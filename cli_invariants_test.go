// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/boyter/lc/v2/internal/clicheck"
)

// messyMIT is the MIT text the tests identify the root LICENSE with,
// the same text TestLCInheritFlag uses.
const messyMIT = "MIT License Copyright (c) 2026 Example\n\n" +
	"Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the \"Software\"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:\n\n" +
	"The above copyright notice and this permission notice (including the next paragraph) shall be included in all copies or substantial portions of the Software.\n\n" +
	"THE SOFTWARE IS PROVIDED \"AS IS\", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.\n"

// newMessyTree builds the messy tree the CLI invariant checks run
// over: a root LICENSE with MIT text, nested folders, an empty
// "license" and a whitespace-only LICENSE.txt, a non-empty
// unidentified licence file, a README naming a licence, SPDX lines
// with a WITH expression and an unknown id, wide-character names, a
// long path, a binary file, an unreadable file (skipped when the tests
// run as root, where chmod cannot make one unreadable) and a file
// over the default --max-size.
func newMessyTree(t *testing.T) (root string, unreadable string) {
	t.Helper()

	root = t.TempDir()
	files := map[string]string{
		"LICENSE":          messyMIT,
		"a.go":             "package a\n",
		"README.md":        "# Proj\n\nLicense: MIT\n\nDocs.\n",
		"sub/b.go":         "// SPDX-License-Identifier: MIT\n\npackage b\n",
		"sub/with.go":      "// SPDX-License-Identifier: Apache-2.0 WITH LLVM-exception\n\npackage c\n",
		"sub/unknown.go":   "// SPDX-License-Identifier: MIT AND WTFPL-9\n\npackage d\n",
		"sub2/license":     "",
		"sub2/LICENSE.txt": "   \n\t\n",
		"sub3/license":     "This folder holds a licence file whose text names nothing at all; it is only prose about nothing in particular whatsoever.\n",
		"sub3/inherit.go":  "package e\n",
		"中文.txt":           "package f\n",
		"Ѭ.txt":            "package g\n",
		"e\u0301.txt":      "package h\n", // e plus a combining acute accent
		"🎉.txt":            "package i\n",
		"long/nested/path/with/many/segments/and/more/deepfile.go": "package j\n",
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

	// A binary file: a null byte, so the default run skips it.
	if err := os.WriteFile(filepath.Join(root, "binary.bin"), []byte("package\x00binary\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A file over the default --max-size of 100,000 bytes.
	big := make([]byte, 100_001)
	for i := range big {
		big[i] = 'x'
	}
	if err := os.WriteFile(filepath.Join(root, "big.go"), big, 0o644); err != nil {
		t.Fatal(err)
	}

	// An unreadable file, unless the tests run as root, where the mode
	// cannot make a file unreadable.
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		secret := filepath.Join(root, "secret.txt")
		if err := os.WriteFile(secret, []byte("package k\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(secret, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(secret, 0o644) })
		unreadable = "secret.txt"
	}
	return root, unreadable
}

// TestCLIInvariantsMessyTree runs the CLI invariant checks of
// internal/clicheck, the same the scripts/clicheck.sh script runs,
// over the messy tree: every table line at the table width, one row or
// more per checked file and nothing else, the counts adding up and
// matching the rows, the inherited licences shown showing the licence
// each file inherits, fixed column positions, and a clean exit.
func TestCLIInvariantsMessyTree(t *testing.T) {
	root, _ := newMessyTree(t)

	for _, v := range clicheck.CheckDir(lcBinary, root) {
		t.Errorf("invariant broken: %s", v)
	}
}

// messyRow returns the table rows of one run whose first field is the
// given path, as the fields of the line.
func messyRow(t *testing.T, stdout, path string) []string {
	t.Helper()
	for _, line := range strings.Split(stdout, "\n") {
		if fields := strings.Fields(line); len(fields) > 0 && fields[0] == path {
			return fields
		}
	}
	t.Fatalf("no row for %q in:\n%s", path, stdout)
	return nil
}

// TestCLIInvariantsMessyTreeInherit checks the inherit rules on the
// messy tree the way a person reads the table: the plain files under
// the identified root LICENSE show MIT, the licence files with no
// licence content inherit it too, and the file under the unidentified
// non-empty licence file shows none. --no-inherit shows only what each
// file states.
func TestCLIInvariantsMessyTreeInherit(t *testing.T) {
	// With --no-inherit the plain files state nothing: blank rows.
	// The unreadable file, when there is one, is the only thing the
	// run may report: exit 1 and its one stderr line.
	root, unreadable := newMessyTree(t)
	stdout, stderr, code := runLC(t, root, "--no-inherit")
	if unreadable == "" {
		if code != 0 || stderr != "" {
			t.Fatalf("exit code = %d, stderr %q, want a clean run", code, stderr)
		}
	} else {
		if code != 1 {
			t.Fatalf("exit code = %d, want 1 for the unreadable file", code)
		}
		if !strings.HasPrefix(stderr, unreadable+": ") || strings.Count(stderr, "\n") != 1 {
			t.Fatalf("stderr %q is not only the one line of the unreadable file", stderr)
		}
	}
	for _, path := range []string{"a.go", "sub3/inherit.go", "sub2/license", "sub2/LICENSE.txt"} {
		if fields := messyRow(t, stdout, path); len(fields) != 1 {
			t.Errorf("row %q states a licence with --no-inherit: %v", path, fields)
		}
	}
	// The root LICENSE is identified as MIT.
	if fields := messyRow(t, stdout, "LICENSE"); !strings.Contains(strings.Join(fields, " "), "MIT") {
		t.Errorf("root LICENSE row does not show MIT: %v", fields)
	}

	// By default the files under the identified root LICENSE show
	// MIT with a blank confidence: the confidence column is the
	// rightmost 10 columns of both tables, all spaces when blank.
	stdout, stderr, code = runLC(t, root)
	if unreadable == "" {
		if code != 0 || stderr != "" {
			t.Fatalf("exit code = %d, stderr %q, want a clean run", code, stderr)
		}
	} else if code != 1 || !strings.HasPrefix(stderr, unreadable+": ") {
		t.Fatalf("exit code = %d, stderr %q, want only the unreadable file", code, stderr)
	}
	for _, path := range []string{"a.go", "sub2/license", "sub2/LICENSE.txt"} {
		fields := messyRow(t, stdout, path)
		joined := strings.Join(fields, " ")
		if !strings.Contains(joined, "MIT") {
			t.Errorf("row %q does not inherit the root MIT: %v", path, fields)
		}
	}
	// The file under the unidentified non-empty licence file shows
	// none: the nearest licence folder names nothing.
	if fields := messyRow(t, stdout, "sub3/inherit.go"); len(fields) != 1 {
		t.Errorf("row %q shows a licence under an unidentified licence file: %v", "sub3/inherit.go", fields)
	}

	// The wide table notes the licence file the id was found in.
	stdout, _, _ = runLC(t, root, "--wide")
	fields := messyRow(t, stdout, "a.go")
	joined := strings.Join(fields, " ")
	if !strings.Contains(joined, "MIT") || !strings.Contains(joined, "LICENSE") {
		t.Errorf("wide row %q does not show MIT with the note LICENSE: %v", "a.go", fields)
	}
}
