// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/boyter/gocodewalker"
)

// Options holds everything the scanner was configured with. Paths says what
// to scan; the rest mirror the command line flags and are not acted on yet.
type Options struct {
	// Paths is what to scan, "." when empty: each entry is a directory or a
	// single file. A file is always scanned, whatever the ignore, hidden and
	// extension rules say.
	Paths []string

	// IncludeBinaryFiles is set by the --binary flag.
	// Not yet applied: plan 1.3.
	IncludeBinaryFiles bool
	// IgnoreIgnoreFile is set by the --no-ignore flag.
	// Not yet applied: plan 1.3.
	IgnoreIgnoreFile bool
	// IgnoreGitIgnore is set by the --no-gitignore flag.
	// Not yet applied: plan 1.3.
	IgnoreGitIgnore bool
	// IncludeHidden is set by the --hidden flag.
	// Not yet applied: plan 1.3.
	IncludeHidden bool
	// AllowListExtensions is set by the --include-ext flag.
	// Not yet applied: plan 1.3.
	AllowListExtensions []string
	// Format is set by the --format flag.
	// Not yet applied: plan 1.3.
	Format string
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
// and a file that is ignored, hidden or of an excluded extension) is
// scanned directly. Each file is emitted at most once, even when it is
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
	fileWalker.IgnoreGitIgnore = false
	fileWalker.IgnoreIgnoreFile = false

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

	if isBinary(data) {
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
