// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// inheritLicence builds a scanned, identified licence file at path.
func inheritLicence(path string, ids ...string) FileResult {
	return FileResult{Path: path, Detection: Detection{
		LicenceFile: true,
		Matches:     []Match{{LicenseIDs: ids, Score: 96.7, Method: MatchTypeText}},
	}}
}

// inheritPlain builds a scanned plain file with nothing found in it.
func inheritPlain(path string) FileResult {
	return FileResult{Path: path}
}

// inheritedOf returns the Inherited of the result for path, failing the
// test when the path is not in the report.
func inheritedOf(t *testing.T, report Report, path string) []Inherited {
	t.Helper()
	for _, r := range report.Results {
		if r.Path == path {
			return r.Inherited
		}
	}
	t.Fatalf("report has no result for %q", path)
	return nil
}

// inheritPaths returns the paths of the inherited licence files.
func inheritPaths(in []Inherited) []string {
	paths := make([]string, 0, len(in))
	for _, x := range in {
		paths = append(paths, x.Path)
	}
	return paths
}

// TestInheritSingleRoot checks a plain file in the directory of a root
// LICENSE inherits it, and that a file two levels down inherits the
// licence of the root when nothing nearer was found.
func TestInheritSingleRoot(t *testing.T) {
	report := NewReport([]FileResult{
		inheritLicence("LICENSE", "MIT"),
		inheritPlain("a.go"),
		inheritPlain("sub/b.go"),
		inheritPlain("sub/deep/c.txt"),
	})
	for _, path := range []string{"a.go", "sub/b.go", "sub/deep/c.txt"} {
		got := inheritedOf(t, report, path)
		if !slices.Equal(inheritPaths(got), []string{"LICENSE"}) {
			t.Errorf("%s inherits %v, want [LICENSE]", path, inheritPaths(got))
		}
	}
	// The inherited matches are the licence file's own matches.
	got := inheritedOf(t, report, "a.go")
	if !slices.Equal(got[0].Matches[0].LicenseIDs, report.Results[0].Matches[0].LicenseIDs) ||
		got[0].Matches[0].Score != report.Results[0].Matches[0].Score {
		t.Errorf("a.go inherits matches %v, want the ones of LICENSE %v",
			got[0].Matches, report.Results[0].Matches)
	}
}

// TestInheritNestedOverride checks a directory with its own licence
// file overrides the one above: files there inherit the nearer licence,
// files outside keep the one above.
func TestInheritNestedOverride(t *testing.T) {
	report := NewReport([]FileResult{
		inheritLicence("LICENSE", "MIT"),
		inheritLicence("sub/LICENSE", "GPL-3.0"),
		inheritPlain("a.go"),
		inheritPlain("sub/b.go"),
	})
	if got := inheritPaths(inheritedOf(t, report, "a.go")); !slices.Equal(got, []string{"LICENSE"}) {
		t.Errorf("a.go inherits %v, want [LICENSE]", got)
	}
	if got := inheritPaths(inheritedOf(t, report, "sub/b.go")); !slices.Equal(got, []string{"sub/LICENSE"}) {
		t.Errorf("sub/b.go inherits %v, want [sub/LICENSE]", got)
	}
}

// TestInheritTwoLicencesOneDir checks that when the directory holding
// two licence files identifies both, the file inherits both listed by
// path, with no AND or OR combined into one.
func TestInheritTwoLicencesOneDir(t *testing.T) {
	report := NewReport([]FileResult{
		inheritLicence("LICENSE-MIT", "MIT"),
		inheritLicence("LICENSE-APACHE", "Apache-2.0"),
		inheritPlain("a.go"),
	})
	got := inheritedOf(t, report, "a.go")
	if !slices.Equal(inheritPaths(got), []string{"LICENSE-APACHE", "LICENSE-MIT"}) {
		t.Errorf("a.go inherits %v, want [LICENSE-APACHE LICENSE-MIT] by path", inheritPaths(got))
	}
	if got[0].Matches[0].LicenseIDs[0] != "Apache-2.0" || got[1].Matches[0].LicenseIDs[0] != "MIT" {
		t.Errorf("a.go inherits the wrong licences: %v", got)
	}
}

