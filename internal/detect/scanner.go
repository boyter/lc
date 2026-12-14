// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/boyter/gocodewalker"
)

// Options holds everything the scanner was configured with. Paths says what
// to scan; the rest mirror the command line flags.
type Options struct {
	// Paths is what to scan, "." when empty: each entry is a directory or a
	// single file. A file is always scanned, whatever the ignore, hidden,
	// excluded directory and extension rules say.
	Paths []string

	// MaxSize is how many bytes of each file are checked. Only the first
	// MaxSize bytes are read; a file longer than that is marked Truncated.
	// Zero means DefaultMaxSize.
	MaxSize int64

	// IncludeBinaryFiles is set by the --binary flag. When false, a file
	// containing a null byte is skipped as binary and not detected in.
	// When true every file is scanned, including binary ones.
	IncludeBinaryFiles bool
	// IgnoreIgnoreFile is set by the --no-ignore flag. When true, .ignore
	// files found while walking are not obeyed.
	IgnoreIgnoreFile bool
	// IgnoreGitIgnore is set by the --no-gitignore flag. When true,
	// .gitignore files found while walking are not obeyed.
	IgnoreGitIgnore bool
	// IncludeHidden is set by the --hidden flag. When true, hidden files
	// and hidden directories are walked. Directories named in
	// ExcludeDirectories are never walked even so.
	IncludeHidden bool
	// AllowListExtensions is set by the --include-ext flag. When not empty,
	// a walked file whose extension, with or without a leading dot, is not
	// in the list is not scanned; matching ignores letter case. A file
	// whose name looks like a licence file is always scanned. Named files
	// are never filtered.
	AllowListExtensions []string
	// ExcludeDirectories is set by the --exclude-dir flag: directory names
	// skipped wherever they are found while walking. ".git", ".hg" and
	// ".svn" are always skipped as well, and a directory given as an
	// argument is always scanned whatever this says.
	ExcludeDirectories []string

	// Hashes is set by the SPDX output formats. When true, every regular
	// file that is opened is hashed in full, streamed, into
	// FileResult.MD5, FileResult.SHA1 and FileResult.SHA256, even when
	// detection was cut short by MaxSize and even for files skipped as
	// binary.
	Hashes bool
}

// FileResult is what happened to one file.
type FileResult struct {
	// Path is the path of the file.
	Path string
	// Detection is what was found in it.
	Detection
	// Inherited holds the licences the file inherits from the licence
	// files of the nearest directory that holds one, one entry per
	// licence file, sorted by Path. A Scanner result leaves it empty:
	// NewReport fills it in on its copy of the results.
	Inherited []Inherited
	// Binary is true when the file was skipped as binary.
	Binary bool
	// Err is set when the file could not be read. The path is not
	// repeated inside it: it is in Path.
	Err error
	// Truncated is true when the file is longer than MaxSize, so only
	// its start was checked.
	Truncated bool
	// NotRegular is true when the file was not read because it is not a
	// regular file: a pipe, socket, device, directory behind a symlink,
	// or broken symlink.
	NotRegular bool
	// MD5, SHA1 and SHA256 are the lower-case hex hashes of the whole
	// file, filled in only when Options.Hashes is set. A file that was
	// not read, such as one with an Err, has none of them.
	MD5    string
	SHA1   string
	SHA256 string
}

// DefaultMaxSize is how many bytes of each file are checked when
// Options.MaxSize is not set.
const DefaultMaxSize int64 = 100_000

// Scanner walks a directory, reads files and detects licences in them.
//
// Memory: every FileResult is held in memory until the scan ends, because
// emit is only called once everything is known and the results are sorted
// by path. A scan of a million files retains a million results, each with
// its matches and, when Options.Hashes is set, three hash strings
// (REVIEW finding 5).
//
// Cost: the licence database loads during the scan, on the first file
// without a valid SPDX-License-Identifier line (plan 3.1); a scan of SPDX
// lines alone never pays for it.
type Scanner struct {
	Options  Options
	detector *Detector
	// detectHook, when set, is called on a worker just before it detects a
	// file. It is a test seam only, set before Scan starts and never after:
	// tests use it to cancel the context from inside the scan, at a known
	// point, instead of sleeping and hoping.
	detectHook func(location string)
}

// NewScanner checks the options. The licence data is not loaded until the
// first file that needs it (plan 3.1), so a scan of SPDX lines alone costs
// almost nothing.
func NewScanner(options Options) (*Scanner, error) {
	return &Scanner{Options: options, detector: NewDetector()}, nil
}

