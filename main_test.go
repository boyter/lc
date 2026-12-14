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
		"Show only what each file states:",
		"Inheritance (shown by default in every format but SPDX, and",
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
// cobra's own "Error: ..." line and the pointer to the help, and never
// the usage text. -h still prints the whole help (TestLCHelp).
func TestLCUnknownFlag(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root, "--no-such-flag")
	if code != 2 {
		t.Errorf("exit code = %d, want 2 for an unknown flag", code)
	}
	if !strings.HasPrefix(stderr, "Error: ") || !strings.Contains(stderr, "unknown flag") {
		t.Errorf("stderr %q does not carry the \"Error: \" unknown flag text", stderr)
	}
	if !strings.Contains(stderr, "Run 'lc -h' for help.") {
		t.Errorf("stderr %q does not point at the help", stderr)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Errorf("stderr %q carries the usage text, want only the error and the help pointer", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty", stdout)
	}
}

// TestLCUsageErrorsCarryErrorPrefix checks the usage errors lc reports
// itself, a bad -f value among them, print "Error: ..." and the help
// pointer, never the usage text, and still exit 2.
func TestLCUsageErrorsCarryErrorPrefix(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root, "-f", "nonsense")
	if code != 2 {
		t.Errorf("exit code = %d, want 2 for a bad -f value", code)
	}
	if !strings.HasPrefix(stderr, "Error: ") {
		t.Errorf("stderr %q does not start with \"Error: \"", stderr)
	}
	if !strings.Contains(stderr, "Run 'lc -h' for help.") {
		t.Errorf("stderr %q does not point at the help", stderr)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Errorf("stderr %q carries the usage text", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty", stdout)
	}
}

// TestLCHelpFlagText checks the help lines of the flags carry the
// wording they settled on: the Note column of --wide, the case-
// insensitivity of -f, the SPDX-only note on the document flags, the
// no-inherit scope of the off switch, the meaning of --max-size and the
// licence-named-files note on -i.
func TestLCHelpFlagText(t *testing.T) {
	stdout, stderr, code := runLC(t, t.TempDir(), "-h")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	for _, want := range []string{
		"print the 109-column table with a Note column (how a licence was found when not from its full text or an SPDX line, or the licence file an inherited licence came from), not the 79-column one",
		"(case-insensitive)",
		"(licence-named files are always checked)",
		"bytes read from each file; text past this is not checked (default 100000)",
		"show only the licences each file states, not those inherited from the nearest licence file in the folders scanned",
		"name of the SPDX document [default: the package name] (spdx formats only)",
		"name of the SPDX package [default: the base name of the package root] (spdx formats only)",
		"namespace of the SPDX document [default: a random one] (spdx formats only)",
		"Naming a\n    single file scans only that file, so it has nothing to inherit;\n    scan its folder instead.",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help does not contain %q", want)
		}
	}
}