// TestInheritTwoLicencesOneUnidentified checks that when one of two
// licence files in the directory was not identified, only the other is
// inherited.
func TestInheritTwoLicencesOneUnidentified(t *testing.T) {
	unidentified := inheritPlain("LICENSE-APACHE")
	unidentified.LicenceFile = true // a licence file nothing was found in
	report := NewReport([]FileResult{
		inheritLicence("LICENSE-MIT", "MIT"),
		unidentified,
		inheritPlain("a.go"),
	})

	got := inheritedOf(t, report, "a.go")
	if !slices.Equal(inheritPaths(got), []string{"LICENSE-MIT"}) {
		t.Errorf("a.go inherits %v, want only [LICENSE-MIT]", inheritPaths(got))
	}
}

// TestInheritUnidentifiedLicenceBlocks checks the manager's rule from
// #34: when the nearest licence file could not be identified, nothing is
// inherited rather than a guess from further up.
func TestInheritUnidentifiedLicenceBlocks(t *testing.T) {
	report := NewReport([]FileResult{
		inheritLicence("LICENSE", "MIT"),
		// A nearer licence file that could not be identified.
		{Path: "sub/COPYING", Detection: Detection{LicenceFile: true}},
		inheritPlain("sub/b.go"),
	})
	if got := inheritedOf(t, report, "sub/b.go"); len(got) != 0 {
		t.Errorf("sub/b.go inherits %v, want nothing: the unidentified COPYING blocks the MIT above",
			inheritPaths(got))
	}
}

// TestInheritSpdxFileDoesNotInherit checks a file that states its own
// licence with an SPDX line inherits nothing, even with a root LICENSE.
func TestInheritSpdxFileDoesNotInherit(t *testing.T) {
	report := NewReport([]FileResult{
		inheritLicence("LICENSE", "MIT"),
		{Path: "a.go", Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"Apache-2.0"}, Score: 100, Method: MatchTypeSpdx},
		}}},
	})
	if got := inheritedOf(t, report, "a.go"); len(got) != 0 {
		t.Errorf("a.go states its own SPDX licence but inherits %v, want nothing", inheritPaths(got))
	}
}

// TestInheritLicenceFilesDoNotInherit checks licence files never
// inherit, even when they state nothing and another directory has a
// licence.
func TestInheritLicenceFilesDoNotInherit(t *testing.T) {
	report := NewReport([]FileResult{
		inheritLicence("LICENSE", "MIT"),
		{Path: "sub/COPYING", Detection: Detection{LicenceFile: true}},
	})
	if got := inheritedOf(t, report, "sub/COPYING"); len(got) != 0 {
		t.Errorf("COPYING inherits %v, want nothing: licence files never inherit", inheritPaths(got))
	}
}

// TestInheritUncheckedFilesDoNotInherit checks binary, unreadable and
// not regular files inherit nothing.
func TestInheritUncheckedFilesDoNotInherit(t *testing.T) {
	report := NewReport([]FileResult{
		inheritLicence("LICENSE", "MIT"),
		{Path: "bin.dat", Binary: true},
		{Path: "unreadable.go", Err: errors.New("permission denied")},
		{Path: "pipe", NotRegular: true},
	})
	for _, path := range []string{"bin.dat", "unreadable.go", "pipe"} {
		if got := inheritedOf(t, report, path); len(got) != 0 {
			t.Errorf("%s inherits %v, want nothing: it was not checked", path, inheritPaths(got))
		}
	}
}

