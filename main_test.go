// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// lcBinary is the lc binary built once for the whole package, so each test
// pays only the run and not the build.
var lcBinary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lc-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	lcBinary = filepath.Join(dir, "lc")
	if runtime.GOOS == "windows" {
		lcBinary += ".exe"
	}

	build := exec.Command("go", "build", "-o", lcBinary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build failed: %v\n%s\n", err, out)
		_ = os.RemoveAll(dir)
		os.Exit(1)
	}

	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// runLC runs the lc binary in the given working directory with the given
// arguments and returns its stdout, stderr and exit code.
func runLC(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()

	cmd := exec.Command(lcBinary, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()

	code := 0
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		code = exitErr.ExitCode()
	default:
		t.Fatalf("running %s: %v", lcBinary, err)
	}
	return stdout.String(), stderr.String(), code
}

// newTestTree builds a small directory tree and returns its path:
//
//	root/a.go        MIT SPDX
//	root/sub/b.go    MIT SPDX
//	root/ignored.go  MIT SPDX, named by root/.gitignore
func newTestTree(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	files := map[string]string{
		"a.go":       "// SPDX-License-Identifier: MIT\n",
		"sub/b.go":   "// SPDX-License-Identifier: MIT\n",
		"ignored.go": "// SPDX-License-Identifier: MIT\n",
		".gitignore": "ignored.go\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// checkResult checks stdout reports the given path as a licence file and
// stderr is empty.
func checkResult(t *testing.T, stdout, stderr string, path string) {
	t.Helper()
	if !strings.Contains(stdout, path) {
		t.Errorf("stdout %q does not mention %s", stdout, path)
	}
	if !strings.Contains(stdout, "MIT") {
		t.Errorf("stdout %q does not mention MIT", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

// checkPathLine checks stdout reports the given path on a line of its
// own, exactly as given: not absolute, no "./" prefix.
func checkPathLine(t *testing.T, stdout, path string) {
	t.Helper()
	for _, line := range strings.Split(stdout, "\n") {
		if line == path {
			return
		}
	}
	t.Errorf("stdout %q has no line exactly %q", stdout, path)
}

// TestLCNoArguments checks lc with no arguments scans the working
// directory.
func TestLCNoArguments(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root)
	if code != 0 {
		t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	checkResult(t, stdout, stderr, "a.go")
	if strings.Contains(stdout, "ignored.go") {
		t.Errorf("stdout %q mentions the gitignored file, want it skipped", stdout)
	}
}

// TestLCDirectoryArgument checks lc names a directory and scans only it,
// printing paths under the name as given.
func TestLCDirectoryArgument(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root, "sub")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	checkPathLine(t, stdout, filepath.Join("sub", "b.go"))
	if !strings.Contains(stdout, "MIT") {
		t.Errorf("stdout %q does not mention MIT", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if strings.Contains(stdout, "a.go") {
		t.Errorf("stdout %q mentions the file outside the named directory", stdout)
	}
}

// TestLCFileArgument checks lc names a file and scans only it, printing
// the path exactly as given.
func TestLCFileArgument(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root, "a.go")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	checkPathLine(t, stdout, "a.go")
	if !strings.Contains(stdout, "MIT") {
		t.Errorf("stdout %q does not mention MIT", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if strings.Contains(stdout, "b.go") {
		t.Errorf("stdout %q mentions sub/b.go, want only the named file", stdout)
	}
}

// TestLCDirectoryAndMissingPath checks a missing path is reported on
// stderr, the rest is still scanned and the exit code is non-zero.
func TestLCDirectoryAndMissingPath(t *testing.T) {
	root := newTestTree(t)
	missing := filepath.Join(root, "no-such-thing")

	stdout, stderr, code := runLC(t, root, root, missing)
	if code == 0 {
		t.Errorf("exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, missing) {
		t.Errorf("stderr %q does not name the missing path %q", stderr, missing)
	}
	checkResult(t, stdout, "", filepath.Join(root, "a.go"))
}

// TestLCDirectoryFromAnotherWorkingDirectory checks lc scans a directory
// given by absolute path while run from elsewhere, and prints paths under
// the name as given.
func TestLCDirectoryFromAnotherWorkingDirectory(t *testing.T) {
	root := newTestTree(t)
	elsewhere := t.TempDir()

	stdout, stderr, code := runLC(t, elsewhere, root)
	if code != 0 {
		t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	checkResult(t, stdout, stderr, filepath.Join(root, "a.go"))
}