// TestLCSpdxFlagsWarnWithOtherFormats checks the flags that only the
// tables or only the SPDX formats use warn, one line each on stderr,
// when they are given with a format they cannot change, and stay
// silent for the format they do change: --wide and --ci are the tables
// alone, --no-inherit the two tables, since JSON and CSV always carry the
// inherited licences and SPDX records only what each file shows.
func TestLCFlagsThatDoNotApplyWarn(t *testing.T) {
	root := newTestTree(t)

	// The tables alone.
	for _, format := range []string{"json", "csv", "summary", "spdx", "spdx-json"} {
		_, stderr, code := runLC(t, root, "-f", format, "--wide", "--ci")
		if code != 0 {
			t.Fatalf("-f %s: exit code = %d, want 0", format, code)
		}
		want := fmt.Sprintf("lc: --wide has no effect with -f %s (only tabular)\n"+
			"lc: --ci has no effect with -f %s (only tabular)\n", format, format)
		if stderr != want {
			t.Errorf("-f %s: stderr = %q, want %q", format, stderr, want)
		}
	}

	// The SPDX formats.
	for _, format := range []string{"spdx", "spdx-json"} {
		_, stderr, code := runLC(t, root, "-f", format, "--no-inherit")
		if code != 0 {
			t.Fatalf("-f %s: exit code = %d, want 0", format, code)
		}
		if want := fmt.Sprintf("lc: --no-inherit has no effect with -f %s (spdx records only what each file shows)\n", format); stderr != want {
			t.Errorf("-f %s: stderr = %q, want %q", format, stderr, want)
		}
	}

	// JSON and CSV always carry inheritance.
	for _, format := range []string{"json", "csv"} {
		_, stderr, code := runLC(t, root, "-f", format, "--no-inherit")
		if code != 0 {
			t.Fatalf("-f %s: exit code = %d, want 0", format, code)
		}
		if want := fmt.Sprintf("lc: --no-inherit has no effect with -f %s (inheritance is always in json and csv)\n", format); stderr != want {
			t.Errorf("-f %s: stderr = %q, want %q", format, stderr, want)
		}
	}

	// The two tables, where --no-inherit does change the output: no
	// line for --no-inherit. The summary has no table rules and no Note
	// column, so --wide and --ci still say nothing there.
	stdout, stderr, code := runLC(t, root, "-f", "tabular", "--no-inherit", "--wide", "--ci")
	if code != 0 {
		t.Fatalf("-f tabular: exit code = %d, want 0", code)
	}
	if stderr != "" {
		t.Errorf("-f tabular: stderr = %q, want empty", stderr)
	}
	if !strings.Contains(stdout, "MIT") {
		t.Errorf("-f tabular: stdout %q does not report the scan", stdout)
	}
	_, stderr, code = runLC(t, root, "-f", "summary", "--no-inherit")
	if code != 0 {
		t.Fatalf("-f summary: exit code = %d, want 0", code)
	}
	if stderr != "" {
		t.Errorf("-f summary: stderr = %q, want empty", stderr)
	}

	// A flag left off, or given its default, is not a flag asked for:
	// nothing is warned about.
	_, stderr, code = runLC(t, root, "-f", "json", "--wide=false", "--ci=false", "--no-inherit=false")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty for the flags left at their default", stderr)
	}
}

// TestLCMaxSizeBadValue checks a --max-size value that is not a whole
// number of bytes is bad usage in lc's words, never the raw text of
// strconv: exit 2, "Error: ..." and the pointer to the help.
func TestLCMaxSizeBadValue(t *testing.T) {
	root := newTestTree(t)

	for _, bad := range []string{"abc", "1.5", "1e5", ""} {
		stdout, stderr, code := runLC(t, root, "--max-size", bad)
		if code != 2 {
			t.Errorf("--max-size %q exited %d, want 2", bad, code)
		}
		want := fmt.Sprintf("Error: --max-size must be a whole number of bytes, got %q\nRun 'lc -h' for help.\n", bad)
		if stderr != want {
			t.Errorf("--max-size %q: stderr = %q, want %q", bad, stderr, want)
		}
		if strings.Contains(stderr, "strconv") {
			t.Errorf("--max-size %q: stderr %q shows the text of strconv", bad, stderr)
		}
		if stdout != "" {
			t.Errorf("--max-size %q: stdout %q is not empty", bad, stdout)
		}
	}

	// pflag reads --max-size with strconv.ParseInt base 0, so 0x10 (16
	// bytes) is a number too: the scan runs, though 16 bytes cut every
	// file short and find nothing.
	stdout, stderr, code := runLC(t, root, "--max-size", "0x10")
	if code != 0 || stderr != "" {
		t.Errorf("--max-size 0x10 exited %d, stderr %q, want a clean run", code, stderr)
	}
	if !strings.Contains(stdout, "2 files checked") {
		t.Errorf("--max-size 0x10: stdout %q does not report the scan", stdout)
	}

	// A value that parses is still accepted, however large. 1 byte cuts
	// every file short, so it only shows in the large value here.
	for _, good := range []string{"1000", "1_000", "9223372036854775807"} {
		stdout, stderr, code := runLC(t, root, "--max-size", good)
		if code != 0 || stderr != "" {
			t.Errorf("--max-size %s exited %d, stderr %q, want a clean run", good, code, stderr)
		}
		if !strings.Contains(stdout, "MIT") {
			t.Errorf("--max-size %s: stdout %q does not report the scan", good, stdout)
		}
	}
}

