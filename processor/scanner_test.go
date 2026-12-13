// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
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
	// The SPDX marker is past the default limit of 100,000 bytes, which
	// Scan must not look at, and the file is cut short at that limit.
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
	if r := got[truncated]; r.Binary || r.Err != nil || !r.Truncated || len(r.Matches) != 0 {
		t.Errorf("big.txt = %+v, want Truncated and no matches, the SPDX line is past 100,000 bytes", r)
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

// scanWithOptions runs Scan over dir with the given options, which are
// merged into the defaults newTestScanner uses, and returns the emitted
// paths sorted.
func scanWithOptions(t *testing.T, dir string, options Options) []string {
	t.Helper()
	options.Paths = []string{dir}
	scanner := &Scanner{Options: options, detector: testDetector()}
	got, err := scanAll(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	return sorted(got)
}

// relative returns names in paths relative to dir with forward slashes,
// so a test can compare sets of names rather than absolute paths.
func relative(t *testing.T, dir string, paths []string) []string {
	t.Helper()
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		r, err := filepath.Rel(dir, p)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, filepath.ToSlash(r))
	}
	slices.Sort(out)
	return out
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

// scanResults runs Scan and returns every emitted result by path, plus
// the error.
func scanResults(t *testing.T, scanner *Scanner) (map[string]FileResult, error) {
	t.Helper()
	byPath := map[string]FileResult{}
	err := scanner.Scan(context.Background(), func(r FileResult) { byPath[r.Path] = r })
	return byPath, err
}

// TestScanUnreadableFile checks a file that cannot be read is emitted
// with an error, the rest of the directory is still scanned, and Scan
// itself returns no error: the file-level error travels in the result.
func TestScanUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, chmod 0o000 does not make a file unreadable")
	}
	dir := t.TempDir()
	good := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	bad := scanFile(t, dir, "unreadable.go", []byte("// SPDX-License-Identifier: MIT\n"))
	if err := os.Chmod(bad, 0o000); err != nil {
		t.Fatal(err)
	}

	got, err := scanResults(t, newTestScanner(t, dir))
	if err != nil {
		t.Errorf("Scan error = %v, want nil: the file error travels in the result", err)
	}
	if len(got) != 2 {
		t.Errorf("emitted %d files, want 2", len(got))
	}
	if r := got[good]; r.Err != nil || r.NotRegular || len(r.Matches) != 1 {
		t.Errorf("a.go = %+v, want one MIT match and no error", r)
	}
	if r := got[bad]; r.Err == nil || r.NotRegular || r.Binary || len(r.Matches) != 0 {
		t.Errorf("unreadable.go = %+v, want a read error and nothing else", r)
	}
}

// TestScanUnreadableDirectory checks a directory that cannot be walked is
// reported exactly once, in the form "path: reason" with the path once,
// while the siblings are still scanned.
func TestScanUnreadableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, chmod 0o000 does not make a directory unreadable")
	}
	dir := t.TempDir()
	good := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	bad := filepath.Join(dir, "locked")
	if err := os.Mkdir(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	scanFile(t, bad, "b.go", []byte("// SPDX-License-Identifier: MIT\n"))
	if err := os.Chmod(bad, 0o000); err != nil {
		t.Fatal(err)
	}
	// t.TempDir cannot remove a directory it cannot read, so make it
	// readable again for the cleanup.
	t.Cleanup(func() { _ = os.Chmod(bad, 0o755) })

	got, err := scanResults(t, newTestScanner(t, dir))
	if err == nil {
		t.Fatal("Scan returned no error for an unreadable directory")
	}
	if n := strings.Count(err.Error(), bad); n != 1 {
		t.Errorf("unreadable directory named %d times in %q, want once", n, err)
	}
	if len(got) != 1 || got[good].Err != nil {
		t.Errorf("results = %+v, want a.go scanned", got)
	}
}

