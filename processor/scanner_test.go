// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// newTestScanner builds a Scanner wired to the shared test detector, so a
// test does not load the ~1.4 GB licence database again. Only
// TestScanNoPathsScansCurrentDir should call NewScanner itself.
func newTestScanner(t *testing.T, paths ...string) *Scanner {
	t.Helper()
	return &Scanner{Options: Options{Paths: paths}, detector: testDetector()}
}

// scanFile writes content to dir with the given name and returns the path.
func scanFile(t *testing.T, dir string, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestScanEmitsOncePerFile checks Scan calls emit exactly once for every
// file in the directory, including unreadable, binary and truncated ones.
func TestScanEmitsOncePerFile(t *testing.T) {
	dir := t.TempDir()

	plain := scanFile(t, dir, "plain.txt", []byte("just some words here, no licence at all\n"))
	spdx := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n\npackage a\n"))
	licence := scanFile(t, dir, "LICENSE", []byte(mitLicenceText))
	noMatch := scanFile(t, dir, "COPYING", []byte("This file is about cheese.\n"))
	binary := scanFile(t, dir, "bin.dat", []byte("binary\x00data\n// SPDX-License-Identifier: MIT\n"))
	// The SPDX marker is past byte 100,000, which Scan must not look at.
	truncated := scanFile(t, dir, "big.txt",
		append([]byte(strings.Repeat("x", 100_000)), []byte("// SPDX-License-Identifier: MIT\n")...))

	var unreadable string
	if os.Geteuid() != 0 {
		unreadable = scanFile(t, dir, "unreadable.go", []byte("// SPDX-License-Identifier: MIT\n"))
		if err := os.Chmod(unreadable, 0o000); err != nil {
			t.Fatal(err)
		}
	}

	wantFiles := map[string]bool{
		plain: true, spdx: true, licence: true, noMatch: true,
		binary: true, truncated: true,
	}
	// When running as root chmod 0o000 does not make a file unreadable,
	// so only expect it when it was actually made unreadable.
	if unreadable != "" {
		wantFiles[unreadable] = true
	}

	scanner := newTestScanner(t, dir)

	var mu sync.Mutex
	got := map[string]FileResult{}
	count := 0
	err := scanner.Scan(context.Background(), func(result FileResult) {
		mu.Lock()
		defer mu.Unlock()
		count++
		if _, twice := got[result.Path]; twice {
			t.Errorf("emit called twice for %s", result.Path)
		}
		got[result.Path] = result
	})
	if err != nil {
		t.Fatal(err)
	}

	if count != len(wantFiles) {
		t.Errorf("emit called %d times, want %d", count, len(wantFiles))
	}
	for path := range got {
		if !wantFiles[path] {
			t.Errorf("emitted a file that was not created: %s", path)
		}
	}
	for path := range wantFiles {
		if _, missing := got[path]; !missing {
			t.Errorf("no emit for %s", path)
		}
	}

	// Each file must carry what the old loop decided about it.
	if r := got[plain]; r.Binary || r.Err != nil || r.LicenceFile || len(r.Matches) != 0 {
		t.Errorf("plain.txt = %+v", r)
	}
	if r := got[spdx]; r.Binary || r.Err != nil || len(r.Matches) != 1 ||
		r.Matches[0].LicenseIDs[0] != "MIT" || r.Matches[0].Method != MatchTypeSpdx {
		t.Errorf("a.go = %+v", r)
	}
	if r := got[licence]; r.Binary || r.Err != nil || !r.LicenceFile || len(r.Matches) == 0 {
		t.Errorf("LICENSE = %+v", r)
	}
	if r := got[noMatch]; r.Binary || r.Err != nil || !r.LicenceFile || len(r.Matches) != 0 {
		t.Errorf("COPYING = %+v", r)
	}
	if r := got[binary]; !r.Binary || r.Err != nil || len(r.Matches) != 0 {
		t.Errorf("bin.dat = %+v, want Binary and nothing else", r)
	}
	if r := got[truncated]; r.Binary || r.Err != nil || len(r.Matches) != 0 {
		t.Errorf("big.txt = %+v, want no matches, the SPDX line is past 100,000 bytes", r)
	}
	if unreadable != "" {
		if r := got[unreadable]; r.Err == nil {
			t.Errorf("unreadable.go = %+v, want a read error", r)
		}
	}
}

// TestScanCancelled checks a cancelled context stops the walk, emit is not
// called and ctx.Err() is returned.
func TestScanCancelled(t *testing.T) {
	dir := t.TempDir()
	for i := range 20 {
		scanFile(t, dir, fmt.Sprintf("file%02d.txt", i),
			[]byte("// SPDX-License-Identifier: MIT\n"))
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	scanner := newTestScanner(t, dir)

	emitCount := 0
	err := scanner.Scan(ctx, func(result FileResult) {
		emitCount++
	})
	if err != context.Canceled {
		t.Errorf("Scan error = %v, want context.Canceled", err)
	}
	if emitCount != 0 {
		t.Errorf("emit called %d times after cancellation, want 0", emitCount)
	}
}

// scanAll runs Scan and returns the emitted paths and the error.
func scanAll(t *testing.T, scanner *Scanner) ([]string, error) {
	t.Helper()
	paths := []string{}
	err := scanner.Scan(context.Background(), func(result FileResult) {
		paths = append(paths, result.Path)
	})
	return paths, err
}

// sorted returns a sorted copy of a, so tests can compare with slices.Equal.
func sorted(in []string) []string {
	out := append([]string(nil), in...)
	slices.Sort(out)
	return out
}

// TestScanNoPathsScansCurrentDir checks Scan with no paths scans ".", with
// paths printed without a "./" prefix.
func TestScanNoPathsScansCurrentDir(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	t.Chdir(dir)

	scanner, err := NewScanner(Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := scanAll(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"a.go"}) {
		t.Errorf("paths = %v, want [a.go] with no ./ prefix", got)
	}
}

// TestScanOneDirectory checks a single directory argument is walked.
func TestScanOneDirectory(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, "sub/b.go", []byte("// SPDX-License-Identifier: BSD-3-Clause\n"))

	got, err := scanAll(t, newTestScanner(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "a.go"), filepath.Join(dir, "sub", "b.go")}
	if !slices.Equal(sorted(got), sorted(want)) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

// TestScanSeveralDirectories checks several directory arguments are all
// walked.
func TestScanSeveralDirectories(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	scanFile(t, dirA, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dirB, "b.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got, err := scanAll(t, newTestScanner(t, dirA, dirB))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dirA, "a.go"), filepath.Join(dirB, "b.go")}
	if !slices.Equal(sorted(got), sorted(want)) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

// TestScanOverlappingDirectories checks a directory given together with one
// of its own subdirectories reports every file once.
func TestScanOverlappingDirectories(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, "sub/b.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got, err := scanAll(t, newTestScanner(t, dir, filepath.Join(dir, "sub"), dir))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "a.go"), filepath.Join(dir, "sub", "b.go")}
	if !slices.Equal(sorted(got), sorted(want)) {
		t.Errorf("paths = %v, want each file once: %v", got, want)
	}
}

// TestScanNamedFile checks a single file argument is scanned directly.
func TestScanNamedFile(t *testing.T) {
	dir := t.TempDir()
	file := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got, err := scanAll(t, newTestScanner(t, file))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{file}) {
		t.Errorf("paths = %v, want [%s]", got, file)
	}
}

// TestScanSeveralNamedFiles checks several file arguments are all scanned.
func TestScanSeveralNamedFiles(t *testing.T) {
	dir := t.TempDir()
	a := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	b := scanFile(t, dir, "b.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got, err := scanAll(t, newTestScanner(t, a, b, a))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{a, b}
	if !slices.Equal(sorted(got), sorted(want)) {
		t.Errorf("paths = %v, want each file once: %v", got, want)
	}
}

// TestScanFileInsideGivenDirectory checks a file given together with the
// directory that contains it is reported once, under the path as given.
func TestScanFileInsideGivenDirectory(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got, err := scanAll(t, newTestScanner(t, dir, filepath.Join(dir, "a.go")))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{filepath.Join(dir, "a.go")}) {
		t.Errorf("paths = %v, want the file once", got)
	}
}

// TestScanNamedFileBypassesIgnoreRules checks a named file is scanned even
// when it is hidden or gitignored, rules the walker would apply.
func TestScanNamedFileBypassesIgnoreRules(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".hidden.go\nsecret.go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hidden := scanFile(t, dir, ".hidden.go", []byte("// SPDX-License-Identifier: MIT\n"))
	ignored := scanFile(t, dir, "secret.go", []byte("// SPDX-License-Identifier: MIT\n"))

	// Walking the directory alone must skip both files...
	got, err := scanAll(t, newTestScanner(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("walking the directory emitted %v, want nothing", got)
	}

	// ...but naming either one scans it anyway.
	got, err = scanAll(t, newTestScanner(t, hidden, ignored))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sorted(got), sorted([]string{hidden, ignored})) {
		t.Errorf("paths = %v, want [%s %s]", got, hidden, ignored)
	}
}

// TestScanMissingPathWithGoodPath checks a path that does not exist is
// reported, while a good path is still scanned, and the error names the
// missing path as it was given.
func TestScanMissingPathWithGoodPath(t *testing.T) {
	dir := t.TempDir()
	file := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	missing := filepath.Join(dir, "no-such-thing")

	got, err := scanAll(t, newTestScanner(t, missing, file))
	if err == nil {
		t.Fatal("Scan returned no error for a missing path")
	}
	if !strings.Contains(err.Error(), missing) {
		t.Errorf("error %q does not name the missing path %q", err, missing)
	}
	if !slices.Equal(got, []string{file}) {
		t.Errorf("paths = %v, want the good file still scanned: [%s]", got, file)
	}
}

// TestScanMissingPathAlone checks the same for a missing path given on its
// own: an error, nothing emitted.
func TestScanMissingPathAlone(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "no-such-thing")

	got, err := scanAll(t, newTestScanner(t, missing))
	if err == nil {
		t.Fatal("Scan returned no error for a missing path")
	}
	if !strings.Contains(err.Error(), missing) {
		t.Errorf("error %q does not name the missing path %q", err, missing)
	}
	if len(got) != 0 {
		t.Errorf("paths = %v, want nothing", got)
	}
}

// TestScanEmptyPath checks an empty path argument is an error, like a
// missing path, while the rest is still scanned; only a wholly empty list
// means the current directory.
func TestScanEmptyPath(t *testing.T) {
	dir := t.TempDir()
	file := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got, err := scanAll(t, newTestScanner(t, "", file))
	if err == nil {
		t.Fatal("Scan returned no error for an empty path")
	}
	if !strings.Contains(err.Error(), "empty path") {
		t.Errorf("error %q does not mention %q", err, "empty path")
	}
	if !slices.Equal(got, []string{file}) {
		t.Errorf("paths = %v, want the good file still scanned: [%s]", got, file)
	}
}

// TestScanMissingPathMessage checks a missing path is reported once as
// "path: no such file or directory", without the path repeated inside the
// stat error, and that errors.Is still sees fs.ErrNotExist.
func TestScanMissingPathMessage(t *testing.T) {
	t.Chdir(t.TempDir())

	_, err := scanAll(t, newTestScanner(t, "no-such-thing"))
	if err == nil {
		t.Fatal("Scan returned no error for a missing path")
	}
	if want := "no-such-thing: no such file or directory"; err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("errors.Is(%v, fs.ErrNotExist) = false, want true", err)
	}
}

// TestScanTrailingSlash checks "dir/" scans the directory, printing paths
// under the cleaned name.
func TestScanTrailingSlash(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got, err := scanAll(t, newTestScanner(t, dir+string(os.PathSeparator)))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "a.go")}
	if !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