// TestLCMaxSizeTooLarge checks a --max-size value too large for an int64
// never names a file size and gets a line of its own, exit 2.
func TestLCMaxSizeTooLarge(t *testing.T) {
	root := newTestTree(t)

	for _, tooLarge := range []string{"9223372036854775808", "99999999999999999999"} {
		stdout, stderr, code := runLC(t, root, "--max-size", tooLarge)
		if code != 2 {
			t.Errorf("--max-size %s exited %d, want 2", tooLarge, code)
		}
		want := fmt.Sprintf("Error: --max-size %q is too large\nRun 'lc -h' for help.\n", tooLarge)
		if stderr != want {
			t.Errorf("--max-size %s: stderr = %q, want %q", tooLarge, stderr, want)
		}
		if strings.Contains(stderr, "strconv") {
			t.Errorf("--max-size %s: stderr %q shows the text of strconv", tooLarge, stderr)
		}
		if stdout != "" {
			t.Errorf("--max-size %s: stdout %q is not empty", tooLarge, stdout)
		}
	}
}

// TestLCBoolFlagBadValue checks every boolean flag, cobra's --help and
// --version included, says in lc's words what it cannot read: no raw
// text of strconv, exit 2, and the pointer to the help.
func TestLCBoolFlagBadValue(t *testing.T) {
	root := newTestTree(t)

	for _, name := range []string{
		"binary", "no-ignore", "no-gitignore", "hidden", "no-inherit", "wide", "ci",
		"help", "version",
	} {
		stdout, stderr, code := runLC(t, root, "--"+name+"=maybe")
		if code != 2 {
			t.Errorf("--%s=maybe exited %d, want 2", name, code)
		}
		want := fmt.Sprintf("Error: --%s must be true or false, got \"maybe\"\nRun 'lc -h' for help.\n", name)
		if stderr != want {
			t.Errorf("--%s=maybe: stderr = %q, want %q", name, stderr, want)
		}
		if strings.Contains(stderr, "strconv") {
			t.Errorf("--%s=maybe: stderr %q shows the text of strconv", name, stderr)
		}
		if stdout != "" {
			t.Errorf("--%s=maybe: stdout %q is not empty", name, stdout)
		}
	}
}

// TestLCNamespaceOnlyCheckedForSPDX checks --document-namespace is
// checked for the SPDX formats only: with any other format it has no
// effect, so a value that is not an absolute URI only draws the
// "no effect" line and the run finishes, exit 0.
func TestLCNamespaceOnlyCheckedForSPDX(t *testing.T) {
	root := newTestTree(t)

	for _, format := range []string{"tabular", "json", "csv", "summary"} {
		stdout, stderr, code := runLC(t, root, "-f", format, "--document-namespace", "not a uri")
		if code != 0 {
			t.Errorf("-f %s: exit code = %d, want 0 (stderr %q)", format, code, stderr)
		}
		want := fmt.Sprintf("lc: --document-namespace has no effect with -f %s (only spdx, spdx-json)\n", format)
		if stderr != want {
			t.Errorf("-f %s: stderr = %q, want %q", format, stderr, want)
		}
		if stdout == "" {
			t.Errorf("-f %s: stdout is empty, want the scan", format)
		}
	}

	// The SPDX formats still refuse it.
	_, stderr, code := runLC(t, root, "-f", "spdx-json", "--document-namespace", "not a uri")
	if code != 2 {
		t.Errorf("-f spdx-json: exit code = %d, want 2", code)
	}
	if !strings.Contains(stderr, "--document-namespace") {
		t.Errorf("stderr %q does not name the flag", stderr)
	}
}