// TestInheritSiblingDirectories checks that a file in directory "ab"
// does not pick up the licence of the sibling directory "a", and that
// directories are matched as a whole, not by prefix.
func TestInheritSiblingDirectories(t *testing.T) {
	report := NewReport([]FileResult{
		inheritLicence("a/LICENSE", "MIT"),
		inheritPlain("a/x.go"),
		inheritPlain("ab/y.go"),
	})
	if got := inheritPaths(inheritedOf(t, report, "a/x.go")); !slices.Equal(got, []string{"a/LICENSE"}) {
		t.Errorf("a/x.go inherits %v, want [a/LICENSE]", got)
	}
	if got := inheritedOf(t, report, "ab/y.go"); len(got) != 0 {
		t.Errorf("ab/y.go inherits %v, want nothing: the licence of sibling a must not leak", inheritPaths(got))
	}
}

// TestInheritAbsolutePaths checks inheritance works for absolute paths
// and stops at the root of the path, where there is no parent.
func TestInheritAbsolutePaths(t *testing.T) {
	root := t.TempDir()
	licence := filepath.Join(root, "LICENSE")
	inner := filepath.Join(root, "sub")
	report := NewReport([]FileResult{
		inheritLicence(licence, "MIT"),
		inheritPlain(filepath.Join(inner, "b.go")),
	})
	if got := inheritPaths(inheritedOf(t, report, filepath.Join(inner, "b.go"))); !slices.Equal(got, []string{licence}) {
		t.Errorf("sub/b.go inherits %v, want [%s]", got, licence)
	}

	// A file above the licence finds nothing, and the climb stops at the
	// root without panicking or reaching a sibling.
	above := NewReport([]FileResult{
		inheritLicence(licence, "MIT"),
		inheritPlain(filepath.Join(filepath.Dir(root), "outside.go")),
	})
	if got := inheritedOf(t, above, filepath.Join(filepath.Dir(root), "outside.go")); len(got) != 0 {
		t.Errorf("outside.go inherits %v, want nothing", inheritPaths(got))
	}
}

// TestInheritDoesNotUseScannedDirectory checks that paths above the
// scanned directory never reach the scanned directory: "../x/a.go" does
// not inherit "./LICENSE", while "../LICENSE" is inherited by it.
func TestInheritDoesNotUseScannedDirectory(t *testing.T) {
	report := NewReport([]FileResult{
		inheritLicence("LICENSE", "MIT"),
		inheritPlain("../x/a.go"),
		inheritPlain("../../x/b.go"),
	})
	// The parent chain of "../x" is "..", which is above the scanned
	// directory, so the "." holding LICENSE must never be reached.
	if got := inheritedOf(t, report, "../x/a.go"); len(got) != 0 {
		t.Errorf("../x/a.go inherits %v, want nothing: the scanned directory is above it",
			inheritPaths(got))
	}
	if got := inheritedOf(t, report, "../../x/b.go"); len(got) != 0 {
		t.Errorf("../../x/b.go inherits %v, want nothing", inheritPaths(got))
	}

	// A licence file above the scanned directory is inherited when it
	// was itself scanned, as when the user scanned both folders.
	withParent := NewReport([]FileResult{
		inheritLicence("../LICENSE", "GPL-3.0"),
		inheritPlain("../x/a.go"),
	})
	if got := inheritPaths(inheritedOf(t, withParent, "../x/a.go")); !slices.Equal(got, []string{"../LICENSE"}) {
		t.Errorf("../x/a.go inherits %v, want [../LICENSE]", got)
	}
}

