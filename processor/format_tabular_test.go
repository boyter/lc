// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"bytes"
	"strings"
	"testing"
)

const wantTabularSample = `Path              Licence       Confidence  Note
COPYING           unidentified  -
a,b.txt           Apache-2.0    100%
cut.go            MIT           100%        cut short
gpl.txt           GPL-3.0       100.0%
multi.txt         MIT           96.7%
multi.txt         JSON          94.4%
quote"x.txt       Unknown       93.5%
spdx.go           MIT           100%
"weird\nname.go"  MIT           80.0%

10 files checked, 3 files with no licence found, 2 cut short
`

const wantTabularEmpty = `0 files checked, 0 files with no licence found
`

// TestTabularFormat checks the tabular format against the exact output the
// shared sample results must produce.
func TestTabularFormat(t *testing.T) {
	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(sampleResults())); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantTabularSample {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), wantTabularSample)
	}
}

// TestTabularFormatEmpty checks the tabular format for an empty report, the
// empty directory case.
func TestTabularFormatEmpty(t *testing.T) {
	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, emptyReport()); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantTabularEmpty {
		t.Errorf("tabular format for an empty report = %q, want %q", buf.String(), wantTabularEmpty)
	}
}

// TestTabularFormatWriteError checks a failing writer is reported.
func TestTabularFormatWriteError(t *testing.T) {
	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	err = f.Format(failWriter{}, NewReport(sampleResults()))
	if err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Errorf("tabular format error = %v, want the write failure", err)
	}
}

// TestTabularFormatQuietFiles checks a scan where nothing was found has
// no header and no rows, only the counts line, in the singular.
func TestTabularFormatQuietFiles(t *testing.T) {
	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport([]FileResult{{Path: "plain.txt"}})); err != nil {
		t.Fatal(err)
	}
	want := "1 file checked, 1 file with no licence found\n"
	if buf.String() != want {
		t.Errorf("tabular format = %q, want %q", buf.String(), want)
	}
}

// TestTabularNoteAlignment checks that a row without a note leaves the
// Note column aligned: every row terminates all four cells, so "cut
// short" starts in the same column as the "Note" header.
func TestTabularNoteAlignment(t *testing.T) {
	results := []FileResult{
		{Path: "a.txt", Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
		}}},
		{Path: "b.txt", Truncated: true, Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
		}}},
		{Path: "c.txt", Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
		}}},
	}
	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	want := "Path   Licence  Confidence  Note\n" +
		"a.txt  MIT      100%\n" +
		"b.txt  MIT      100%        cut short\n" +
		"c.txt  MIT      100%\n" +
		"\n" +
		"3 files checked, 0 files with no licence found, 1 cut short\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	lines := strings.Split(buf.String(), "\n")
	noteCol := strings.Index(lines[0], "Note")
	cutCol := strings.Index(lines[2], "cut short")
	if noteCol != cutCol {
		t.Errorf("%q starts at column %d, want the %d of %q", "cut short", cutCol, noteCol, "Note")
	}
}