// Scan walks the paths in Options.Paths and detects licences in every file
// it finds, calling emit once per file. A directory is walked with the
// usual ignore rules; anything else named (including a symlink to a file,
// and a file that is ignored, hidden, excluded by name or of an excluded
// extension) is scanned directly. Each file is emitted at most once, even when it is
// reached through two paths, such as "lc dir dir/a.go". Paths that could
// not be examined are collected and returned joined at the end, after
// everything else has been scanned; the message carries the path as it was
// given.
//
// The files are read and detected by several workers at once, one per CPU
// as GOMAXPROCS says, and one collector owns the results. emit is called
// only once everything has been scanned, with the results sorted by Path,
// so what the caller sees, the order of the errors and the exit code do
// not depend on which worker finished first.
//
// When ctx is cancelled the walk stops as soon as it can, files still
// waiting in the queue are dropped rather than detected, the queue is
// drained so nothing leaks, nothing is emitted and ctx.Err() is returned.
// Otherwise the joined errors, if any, are returned.
//
// A panic inside the detection of one file is that file's error and never
// the end of the scan: the FileResult carries an *InternalPanicError,
// which errors.Is(err, ErrInternal) recognises, with the panic value and
// the stack. Scan also returns an error matching ErrInternal when any
// file panicked, so a caller that only checks the returned error sees
// the failure (REVIEW finding 3).
func (s *Scanner) Scan(ctx context.Context, emit func(FileResult)) error {
	// The panic counter belongs to this Scan, not to the Scanner: two
	// Scans running at once on one Scanner must not share it, or one
	// resetting it would swallow the other's panics (Codex review
	// finding 11). Workers write it, this goroutine reads it once the
	// scan ends.
	var internalPanics atomic.Int64
	paths := s.Options.Paths
	if len(paths) == 0 {
		paths = []string{"."}
	}

	// seen holds the absolute cleaned path of every file already queued, so
	// a file reached twice is scanned once. Symlinks are not resolved: two
	// arguments naming the same file, such as the "lc dir dir/a.go" example
	// in the Scan documentation above, are still deduplicated, and that is
	// all it takes. newFile is only ever called from this goroutine.
	seen := make(map[string]bool)
	newFile := func(cleaned string) bool {
		abs, err := filepath.Abs(cleaned)
		if err != nil {
			abs = cleaned
		}
		if seen[abs] {
			return false
		}
		seen[abs] = true
		return true
	}

	var dirs []string
	// direct holds the files named on the command line, which are never
	// walked, and which are handed to the workers before the walk starts.
	var direct []scanJob
	var pathErrors []error

	for _, p := range paths {
		if p == "" {
			pathErrors = append(pathErrors, errors.New("empty path"))
			continue
		}
		cleaned := filepath.Clean(p)
		info, err := os.Stat(cleaned)
		if err != nil {
			// Report the cause without the path repeated inside it.
			pathErrors = append(pathErrors, fmt.Errorf("%s: %w", p, errCause(err)))
			continue
		}
		if info.IsDir() {
			// Only directories go to gocodewalker; duplicate files inside a
			// directory are dropped when they come out of the queue.
			dirs = append(dirs, cleaned)
			continue
		}
		if !info.Mode().IsRegular() {
			// A pipe, socket or device named on the command line would
			// hang if read, so it is refused like a missing path.
			pathErrors = append(pathErrors, fmt.Errorf("%s: not a regular file", p))
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !newFile(cleaned) {
			continue
		}
		direct = append(direct, scanJob{ctx: ctx, location: cleaned, filename: filepath.Base(cleaned)})
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	// The workers: one per CPU, as GOMAXPROCS says. There is no --jobs
	// flag, because GOMAXPROCS is how that is asked for. Both channels are
	// bounded, so a tree of a million files never queues anything but
	// paths: only a few times the number of workers' worth at once.
	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan scanJob, 2*workers)
	results := make(chan FileResult, workers)

	// One collector owns the results, so no result is written by two
	// goroutines and none is lost when a worker dies.
	var collected []FileResult
	collectedDone := make(chan struct{})
	go func() {
		defer close(collectedDone)
		for result := range results {
			collected = append(collected, result)
		}
	}()

	var workersDone sync.WaitGroup
	for range workers {
		workersDone.Add(1)
		go func() {
			defer workersDone.Done()
			for job := range jobs {
				// A cancelled context stops detection promptly: files
				// still waiting in the queue are dropped, not detected,
				// so at most the file in hand finishes (REVIEW finding 4).
				// Nothing is emitted either way; Scan returns ctx.Err().
				if ctx.Err() != nil {
					continue
				}
				if s.detectHook != nil {
					s.detectHook(job.location)
				}
				// A panic over one file is that file's error, not the end
				// of the scan: detectJob recovers it, the worker carries
				// on, and the scan still finishes instead of waiting for
				// a result that will never come.
				results <- s.detectJob(job, &internalPanics)
			}
		}()
	}
	// Closing results once every worker is gone is what lets the collector
	// finish, whichever way the workers end.
	go func() {
		workersDone.Wait()
		close(results)
	}()

	// The files named on the command line are queued first, so a file
	// reached both by name and by the walk is reported under the name it
	// was given.
dispatch:
	for _, job := range direct {
		select {
		case jobs <- job:
		case <-ctx.Done():
			break dispatch
		}
	}

	// Directory errors are recorded and the walk carries on. The handler
	// runs on the walking goroutines, so it needs the mutex. The path is
	// named once: errCause strips it from the inner error.
	var walkErrorsMu sync.Mutex
	var walkErrors []walkError
	// cancelled is set when the context was cancelled during the scan, so
	// the walk stops and nothing is emitted.
	cancelled := ctx.Err() != nil
	// fileListQueue is the walker's own queue: bounded, so a huge tree
	// never holds every file path in memory.
	fileListQueue := make(chan *gocodewalker.File, walkQueueSize)
	// A cancelled context means the walk is not started at all, even when
	// it was cancelled while the named files were being queued.
	if len(dirs) > 0 && !cancelled {
		fileWalker := gocodewalker.NewParallelFileWalker(dirs, fileListQueue)
		fileWalker.IgnoreGitIgnore = s.Options.IgnoreGitIgnore
		fileWalker.IgnoreIgnoreFile = s.Options.IgnoreIgnoreFile
		fileWalker.IncludeHidden = s.Options.IncludeHidden
		// Submodules are scanned, so their licences ship too:
		// IgnoreGitModules in gocodewalker means "do not treat
		// .gitmodules paths as ignored", the same sense as our flags.
		fileWalker.IgnoreGitModules = true
		fileWalker.ExcludeDirectory = excludedDirectories(s.Options)
		fileWalker.SetErrorHandler(func(err error) bool {
			var we walkError
			if path := pathOf(err); path != "" {
				we = walkError{path: path, err: fmt.Errorf("%s: %w", path, errCause(err))}
			} else {
				we = walkError{err: err}
			}
			walkErrorsMu.Lock()
			walkErrors = append(walkErrors, we)
			walkErrorsMu.Unlock()
			// true: the walk continues past this directory.
			return true
		})

		// Terminate the walk when the context is cancelled, which is what
		// makes Ctrl-C stop promptly. The done channel makes this
		// goroutine exit as soon as Scan finishes without leaking.
		done := make(chan struct{})
		defer close(done)
		go func() {
			select {
			case <-ctx.Done():
				fileWalker.Terminate()
			case <-done:
			}
		}()

		walkErr := make(chan error, 1)
		go func() { walkErr <- fileWalker.Start() }()

		// This goroutine is the dispatcher: it takes files out of the
		// walker's queue, drops the ones already seen or filtered by
		// --include-ext, and hands the rest to a worker. Keep draining
		// the queue even once the context is cancelled, so the walker is
		// not left blocked on a send, but stop handing work out.
		for f := range fileListQueue {
			if ctx.Err() != nil {
				cancelled = true
				continue
			}
			if !newFile(f.Location) {
				continue
			}
			if !s.keepExtension(f.Filename) {
				continue
			}
			select {
			case jobs <- scanJob{ctx: ctx, location: f.Location, filename: f.Filename}:
			case <-ctx.Done():
				cancelled = true
			}
		}
		// The walker has closed the queue and finished, so this cannot
		// block. It is nil unless the walk was terminated above.
		if err := <-walkErr; err != nil {
			pathErrors = append(pathErrors, err)
		}
	}
	close(jobs)

	// Every worker has seen a closed jobs channel, so they all finish,
	// results is closed and the collector finishes. Nothing is left
	// blocked or leaked on any path out of here.
	<-collectedDone
	if cancelled || ctx.Err() != nil {
		return ctx.Err()
	}

	// emit is called only here, once everything is known, and in path
	// order: the caller prints what it cannot read as the results come
	// in, and the order of those lines must not depend on which worker
	// finished first.
	slices.SortFunc(collected, func(a, b FileResult) int {
		return strings.Compare(a.Path, b.Path)
	})
	for _, result := range collected {
		emit(result)
	}

	// A panic in detection is each file's error too, printed through
	// emit, but a caller that only checks the returned error must still
	// see that lc failed (REVIEW finding 3). One joined error says how
	// many files panicked; the stacks stay in the per-file errors.
	if n := internalPanics.Load(); n > 0 {
		pathErrors = append(pathErrors, fmt.Errorf("%w: panic while checking %d file(s)", ErrInternal, n))
	}

	// The licence data is loaded while the scan runs, so a load that
	// failed is reported here rather than lost: the files were answered
	// from SPDX lines alone.
	if s.detector != nil {
		if err := s.detector.Err(); err != nil {
			pathErrors = append(pathErrors, err)
		}
	}

	// The walking errors are sorted by path for the same reason: the
	// walker reports them from several goroutines at once.
	slices.SortFunc(walkErrors, func(a, b walkError) int {
		return strings.Compare(a.path, b.path)
	})
	for _, we := range walkErrors {
		pathErrors = append(pathErrors, we.err)
	}
	return errors.Join(pathErrors...)
}

// walkQueueSize is how many files the walker may have queued ahead of the
// scanner: enough to keep the workers fed, bounded so that scanning a very
// large tree does not hold every file path in memory.
const walkQueueSize = 1000

// walkError is one directory the walker could not read, with the path it
// was reported for, so the errors can be sorted rather than coming out in
// whichever order the walking goroutines found them.
type walkError struct {
	path string
	err  error
}

// scanJob is one file to read and detect: a path and the file name the
// detection is told it has.
type scanJob struct {
	ctx      context.Context
	location string
	filename string
}

// detectJob reads and detects one file. A panic inside is that file's
// error, not the end of the scan: recover turns it into a FileResult whose
// Path names the file once and whose Err is an *InternalPanicError with
// the panic value and the stack, so the failure is unmistakable (it says
// "internal error" and errors.Is(err, ErrInternal) matches) and the worker
// carries on.
func (s *Scanner) detectJob(job scanJob, internalPanics *atomic.Int64) (result FileResult) {
	defer func() {
		if p := recover(); p != nil {
			internalPanics.Add(1)
			result = FileResult{
				Path: job.location,
				Err: &InternalPanicError{
					Value: p,
					Stack: string(debug.Stack()),
				},
			}
		}
	}()
	return s.scanFile(job.ctx, job.location, job.filename)
}

// ErrInternal marks a failure caused by a bug in lc itself, never by the
// files scanned: a panic during the detection of a file. Scan returns an
// error matching it when any file panicked, and each such FileResult
// carries an *InternalPanicError, which also matches.
var ErrInternal = errors.New("internal error")

// InternalPanicError is the error of a file whose detection panicked:
// lc hit a bug rather than a problem with the file. Value is what the
// panic carried and Stack is the stack trace at the recover. It matches
// errors.Is(err, ErrInternal).
type InternalPanicError struct {
	Value any
	Stack string
}

func (e *InternalPanicError) Error() string {
	return fmt.Sprintf("internal error: panic while checking the file: %v\n%s", e.Value, e.Stack)
}

// Unwrap makes errors.Is(err, ErrInternal) true.
func (e *InternalPanicError) Unwrap() error { return ErrInternal }

// pathOf returns the path held in an *fs.PathError, or "" when there is
// none.
func pathOf(err error) string {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Path
	}
	return ""
}

