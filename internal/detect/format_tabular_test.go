// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"strings"
	"testing"
)

// narrowRuleLine is the ─ rule a narrow table writes above and below
// the header and at the end, and wideRuleLine the same for the 109-
// column --wide table.
const (
	narrowRuleLine = "───────────────────────────────────────────────────────────────────────────────"
	wideRuleLine   = "─────────────────────────────────────────────────────────────────────────────────────────────────────────────"
)

// wantTabularSample is the exact 79-column table the shared sample
// results must produce: rules, a header, the rows with the confidence
// right-aligned, and the counts line after the closing rule.
const wantTabularSample = narrowRuleLine + `
Path              Licence       Confidence  Note
` + narrowRuleLine + `
COPYING           unidentified           -
a,b.txt           Apache-2.0        100.0%
cut.go            MIT               100.0%  short
gpl.txt           GPL-3.0           100.0%
multi.txt         MIT                96.7%
multi.txt         JSON               94.4%
quote"x.txt       Unknown            93.5%
spdx.go           MIT               100.0%
"weird\nname.go"  MIT                80.0%
` + narrowRuleLine + `

10 files checked, 3 files with no licence found, 2 cut short
`

// wantTabularWideSample is the exact 109-column table the same results
// must produce with the Wide option: the fixed printf widths of the
// wide layout, rules included, the notes whole and the confidence
// right-aligned.
const wantTabularWideSample = wideRuleLine + `
Path                                 Licence                      Confidence Note
` + wideRuleLine + `
COPYING                              unidentified                          -
a,b.txt                              Apache-2.0                       100.0%
cut.go                               MIT                              100.0% cut short
gpl.txt                              GPL-3.0                          100.0%
multi.txt                            MIT                               96.7%
multi.txt                            JSON                              94.4%
quote"x.txt                          Unknown                           93.5%
spdx.go                              MIT                              100.0%
"weird\nname.go"                     MIT                               80.0%
` + wideRuleLine + `

10 files checked, 3 files with no licence found, 2 cut short
`

const wantTabularEmpty = `0 files checked, 0 files with no licence found
`

// TestTabularFormat checks the default (narrow) format against the
// exact 80-column output the shared sample results must produce.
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
	checkNarrowWidth(t, buf.String())
}

// checkNarrowWidth checks no line of a narrow table is wider than the
// 79 columns the format promises.
func checkNarrowWidth(t *testing.T, out string) {
	t.Helper()
	for i, line := range strings.Split(out, "\n") {
		if w := len([]rune(line)); w > narrowWidth {
			t.Errorf("line %d is %d columns wide, want at most %d: %q", i+1, w, narrowWidth, line)
		}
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
// no header, no rules and no rows, only the counts line, in the singular.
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

// TestTabularNarrowNoteOnRowLine checks the Note column holds the note
// cut to its short word, right after the confidence, and that no line
// of the table is wider than 79 columns.
func TestTabularNarrowNoteOnRowLine(t *testing.T) {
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
	want := narrowRuleLine + "\n" +
		"Path   Licence  Confidence  Note\n" +
		narrowRuleLine + "\n" +
		"a.txt  MIT          100.0%\n" +
		"b.txt  MIT          100.0%  short\n" +
		"c.txt  MIT          100.0%\n" +
		narrowRuleLine + "\n" +
		"\n" +
		"3 files checked, 0 files with no licence found, 1 cut short\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkNarrowWidth(t, buf.String())
}

// TestTabularFormatInherit checks the exact narrow table with the
// Inherit option: files that only inherit get one row per inherited
// id, the id in the Licence column with "-" as the confidence and
// "inh." as the note, and the counts line is unchanged.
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
	want := narrowRuleLine + "\n" +
		"Path            Licence     Confidence  Note\n" +
		narrowRuleLine + "\n" +
		"LICENSE         MIT              96.7%\n" +
		"LICENSE-APACHE  Apache-2.0       96.7%\n" +
		"a.go            MIT                  -  inh.\n" +
		"a.go            Apache-2.0           -  inh.\n" +
		"spdx.go         MIT             100.0%\n" +
		narrowRuleLine + "\n" +
		"\n" +
		"4 files checked, 1 file with no licence found\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkNarrowWidth(t, buf.String())
}

// TestTabularFormatInheritKeepsException checks an inherited row shows
// the exception like the stated match does, never the plain id alone.
func TestTabularFormatInheritKeepsException(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"GPL-2.0-only"}, Exceptions: []string{"Classpath-exception-2.0"},
				Score: 96.7, Method: MatchTypeText},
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
	if !strings.Contains(buf.String(), "GPL-2.0-only WITH Classpath-exception-2.0") {
		t.Errorf("tabular format has no inherited WITH expression:\n%s", buf.String())
	}
	// The plain id alone must not stand where the exception belongs.
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.HasPrefix(line, "a.go") && !strings.Contains(line, " WITH ") {
			t.Errorf("the inherited row dropped the exception: %q", line)
		}
	}
	checkNarrowWidth(t, buf.String())
}