// TestParentDir checks the parent of a path as text, including the
// refusals: ".", ".." and paths above it, and the root of an absolute
// path or a Windows volume.
func TestParentDir(t *testing.T) {
	sep := string(filepath.Separator)
	cases := []struct {
		in   string
		out  string
		want bool
	}{
		{in: "a", out: ".", want: true},
		{in: "a/b", out: "a", want: true},
		{in: "a/b/c", out: "a/b", want: true},
		{in: ".", want: false},
		{in: "..", want: false},
		// "../.." climbs to "..", but never on to ".", which the rule
		// below refuses; the ".." case covers the climb to ".".
		{in: filepath.Join("..", ".."), out: "..", want: true},
		{in: filepath.Join("..", "x"), out: "..", want: true},
		{in: filepath.Join("..", "x", "a.go"), out: filepath.Join("..", "x"), want: true},
		{in: ".." + sep + "a", out: "..", want: true},
		{in: ".." + "foo", out: ".", want: true}, // a directory named "..foo"
		{in: "/", want: false},
		{in: "/a", out: "/", want: true},
		{in: "/a/b", out: "/a", want: true},
	}
	for _, c := range cases {
		got, ok := parentDir(c.in)
		if ok != c.want {
			t.Errorf("parentDir(%q) ok = %v, want %v", c.in, ok, c.want)
			continue
		}
		if ok && got != c.out {
			t.Errorf("parentDir(%q) = %q, want %q", c.in, got, c.out)
		}
	}

	// The root of a Windows volume has no parent, if this runs there.
	if vol := filepath.VolumeName("C:" + sep); vol != "" {
		if got, ok := parentDir(vol); ok {
			t.Errorf("parentDir(%q) = %q, true; want the volume root to have no parent", vol, got)
		}
	}
}

// TestNewReportInheritedLeavesCallerAlone checks NewReport fills the
// inherited licences on its copy only, sorted by path, and never
// touches the caller's results.
func TestNewReportInheritedLeavesCallerAlone(t *testing.T) {
	results := []FileResult{
		inheritLicence("zLICENSE", "MIT"),
		inheritLicence("aLICENSE", "Apache-2.0"),
		inheritPlain("b.go"),
	}
	report := NewReport(results)

	// The caller's results are untouched: no Inherited, unsorted.
	for _, r := range results {
		if len(r.Inherited) != 0 {
			t.Errorf("caller's result %q was changed: Inherited = %v", r.Path, r.Inherited)
		}
	}
	if results[0].Path != "zLICENSE" {
		t.Errorf("caller's results were sorted: %v", results)
	}

	// The report's result inherits both, sorted by path.
	if got := inheritPaths(inheritedOf(t, report, "b.go")); !slices.Equal(got, []string{"aLICENSE", "zLICENSE"}) {
		t.Errorf("b.go inherits %v, want [aLICENSE zLICENSE] sorted by path", got)
	}
}

// TestComputeInheritedHundredThousandFiles checks a report of 100,000
// files works out the inherited licences in well under two seconds: the
// licence files are indexed by directory and every directory's answer
// remembered, so no file climbs more than once per directory.
func TestComputeInheritedHundredThousandFiles(t *testing.T) {
	const files = 100_000
	results := make([]FileResult, 0, files+1000)
	results = append(results, inheritLicence("LICENSE", "MIT"))
	for i := range files {
		dir := fmt.Sprintf("d%04d/sub", i%1000)
		results = append(results, inheritPlain(dir+"/f.go"))
	}

	start := time.Now()
	report := NewReport(results)
	if elapsed := time.Since(start); elapsed >= 2*time.Second {
		t.Fatalf("NewReport over 100,000 files took %v, want under 2s", elapsed)
	}
	for _, path := range []string{"d0000/sub/f.go", "d0999/sub/f.go"} {
		if got := inheritPaths(inheritedOf(t, report, path)); !slices.Equal(got, []string{"LICENSE"}) {
			t.Errorf("%s inherits %v, want [LICENSE]", path, got)
		}
	}
}