// TestScanMaxSize checks MaxSize: a marker just inside the limit is
// found, one just outside is not, a file exactly at the limit is not
// Truncated and one byte more is, and 0 means DefaultMaxSize.
func TestScanMaxSize(t *testing.T) {
	const maxSize = 100
	const marker = "// SPDX-License-Identifier: MIT\n"
	dir := t.TempDir()

	inside := scanFile(t, dir, "inside.txt",
		append([]byte(strings.Repeat("x", maxSize-len(marker))), []byte(marker)...))
	outside := scanFile(t, dir, "outside.txt",
		append([]byte(strings.Repeat("x", maxSize)), []byte(marker)...))
	exact := scanFile(t, dir, "exact.txt", []byte(strings.Repeat("x", maxSize)))
	over := scanFile(t, dir, "over.txt", []byte(strings.Repeat("x", maxSize+1)))

	scanner := &Scanner{Options: Options{Paths: []string{dir}, MaxSize: maxSize}, detector: testDetector()}
	got, err := scanResults(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	if r := got[inside]; r.Truncated || len(r.Matches) != 1 || r.Matches[0].LicenseIDs[0] != "MIT" {
		t.Errorf("inside.txt = %+v, want the marker found and not Truncated", r)
	}
	if r := got[outside]; !r.Truncated || len(r.Matches) != 0 {
		t.Errorf("outside.txt = %+v, want Truncated and no match", r)
	}
	if r := got[exact]; r.Truncated {
		t.Errorf("exact.txt = %+v, want not Truncated at exactly the limit", r)
	}
	if r := got[over]; !r.Truncated {
		t.Errorf("over.txt = %+v, want Truncated one byte over the limit", r)
	}

	// 0 means DefaultMaxSize.
	insideDefault := scanFile(t, dir, "inside-default.txt",
		append([]byte(strings.Repeat("x", int(DefaultMaxSize)-len(marker))), []byte(marker)...))
	outsideDefault := scanFile(t, dir, "outside-default.txt",
		append([]byte(strings.Repeat("x", int(DefaultMaxSize))), []byte(marker)...))

	scanner = &Scanner{Options: Options{Paths: []string{dir}}, detector: testDetector()}
	got, err = scanResults(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	if r := got[insideDefault]; r.Truncated || len(r.Matches) != 1 {
		t.Errorf("inside-default.txt = %+v, want the marker found at the default limit", r)
	}
	if r := got[outsideDefault]; !r.Truncated || len(r.Matches) != 0 {
		t.Errorf("outside-default.txt = %+v, want Truncated past the default limit", r)
	}
}

// TestScanSymlinkProblemsWhileWalking checks what is found while walking
// and cannot be read is marked NotRegular and is not an error: a broken
// symlink, a symlink loop, and a symlink to a directory, which is not
// followed. A good file beside them is still scanned.
func TestScanSymlinkProblemsWhileWalking(t *testing.T) {
	dir := t.TempDir()
	good := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	real := scanFile(t, dir, "real/b.go", []byte("// SPDX-License-Identifier: MIT\n"))

	broken := filepath.Join(dir, "broken")
	if err := os.Symlink(filepath.Join(dir, "nowhere"), broken); err != nil {
		t.Skipf("symlinks are not supported here: %v", err)
	}
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Skipf("symlinks are not supported here: %v", err)
	}
	dirLink := filepath.Join(dir, "dirlink")
	if err := os.Symlink(filepath.Join(dir, "real"), dirLink); err != nil {
		t.Skipf("symlinks are not supported here: %v", err)
	}

	got, err := scanResults(t, newTestScanner(t, dir))
	if err != nil {
		t.Errorf("Scan error = %v, want nil: unreadable symlinks are not errors", err)
	}
	for _, p := range []string{broken, loop, dirLink} {
		if r := got[p]; !r.NotRegular || r.Err != nil {
			t.Errorf("%s = %+v, want NotRegular and no error", filepath.Base(p), r)
		}
	}
	if r := got[good]; r.NotRegular || r.Err != nil || len(r.Matches) != 1 {
		t.Errorf("a.go = %+v, want one MIT match", r)
	}
	if r := got[real]; r.NotRegular || r.Err != nil || len(r.Matches) != 1 {
		t.Errorf("real/b.go = %+v, want one MIT match", r)
	}
}

// TestScanFileMissingPathIsError calls scanFile directly on a path that
// does not exist. A vanished plain file is an error, not NotRegular: only
// symlinks are skipped.
func TestScanFileMissingPathIsError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone.go")
	r := newTestScanner(t).scanFile(context.Background(), missing, "gone.go")
	if !errors.Is(r.Err, fs.ErrNotExist) {
		t.Errorf("scanFile(%s).Err = %v, want fs.ErrNotExist", missing, r.Err)
	}
	if r.NotRegular {
		t.Errorf("scanFile(%s).NotRegular = true, want false", missing)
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
// walk returns context.Canceled, nothing is emitted and no goroutine is
// left behind.
//
// The cancellation is deterministic, not a sleep and a hope: detectHook
// runs on a worker just before it detects a file, so cancelling there
// always lands mid-scan, after the walk has started and before it can
// finish, with results already on their way to the collector.
func TestScanCancelledPartway(t *testing.T) {
	dir := t.TempDir()
	for i := range 200 {
		scanFile(t, dir, fmt.Sprintf("COPYING-%04d.txt", i), []byte(mitLicenceText))
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))

	before := runtime.NumGoroutine()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hookCalled := false
	scanner := newTestScanner(t, dir)
	scanner.detectHook = func(string) {
		hookCalled = true
		cancel()
	}

	emitCount := 0
	err := scanner.Scan(ctx, func(FileResult) {
		emitCount++
	})

	// Scan waited for the workers, so reading hookCalled here is safe.
	if !hookCalled {
		t.Fatal("detectHook never ran, the scan never reached detection")
	}
	if err != context.Canceled {
		t.Errorf("Scan error = %v, want context.Canceled", err)
	}
	if emitCount != 0 {
		t.Errorf("emit called %d times after cancellation, want 0", emitCount)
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

// TestScanIgnoreFileOption checks --no-ignore: a file named by .ignore is
// skipped while walking the directory, emitted with IgnoreIgnoreFile.
func TestScanIgnoreFileOption(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, ".ignore", []byte("b.go\n"))
	scanFile(t, dir, "b.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got := relative(t, dir, scanWithOptions(t, dir, Options{}))
	if want := []string{"a.go"}; !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}

	got = relative(t, dir, scanWithOptions(t, dir, Options{IgnoreIgnoreFile: true}))
	if want := []string{"a.go", "b.go"}; !slices.Equal(got, want) {
		t.Errorf("paths with IgnoreIgnoreFile = %v, want %v", got, want)
	}
}

// TestScanGitIgnoreOption checks --no-gitignore: a file named by .gitignore
// is skipped while walking, emitted with IgnoreGitIgnore.
func TestScanGitIgnoreOption(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, ".gitignore", []byte("b.go\n"))
	scanFile(t, dir, "b.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got := relative(t, dir, scanWithOptions(t, dir, Options{}))
	if want := []string{"a.go"}; !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}

	got = relative(t, dir, scanWithOptions(t, dir, Options{IgnoreGitIgnore: true}))
	if want := []string{"a.go", "b.go"}; !slices.Equal(got, want) {
		t.Errorf("paths with IgnoreGitIgnore = %v, want %v", got, want)
	}
}

// TestScanHiddenOption checks --hidden: hidden files and hidden directories
// are skipped by default and walked with IncludeHidden.
func TestScanHiddenOption(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, ".hidden.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, ".hiddendir/c.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got := relative(t, dir, scanWithOptions(t, dir, Options{}))
	if want := []string{"a.go"}; !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}

	got = relative(t, dir, scanWithOptions(t, dir, Options{IncludeHidden: true}))
	if want := []string{".hidden.go", ".hiddendir/c.go", "a.go"}; !slices.Equal(got, want) {
		t.Errorf("paths with IncludeHidden = %v, want %v", got, want)
	}
}