// TestLCSpdxDocumentSettingsWarn checks --document-name,
// --document-namespace and --package-name given with a non-SPDX format
// print one "no effect" line each on stderr and leave the exit code
// alone; with spdx or spdx-json they print nothing.
func TestLCSpdxDocumentSettingsWarn(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root, "-f", "tabular",
		"--document-name", "doc", "--package-name", "pkg")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr)
	}
	want := "lc: --document-name has no effect with -f tabular (only spdx, spdx-json)\n" +
		"lc: --package-name has no effect with -f tabular (only spdx, spdx-json)\n"
	if stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if !strings.Contains(stdout, "MIT") {
		t.Errorf("stdout %q does not report the scan", stdout)
	}

	_, stderr, code = runLC(t, root, "-f", "csv", "--document-namespace", "https://example.com/x")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if want := "lc: --document-namespace has no effect with -f csv (only spdx, spdx-json)\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}

	for _, format := range []string{"spdx", "spdx-json", "SPDX-JSON"} {
		_, stderr, code = runLC(t, root, "-f", format,
			"--document-name", "doc", "--package-name", "pkg", "--document-namespace", "https://example.com/x")
		if code != 0 {
			t.Fatalf("-f %s: exit code = %d", format, code)
		}
		if stderr != "" {
			t.Errorf("-f %s: stderr = %q, want empty", format, stderr)
		}
	}
}

// TestLCDocumentNamespace checks --document-namespace must be an
// absolute URI: anything else is exit 2 before anything is scanned, a
// valid one is used as the namespace, and empty keeps the random
// default (pinned by TestLCSPDXTwoRuns).
func TestLCDocumentNamespace(t *testing.T) {
	root := newTestTree(t)

	for _, bad := range []string{"not a uri", "example.com/no-scheme", "https://ex ample", "ftp"} {
		stdout, stderr, code := runLC(t, root, "-f", "spdx", "--document-namespace", bad)
		if code != 2 {
			t.Errorf("--document-namespace %q exited %d, want 2", bad, code)
		}
		if !strings.Contains(stderr, "--document-namespace") {
			t.Errorf("stderr %q does not name the flag", stderr)
		}
		if stdout != "" {
			t.Errorf("stdout %q is not empty for the bad namespace %q", stdout, bad)
		}
	}

	stdout, stderr, code := runLC(t, root, "-f", "spdx", "--document-namespace", "https://example.com/lc/test")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "DocumentNamespace: https://example.com/lc/test\n") {
		t.Errorf("output does not use the given namespace:\n%s", stdout)
	}
}

