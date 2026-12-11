// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// newTestScanner builds a Scanner wired to the shared test detector, so a
// test does not load the ~1.4 GB licence database again. Only
// TestScannerDefaultDirectory should call NewScanner itself.
func newTestScanner(t *testing.T, directory string) *Scanner {
	t.Helper()
	return &Scanner{Options: Options{Directory: directory}, detector: testDetector()}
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

// TestScannerDefaultDirectory checks an empty Directory scans ".".
func TestScannerDefaultDirectory(t *testing.T) {
	scanner, err := NewScanner(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if scanner.Options.Directory != "." {
		t.Errorf("Directory = %q, want %q", scanner.Options.Directory, ".")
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