// TestInheritScannedLicences checks inheritance over files really read
// from disk: a root MIT LICENSE and plain files pick it up, and an SPDX
// file states its own licence.
func TestInheritScannedLicences(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "LICENSE", []byte(mitLicenceText))
	scanFile(t, dir, "a.go", []byte("just some words, no licence\n"))
	scanFile(t, dir, "sub/b.go", []byte("// SPDX-License-Identifier: Apache-2.0\n\npackage b\n"))

	var results []FileResult
	scanner := newTestScanner(t, dir)
	if err := scanner.Scan(t.Context(), func(r FileResult) { results = append(results, r) }); err != nil {
		t.Fatal(err)
	}
	report := NewReport(results)

	a := inheritedOf(t, report, filepath.Join(dir, "a.go"))
	if len(a) != 1 || !slices.Equal(a[0].Matches[0].LicenseIDs, report.Results[0].Matches[0].LicenseIDs) {
		t.Errorf("a.go inherits %v, want the MIT of the root LICENSE", a)
	}
	b := inheritedOf(t, report, filepath.Join(dir, "sub", "b.go"))
	if len(b) != 0 {
		t.Errorf("sub/b.go states its own SPDX licence but inherits %v", inheritPaths(b))
	}
	_ = os.Stdout
}

// TestInheritEmptyLicenceFileDoesNotBlock checks the scc fixture over
// files really read from disk: the 0-byte "license" in
// scc/examples/language is not a licence file, so the files around it
// inherit the MIT of the root LICENSE instead of inheriting nothing. A
// whitespace-only COPYING is the same. A non-empty licence file that
// matches nothing still blocks, as #34 decided on purpose.
func TestInheritEmptyLicenceFileDoesNotBlock(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "LICENSE", []byte(mitLicenceText))
	scanFile(t, dir, "sub/empty/license", nil)
	scanFile(t, dir, "sub/empty/a.txt", []byte("x\n"))
	scanFile(t, dir, "sub/blank/COPYING", []byte(" \t\n"))
	scanFile(t, dir, "sub/blank/a.txt", []byte("x\n"))
	scanFile(t, dir, "sub/real/COPYING", []byte("This file is about cheese and has nothing to do with software.\n"))
	scanFile(t, dir, "sub/real/a.txt", []byte("x\n"))

	var results []FileResult
	scanner := newTestScanner(t, dir)
	if err := scanner.Scan(t.Context(), func(r FileResult) { results = append(results, r) }); err != nil {
		t.Fatal(err)
	}
	report := NewReport(results)
	byPath := make(map[string]FileResult, len(report.Results))
	for _, r := range report.Results {
		byPath[r.Path] = r
	}

	rootLicense := filepath.Join(dir, "LICENSE")
	for _, rel := range []string{
		filepath.Join("sub", "empty", "license"),
		filepath.Join("sub", "empty", "a.txt"),
		filepath.Join("sub", "blank", "COPYING"),
		filepath.Join("sub", "blank", "a.txt"),
	} {
		path := filepath.Join(dir, rel)
		r := byPath[path]
		if r.LicenceFile && rel != "LICENSE" {
			t.Errorf("%s is a licence file, want not: it holds no licence content", rel)
		}
		if in := inheritedOf(t, report, path); !slices.Equal(inheritPaths(in), []string{rootLicense}) {
			t.Errorf("%s inherits %v, want [LICENSE] with its MIT", rel, inheritPaths(in))
		}
	}

	// The non-empty unidentified licence file still blocks, and is still
	// a licence file with nothing found in it.
	realCopy := filepath.Join(dir, "sub", "real", "COPYING")
	if r := byPath[realCopy]; !r.LicenceFile || len(r.Matches) != 0 {
		t.Errorf("sub/real/COPYING = %+v, want a licence file with no matches", r)
	}
	if in := inheritedOf(t, report, filepath.Join(dir, "sub", "real", "a.txt")); len(in) != 0 {
		t.Errorf("sub/real/a.txt inherits %v, want nothing: the unidentified COPYING blocks the MIT above",
			inheritPaths(in))
	}
}