// TestTabularFormatInheritOff checks the narrow table without the
// option lists no inherit-only file and carries no inherited text, and
// the wide table with the option gives the inherited ids rows of their
// own with the licence file path as the note.
func TestTabularFormatInheritOff(t *testing.T) {
	results := []FileResult{
		inheritLicence("LICENSE", "MIT"),
		inheritPlain("a.go"),
	}
	with, err := NewFormatter("tabular", FormatOptions{Inherit: true, Wide: true})
	if err != nil {
		t.Fatal(err)
	}
	var withBuf bytes.Buffer
	if err := with.Format(&withBuf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(withBuf.String(), "Inherited") {
		t.Fatalf("wide table with the option has an Inherited column: %q", withBuf.String())
	}
	if !strings.Contains(withBuf.String(), "a.go") || !strings.Contains(withBuf.String(), "MIT") {
		t.Fatalf("wide table with the option does not show the inherited licence: %q", withBuf.String())
	}

	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	// Without the option a.go, which only inherits, gets no row.
	want := narrowRuleLine + "\n" +
		"Path     Licence  Confidence\n" +
		narrowRuleLine + "\n" +
		"LICENSE  MIT           96.7%\n" +
		narrowRuleLine + "\n" +
		"\n" +
		"2 files checked, 1 file with no licence found\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkNarrowWidth(t, buf.String())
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
// inherited licence file is shown in the wide table, each as a row of
// its own with the licence file path as the note, not only the first,
// and that the narrow table gives the inherited ids rows of their own
// with "inh." as the note.
func TestTabularFormatInheritAllMatches(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 96.7, Method: MatchTypeText},
			{LicenseIDs: []string{"JSON"}, Score: 94.4, Method: MatchTypeVector},
		}}},
		inheritPlain("a.go"),
	}
	wide, err := NewFormatter("tabular", FormatOptions{Inherit: true, Wide: true})
	if err != nil {
		t.Fatal(err)
	}
	var wideBuf bytes.Buffer
	if err := wide.Format(&wideBuf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	// Both ids get a row of their own, each noting the path of the
	// licence file they were found in.
	for _, id := range []string{"MIT", "JSON"} {
		found := false
		for _, line := range strings.Split(wideBuf.String(), "\n") {
			if strings.HasPrefix(line, "a.go") && strings.Contains(line, id) && strings.HasSuffix(line, " LICENSE") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("wide table printed as %q, want a row for %s with the note LICENSE", wideBuf.String(), id)
		}
	}
	checkWideWidth(t, wideBuf.String())

	f, err := NewFormatter("tabular", FormatOptions{Inherit: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "inh.") {
		t.Errorf("narrow table printed as %q, want the short note %q", buf.String(), "inh.")
	}
}

// TestTabularFormatInheritWide checks the exact 109-column table with
// the Inherit option: files that only inherit get one row per
// inherited licence, the id in the Licence column with "-" as the
// confidence, and the path of the licence file in the Note column,
// shortened from the front with "~" when it is too long for the column.
func TestTabularFormatInheritWide(t *testing.T) {
	results := []FileResult{
		inheritLicence("vendor/very/deep/licenses/MIT-LICENSE", "MIT"),
		inheritPlain("vendor/very/deep/licenses/a.go"),
	}
	f, err := NewFormatter("tabular", FormatOptions{Inherit: true, Wide: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	want := wideRuleLine + "\n" +
		"Path                                 Licence                      Confidence Note\n" +
		wideRuleLine + "\n" +
		"~very/deep/licenses/MIT-LICENSE      MIT                               96.7%\n" +
		"vendor/very/deep/licenses/a.go       MIT                                   - ~very/deep/licenses/MIT-LICENSE\n" +
		wideRuleLine + "\n" +
		"\n" +
		"2 files checked, 1 file with no licence found\n"
	if buf.String() != want {
		t.Errorf("wide tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkWideWidth(t, buf.String())
}

// TestTabularFormatExpressions checks the exact narrow table for SPDX
// expressions: one row per distinct expression text at 100.0% in place
// of the rows of the SPDX matches, "unknown" for an unknown id or
// exception, the known ids joined with ", " and "malformed" for a
// broken line, all as the short words of the Note column. A file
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
	want := narrowRuleLine + "\n" +
		"Path        Licence                        Confidence  Note\n" +
		narrowRuleLine + "\n" +
		"both.go     MIT OR Apache-2.0                  100.0%\n" +
		"broken.go   MIT, Unlicense, GPL-2.0            100.0%  malformed\n" +
		"cut.go      Apache-2.0                         100.0%  short\n" +
		"dup.go      MIT                                100.0%\n" +
		"mixed.go    MIT OR FooBar-9                    100.0%  unknown\n" +
		"unknown.go  FooBar-9                           100.0%  unknown\n" +
		"with.go     GPL-2.0 WITH FooException-1.0      100.0%  unknown\n" +
		narrowRuleLine + "\n" +
		"\n" +
		"8 files checked, 1 file with no licence found, 1 cut short\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkNarrowWidth(t, buf.String())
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
	want := narrowRuleLine + "\n" +
		"Path  Licence                         Confidence\n" +
		narrowRuleLine + "\n" +
		"a.c  Apache-2.0 WITH LLVM-exception      100.0%\n" +
		"b.c  Apache-2.0                          100.0%\n" +
		narrowRuleLine + "\n" +
		"\n" +
		"2 files checked, 0 files with no licence found\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkNarrowWidth(t, buf.String())
}

// TestTabularFormatWide checks the Wide option prints the fixed 109-
// column table: the rules, header and rows of the wide layout, the
// sample results with the notes whole, and no line wider than 109
// columns.
func TestTabularFormatWide(t *testing.T) {
	f, err := NewFormatter("tabular", FormatOptions{Wide: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(sampleResults())); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantTabularWideSample {
		t.Errorf("wide tabular format =\n%q\nwant\n%q", buf.String(), wantTabularWideSample)
	}
	checkWideWidth(t, buf.String())
}

// checkWideWidth checks no line of a wide table is wider than the 109
// columns the format promises.
func checkWideWidth(t *testing.T, out string) {
	t.Helper()
	for i, line := range strings.Split(out, "\n") {
		if w := len([]rune(line)); w > wideWidth {
			t.Errorf("line %d is %d columns wide, want at most %d: %q", i+1, w, wideWidth, line)
		}
	}
}

// TestTabularFormatNarrowLongPath checks a path too long for its
// column is shortened from the front with "~", keeping the file name
// and the last whole path component it can, and the table stays within
// 79 columns.
func TestTabularFormatNarrowLongPath(t *testing.T) {
	long := "a/very/long/path/full/of/directories/and/files/some-source-file-with-a-long-name.go"
	results := []FileResult{
		{Path: long, Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
		}}},
		{Path: "b.go", Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"Apache-2.0"}, Score: 100, Method: MatchTypeSpdx},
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
	want := narrowRuleLine + "\n" +
		"Path                                                     Licence     Confidence\n" +
		narrowRuleLine + "\n" +
		"~and/files/some-source-file-with-a-long-name.go          MIT             100.0%\n" +
		"b.go                                                     Apache-2.0      100.0%\n" +
		narrowRuleLine + "\n" +
		"\n" +
		"2 files checked, 0 files with no licence found\n"
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkNarrowWidth(t, buf.String())
}

// TestTabularFormatNarrowShortNote checks a note beside a long licence
// id and a long path is shown as its short word: the Note column is
// sized to it, the licence id is never cut, and the table still ends
// within 79 columns.
func TestTabularFormatNarrowShortNote(t *testing.T) {
	longID := "GPL-2.0-with-Classpath-exception-linking"
	long := "a/very/long/path/full/of/directories/and/files/some-source-file.go"
	results := []FileResult{
		{Path: long, Truncated: true, Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{longID}, Score: 96.7, Method: MatchTypeText},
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
	checkNarrowWidth(t, buf.String())
	if !strings.Contains(buf.String(), longID) {
		t.Errorf("licence id cut from %q, want it whole", buf.String())
	}
	if !strings.Contains(buf.String(), "short") {
		t.Errorf("note of %q is not the short word: %q", buf.String(), "short")
	}
	for _, line := range strings.Split(buf.String(), "\n") {
		if !strings.Contains(line, longID) {
			continue
		}
		if strings.Contains(line, "cut short") {
			t.Errorf("row %q prints the whole note, want the short word in the narrow table", line)
		}
	}
}

// TestJoinUnique checks the notes of a row are joined in order with
// ", " and repeats dropped, so a file with several malformed lines says
// "malformed" once and the joined note stays inside the columns.
func TestJoinUnique(t *testing.T) {
	got := joinUnique([]string{"cut short", "malformed", "cut short", "", "unknown"})
	if got != "cut short, malformed, unknown" {
		t.Errorf("joinUnique = %q, want %q", got, "cut short, malformed, unknown")
	}
	if got := joinUnique([]string{"malformed", "malformed"}); got != "malformed" {
		t.Errorf("joinUnique = %q, want %q", got, "malformed")
	}
	if got := joinUnique(nil); got != "" {
		t.Errorf("joinUnique(nil) = %q, want empty", got)
	}
}

// TestShortNote checks the whole notes are cut to the words of the
// narrow Note column and the ones already short are kept.
func TestShortNote(t *testing.T) {
	cases := map[string]string{
		"notice":           "notice",
		"named":            "named",
		"malformed":        "malformed",
		"notice in README": "README",
		"named in README":  "README",
		"unknown licence":  "unknown",
		"cut short":        "short",
	}
	for whole, short := range cases {
		if got := shortNote(whole); got != short {
			t.Errorf("shortNote(%q) = %q, want %q", whole, got, short)
		}
	}
}

// TestTabularFormatCI checks the CI option draws the rules of both
// widths with ASCII "-" and writes no other non-ASCII rule character,
// and that the tables keep their widths.
func TestTabularFormatCI(t *testing.T) {
	results := []FileResult{
		{Path: "a.txt", Truncated: true, Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
		}}},
	}
	f, err := NewFormatter("tabular", FormatOptions{CI: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	checkNarrowWidth(t, buf.String())
	if strings.Contains(buf.String(), "─") {
		t.Errorf("CI narrow table holds the Unicode rule: %q", buf.String())
	}
	if !strings.Contains(buf.String(), strings.Repeat("-", narrowWidth)+"\n") {
		t.Errorf("CI narrow table has no %d-column ASCII rule: %q", narrowWidth, buf.String())
	}

	wide, err := NewFormatter("tabular", FormatOptions{CI: true, Wide: true})
	if err != nil {
		t.Fatal(err)
	}
	var wideBuf bytes.Buffer
	if err := wide.Format(&wideBuf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	checkWideWidth(t, wideBuf.String())
	if strings.Contains(wideBuf.String(), "─") {
		t.Errorf("CI wide table holds the Unicode rule: %q", wideBuf.String())
	}
	if !strings.Contains(wideBuf.String(), strings.Repeat("-", wideWidth)+"\n") {
		t.Errorf("CI wide table has no %d-column ASCII rule: %q", wideWidth, wideBuf.String())
	}
}

// TestShortenPath checks a path is only touched when it is wider than
// the column, keeps its end, gains a "~" and, where the kept end holds
// one, is cut after a "/" so a whole path component survives.
func TestShortenPath(t *testing.T) {
	if got := shortenPath("a.go", 10); got != "a.go" {
		t.Errorf("shortenPath(\"a.go\", 10) = %q, want it unchanged", got)
	}
	long := "some/directory/with-a-fairly-long-name/source-file.go"
	got := shortenPath(long, 20)
	if len([]rune(got)) > 20 {
		t.Errorf("shortenPath returned %d columns, want at most 20: %q", len([]rune(got)), got)
	}
	if !strings.HasPrefix(got, "~") || !strings.HasSuffix(got, "source-file.go") {
		t.Errorf("shortenPath(%q, 20) = %q, want a \"~\" front and the file name kept", long, got)
	}
	if strings.Contains(got[1:], "/") && strings.HasPrefix(got[1:], "/") {
		t.Errorf("shortenPath(%q, 20) = %q, want the cut after a \"/\"", long, got)
	}
	if got := shortenPath("abcdef", 1); got != "~" {
		t.Errorf("shortenPath(\"abcdef\", 1) = %q, want \"~\"", got)
	}
}