// errCause reports why something failed without the path repeated inside
// it: the inner error of an *fs.PathError, which errors.Is still sees.
func errCause(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

// scanFile reads one file, at most Options.MaxSize bytes of it, and
// detects licences in what was read. Anything that is not a regular file
// is marked NotRegular and never opened: reading a pipe or a device can
// hang forever.
func (s *Scanner) scanFile(ctx context.Context, location string, filename string) FileResult {
	result := FileResult{Path: location}

	info, err := os.Stat(location)
	if err != nil {
		// A missing file or a symlink loop is skipped only when Lstat
		// confirms the path is a symlink. Otherwise, such as a file
		// deleted during the scan, it is an error.
		if errors.Is(err, fs.ErrNotExist) || isLoopError(err) {
			if li, lerr := os.Lstat(location); lerr == nil && li.Mode()&os.ModeSymlink != 0 {
				result.NotRegular = true
				return result
			}
		}
		result.Err = errCause(err)
		return result
	}
	if !info.Mode().IsRegular() {
		// A pipe, socket, device, or a directory behind a symlink.
		result.NotRegular = true
		return result
	}

	file, err := os.Open(location)
	if err != nil {
		result.Err = errCause(err)
		return result
	}
	defer func() { _ = file.Close() }()

	maxSize := s.Options.MaxSize
	if maxSize <= 0 {
		maxSize = DefaultMaxSize
	}

	// Read one byte more than the limit to learn whether the file was
	// cut short, and never more than that. maxSize+1 overflows to a
	// negative number when MaxSize is math.MaxInt64 and no file can be
	// longer than that, so all of it is read then.
	reader := io.Reader(file)
	if limit := maxSize + 1; limit > 0 {
		reader = io.LimitReader(file, limit)
	}
	// When hashes are asked for, everything read for detection also goes
	// into the two hash writers, streamed: the file is never held twice
	// in memory. What is left past the limit is drained below, so the
	// hashes always cover the whole file.
	var md5Hash, sha1Hash, sha256Hash hash.Hash
	if s.Options.Hashes {
		md5Hash, sha1Hash, sha256Hash = md5.New(), sha1.New(), sha256.New()
		readers := []io.Writer{md5Hash, sha1Hash, sha256Hash}
		reader = io.TeeReader(reader, io.MultiWriter(readers...))
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		result.Err = errCause(err)
		return result
	}
	if int64(len(data)) > maxSize {
		result.Truncated = true
		data = data[:maxSize]
		if sha1Hash != nil {
			// Hash the rest of the file, which detection did not read.
			// The file is still open at the byte detection stopped
			// at: copy the rest into the hash writers.
			writers := []io.Writer{md5Hash, sha1Hash, sha256Hash}
			if _, derr := io.Copy(io.MultiWriter(writers...), file); derr != nil {
				result.Err = errCause(derr)
				return result
			}
		}
	}
	if sha1Hash != nil {
		result.MD5 = hex.EncodeToString(md5Hash.Sum(nil))
		result.SHA1 = hex.EncodeToString(sha1Hash.Sum(nil))
		result.SHA256 = hex.EncodeToString(sha256Hash.Sum(nil))
	}

	// TODO actually it shouldn't even read it unless the filename is useful
	if !s.Options.IncludeBinaryFiles && isBinary(data) {
		result.Binary = true
		return result
	}

	// Stop before the expensive part: a cancelled context must not pay
	// for loading the licence data for a file nobody will see (REVIEW
	// finding 4). Scan discards the result when it was cancelled.
	if err := ctx.Err(); err != nil {
		result.Err = err
		return result
	}

	// The cut is handed in: an SPDX line on the final, incomplete line
	// of a cut file is a fragment and is not answered (Codex review
	// finding 2).
	result.Detection = s.detector.DetectCut(filename, data, result.Truncated)
	return result
}

// isBinary checks if the content is binary by looking for null bytes, which
// is how GNU grep, git and ripgrep check for binary files
func isBinary(data []byte) bool {
	for _, b := range data {
		if b == 0 {
			return true
		}
	}
	return false
}

// excludedDirectories returns the directory names the walker must never
// enter: always the version control directories, then whatever
// --exclude-dir named, cleaned, dropping empty names and ".".
func excludedDirectories(options Options) []string {
	dirs := []string{".git", ".hg", ".svn"}
	for _, dir := range options.ExcludeDirectories {
		cleaned := filepath.Clean(dir)
		if cleaned == "" || cleaned == "." {
			continue
		}
		dirs = append(dirs, cleaned)
	}
	return dirs
}

// keepExtension reports whether a walked file should be scanned under
// --include-ext: any file when the list is empty, otherwise files whose
// extension, with or without a leading dot, is listed (ignoring letter
// case) and files whose name looks like a licence file name.
func (s *Scanner) keepExtension(filename string) bool {
	if len(s.Options.AllowListExtensions) == 0 {
		return true
	}
	if IsLicenceFile(filename) {
		return true
	}
	extension := strings.ToLower(strings.TrimPrefix(gocodewalker.GetExtension(filename), "."))
	return slices.ContainsFunc(s.Options.AllowListExtensions, func(allowed string) bool {
		return extension == strings.ToLower(strings.TrimPrefix(allowed, "."))
	})
}