// TestLCSymlinks checks a symlink to a file inside the tree is
// followed and scanned, and that broken links and loops are listed as
// not regular files and never read: no row for them, a count for them,
// and no error, so the exit code stays 0.
func TestLCSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	root := newTestTree(t)
	if err := os.Symlink(filepath.Join(root, "a.go"), filepath.Join(root, "link.go")); err != nil {
		t.Skipf("symlinks are not supported here: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "nowhere"), filepath.Join(root, "broken.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "loopb"), filepath.Join(root, "loopa")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "loopa"), filepath.Join(root, "loopb")); err != nil {
		t.Fatal(err)
	}

	// The table lists the followed link with the licence it resolves
	// to, never the broken link or the two loops, and counts the three
	// as not regular files.
	stdout, stderr, code := runLC(t, root)
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q, want a clean run", code, stderr)
	}
	checkPathLine(t, stdout, "link.go")
	for _, line := range strings.Split(stdout, "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			switch fields[0] {
			case "broken.go", "loopa", "loopb":
				t.Errorf("table has a row for the link %q: %q", fields[0], line)
			}
		}
	}
	if !strings.Contains(stdout, "3 not regular files") {
		t.Errorf("counts line %q does not count the three links as not regular", stdout)
	}

	// The csv confirms it per file: the link is a checked file with
	// the MIT licence, the other three are not regular and carry no
	// error.
	csvColumns := []string{"path", "licenses", "confidence", "start_line", "end_line",
		"expressions", "license_file", "truncated", "binary", "not_regular",
		"inherited_licenses", "inherited_from", "error"}
	stdout, stderr, code = runLC(t, root, "-f", "csv")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	rows := map[string][]string{}
	for _, fields := range strings.Split(stdout, "\n") {
		if row := strings.Split(fields, ","); len(row) == len(csvColumns) {
			rows[row[0]] = row
		}
	}
	link, ok := rows["link.go"]
	if !ok {
		t.Fatalf("csv has no row for link.go:\n%s", stdout)
	}
	if !strings.Contains(link[1], "MIT") || link[9] != "false" {
		t.Errorf("link.go row = %v, want the MIT licence and not_regular false", link)
	}
	for _, name := range []string{"broken.go", "loopa", "loopb"} {
		row, ok := rows[name]
		if !ok {
			t.Fatalf("csv has no row for %s:\n%s", name, stdout)
		}
		if row[9] != "true" || row[12] != "" {
			t.Errorf("%s row = %v, want not_regular true and no error", name, row)
		}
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
// is an output failure: exit 1 before anything is scanned, and the
// failure prints with the "Error: " prefix usage errors carry but
// without the help pointer, these not being usage errors.
func TestLCOutputMissingFolder(t *testing.T) {
	root := newTestTree(t)
	out := filepath.Join(root, "no-such-folder", "out.json")

	stdout, stderr, code := runLC(t, root, "-o", out)
	if code != 1 {
		t.Errorf("exit code = %d, want 1 for -o into a missing folder", code)
	}
	if !strings.HasPrefix(stderr, "Error: ") {
		t.Errorf("stderr %q does not start with \"Error: \"", stderr)
	}
	if strings.Contains(stderr, "Run 'lc -h'") {
		t.Errorf("stderr %q carries the help pointer of a usage error", stderr)
	}
	if !strings.Contains(stderr, "does not exist") {
		t.Errorf("stderr %q does not explain the problem", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty", stdout)
	}
}

// TestLCOutputUnwritableFolder checks -o into a folder that cannot be
// written to is an output failure: exit 1, with the write failure on
// stderr, prefixed "Error: " and without the help pointer.
func TestLCOutputUnwritableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, chmod cannot make a folder unwritable")
	}
	if runtime.GOOS == "windows" {
		t.Skip("folder permissions do not work this way on Windows")
	}
	root := newTestTree(t)
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	stdout, stderr, code := runLC(t, root, "-o", filepath.Join(locked, "out.json"))
	if code != 1 {
		t.Errorf("exit code = %d, want 1 for -o into an unwritable folder (stderr %q)", code, stderr)
	}
	if !strings.HasPrefix(stderr, "Error: ") {
		t.Errorf("stderr %q does not start with \"Error: \"", stderr)
	}
	if strings.Contains(stderr, "Run 'lc -h'") {
		t.Errorf("stderr %q carries the help pointer of a usage error", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty", stdout)
	}
}

// TestLCOutputDirectory checks -o naming a directory is an output
// failure: exit 1.
func TestLCOutputDirectory(t *testing.T) {
	root := newTestTree(t)

	stdout, stderr, code := runLC(t, root, "-o", filepath.Join(root, "sub"))
	if code != 1 {
		t.Errorf("exit code = %d, want 1 for -o naming a directory", code)
	}
	if !strings.HasPrefix(stderr, "Error: ") {
		t.Errorf("stderr %q does not start with \"Error: \"", stderr)
	}
	if strings.Contains(stderr, "Run 'lc -h'") {
		t.Errorf("stderr %q carries the help pointer of a usage error", stderr)
	}
	if !strings.Contains(stderr, "is a directory") {
		t.Errorf("stderr %q does not explain the problem", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout %q is not empty", stdout)
	}
}

// TestLCSummaryInheritClause checks -f summary honours inheritance
// being shown by default and hidden by --no-inherit: the counts line
// carries the same "N inherited" clause as the tabular table, the files
// that only inherited being counted as inherited instead of as files
// with none.
func TestLCSummaryInheritClause(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"LICENSE":  messyMIT,
		"a.go":     "package a\n",
		"sub/b.go": "package b\n",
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

	// Inheritance is shown by default, so the counts line carries the
	// inherited clause.
	stdout, stderr, code := runLC(t, root, "-f", "summary")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "3 files checked: 1 with a licence, 0 with none, 2 inherited") {
		t.Errorf("summary shows inheritance but lacks the inherited clause of the table:\n%s", stdout)
	}

	stdout, stderr, code = runLC(t, root, "-f", "summary", "--no-inherit")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, "3 files checked: 1 with a licence, 2 with none") {
		t.Errorf("summary with --no-inherit has no plain counts line:\n%s", stdout)
	}
	if strings.Contains(stdout, "inherited") {
		t.Errorf("summary with --no-inherit carries an inherited clause:\n%s", stdout)
	}
}

