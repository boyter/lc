// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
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

// checkPathLine checks stdout reports the given path as a row of the
// tabular table, exactly as given: not absolute, no "./" prefix.
func checkPathLine(t *testing.T, stdout, path string) {
	t.Helper()
	for _, line := range strings.Split(stdout, "\n") {
		if fields := strings.Fields(line); len(fields) > 0 && fields[0] == path {
			return
		}
	}
	t.Errorf("stdout %q has no row for %q", stdout, path)
}

// TestLCNoArguments checks lc with no arguments scans the working
// directory. The unflagged listing over the flag tree is checked here,
// once, for the whole package.
// TestLCHelp checks -h carries the Examples section and the help on
// inheritance, in the order Usage, Examples, the how-to-read section,
// Flags.
func TestLCHelp(t *testing.T) {
	stdout, stderr, code := runLC(t, t.TempDir(), "-h")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	for _, want := range []string{
		"Examples:",
		"Show the licence each file inherits from its folder:",
		"Inheritance (--inherit, always in JSON and CSV):",
		"How to read the results:",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help does not contain %q", want)
		}
	}
	usage := strings.Index(stdout, "Usage:")
	examples := strings.Index(stdout, "Examples:")
	reading := strings.Index(stdout, "How to read the results:")
	flags := strings.Index(stdout, "Flags:")
	if usage >= examples || examples >= reading || reading >= flags {
		t.Errorf("help sections out of order: Usage at %d, Examples at %d, "+
			"how-to-read at %d, Flags at %d", usage, examples, reading, flags)
	}
}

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
// stderr, the rest is still scanned and the exit code is non-zero. The
// csv format carries the paths whole: the table's Path column is a
// fixed 47 columns and shortens an absolute temp path from the front.
func TestLCDirectoryAndMissingPath(t *testing.T) {
	root := newTestTree(t)
	missing := filepath.Join(root, "no-such-thing")

	stdout, stderr, code := runLC(t, root, root, missing, "-f", "csv")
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
// the name as given. The csv format, because both tables shorten paths
// too long for their columns from the front with "~".
func TestLCDirectoryFromAnotherWorkingDirectory(t *testing.T) {
	root := newTestTree(t)
	elsewhere := t.TempDir()

	stdout, stderr, code := runLC(t, elsewhere, root, "-f", "csv")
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

// reportedPaths returns the paths lc reported in the tabular stdout,
// sorted. tabwriter aligns with spaces, so a row is whitespace-separated
// and the path, with no spaces of its own in these trees, is the first
// field. The scan runs in parallel, but the report is sorted by path,
// and tests compare the list of paths rather than the output itself.
func reportedPaths(stdout string) []string {
	lines := strings.Split(stdout, "\n")
	// The rows end at the closing rule: the rules are the top rule, the
	// one below the header, the closing rule and the final one, so the
	// rows are the lines before the second-to-last rule. The counts
	// lines between the closing and the final rule are not rows.
	var rules []int
	for i, line := range lines {
		if line != "" && strings.Trim(line, "─-") == "" {
			rules = append(rules, i)
		}
	}
	closing := len(lines)
	if len(rules) >= 2 {
		closing = rules[len(rules)-2]
	}
	paths := []string{}
	for _, line := range lines[:closing] {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		// The header and the ─ rules are not rows.
		if fields[0] == "Path" || strings.Trim(fields[0], "─") == "" {
			continue
		}
		paths = append(paths, fields[0])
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
	// hidden directory. The dot-ignored .gitignore and .ignore are
	// scanned with --hidden too and, holding nothing, are listed with a
	// blank Licence and Confidence cell: every checked file gets a row.
	checkPaths(t, stdout, ".gitignore", ".hidden.go", filepath.Join(".hiddendir", "c.go"),
		".ignore", "a.go", "other.txt", filepath.Join("sub", "b.go"), filepath.Join("vendor", "d.go"))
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
	if !strings.Contains(stderr, "valid formats: tabular, json, csv, summary, spdx, spdx-json") {
		t.Errorf("stderr %q does not list the valid formats", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty, a bad format should fail before any output", stdout)
	}
}

// TestLCUnreadableFile checks a file that cannot be read makes the exit
// code 1, is named exactly once on stderr, and the rest is still
// reported on stdout. The paths are checked in the csv format, which
// carries them whole: the table's Path column is a fixed 47 columns
// and shortens an absolute temp path from the front.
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
	if strings.Contains(stdout, "unreadable.go") {
		t.Errorf("stdout %q reports the unreadable file", stdout)
	}
	// The paths are checked in the csv run: the table's Path column
	// is a fixed 47 columns and shortens an absolute temp path from
	// the front, and the table leaves the unreadable file out.
	csvOut, _, code := runLC(t, root, root, "-f", "csv")
	if code != 1 {
		t.Errorf("csv exit code = %d, want 1", code)
	}
	for _, want := range []string{filepath.Join(root, "a.go"), filepath.Join(root, "sub", "b.go")} {
		if !strings.Contains(csvOut, want+",") {
			t.Errorf("csv stdout %q does not report %q", csvOut, want)
		}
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
	// far.txt is listed, every checked file is, but with a blank Licence
	// and Confidence cell: the marker past the limit is not reported.
	if strings.Contains(stdout, "MIT") {
		t.Errorf("stdout %q reports a marker past the limit", stdout)
	}
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "far.txt") && strings.TrimSpace(line) != "far.txt" {
			t.Errorf("row %q reports a licence for the cut file, want it blank", line)
		}
	}
}

// TestLCJSONEmptyDirectory checks -f json on an empty directory prints
// exactly "[]", so it can be piped into jq.
func TestLCJSONEmptyDirectory(t *testing.T) {
	root := t.TempDir()

	stdout, stderr, code := runLC(t, root, "-f", "json")
	if code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if stdout != "[]\n" {
		t.Errorf("stdout = %q, want \"[]\\n\"", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

// TestLCJSONOutputReadBack checks the json output can be read back and
// describes what was found.
func TestLCJSONOutputReadBack(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root, "-f", "json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}

	var files []struct {
		Path        string `json:"path"`
		LicenseFile bool   `json:"license_file"`
		Matches     []struct {
			LicenseIDs []string `json:"license_ids"`
			Score      float64  `json:"score"`
			Method     string   `json:"method"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(stdout), &files); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}

	byPath := make(map[string]int, len(files))
	for i, f := range files {
		byPath[f.Path] = i
	}
	i, ok := byPath[filepath.Join("sub", "b.go")]
	if !ok {
		t.Fatalf("stdout %q has no entry for sub/b.go", stdout)
	}
	got := files[i]
	if got.LicenseFile || len(got.Matches) != 1 ||
		len(got.Matches[0].LicenseIDs) != 1 || got.Matches[0].LicenseIDs[0] != "MIT" ||
		got.Matches[0].Score != 100 || got.Matches[0].Method != "SPDX" {
		t.Errorf("sub/b.go entry = %+v, want one MIT SPDX match", got)
	}
}

// TestLCOutputFileTwiceIdentical checks -o writes the results to a file,
// that a second run into the same file inside the scanned directory gives
// identical bytes, and that the output file never lists itself.
func TestLCOutputFileTwiceIdentical(t *testing.T) {
	root := newTestTree(t)
	out := filepath.Join(root, "out.json")

	var first []byte
	for run := 1; run <= 2; run++ {
		stdout, stderr, code := runLC(t, root, "-f", "json", "-o", out)
		if code != 0 || stderr != "" || stdout != "" {
			t.Fatalf("run %d: exit code = %d, stdout %q, stderr %q", run, code, stdout, stderr)
		}
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if run == 1 {
			first = got
			continue
		}
		if !bytes.Equal(got, first) {
			t.Errorf("second run wrote different bytes:\nfirst  %q\nsecond %q", first, got)
		}
	}
	if strings.Contains(string(first), "out.json") {
		t.Errorf("results list the output file itself: %q", first)
	}
}

// TestLCOutputNamingAnArgument checks -o naming a path to check is bad
// usage: exit 2 and the file is left untouched.
func TestLCOutputNamingAnArgument(t *testing.T) {
	root := newTestTree(t)
	out := filepath.Join(root, "keep.txt")
	if err := os.WriteFile(out, []byte("old content"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runLC(t, root, "-f", "json", "-o", out, out)
	if code != 2 {
		t.Errorf("exit code = %d, want 2 for -o naming an argument", code)
	}
	if !strings.Contains(stderr, "also a path to check") {
		t.Errorf("stderr %q does not explain the problem", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty", stdout)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old content" {
		t.Errorf("output file was overwritten with %q, want it untouched", got)
	}
}

// TestLCOutputMissingFolder checks -o into a folder that does not exist
// is bad usage: exit 2 before anything is scanned.
func TestLCOutputMissingFolder(t *testing.T) {
	root := newTestTree(t)
	out := filepath.Join(root, "no-such-folder", "out.json")

	stdout, stderr, code := runLC(t, root, "-o", out)
	if code != 2 {
		t.Errorf("exit code = %d, want 2 for -o into a missing folder", code)
	}
	if !strings.Contains(stderr, "does not exist") {
		t.Errorf("stderr %q does not explain the problem", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty", stdout)
	}
}

// TestLCOutputDirectory checks -o naming a directory is bad usage:
// exit 2.
func TestLCOutputDirectory(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root, "-o", filepath.Join(root, "sub"))
	if code != 2 {
		t.Errorf("exit code = %d, want 2 for -o naming a directory", code)
	}
	if !strings.Contains(stderr, "is a directory") {
		t.Errorf("stderr %q does not explain the problem", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty", stdout)
	}
}

// TestLCInheritFlag is the end-to-end check of --inherit: a root LICENSE
// with real MIT text is identified, the plain files in it and below
// inherit it, and the table shows it with --inherit and not without.
func TestLCInheritFlag(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"LICENSE":  "MIT License Copyright (c) 2026 Example\n\nPermission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the \"Software\"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:\n\nThe above copyright notice and this permission notice (including the next paragraph) shall be included in all copies or substantial portions of the Software.\n\nTHE SOFTWARE IS PROVIDED \"AS IS\", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.\n",
		"a.go":     "package a\n",
		"sub/b.go": "package b\n",
		"spdx.go":  "// SPDX-License-Identifier: Apache-2.0\n\npackage main\n",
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

	// Without --inherit the table has no Inherited column.
	stdout, stderr, code := runLC(t, root)
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "Inherited") {
		t.Errorf("table without --inherit has an Inherited column: %q", stdout)
	}

	// With --inherit the plain files show the inherited licence: the
	// narrow table gives the id in the Licence column with a blank
	// confidence, the wide one the licence file path as the note.
	stdout, stderr, code = runLC(t, root, "--inherit")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	for _, line := range strings.Split(stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "a.go", filepath.Join("sub", "b.go"):
			// The confidence column is the rightmost 10 columns of
			// both tables, right-aligned; a blank one is all spaces.
			if !strings.Contains(line, "MIT") || !strings.HasSuffix(line, strings.Repeat(" ", 10)) {
				t.Errorf("row %q does not show the inherited licence with a blank confidence", line)
			}
		case "spdx.go":
			if strings.Contains(line, "MIT") {
				t.Errorf("row %q states its own licence and must not inherit", line)
			}
		}
	}
	stdout, stderr, code = runLC(t, root, "--inherit", "--wide")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	for _, line := range strings.Split(stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "a.go" && (!strings.Contains(line, "MIT") || !strings.Contains(line, "LICENSE") || !strings.HasSuffix(line, strings.Repeat(" ", 10))) {
			t.Errorf("wide row %q does not show MIT with the note LICENSE and a blank confidence last", line)
		}
	}

	// The JSON format always carries the inherited licence.
	stdout, stderr, code = runLC(t, root, "-f", "json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	var report []map[string]any
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("json output: %v", err)
	}
	for _, file := range report {
		path, _ := file["path"].(string)
		inherited, ok := file["inherited"].([]any)
		if !ok {
			t.Fatalf("%s has no inherited list: %v", path, file["inherited"])
		}
		switch path {
		case "a.go", filepath.Join("sub", "b.go"):
			if len(inherited) != 1 {
				t.Errorf("%s inherits %v, want the root LICENSE", path, inherited)
				continue
			}
			entry, _ := inherited[0].(map[string]any)
			if entry["path"] != "LICENSE" {
				t.Errorf("%s inherits from %v, want LICENSE", path, entry["path"])
			}
		default:
			if len(inherited) != 0 {
				t.Errorf("%s inherits %v, want none", path, inherited)
			}
		}
	}
}

// TestLCWideFlag checks --wide prints the fixed 109-column table: the
// rules and the Note header of the wide layout, before the confidence
// which the 80-column table does not have here, and that every line of
// the default table stays within 80 columns.
func TestLCWideFlag(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("// SPDX-License-Identifier: MIT\n\npackage a\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runLC(t, root)
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "\tNote") || strings.Contains(stdout, "Confidence  Note") {
		t.Errorf("default table has a Note column: %q", stdout)
	}
	for _, line := range strings.Split(stdout, "\n") {
		if w := len([]rune(line)); w > 79 {
			t.Errorf("default line %q is %d columns wide, want at most 79", line, w)
		}
	}

	stdout, stderr, code = runLC(t, root, "--wide")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	found := false
	for _, line := range strings.Split(stdout, "\n") {
		if strings.Contains(line, "Path") && strings.Contains(line, "Note") && strings.HasSuffix(line, "Confidence") {
			found = true
		}
	}
	if !found {
		t.Errorf("wide table has no Note column before the confidence: %q", stdout)
	}
	if !strings.Contains(stdout, strings.Repeat("─", 109)+"\n") {
		t.Errorf("wide table has no 109-column rule: %q", stdout)
	}
	for _, line := range strings.Split(stdout, "\n") {
		if w := len([]rune(line)); w > 109 {
			t.Errorf("wide line %q is %d columns wide, want at most 109", line, w)
		}
	}
}

// TestLCCiFlag checks --ci draws the table rules with ASCII "-" in
// both table widths and writes no Unicode rule character at all.
func TestLCCiFlag(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("// SPDX-License-Identifier: MIT\n\npackage a\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runLC(t, root, "--ci")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "─") {
		t.Errorf("--ci table holds the Unicode rule: %q", stdout)
	}
	if !strings.Contains(stdout, strings.Repeat("-", 79)+"\n") {
		t.Errorf("--ci table has no 79-column ASCII rule: %q", stdout)
	}

	stdout, stderr, code = runLC(t, root, "--ci", "--wide")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "─") {
		t.Errorf("--ci --wide table holds the Unicode rule: %q", stdout)
	}
	if !strings.Contains(stdout, strings.Repeat("-", 109)+"\n") {
		t.Errorf("--ci --wide table has no 109-column ASCII rule: %q", stdout)
	}
}

// TestLCSpdxExpressions runs the whole program over a tree whose files
// state SPDX expressions and checks every format shows them: the
// expression text at 100.0% in the table, unknown ids marked "unknown"
// in the Note column of the --wide table only, the default table
// carrying no note, the expressions column in CSV, the expressions key
// in JSON with the known flag, and "FooBar-9 (unknown)" in the
// summary. A file stating an unknown licence counts as stating
// something: it is listed and inherits nothing.
func TestLCSpdxExpressions(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"both.go":    "// SPDX-License-Identifier: MIT OR Apache-2.0\n",
		"unknown.go": "// SPDX-License-Identifier: FooBar-9\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// The table shows the expression text at 100.0% and counts both
	// files as having a licence found; the default table has no Note
	// column, so the unknown mark stays out of it.
	stdout, stderr, code := runLC(t, root)
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "MIT OR Apache-2.0") {
		t.Errorf("table does not show the expression: %q", stdout)
	}
	if !strings.Contains(stdout, "FooBar-9") {
		t.Errorf("table does not show the unknown id: %q", stdout)
	}
	for _, line := range strings.Split(stdout, "\n") {
		if strings.Contains(line, "Path") && strings.Contains(line, "Note") {
			t.Errorf("default table has a Note column: %q", line)
		}
	}
	if !strings.Contains(stdout, "2 files checked: 2 with a licence, 0 with none") {
		t.Errorf("counts line = %q, want both files as having a licence found", stdout)
	}

	// The --wide table has the Note column and marks the unknown id.
	stdout, stderr, code = runLC(t, root, "--wide")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "unknown") {
		t.Errorf("wide table does not mark the unknown id: %q", stdout)
	}

	// The CSV carries the texts in the new expressions column.
	stdout, stderr, code = runLC(t, root, "-f", "csv")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "path,licenses,confidence,start_line,end_line,expressions,license_file") {
		t.Errorf("csv header does not hold the expected columns: %q", stdout)
	}
	if !strings.Contains(stdout, "MIT OR Apache-2.0") {
		t.Errorf("csv does not show the expression: %q", stdout)
	}

	// The JSON carries the expressions with the known flag.
	stdout, stderr, code = runLC(t, root, "-f", "json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	var report []map[string]any
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("json output: %v", err)
	}
	for _, file := range report {
		path, _ := file["path"].(string)
		exprs, ok := file["expressions"].([]any)
		if !ok || len(exprs) != 1 {
			t.Fatalf("%s expressions = %v, want one", path, file["expressions"])
		}
		e := exprs[0].(map[string]any)
		switch path {
		case "both.go":
			if e["text"] != "MIT OR Apache-2.0" {
				t.Errorf("both.go expression text = %v", e["text"])
			}
			lic := e["licenses"].([]any)[0].(map[string]any)
			if lic["id"] != "MIT" || lic["known"] != true {
				t.Errorf("both.go first licence = %v, want MIT known", lic)
			}
		case "unknown.go":
			if e["text"] != "FooBar-9" {
				t.Errorf("unknown.go expression text = %v", e["text"])
			}
			lic := e["licenses"].([]any)[0].(map[string]any)
			if lic["id"] != "FooBar-9" || lic["known"] != false {
				t.Errorf("unknown.go licence = %v, want FooBar-9 unknown", lic)
			}
			if in := file["inherited"].([]any); len(in) != 0 {
				t.Errorf("unknown.go inherits %v, want none", in)
			}
		}
	}

	// The summary counts the unknown id, marked.
	stdout, stderr, code = runLC(t, root, "-f", "summary")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "FooBar-9 (unknown)") {
		t.Errorf("summary does not count the unknown id: %q", stdout)
	}
}

// TestLCInterruptedStopsCleanly checks Ctrl-C (SIGINT) stops a running
// scan cleanly: lc exits with code 1 and says it was interrupted. It
// runs the binary as a subprocess over a tree big enough that the scan
// is still running when the signal arrives. Skipped on Windows, where
// SIGINT cannot be sent this way.
func TestLCInterruptedStopsCleanly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SIGINT delivery is not available on Windows")
	}

	// A tree of 100,000 small files: seconds of scanning on any
	// machine, so the signal below lands while the walk is still
	// running.
	root := t.TempDir()
	for d := range 50 {
		dir := filepath.Join(root, fmt.Sprintf("d%02d", d))
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for i := range 2000 {
			path := filepath.Join(dir, fmt.Sprintf("f%04d.txt", i))
			if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	cmd := exec.Command(lcBinary, ".")
	cmd.Dir = root
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	// Let the scan get going, then interrupt it.
	time.Sleep(300 * time.Millisecond)
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatalf("sending SIGINT: %v", err)
	}

	errBuf := new(bytes.Buffer)
	if _, err := io.Copy(errBuf, stderr); err != nil {
		t.Fatal(err)
	}
	err = cmd.Wait()

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("lc did not exit with an error after SIGINT: %v", err)
	}
	if code := exitErr.ExitCode(); code != 1 {
		t.Errorf("exit code after SIGINT = %d, want 1 (stderr %q)", code, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "interrupted") {
		t.Errorf("stderr = %q, want it to say interrupted", errBuf.String())
	}
}