// TestInheritUnknownSpdxFileDoesNotInherit checks the inheritance rule
// for expressions: a file stating a licence, even one lc cannot name,
// states something and inherits nothing, while a plain file in the same
// directory still inherits from the licence file around it.
func TestInheritUnknownSpdxFileDoesNotInherit(t *testing.T) {
	report := NewReport([]FileResult{
		inheritLicence("LICENSE", "MIT"),
		{Path: "unknown.go", Detection: Detection{Expressions: []Expression{
			{Text: "FooBar-9", Licenses: []ExpressionID{{ID: "FooBar-9"}}},
		}}},
		inheritPlain("a.go"),
	})
	if in := inheritedOf(t, report, "unknown.go"); len(in) != 0 {
		t.Errorf("unknown.go states FooBar-9 and must not inherit, got %v", inheritPaths(in))
	}
	if in := inheritedOf(t, report, "a.go"); !slices.Equal(inheritPaths(in), []string{"LICENSE"}) {
		t.Errorf("a.go inherits %v, want [LICENSE]", inheritPaths(in))
	}
}

// TestInheritUnreadableBinaryLicenceFilesBlock checks a licence-named
// file lc could not identify — one it could not read or skipped as
// binary — still blocks inheritance in its folder, the way an
// unidentified licence file does: the file might hold a licence closer
// than anything further up, and lc cannot say. An empty licence-named
// file still does not block (commit 382611c): that case has content lc
// read and found to hold no words.
func TestInheritUnreadableBinaryLicenceFilesBlock(t *testing.T) {
	dir := t.TempDir()
	scanFile(t, dir, "LICENSE", []byte(mitLicenceText))
	// A UTF-16 LICENSE is binary: a null byte, skipped unless --binary.
	scanFile(t, dir, "vendor/foo/LICENSE", []byte("M\x00I\x00T\x00"))
	scanFile(t, dir, "vendor/foo/x.go", []byte("x\n"))

	var results []FileResult
	scanner := newTestScanner(t, dir)
	if err := scanner.Scan(t.Context(), func(r FileResult) { results = append(results, r) }); err != nil {
		t.Fatal(err)
	}
	report := NewReport(results)

	if r := byPathOf(t, report, filepath.Join(dir, "vendor", "foo", "LICENSE")); !r.Binary {
		t.Errorf("vendor/foo/LICENSE = %+v, want it skipped as binary by the fixture", r)
	}
	if in := inheritedOf(t, report, filepath.Join(dir, "vendor", "foo", "x.go")); len(in) != 0 {
		t.Errorf("vendor/foo/x.go inherits %v, want nothing: the unreadable-idea binary LICENSE blocks the root MIT",
			inheritPaths(in))
	}

	// A licence-named file lc could not read blocks too.
	if os.Geteuid() != 0 {
		locked := scanFile(t, dir, "vendor/locked/LICENSE", []byte(mitLicenceText))
		scanFile(t, dir, "vendor/locked/x.go", []byte("x\n"))
		if err := os.Chmod(locked, 0o000); err != nil {
			t.Fatal(err)
		}
		results = nil
		scanner = newTestScanner(t, dir)
		if err := scanner.Scan(t.Context(), func(r FileResult) { results = append(results, r) }); err != nil {
			t.Fatal(err)
		}
		report = NewReport(results)
		if r := byPathOf(t, report, locked); r.Err == nil {
			t.Errorf("%s = %+v, want it unreadable by the fixture", locked, r)
		}
		if in := inheritedOf(t, report, filepath.Join(dir, "vendor", "locked", "x.go")); len(in) != 0 {
			t.Errorf("vendor/locked/x.go inherits %v, want nothing: the unreadable LICENSE blocks the root MIT",
				inheritPaths(in))
		}
	}
}

// byPathOf returns the result for path or fails the test.
func byPathOf(t *testing.T, report Report, path string) FileResult {
	t.Helper()
	for _, r := range report.Results {
		if r.Path == path {
			return r
		}
	}
	t.Fatalf("report has no result for %q", path)
	return FileResult{}
}
