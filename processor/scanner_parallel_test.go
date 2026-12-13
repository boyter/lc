// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// mixedTree writes a tree of 600 files of every kind the scanner treats
// differently: licence texts, SPDX sources, binaries, a file cut short by
// MaxSize, a file that cannot be read, a symlink to a directory and a
// broken symlink. It returns the number of files written, and the path of
// the unreadable one, empty when that could not be made (running as root).
func mixedTree(t *testing.T, dir string) (int, string) {
	t.Helper()
	written := 0
	write := func(name string, content []byte) {
		scanFile(t, dir, name, content)
		written++
	}
	for i := range 200 {
		// Licence texts, the expensive ones.
		write(fmt.Sprintf("COPYING-%03d.txt", i), []byte(mitLicenceText))
	}
	for i := range 200 {
		// Sources carrying an SPDX line.
		write(fmt.Sprintf("src/file%03d.go", i),
			[]byte(fmt.Sprintf("// SPDX-License-Identifier: MIT-%03d\n\npackage src\n", i)))
	}
	for i := range 100 {
		// Binaries, skipped without --binary.
		write(fmt.Sprintf("bin/data%03d.dat", i),
			[]byte("binary\x00data\n// SPDX-License-Identifier: MIT\n"))
	}
	for i := range 50 {
		// Files whose SPDX line is past the default MaxSize, so they come
		// out Truncated with no match.
		write(fmt.Sprintf("big/big%03d.txt", i),
			append([]byte(strings.Repeat("x", int(DefaultMaxSize))),
				[]byte("// SPDX-License-Identifier: MIT\n")...))
	}
	// A directory the walker cannot enter, and a file in it.
	locked := filepath.Join(dir, "locked")
	scanFile(t, locked, "hidden.go", []byte("// SPDX-License-Identifier: MIT\n"))
	if err := os.Chmod(locked, 0o000); err == nil {
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	}

	unreadable := ""
	if os.Geteuid() != 0 {
		unreadable = scanFile(t, dir, "unreadable.go", []byte("// SPDX-License-Identifier: MIT\n"))
		if err := os.Chmod(unreadable, 0o000); err != nil {
			unreadable = ""
		} else {
			written++
		}
	}

	// A symlink to a directory and a broken one: both are NotRegular.
	if err := os.Symlink(filepath.Join(dir, "src"), filepath.Join(dir, "srclink")); err == nil {
		written++
	}
	if err := os.Symlink(filepath.Join(dir, "nowhere"), filepath.Join(dir, "broken")); err == nil {
		written++
	}
	return written, unreadable
}

// describeResults turns results into one comparable string per path, so a
// result from one run can be compared with a result from another: the
// errors compare by message, and everything else is printed.
func describeResults(results []FileResult) []string {
	out := make([]string, 0, len(results))
	for _, r := range results {
		errText := "<nil>"
		if r.Err != nil {
			errText = r.Err.Error()
		}
		out = append(out, fmt.Sprintf("%s|%v|%v|%v|%v|%s",
			r.Path, r.Binary, r.NotRegular, r.Truncated, errText,
			describeDetection(r.Detection)))
	}
	slices.Sort(out)
	return out
}

// describeDetection prints what was detected in a file, without the
// pointers a %+v would show.
func describeDetection(d Detection) string {
	var parts []string
	for _, m := range d.Matches {
		parts = append(parts, fmt.Sprintf("%v/%v/%v", m.LicenseIDs, m.Score, m.Method))
	}
	var exprs []string
	for _, e := range d.Expressions {
		exprs = append(exprs, e.Text)
	}
	return fmt.Sprintf("licence=%v matches=[%s] expressions=[%s]",
		d.LicenceFile, strings.Join(parts, " "), strings.Join(exprs, " "))
}

// scanCollect runs Scan and returns the results sorted by path together
// with the error Scan returned, empty when it returned none. The tree has
// a directory that cannot be walked, so an error is normal here.
func scanCollect(t *testing.T, scanner *Scanner) ([]FileResult, error) {
	t.Helper()
	var results []FileResult
	err := scanner.Scan(context.Background(), func(r FileResult) {
		results = append(results, r)
	})
	slices.SortFunc(results, func(a, b FileResult) int {
		return strings.Compare(a.Path, b.Path)
	})
	return results, err
}

// errorText is the message Scan returned, empty for none.
func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// TestScanParallelMatchesSerial checks a scan with one worker and a scan
// with eight give the very same results over a tree of every kind of file:
// same files, same licences, same errors, in the same order.
func TestScanParallelMatchesSerial(t *testing.T) {
	dir := t.TempDir()
	written, unreadable := mixedTree(t, dir)
	if written < 500 {
		t.Fatalf("the tree holds %d files, want at least 500", written)
	}

	old := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(old)

	runtime.GOMAXPROCS(1)
	serialResults, serialErr := scanCollect(t, newTestScanner(t, dir))
	serial := describeResults(serialResults)

	runtime.GOMAXPROCS(8)
	parallelResults, parallelErr := scanCollect(t, newTestScanner(t, dir))
	parallel := describeResults(parallelResults)

	// The directory that cannot be walked is reported the same way by
	// both, once, whatever order the walking goroutines found it in.
	if errorText(serialErr) != errorText(parallelErr) {
		t.Errorf("errors differ: %q and %q", errorText(serialErr), errorText(parallelErr))
	}

	if len(serial) != written {
		t.Errorf("one worker scanned %d files, want %d", len(serial), written)
	}
	if !slices.Equal(serial, parallel) {
		t.Errorf("eight workers differ from one:\n%s",
			firstDifference(serial, parallel))
	}
	if unreadable != "" {
		found := false
		for _, line := range parallel {
			if strings.HasPrefix(line, unreadable+"|") && !strings.Contains(line, "|<nil>|") {
				found = true
			}
		}
		if !found {
			t.Errorf("no read error reported for %s", unreadable)
		}
	}
}

