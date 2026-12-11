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
	"slices"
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
// directory. The unflagged listing over the flag tree is checked here,
// once, for the whole package.
func TestLCNoArguments(t *testing.T) {
	root := newFlagTree(t)

	stdout, stderr, code := runLC(t, root)
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	checkPaths(t, stdout, "a.go", "other.txt", filepath.Join("sub", "b.go"), filepath.Join("vendor", "d.go"))
	if !strings.Contains(stdout, "MIT") {
		t.Errorf("stdout %q does not mention MIT", stdout)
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

// newFlagTree builds the tree every flag test uses, on top of newTestTree:
//
//	root/a.go         MIT SPDX
//	root/sub/b.go     MIT SPDX
//	root/ignored.go   MIT SPDX, named by root/.gitignore
//	root/ignoreme.go  MIT SPDX, named by root/.ignore
//	root/.hidden.go   MIT SPDX
//	root/.hiddendir/c.go  MIT SPDX
//	root/bin.dat      a null byte, then the MIT SPDX line
//	root/other.txt    MIT SPDX
//	root/vendor/d.go  MIT SPDX
func newFlagTree(t *testing.T) string {
	t.Helper()

	root := newTestTree(t)
	files := map[string]string{
		"ignoreme.go":     "// SPDX-License-Identifier: MIT\n",
		".ignore":         "ignoreme.go\n",
		".hidden.go":      "// SPDX-License-Identifier: MIT\n",
		".hiddendir/c.go": "// SPDX-License-Identifier: MIT\n",
		"bin.dat":         "binary\x00data\n// SPDX-License-Identifier: MIT\n",
		"other.txt":       "// SPDX-License-Identifier: MIT\n",
		"vendor/d.go":     "// SPDX-License-Identifier: MIT\n",
		".git/config":     "// SPDX-License-Identifier: MIT\n",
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

// reportedPaths returns the paths lc reported in stdout, sorted. The scan
// runs in parallel, so the results are not printed in a fixed order, and
// tests compare the sorted list of paths rather than the output itself.
func reportedPaths(stdout string) []string {
	paths := []string{}
	for _, line := range strings.Split(stdout, "\n") {
		// Each result is the path on its own line followed by its
		// indented " Licence: ..." lines.
		if line == "" || strings.HasPrefix(line, " ") {
			continue
		}
		paths = append(paths, line)
	}
	slices.Sort(paths)
	return paths
}

// checkPaths checks the paths lc reported are exactly want.
func checkPaths(t *testing.T, stdout string, want ...string) {
	t.Helper()
	if got := reportedPaths(stdout); !slices.Equal(got, want) {
		t.Errorf("paths reported = %v, want %v", got, want)
	}
}

// TestLCNoIgnoreFlag checks --no-ignore is what makes the .ignore file stop
// being obeyed.
func TestLCNoIgnoreFlag(t *testing.T) {
	root := newFlagTree(t)

	stdout, stderr, code := runLC(t, root, "--no-ignore")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	checkPaths(t, stdout, "a.go", filepath.Join("ignoreme.go"), "other.txt",
		filepath.Join("sub", "b.go"), filepath.Join("vendor", "d.go"))
}

// TestLCNoGitignoreFlag checks --no-gitignore is what makes the .gitignore
// file stop being obeyed, and that it leaves .ignore obeyed.
func TestLCNoGitignoreFlag(t *testing.T) {
	root := newFlagTree(t)

	stdout, stderr, code := runLC(t, root, "--no-gitignore")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	checkPaths(t, stdout, "a.go", "ignored.go", "other.txt",
		filepath.Join("sub", "b.go"), filepath.Join("vendor", "d.go"))
}

// TestLCHiddenFlag checks --hidden is what makes hidden files and hidden
// directories scanned.
func TestLCHiddenFlag(t *testing.T) {
	root := newFlagTree(t)

	stdout, stderr, code := runLC(t, root, "--hidden")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	// .hidden.go is hidden but not ignored, so --hidden adds it and the
	// hidden directory.
	checkPaths(t, stdout, ".hidden.go", filepath.Join(".hiddendir", "c.go"),
		"a.go", "other.txt", filepath.Join("sub", "b.go"), filepath.Join("vendor", "d.go"))
}

// TestLCBinaryFlag checks --binary is what makes a file with a null byte
// scanned: bin.dat holds a null byte and then the MIT SPDX line, and is
// only reported with the flag.
func TestLCBinaryFlag(t *testing.T) {
	root := newFlagTree(t)

	stdout, stderr, code := runLC(t, root, "--binary")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	checkPaths(t, stdout, "a.go", "bin.dat", "other.txt",
		filepath.Join("sub", "b.go"), filepath.Join("vendor", "d.go"))
}

// TestLCIncludeExtFlag checks -i scans only the files of the extensions
// named.
func TestLCIncludeExtFlag(t *testing.T) {
	root := newFlagTree(t)

	stdout, stderr, code := runLC(t, root, "-i", "go")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	checkPaths(t, stdout, "a.go", filepath.Join("sub", "b.go"), filepath.Join("vendor", "d.go"))
}

// TestLCExcludeDirFlag checks --exclude-dir skips the directories named.
// A directory named as the argument itself being scanned whatever the
// flag says is checked in scanner_test.go.
func TestLCExcludeDirFlag(t *testing.T) {
	root := newFlagTree(t)

	stdout, stderr, code := runLC(t, root, "--exclude-dir", "vendor,sub")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	checkPaths(t, stdout, "a.go", "other.txt")
}

// TestLCFormatFlag checks -f takes the format name in any case and
// reports the same files, and rejects anything else before anything is
// printed.
func TestLCFormatFlag(t *testing.T) {
	root := newFlagTree(t)

	stdout, stderr, code := runLC(t, root, "-f", "TABULAR")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	checkPaths(t, stdout, "a.go", "other.txt", filepath.Join("sub", "b.go"), filepath.Join("vendor", "d.go"))

	stdout, stderr, code = runLC(t, root, "-f", "nonsense")
	if code != 2 {
		t.Errorf("-f nonsense exited %d, want 2 for bad usage", code)
	}
	if !strings.Contains(stderr, `unknown format "nonsense"`) {
		t.Errorf("stderr %q does not name the bad format", stderr)
	}
	if !strings.Contains(stderr, "valid formats: tabular") {
		t.Errorf("stderr %q does not list the valid formats", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty, a bad format should fail before any output", stdout)
	}
}

// TestLCUnreadableFile checks a file that cannot be read makes the exit
// code 1, is named exactly once on stderr, and the rest is still
// reported on stdout.
func TestLCUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, chmod 0o000 does not make a file unreadable")
	}
	root := newTestTree(t)
	bad := filepath.Join(root, "unreadable.go")
	if err := os.WriteFile(bad, []byte("// SPDX-License-Identifier: MIT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(bad, 0o000); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runLC(t, root, root)
	if code != 1 {
		t.Errorf("exit code = %d, want 1 (stderr %q)", code, stderr)
	}
	if n := strings.Count(stderr, bad); n != 1 {
		t.Errorf("unreadable file named %d times on stderr %q, want once", n, stderr)
	}
	checkPaths(t, stdout, filepath.Join(root, "a.go"), filepath.Join(root, "sub", "b.go"))
	if strings.Contains(stdout, "unreadable.go") {
		t.Errorf("stdout %q reports the unreadable file", stdout)
	}
}

// TestLCUnknownFlag checks an unknown flag is bad usage: exit 2 with
// cobra's own error text.
func TestLCUnknownFlag(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root, "--no-such-flag")
	if code != 2 {
		t.Errorf("exit code = %d, want 2 for an unknown flag", code)
	}
	if !strings.Contains(stderr, "unknown flag") {
		t.Errorf("stderr %q does not carry cobra's unknown flag text", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty", stdout)
	}
}

// TestLCMaxSizeZero checks --max-size 0 is bad usage: exit 2.
func TestLCMaxSizeZero(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root, "--max-size", "0")
	if code != 2 {
		t.Errorf("exit code = %d, want 2 for --max-size 0", code)
	}
	if !strings.Contains(stderr, "--max-size") {
		t.Errorf("stderr %q does not mention --max-size", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty", stdout)
	}
}

// TestLCMaxSizeMissesMarker checks --max-size cuts files short: a marker
// at byte 50 is not found with --max-size 10, and that is not an error.
func TestLCMaxSizeMissesMarker(t *testing.T) {
	root := newTestTree(t)
	far := filepath.Join(root, "far.txt")
	if err := os.WriteFile(far,
		append([]byte(strings.Repeat("x", 50)), []byte("// SPDX-License-Identifier: MIT\n")...),
		0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runLC(t, root, "--max-size", "10")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	if strings.Contains(stdout, "far.txt") || strings.Contains(stdout, "MIT") {
		t.Errorf("stdout %q reports a marker past the limit", stdout)
	}
}
