// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
	"os"

	"github.com/boyter/gocodewalker"
)

// Options holds everything the scanner was configured with. Directory says
// what to scan; the rest mirror the command line flags and are not acted on
// yet.
type Options struct {
	// Directory is what to scan, "." when empty.
	Directory string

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
	if options.Directory == "" {
		options.Directory = "."
	}
	detector, err := NewDetector()
	if err != nil {
		return nil, err
	}
	return &Scanner{Options: options, detector: detector}, nil
}

// Scan walks the directory, reads each file, detects licences in it and calls
// emit once per file, including files with no match and files that were
// skipped as binary or could not be read. emit is never called twice at once
// and is never called after Scan returns.
//
// When ctx is cancelled the walk stops as soon as it can, the file queue is
// drained so nothing leaks, emit stops being called and ctx.Err() is
// returned. Otherwise the error from the walk is returned.
func (s *Scanner) Scan(ctx context.Context, emit func(FileResult)) error {
	fileListQueue := make(chan *gocodewalker.File, 1000)

	fileWalker := gocodewalker.NewFileWalker(s.Options.Directory, fileListQueue)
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
		emit(s.scanFile(f.Location, f.Filename))
	}

	if cancelled || ctx.Err() != nil {
		return ctx.Err()
	}
	return <-walkErr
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