// TestScanGitDirectoryAlwaysExcluded checks .git is never walked, even with
// IncludeHidden, while .hg and .svn are skipped only because they too are
// excluded.
func TestScanGitDirectoryAlwaysExcluded(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, ".git/config", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, ".hg/hgrc", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, ".svn/entries", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, ".gitmodules", []byte("[submodule \"vendor/x\"]\n\tpath = vendor/x\n"))
	scanFile(t, dir, "vendor/x/a.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got := relative(t, dir, scanWithOptions(t, dir, Options{IncludeHidden: true}))
	if want := []string{".gitmodules", "vendor/x/a.go"}; !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

// TestScanGitSubmodulesScanned checks a directory named by .gitmodules is
// scanned rather than skipped as a submodule, and that without the option
// a .gitignore naming it would hide it: IgnoreGitModules is always on, so
// a submodule's licences ship too.
func TestScanGitSubmodulesScanned(t *testing.T) {
	dir := t.TempDir()
	// .gitmodules is a dotfile, so this needs --hidden to be seen at all.
	scanFile(t, dir, ".gitmodules", []byte("[submodule \"vendor/x\"]\n\tpath = vendor/x\n"))
	scanFile(t, dir, "vendor/x/a.go", []byte("// SPDX-License-Identifier: MIT\n"))

	// Nothing ignores the submodule here, so it is walked.
	got := relative(t, dir, scanWithOptions(t, dir, Options{IncludeHidden: true}))
	if want := []string{".gitmodules", "vendor/x/a.go"}; !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}

	// With IgnoreGitModules set the walker does not read .gitmodules, so
	// a .gitignore naming the submodule hides it, as it would hide any
	// directory: the ignore files are obeyed and submodules are not.
	scanFile(t, dir, ".gitignore", []byte("vendor/\n"))
	got = relative(t, dir, scanWithOptions(t, dir, Options{IncludeHidden: true}))
	want := []string{".gitignore", ".gitmodules"}
	if !slices.Equal(got, want) {
		t.Errorf("paths with .gitignore = %v, want %v", got, want)
	}
}

