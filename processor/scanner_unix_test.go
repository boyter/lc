// SPDX-License-Identifier: AGPL-3.0-only

//go:build unix

package processor

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// mkfifo makes a named pipe at path in dir.
func mkfifo(t *testing.T, dir string, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := syscall.Mkfifo(path, 0o666); err != nil {
		t.Skipf("named pipes are not supported here: %v", err)
	}
	return path
}

// TestScanNamedPipeInDirectory checks a named pipe in a walked directory
// is skipped as NotRegular and the scan finishes: reading the pipe would
// hang forever, so it must never be opened.
func TestScanNamedPipeInDirectory(t *testing.T) {
	dir := t.TempDir()
	good := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	pipe := mkfifo(t, dir, "pipe")

	type scanOut struct {
		results map[string]FileResult
		err     error
	}
	done := make(chan scanOut, 1)
	go func() {
		got, err := scanResults(t, newTestScanner(t, dir))
		done <- scanOut{got, err}
	}()

	var out scanOut
	select {
	case out = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("scan did not finish in 10 s: the named pipe was read")
	}

	if out.err != nil {
		t.Errorf("Scan error = %v, want nil", out.err)
	}
	if len(out.results) != 2 {
		t.Errorf("emitted %d files, want 2", len(out.results))
	}
	if r := out.results[pipe]; !r.NotRegular || r.Err != nil {
		t.Errorf("pipe = %+v, want NotRegular and no error", r)
	}
	if r := out.results[good]; r.NotRegular || r.Err != nil || len(r.Matches) != 1 {
		t.Errorf("a.go = %+v, want one MIT match", r)
	}
}

// TestScanPipeNamedLicense prints nothing checks a pipe called LICENSE is
// marked NotRegular and the tabular format writes no row for it, not even
// "unidentified": it was never read.
func TestScanPipeNamedLicense(t *testing.T) {
	dir := t.TempDir()
	pipe := mkfifo(t, dir, "LICENSE")

	got, err := scanResults(t, newTestScanner(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	r := got[pipe]
	if !r.NotRegular || r.Err != nil {
		t.Fatalf("LICENSE pipe = %+v, want NotRegular and no error", r)
	}
	var out bytes.Buffer
	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Format(&out, NewReport([]FileResult{r})); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "LICENSE") {
		t.Errorf("tabular wrote %q for a pipe named LICENSE, want no row", out.String())
	}
}

// TestScanPipeAsArgument checks a named pipe given as an argument is an
// error naming it as not a regular file, and nothing is emitted.
func TestScanPipeAsArgument(t *testing.T) {
	dir := t.TempDir()
	pipe := mkfifo(t, dir, "pipe")

	got, err := scanAll(t, newTestScanner(t, pipe))
	if err == nil {
		t.Fatal("Scan returned no error for a pipe argument")
	}
	if !strings.Contains(err.Error(), pipe) || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("error = %q, want %q naming the pipe", err, pipe+": not a regular file")
	}
	if len(got) != 0 {
		t.Errorf("paths = %v, want nothing", got)
	}
}

// TestScanSparseFileMemory checks scanning a 1 GB sparse file allocates
// no more than scanning a small one: only the first MaxSize+1 bytes are
// read, whatever the file is.
func TestScanSparseFileMemory(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.img")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(1 << 30); err != nil { // 1 GB, mostly unwritten
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	// Warm up the detector and the read path on a small file first, so
	// one-off allocations are not counted against the big one.
	if _, err := scanResults(t, newTestScanner(t, scanFile(t, dir, "small.txt", []byte("// SPDX-License-Identifier: MIT\n")))); err != nil {
		t.Fatal(err)
	}
	runtime.GC()

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	got, err := scanResults(t, newTestScanner(t, big))
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}

	if r := got[big]; !r.Truncated || r.Err != nil {
		t.Errorf("big.img = %+v, want Truncated and no error", r)
	}
	if delta := after.TotalAlloc - before.TotalAlloc; delta > 10<<20 {
		t.Errorf("scanning a 1 GB file allocated %d bytes, want under %d", delta, 10<<20)
	}
}

// TestScanSymlinkIntoUnreadableDirectory checks a symlink is reported as
// unreadable, not as NotRegular, when the failure is reaching its target:
// the directory holding the target has no permission at all.
func TestScanSymlinkIntoUnreadableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, chmod 0o000 does not make a directory unreadable")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	walked := filepath.Join(root, "walked")
	for _, dir := range []string{locked, walked} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	scanFile(t, walked, "a.go", []byte("// SPDX-License-Identifier: MIT\n"))
	scanFile(t, locked, "b.go", []byte("// SPDX-License-Identifier: MIT\n"))
	link := filepath.Join(walked, "link.go")
	if err := os.Symlink(filepath.Join(locked, "b.go"), link); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	// t.TempDir cannot remove a directory it cannot read, so make it
	// readable again for the cleanup.
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	got, err := scanResults(t, newTestScanner(t, walked))
	if err != nil {
		t.Errorf("Scan error = %v, want nil: the file error travels in the result", err)
	}
	r, ok := got[link]
	if !ok {
		t.Fatalf("the symlink was not emitted: %+v", got)
	}
	if !errors.Is(r.Err, fs.ErrPermission) {
		t.Errorf("Err = %v, want it to match fs.ErrPermission", r.Err)
	}
	if r.NotRegular {
		t.Errorf("link.go = %+v, want NotRegular false", r)
	}
}
