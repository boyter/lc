// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/boyter/gocodewalker"
)

// Options holds everything the scanner was configured with. Paths says what
// to scan; the rest mirror the command line flags.
type Options struct {
	// Paths is what to scan, "." when empty: each entry is a directory or a
	// single file. A file is always scanned, whatever the ignore, hidden,
	// excluded directory and extension rules say.
	Paths []string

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
}

// FileResult is what happened to one file.
type FileResult struct {
	// Path is the path of the file.
	Path string
	// Detection is what was found in it.
	Detection
	// Binary is true when the file was skipped as binary.
	Binary bool
	// Err is set when the file could not be read.
	Err error
}

// maxDetectBytes is how much of each file is handed to Detect.
const maxDetectBytes = 100_000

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
			var pathErr *fs.PathError
			if errors.As(err, &pathErr) {
				err = pathErr.Err
			}
			pathErrors = append(pathErrors, fmt.Errorf("%s: %w", p, err))
			continue
		}
		if info.IsDir() {
			// Only directories go to gocodewalker; duplicate files inside a
			// directory are dropped when they come out of the queue.
			dirs = append(dirs, cleaned)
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
	pathErrors = append(pathErrors, <-walkErr)
	return errors.Join(pathErrors...)
}

// scanFile reads one file and detects licences in it.
func (s *Scanner) scanFile(location string, filename string) FileResult {
	result := FileResult{Path: location}

	data, err := os.ReadFile(location)
	if err != nil {
		result.Err = err
		return result
	}

	// TODO should be configurable and avoid doing it at all
	// TODO actually it shouldn't even read it unless the filename is useful
	if len(data) > maxDetectBytes {
		data = data[:maxDetectBytes]
	}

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