// TestLCInheritFlag is the end-to-end check of inheritance in the
// table, shown by default and hidden with --no-inherit: a root LICENSE
// with real MIT text is identified, the plain files in it and below
// inherit it, and the table shows it by default and not with
// --no-inherit.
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

	// With --no-inherit the table has no Inherited column.
	stdout, stderr, code := runLC(t, root, "--no-inherit")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if strings.Contains(stdout, "Inherited") {
		t.Errorf("table with --no-inherit has an Inherited column: %q", stdout)
	}

	// By default the plain files show the inherited licence: the
	// narrow table gives the id in the Licence column with a blank
	// confidence, the wide one the licence file path as the note.
	stdout, stderr, code = runLC(t, root)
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
	stdout, stderr, code = runLC(t, root, "--wide")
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
	if !strings.HasPrefix(errBuf.String(), "Error: interrupted") {
		t.Errorf("stderr = %q, want it to start with \"Error: interrupted\"", errBuf.String())
	}
}

// TestFlagValueError checks the one regexp that says pflag's raw text
// of strconv in lc's words: the shorthand form of the flag, the pass
// through of anything it does not recognise, and both causes of a bad
// number.
func TestFlagValueError(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{`invalid argument "maybe" for "-h, --help" flag: strconv.ParseBool: parsing "maybe": invalid syntax`,
			`--help must be true or false, got "maybe"`},
		{`invalid argument "abc" for "--max-size" flag: strconv.ParseInt: parsing "abc": invalid syntax`,
			`--max-size must be a whole number of bytes, got "abc"`},
		{`invalid argument "99999999999999999999" for "--max-size" flag: strconv.ParseInt: parsing "99999999999999999999": value out of range`,
			`--max-size "99999999999999999999" is too large`},
		{`invalid argument "1.5" for "--format" flag: something else entirely`,
			`invalid argument "1.5" for "--format" flag: something else entirely`},
		{`unknown flag: --foo`, `unknown flag: --foo`},
	} {
		got := flagValueError(fmt.Errorf("%s", tc.in))
		if got.Error() != tc.want {
			t.Errorf("flagValueError(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestLCInterruptedWritesNothing checks a cancelled scan writes no
// results: with -o the output file keeps what it held, never a fresh
// empty report, and nothing goes to stdout. The exit code stays 1.
func TestLCInterruptedWritesNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SIGINT delivery is not available on Windows")
	}

	// A tree big enough that the scan is still running when the signal
	// arrives, as TestLCInterruptedStopsCleanly does.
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
	// An existing report from an earlier run, outside the scanned tree.
	outDir := t.TempDir()
	out := filepath.Join(outDir, "report.txt")
	if err := os.WriteFile(out, []byte("OLD REPORT\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(lcBinary, "-o", out, ".")
	cmd.Dir = root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	time.Sleep(300 * time.Millisecond)
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatalf("sending SIGINT: %v", err)
	}

	outBuf, errBuf := new(bytes.Buffer), new(bytes.Buffer)
	stdoutDone := make(chan struct{})
	go func() {
		defer close(stdoutDone)
		_, _ = io.Copy(outBuf, stdout)
	}()
	_, _ = io.Copy(errBuf, stderr)
	<-stdoutDone
	err = cmd.Wait()

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("lc did not exit with an error after SIGINT: %v", err)
	}
	if code := exitErr.ExitCode(); code != 1 {
		t.Errorf("exit code after SIGINT = %d, want 1 (stderr %q)", code, errBuf.String())
	}
	if outBuf.Len() != 0 {
		t.Errorf("stdout after SIGINT = %q, want nothing", outBuf.String())
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("reading the output file: %v", err)
	}
	if string(got) != "OLD REPORT\n" {
		t.Errorf("output file after SIGINT = %q, want it untouched: %q", got, "OLD REPORT\n")
	}
}