// TestScanSymlinkArguments checks a symlink to a directory given as an
// argument is walked, and a symlink to a file is scanned, both under the
// name as given.
func TestScanSymlinkArguments(t *testing.T) {
	dir := t.TempDir()
	real := scanFile(t, dir, "real/a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	dirLink := filepath.Join(dir, "dirlink")
	if err := os.Symlink(filepath.Join(dir, "real"), dirLink); err != nil {
		t.Skipf("symlinks are not supported here: %v", err)
	}
	fileLink := filepath.Join(dir, "filelink")
	if err := os.Symlink(real, fileLink); err != nil {
		t.Skipf("symlinks are not supported here: %v", err)
	}

	got, err := scanAll(t, newTestScanner(t, dirLink, fileLink))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dirLink, "a.go"), fileLink}
	if !slices.Equal(sorted(got), sorted(want)) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

// TestIsBinaryStandalone covers the plain isBinary function.
func TestIsBinaryStandalone(t *testing.T) {
	if isBinary([]byte{0}) != true {
		t.Errorf("a null byte should be binary")
	}
	if isBinary([]byte("MIT License\n")) != false {
		t.Errorf("text should not be binary")
	}
	if isBinary(nil) != false {
		t.Errorf("empty content should not be binary")
	}
}

// TestScanCancelledPartway checks a context cancelled partway through the
// walk (inside emit, after the first file of a directory of 2,000 small
// files) returns context.Canceled, emit is called exactly once and no
// goroutines are left behind.
func TestScanCancelledPartway(t *testing.T) {
	dir := t.TempDir()
	for i := range 2000 {
		scanFile(t, dir, fmt.Sprintf("file%04d.txt", i),
			[]byte("// SPDX-License-Identifier: MIT\n"))
	}

	before := runtime.NumGoroutine()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	emitCount := 0
	err := newTestScanner(t, dir).Scan(ctx, func(FileResult) {
		emitCount++
		cancel()
	})

	if err != context.Canceled {
		t.Errorf("Scan error = %v, want context.Canceled", err)
	}
	if emitCount != 1 {
		t.Errorf("emit called %d times, want exactly 1", emitCount)
	}

	// Give the walk and its goroutines a moment to wind down, retrying for
	// up to two seconds, then check nothing leaked.
	deadline := time.Now().Add(2 * time.Second)
	var after int
	for {
		after = runtime.NumGoroutine()
		if after <= before {
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("goroutines leaked: %d before, %d after", before, after)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
}
