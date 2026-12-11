// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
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
	"slices"
	"strings"
	"sync"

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
	// FileResult.SHA1 and FileResult.SHA256, even when detection was cut
	// short by MaxSize and even for files skipped as binary.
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
	// SHA1 and SHA256 are the lower-case hex hashes of the whole file,
	// filled in only when Options.Hashes is set. A file that was not
	// read, such as one with an Err, has neither.
	SHA1   string
	SHA256 string
}

// DefaultMaxSize is how many bytes of each file are checked when
// Options.MaxSize is not set.
const DefaultMaxSize int64 = 100_000

// Scanner walks a directory, reads files and detects licences in them.
type Scanner struct {
	Options  Options
	detector *Detector
}

// NewScanner checks the options and loads the licence data once.
func NewScanner(options Options) (*Scanner, error) {
	detector, err := NewDetector()
	if err != nil {
		return nil, err
	}
	return &Scanner{Options: options, detector: detector}, nil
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
// When ctx is cancelled the walk stops as soon as it can, the file queue is
// drained so nothing leaks, emit stops being called and ctx.Err() is
// returned. Otherwise the joined errors, if any, are returned.
func (s *Scanner) Scan(ctx context.Context, emit func(FileResult)) error {
	paths := s.Options.Paths
	if len(paths) == 0 {
		paths = []string{"."}
	}

	// seen holds the absolute cleaned path of every file already emitted, so
	// a file reached twice is reported once. Symlinks are not resolved: two
	// arguments naming the same file, such as the "lc dir dir/a.go" example
	// in the Scan documentation above, are still deduplicated, and that is
	// all it takes.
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
		emit(s.scanFile(cleaned, filepath.Base(cleaned)))
	}

	if len(dirs) == 0 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.Join(pathErrors...)
	}

	fileListQueue := make(chan *gocodewalker.File, 1000)

	fileWalker := gocodewalker.NewParallelFileWalker(dirs, fileListQueue)
	fileWalker.IgnoreGitIgnore = s.Options.IgnoreGitIgnore
	fileWalker.IgnoreIgnoreFile = s.Options.IgnoreIgnoreFile
	fileWalker.IncludeHidden = s.Options.IncludeHidden
	// Submodules are scanned, so their licences ship too: IgnoreGitModules
	// in gocodewalker means "do not treat .gitmodules paths as ignored",
	// the same sense as our flags.
	fileWalker.IgnoreGitModules = true
	fileWalker.ExcludeDirectory = excludedDirectories(s.Options)

	// Directory errors are recorded and the walk carries on. The handler
	// runs on the walking goroutines, so it needs the mutex. The path is
	// named once: errCause strips it from the inner error.
	var walkErrorsMu sync.Mutex
	var walkErrors []error
	fileWalker.SetErrorHandler(func(err error) bool {
		walkErrorsMu.Lock()
		defer walkErrorsMu.Unlock()
		if path := pathOf(err); path != "" {
			walkErrors = append(walkErrors, fmt.Errorf("%s: %w", path, errCause(err)))
		} else {
			walkErrors = append(walkErrors, err)
		}
		// true: the walk continues past this directory.
		return true
	})

	// Terminate the walk when the context is cancelled. The done channel
	// makes this goroutine exit as soon as Scan finishes without leaking.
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

	// Keep draining the queue even once the context is cancelled, so the
	// walker is not left blocked on a send, but stop calling emit.
	cancelled := false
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
		emit(s.scanFile(f.Location, f.Filename))
	}

	if cancelled || ctx.Err() != nil {
		return ctx.Err()
	}
	walkErrorsMu.Lock()
	pathErrors = append(pathErrors, walkErrors...)
	walkErrorsMu.Unlock()
	// Collect the walker's error here. The handler always continues, so
	// it is nil unless the walk was terminated above.
	pathErrors = append(pathErrors, <-walkErr)
	return errors.Join(pathErrors...)
}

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
func (s *Scanner) scanFile(location string, filename string) FileResult {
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
	var sha1Hash, sha256Hash hash.Hash
	if s.Options.Hashes {
		sha1Hash, sha256Hash = sha1.New(), sha256.New()
		reader = io.TeeReader(reader, io.MultiWriter(sha1Hash, sha256Hash))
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
			if _, derr := io.Copy(io.MultiWriter(sha1Hash, sha256Hash), file); derr != nil {
				result.Err = errCause(derr)
				return result
			}
		}
	}
	if sha1Hash != nil {
		result.SHA1 = hex.EncodeToString(sha1Hash.Sum(nil))
		result.SHA256 = hex.EncodeToString(sha256Hash.Sum(nil))
	}

	// TODO actually it shouldn't even read it unless the filename is useful
	if !s.Options.IncludeBinaryFiles && isBinary(data) {
		result.Binary = true
		return result
	}

	result.Detection = s.detector.Detect(filename, data)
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