// TestScanBinaryOption checks --binary: a file with a null byte is emitted
// as binary and not detected in by default, and detected with
// IncludeBinaryFiles.
func TestScanBinaryOption(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	bin := scanFile(t, dir, "bin.dat", []byte("binary\x00data\n// SPDX-License-Identifier: MIT\n"))

	got := relative(t, dir, scanWithOptions(t, dir, Options{}))
	if want := []string{"a.go", "bin.dat"}; !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}

	scanner := &Scanner{Options: Options{Paths: []string{dir}}, detector: testDetector()}
	byPath := map[string]FileResult{}
	if err := scanner.Scan(context.Background(), func(r FileResult) { byPath[r.Path] = r }); err != nil {
		t.Fatal(err)
	}
	if r := byPath[bin]; !r.Binary || r.Err != nil || len(r.Matches) != 0 {
		t.Errorf("bin.dat = %+v, want Binary and no matches", r)
	}

	byPath = map[string]FileResult{}
	scanner = &Scanner{Options: Options{Paths: []string{dir}, IncludeBinaryFiles: true}, detector: testDetector()}
	if err := scanner.Scan(context.Background(), func(r FileResult) { byPath[r.Path] = r }); err != nil {
		t.Fatal(err)
	}
	if r := byPath[bin]; r.Binary || r.Err != nil || len(r.Matches) != 1 || r.Matches[0].LicenseIDs[0] != "MIT" {
		t.Errorf("bin.dat with IncludeBinaryFiles = %+v, want one MIT match and not Binary", r)
	}
	if len(byPath) != 2 {
		t.Errorf("emitted %d files with IncludeBinaryFiles, want 2", len(byPath))
	}
}

// TestScanIncludeExtOption checks --include-ext: with a list only files of
// those extensions, with or without a leading dot, are scanned, and files
// whose name looks like a licence file are always scanned.
func TestScanIncludeExtOption(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, "b.txt", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, "LICENSE", []byte(mitLicenceText))
	scanFile(t, dir, "c.go.LICENSE", []byte(mitLicenceText))
	scanFile(t, dir, "MIT.LICENSE", []byte(mitLicenceText))

	for _, list := range [][]string{{"go"}, {".go"}} {
		got := relative(t, dir, scanWithOptions(t, dir, Options{AllowListExtensions: list}))
		// "go" and ".go" name the same extension; a.go is in, b.txt is not,
		// and every licence named file is in whatever the list says.
		want := []string{"LICENSE", "MIT.LICENSE", "a.go", "c.go.LICENSE"}
		if !slices.Equal(got, want) {
			t.Errorf("paths with %v = %v, want %v", list, got, want)
		}
	}

	// A list of "license" matches the .LICENSE extension ignoring case,
	// so c.go.LICENSE stays; LICENSE and MIT.LICENSE are licence named
	// files and stay whatever the list says.
	got := relative(t, dir, scanWithOptions(t, dir, Options{AllowListExtensions: []string{"license"}}))
	if want := []string{"LICENSE", "MIT.LICENSE", "c.go.LICENSE"}; !slices.Equal(got, want) {
		t.Errorf("paths with license = %v, want %v", got, want)
	}
}

// TestScanIncludeExtIgnoresCase checks --include-ext matching ignores
// letter case: "Go" and "GO" match a.go, and b.GO is matched by "go".
func TestScanIncludeExtIgnoresCase(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, "b.GO", []byte("// SPDX-License-Identifier: MIT\n"))

	for _, list := range [][]string{{"Go"}, {"GO"}, {"go"}} {
		got := relative(t, dir, scanWithOptions(t, dir, Options{AllowListExtensions: list}))
		want := []string{"a.go", "b.GO"}
		if !slices.Equal(got, want) {
			t.Errorf("paths with %v = %v, want %v", list, got, want)
		}
	}
}