// TestTabularFormatInherit checks the exact table with the Inherit
// option: an Inherited column between Confidence and Note, files that
// only inherit listed with "-" in the Licence and Confidence cells, and
// the counts line unchanged.
func TestTabularFormatInherit(t *testing.T) {
	results := []FileResult{
		inheritLicence("LICENSE", "MIT"),
		inheritLicence("LICENSE-APACHE", "Apache-2.0"),
		inheritPlain("a.go"),
		{Path: "spdx.go", Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
		}}},
	}
	f, err := NewFormatter("tabular", FormatOptions{Inherit: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	// Columns are padded to the widest cell plus two spaces, the
	// trailing padding of each line is stripped by writeAligned:
	// Path 15, Licence 12, Confidence 12, Inherited 44. The counts
	// line is unchanged: a.go counts as checked with no licence found.
	want := "Path            Licence     Confidence  Inherited                                   Note\n" +
		"LICENSE         MIT         96.7%       -\n" +
		"LICENSE-APACHE  Apache-2.0  96.7%       -\n" +
		"a.go            -           -           MIT (LICENSE), Apache-2.0 (LICENSE-APACHE)\n" +
		"spdx.go         MIT         100%        -\n" +
		"\n" +
		"4 files checked, 1 file with no licence found\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestTabularFormatInheritOff checks the table without the option is
// byte for byte the table it always was: no Inherited column and no
// rows for files that only inherit.
func TestTabularFormatInheritOff(t *testing.T) {
	results := []FileResult{
		inheritLicence("LICENSE", "MIT"),
		inheritPlain("a.go"),
	}
	with, err := NewFormatter("tabular", FormatOptions{Inherit: true})
	if err != nil {
		t.Fatal(err)
	}
	var withBuf bytes.Buffer
	if err := with.Format(&withBuf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(withBuf.String(), "Inherited") {
		t.Fatalf("table with the option has no Inherited column: %q", withBuf.String())
	}

	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	want := "Path     Licence  Confidence  Note\n" +
		"LICENSE  MIT      96.7%\n" +
		"\n" +
		"2 files checked, 1 file with no licence found\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestTabularFormatInheritUnidentified checks that with the Inherit
// option a licence file that could not be identified still prints
// "unidentified": only the files that just inherit print "-" as their
// licence.
func TestTabularFormatInheritUnidentified(t *testing.T) {
	results := []FileResult{
		inheritLicence("LICENSE", "MIT"),
		{Path: "COPYING", Detection: Detection{LicenceFile: true}},
		inheritPlain("a.go"),
	}
	f, err := NewFormatter("tabular", FormatOptions{Inherit: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "unidentified") {
		t.Errorf("unidentified licence file printed as %q, want \"unidentified\"", buf.String())
	}
}

// TestTabularFormatInheritAllMatches checks that every match of an
// inherited licence file is shown, each with its own "licence (path)"
// entry, not only the first.
func TestTabularFormatInheritAllMatches(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 96.7, Method: MatchTypeText},
			{LicenseIDs: []string{"JSON"}, Score: 94.4, Method: MatchTypeVector},
		}}},
		inheritPlain("a.go"),
	}
	f, err := NewFormatter("tabular", FormatOptions{Inherit: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "MIT (LICENSE), JSON (LICENSE)") {
		t.Errorf("inherited column =\n%q\nwant it to hold %q", buf.String(), "MIT (LICENSE), JSON (LICENSE)")
	}
}

// TestTabularFormatExpressions checks the exact table for SPDX
// expressions: one row per distinct expression text at 100% in place
// of the rows of the SPDX matches, "unknown licence" for an unknown id
// or exception, the known ids joined with ", " and "malformed" for a
// broken line, and the expression notes after "cut short". A file
// stating only an unknown id is listed and does not count as "no
// licence found".
func TestTabularFormatExpressions(t *testing.T) {
	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(spdxExpressionResults())); err != nil {
		t.Fatal(err)
	}
	want := "Path        Licence                        Confidence  Note\n" +
		"both.go     MIT OR Apache-2.0              100%\n" +
		"broken.go   MIT, Unlicense, GPL-2.0        100%        malformed\n" +
		"cut.go      Apache-2.0                     100%        cut short\n" +
		"dup.go      MIT                            100%\n" +
		"mixed.go    MIT OR FooBar-9                100%        unknown licence\n" +
		"unknown.go  FooBar-9                       100%        unknown licence\n" +
		"with.go     GPL-2.0 WITH FooException-1.0  100%        unknown licence\n" +
		"\n" +
		"8 files checked, 1 file with no licence found, 1 cut short\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestTabularFormatWithException checks the TO-FIX case in the table:
// a known exception stays in the Licence cell, "Apache-2.0 WITH
// LLVM-exception", with no note, as it always has.
func TestTabularFormatWithException(t *testing.T) {
	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	results := []FileResult{
		spdxLineResult("a.c", "// SPDX-License-Identifier: Apache-2.0 WITH LLVM-exception\n"),
		spdxLineResult("b.c", "// SPDX-License-Identifier: Apache-2.0\n"),
	}
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	want := "Path  Licence                         Confidence  Note\n" +
		"a.c   Apache-2.0 WITH LLVM-exception  100%\n" +
		"b.c   Apache-2.0                      100%\n" +
		"\n" +
		"2 files checked, 0 files with no licence found\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
}
