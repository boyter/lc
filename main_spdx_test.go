// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLCSPDXTwoRuns checks an SPDX document end to end: two runs over
// the same tree give the same bytes, the only differences being the
// timestamp and the namespace. It runs lc exactly twice.
func TestLCSPDXTwoRuns(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("// SPDX-License-Identifier: MIT\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var outputs []string
	for range 2 {
		stdout, stderr, code := runLC(t, root, "-f", "spdx")
		if code != 0 || stderr != "" {
			t.Fatalf("exit code = %d, stderr %q", code, stderr)
		}
		outputs = append(outputs, stdout)
	}

	// The only lines that may differ are the ones that carry the
	// random parts: the creation time and the namespace.
	strip := func(out string) string {
		var kept []string
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, "Created:") || strings.HasPrefix(line, "DocumentNamespace:") {
				continue
			}
			kept = append(kept, line)
		}
		return strings.Join(kept, "\n")
	}
	if strip(outputs[0]) != strip(outputs[1]) {
		t.Errorf("two runs differ beyond time and namespace:\n%s\n---\n%s", outputs[0], outputs[1])
	}

	out := outputs[0]
	for _, want := range []string{
		"SPDXVersion: SPDX-2.3",
		"FilesAnalyzed: true",
		"LicenseConcluded: MIT",
		"LicenseInfoInFile: MIT",
		"FileChecksum: MD5: ",
		"FileChecksum: SHA1: ",
		"FileChecksum: SHA256: ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not hold %q:\n%s", want, out)
		}
	}
	// The file name is relative to the working directory, as SPDX wants.
	if !strings.Contains(out, "FileName: ./a.go\n") {
		t.Errorf("output does not name ./a.go:\n%s", out)
	}
	// The default namespace is built from the default package name,
	// the base name of the working directory.
	if !strings.Contains(out, "DocumentNamespace: https://spdx.org/spdxdocs/") {
		t.Errorf("output has no default namespace:\n%s", out)
	}
}