// firstDifference describes the first line the two runs disagree on.
func firstDifference(want, got []string) string {
	for i := range min(len(want), len(got)) {
		if want[i] != got[i] {
			return fmt.Sprintf("line %d:\n want %s\n  got %s", i, want[i], got[i])
		}
	}
	return fmt.Sprintf("lengths differ: %d and %d", len(want), len(got))
}

// TestScanEmitsInPathOrder checks emit is called in path order however
// the workers finish: the caller prints what it cannot read as the results
// come in, so their order must not depend on timing.
func TestScanEmitsInPathOrder(t *testing.T) {
	dir := t.TempDir()
	mixedTree(t, dir)

	old := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(old)
	runtime.GOMAXPROCS(8)

	var paths []string
	// The tree holds a directory that cannot be walked, so the error is
	// expected; only the order of the emitted files matters here.
	_ = newTestScanner(t, dir).Scan(context.Background(), func(r FileResult) {
		paths = append(paths, r.Path)
	})
	if !slices.IsSortedFunc(paths, func(a, b string) int { return strings.Compare(a, b) }) {
		t.Errorf("emit called out of order, first difference:\n%s",
			firstDifference(sorted(paths), paths))
	}
}

// TestScanParallelNoGoroutineLeak checks a finished scan leaves no
// worker, collector or walker goroutine behind.
func TestScanParallelNoGoroutineLeak(t *testing.T) {
	dir := t.TempDir()
	mixedTree(t, dir)

	old := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(old)
	runtime.GOMAXPROCS(8)

	before := runtime.NumGoroutine()
	// The directory that cannot be walked makes Scan return an error, as
	// it must; the goroutines are what is being checked here.
	if _, err := scanCollect(t, newTestScanner(t, dir)); err == nil {
		t.Error("Scan returned no error for the directory that cannot be walked")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		if after := runtime.NumGoroutine(); after <= before {
			return
		} else if time.Now().After(deadline) {
			t.Errorf("goroutines leaked: %d before, %d after", before, after)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestScanWorkerPanicBecomesAnError checks a file that makes detection
// panic is reported as an error for that file alone: the worker carries on
// and the scan finishes rather than hanging or losing the other files.
//
// A Scanner with no detector is how detection is made to panic here:
// Detect reaches into the detector for a licence file, so it panics on
// that file and nowhere else, and no test seam has to be added to the
// scanner for it.
func TestScanWorkerPanicBecomesAnError(t *testing.T) {
	dir := t.TempDir()
	licence := scanFile(t, dir, "LICENSE", []byte(mitLicenceText))
	good := scanFile(t, dir, "a.go", []byte("// SPDX-License-Identifier: MIT\n\npackage a\n"))

	old := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(old)
	runtime.GOMAXPROCS(8)

	scanner := &Scanner{Options: Options{Paths: []string{dir}}}
	var results []FileResult
	// The scan itself reports the panic too, as an error matching
	// ErrInternal: a caller that only checks the returned error must not
	// see success. It does not stop the scan: every file is still emitted.
	err := scanner.Scan(context.Background(), func(r FileResult) {
		results = append(results, r)
	})
	if err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("Scan error = %v, want an error matching ErrInternal", err)
	}
	if !strings.Contains(err.Error(), "internal error") {
		t.Errorf("Scan error %q does not say \"internal error\"", err)
	}
	byPath := map[string]FileResult{}
	for _, r := range results {
		byPath[r.Path] = r
	}
	if len(results) != 2 {
		t.Fatalf("emitted %d results, want 2", len(results))
	}
	if r := byPath[licence]; r.Err == nil || !errors.Is(r.Err, ErrInternal) ||
		!strings.Contains(r.Err.Error(), "internal error") ||
		!strings.Contains(r.Err.Error(), "panic") ||
		!strings.Contains(r.Err.Error(), "goroutine ") {
		t.Errorf("LICENSE = %+v, want an *InternalPanicError naming the panic and holding a stack", r)
	}
	var panicErr *InternalPanicError
	if !errors.As(byPath[licence].Err, &panicErr) || panicErr.Value == nil || panicErr.Stack == "" {
		t.Errorf("LICENSE error does not unwrap to an *InternalPanicError with a value and stack")
	}
	if r := byPath[good]; r.Err != nil || len(r.Matches) != 1 || r.Matches[0].LicenseIDs[0] != "MIT" {
		t.Errorf("a.go = %+v, want the other file still detected", r)
	}
}