// TestScanExcludeDirectoriesOption checks --exclude-dir: named directories
// are skipped wherever they are found while walking, at any depth, and a
// directory given as the argument itself is still scanned.
func TestScanExcludeDirectoriesOption(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, "vendor/b.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, "sub/vendor/c.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, "vendors/d.go", []byte("// SPDX-License-Identifier: MIT\n"))

	got := relative(t, dir, scanWithOptions(t, dir, Options{ExcludeDirectories: []string{"vendor"}}))
	// vendor/ and sub/vendor/ are out at any depth; vendors/ is a different
	// name and stays.
	want := []string{"a.go", "vendors/d.go"}
	if !slices.Equal(got, want) {
		t.Errorf("paths with vendor excluded = %v, want %v", got, want)
	}

	// The argument itself is scanned whatever it is named.
	got = scanWithOptions(t, filepath.Join(dir, "vendor"), Options{ExcludeDirectories: []string{"vendor"}})
	want = []string{filepath.Join(dir, "vendor", "b.go")}
	if !slices.Equal(got, want) {
		t.Errorf("paths scanning vendor itself = %v, want %v", got, want)
	}
}

// TestScanExcludeDirectoriesAreCleaned checks --exclude-dir entries are
// cleaned before use: "./vendor", "vendor/" and "vendor" all skip vendor,
// while "" and "." skip nothing.
func TestScanExcludeDirectoriesAreCleaned(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, dir, "vendor/b.go", []byte("// SPDX-License-Identifier: MIT\n"))

	for _, list := range [][]string{{"./vendor"}, {"vendor/"}, {"vendor"}} {
		got := relative(t, dir, scanWithOptions(t, dir, Options{ExcludeDirectories: list}))
		want := []string{"a.go"}
		if !slices.Equal(got, want) {
			t.Errorf("paths with %v excluded = %v, want %v", list, got, want)
		}
	}

	for _, list := range [][]string{{""}, {"."}, {"", "."}} {
		got := relative(t, dir, scanWithOptions(t, dir, Options{ExcludeDirectories: list}))
		want := []string{"a.go", filepath.Join("vendor", "b.go")}
		if !slices.Equal(got, want) {
			t.Errorf("paths with %v excluded = %v, want %v", list, got, want)
		}
	}
}

// TestScanNamedFilesIgnoreEveryOption checks a file named as an argument is
// scanned whatever the options say: extension, excluded directory names,
// hidden and binary alike.
func TestScanNamedFilesIgnoreEveryOption(t *testing.T) {
	dir := t.TempDir()
	a := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	b := scanFile(t, dir, ".hidden.go", []byte("// SPDX-License-Identifier: MIT\n"))
	c := scanFile(t, dir, "bin.dat", []byte("binary\x00data\n// SPDX-License-Identifier: MIT\n"))
	d := scanFile(t, dir, "vendor/x.rs", []byte("// SPDX-License-Identifier: MIT\n"))

	scanner := &Scanner{Options: Options{
		Paths:               []string{a, b, c, d},
		AllowListExtensions: []string{"txt"},
		ExcludeDirectories:  []string{"vendor"},
		IncludeBinaryFiles:  true,
	}, detector: testDetector()}

	byPath := map[string]FileResult{}
	if err := scanner.Scan(context.Background(), func(r FileResult) { byPath[r.Path] = r }); err != nil {
		t.Fatal(err)
	}
	if len(byPath) != 4 {
		t.Errorf("emitted %d files, want all four named ones", len(byPath))
	}
	for path, r := range byPath {
		if r.Binary || r.Err != nil || len(r.Matches) != 1 || r.Matches[0].LicenseIDs[0] != "MIT" {
			t.Errorf("%s = %+v, want one MIT match and neither Binary nor an error", filepath.Base(path), r)
		}
	}
}

// TestScanMaxSizeAtMaxInt64 checks MaxSize of math.MaxInt64 does not
// overflow when the extra byte is asked for: the licence is still found
// and the file is not marked Truncated.
func TestScanMaxSizeAtMaxInt64(t *testing.T) {
	dir := t.TempDir()
	licence := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n\npackage a\n"))

	scanner := &Scanner{Options: Options{Paths: []string{dir}, MaxSize: math.MaxInt64}, detector: testDetector()}
	got, err := scanResults(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	r := got[licence]
	if r.Err != nil || r.Truncated {
		t.Errorf("LICENSE = %+v, want no error and not Truncated", r)
	}
	if len(r.Matches) != 1 || r.Matches[0].LicenseIDs[0] != "MIT" {
		t.Errorf("LICENSE = %+v, want one MIT match", r)
	}
}