// spdxFileNames returns the FileName values of an SPDX tag-value
// document, sorted.
func spdxFileNames(t *testing.T, out string) []string {
	t.Helper()
	var names []string
	for line := range strings.SplitSeq(out, "\n") {
		if name, ok := strings.CutPrefix(line, "FileName: "); ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// TestLCSPDXFileNames checks the SPDX file names are relative to the
// package root for every shape of the arguments, and that every name is
// exactly the one SPDX wants: no name is absolute or starts with "..".
func TestLCSPDXFileNames(t *testing.T) {
	// The tree of the "../x" case: tmp/x/x.go with tmp/cwd as the
	// working directory the argument "../x" is given from.
	base := t.TempDir()
	x := filepath.Join(base, "x")
	cwd := filepath.Join(base, "cwd")
	for dir, file := range map[string]string{x: "x.go", cwd: "keep.txt"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte("// SPDX-License-Identifier: MIT\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// The tree of the two directory case: tmp/p/p.go and tmp/q/q.go.
	twoDirs := t.TempDir()
	for _, dir := range []string{"p", "q"} {
		if err := os.MkdirAll(filepath.Join(twoDirs, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		name := dir + "/" + dir + ".go"
		if err := os.WriteFile(filepath.Join(twoDirs, filepath.FromSlash(name)), []byte("// SPDX-License-Identifier: MIT\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// The tree of the hostile name case: a file with a newline in its
	// name.
	hostile := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostile, "a\nb.go"), []byte("// SPDX-License-Identifier: MIT\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	root := newTestTree(t)

	cases := []struct {
		name string
		dir  string
		args []string
		want []string
	}{
		{"no arguments", root, nil, []string{"./a.go", "./sub/b.go"}},
		{"one relative directory", root, []string{"sub"}, []string{"./b.go"}},
		{"one absolute directory", root, []string{filepath.Join(root, "sub")}, []string{"./b.go"}},
		{"directory as ../x", cwd, []string{"../x"}, []string{"./x.go"}},
		{"two directories", twoDirs, []string{"p", "q"}, []string{"./p/p.go", "./q/q.go"}},
		{"a file", root, []string{"a.go"}, []string{"./a.go"}},
		{"a file and a directory", root, []string{"a.go", "sub"}, []string{"./a.go", "./sub/b.go"}},
		{"a name with a newline", hostile, nil, []string{"./a%0Ab.go"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code := runLC(t, tc.dir, append([]string{"-f", "spdx"}, tc.args...)...)
			if code != 0 || stderr != "" {
				t.Fatalf("exit code = %d, stderr %q", code, stderr)
			}
			got := spdxFileNames(t, stdout)
			if len(got) != len(tc.want) {
				t.Fatalf("file names = %q, want %q", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("file names = %q, want %q", got, tc.want)
					break
				}
			}
		})
	}
}

// TestLCSPDXNamesUnreadableFiles checks the document-level comment of
// both SPDX formats names the files lc could not read, with the file
// name the file entries would give, while the unreadable file itself
// has no entry: a checksum is impossible for it.
func TestLCSPDXNamesUnreadableFiles(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, chmod 0o000 does not make a file unreadable")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("// SPDX-License-Identifier: MIT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(root, "secret.go")
	if err := os.WriteFile(secret, []byte("// SPDX-License-Identifier: MIT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(secret, 0o000); err != nil {
		t.Fatal(err)
	}

	stdout, _, code := runLC(t, root, "-f", "spdx")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 for the unreadable file", code)
	}
	if !strings.Contains(stdout, "DocumentComment: <text>lc could not read: ./secret.go</text>\n") {
		t.Errorf("tag-value output has no document comment naming ./secret.go:\n%s", stdout)
	}
	if strings.Contains(stdout, "FileName: ./secret.go") {
		t.Errorf("the unreadable file has a file entry:\n%s", stdout)
	}

	stdout, _, code = runLC(t, root, "-f", "spdx-json")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1 for the unreadable file", code)
	}
	if !strings.Contains(stdout, `"comment": "lc could not read: ./secret.go"`) {
		t.Errorf("JSON output has no document comment naming ./secret.go:\n%s", stdout)
	}
}

// TestLCSPDXInheritDoesNotChangeDocument checks --no-inherit changes no
// SPDX document: SPDX records only what each file itself shows, so the
// documents of a run with and without the flag are the same but for
// the time and the random namespace.
func TestLCSPDXInheritDoesNotChangeDocument(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"LICENSE": messyMIT,
		"a.go":    "package a\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	strip := func(out string) string {
		var kept []string
		for _, line := range strings.Split(out, "\n") {
			lower := strings.ToLower(line)
			if strings.Contains(lower, "created") || strings.Contains(lower, "namespace") {
				continue
			}
			kept = append(kept, line)
		}
		return strings.Join(kept, "\n")
	}

	for _, format := range []string{"spdx", "spdx-json"} {
		base, stderr, code := runLC(t, root, "-f", format)
		if code != 0 || stderr != "" {
			t.Fatalf("-f %s: exit code = %d, stderr %q", format, code, stderr)
		}
		// The flag does nothing here, so lc says so on stderr and
		// leaves the exit code alone; the document must be the same.
		warning := fmt.Sprintf("lc: --no-inherit has no effect with -f %s (spdx records only what each file shows)\n", format)
		inherited, stderr, code := runLC(t, root, "-f", format, "--no-inherit")
		if code != 0 || stderr != warning {
			t.Fatalf("-f %s --no-inherit: exit code = %d, stderr %q, want %q", format, code, stderr, warning)
		}
		if strip(base) != strip(inherited) {
			t.Errorf("-f %s: --no-inherit changed the document:\n%s\n---\n%s", format, base, inherited)
		}
	}
}

// TestLCSPDXTwoFilesOneFolder checks two files given from the folder
// they sit in: the package root is that folder, not the folder above
// it. filepath.Rel(dir, dir) is ".", which is inside the root, so the
// file names carry no folder prefix and the package is named after the
// folder itself.
func TestLCSPDXTwoFilesOneFolder(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.go", "b.go"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("// SPDX-License-Identifier: MIT\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stdout, stderr, code := runLC(t, dir, "-f", "spdx-json", "a.go", "b.go")
	if code != 0 || stderr != "" {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	wantName := filepath.Base(dir)
	if !strings.Contains(stdout, "\"name\": \""+wantName+"\"") {
		t.Errorf("package name not %q:\n%s", wantName, stdout)
	}
	for _, name := range []string{"./a.go", "./b.go"} {
		if !strings.Contains(stdout, "\"fileName\": \""+name+"\"") {
			t.Errorf("no file name %q without a folder prefix:\n%s", name, stdout)
		}
	}
}
