// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
)

// narrowRuleLine is the ─ rule a narrow table writes above and below
// the header and at the end, and wideRuleLine the same for the 109-
// column --wide table.
const (
	narrowRuleLine = "───────────────────────────────────────────────────────────────────────────────"
	wideRuleLine   = "─────────────────────────────────────────────────────────────────────────────────────────────────────────────"
)

// wantTabularSample is the exact 79-column table the shared sample
// results must produce: rules, a header with no Note column, the rows
// with the confidence right-aligned as the rightmost column so every
// line ends at column 79, and the counts line after the closing rule.
const wantTabularSample = narrowRuleLine + `
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
COPYING                                          unidentified                  
a,b.txt                                          Apache-2.0              100.0%
cut.go                                           MIT                     100.0%
cutlong.txt                                                                    
gpl.txt                                          GPL-3.0                 100.0%
multi.txt                                        MIT                      96.7%
multi.txt                                        JSON                     94.4%
plain.txt                                                                      
quote"x.txt                                      Unknown                  93.5%
spdx.go                                          MIT                     100.0%
"weird\nname.go"                                 MIT                      80.0%
───────────────────────────────────────────────────────────────────────────────
10 files checked: 7 with a licence, 2 with none, 1 licence file not identified
2 cut short, 1 skipped (binary), 1 unreadable, 1 not regular file
` + narrowRuleLine + `
`

// wantTabularWideSample is the exact 109-column table the same results
// must produce with the Wide option: the fixed printf widths of the
// wide layout, rules included, the Note column before the confidence,
// the notes whole and every line ending at column 109.
const wantTabularWideSample = wideRuleLine + `
Path                                 Licence                      Note                             Confidence
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
COPYING                              unidentified                                                            
a,b.txt                              Apache-2.0                                                        100.0%
cut.go                               MIT                          cut short                            100.0%
cutlong.txt                                                       cut short                                  
gpl.txt                              GPL-3.0                                                           100.0%
multi.txt                            MIT                                                                96.7%
multi.txt                            JSON                                                               94.4%
plain.txt                                                                                                    
quote"x.txt                          Unknown                                                            93.5%
spdx.go                              MIT                                                               100.0%
"weird\nname.go"                     MIT                                                                80.0%
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
10 files checked: 7 with a licence, 2 with none, 1 licence file not identified, 2 cut short
1 skipped (binary), 1 unreadable, 1 not regular file
` + wideRuleLine + `
`

// wantTabularEmpty is the table of the empty directory case: with no
// rows there is no header, only the rule, the counts line and the
// rule.
const wantTabularEmpty = narrowRuleLine + `
0 files checked: 0 with a licence, 0 with none
` + narrowRuleLine + `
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
	checkExactNarrowWidth(t, buf.String())
}

// checkNarrowWidth checks no line of a narrow table is wider than the
// 79 columns the format promises.
func checkNarrowWidth(t *testing.T, out string) {
	t.Helper()
	for i, line := range strings.Split(out, "\n") {
		if w := tableLineWidth(line); w > narrowWidth {
			t.Errorf("line %d is %d columns wide, want at most %d: %q", i+1, w, narrowWidth, line)
		}
	}
}

// checkExactNarrowWidth checks every table line of a narrow table,
// rules, header and rows, is exactly the 79 columns the format
// promises; the counts lines inside the closing and the final rule are
// checked by checkExactTableWidth to fit within 79 columns.
func checkExactNarrowWidth(t *testing.T, out string) {
	t.Helper()
	checkExactTableWidth(t, out, narrowWidth)
}

// checkExactWideWidth is checkExactNarrowWidth for the --wide table at
// 109 columns.
func checkExactWideWidth(t *testing.T, out string) {
	t.Helper()
	checkExactTableWidth(t, out, wideWidth)
}

// checkExactTableWidth checks the table is framed exactly: every line
// up to the closing rule, rules, header and rows alike, is exactly
// width columns wide, the closing rule is the second-to-last line made
// only of rule characters, "─" or "-", the counts lines between the
// closing rule and the final rule are at most width columns wide, and
// the final rule is exactly width.
func checkExactTableWidth(t *testing.T, out string, width int) {
	t.Helper()
	lines := strings.Split(out, "\n")
	var rules []int
	for i, line := range lines {
		if line != "" && strings.Trim(line, "─-") == "" {
			if w := tableLineWidth(line); w != width {
				t.Errorf("line %d rule is %d columns wide, want exactly %d: %q", i+1, w, width, line)
			}
			rules = append(rules, i)
		}
	}
	if len(rules) < 2 {
		t.Fatalf("output has %d rules, want at least the closing rule and the final rule:\n%s", len(rules), out)
	}
	closing, final := rules[len(rules)-2], rules[len(rules)-1]
	for i, line := range lines[:closing] {
		if line == "" || strings.Trim(line, "─-") == "" {
			continue
		}
		if w := tableLineWidth(line); w != width {
			t.Errorf("line %d is %d columns wide, want exactly %d: %q", i+1, w, width, line)
		}
	}
	for i := closing + 1; i < final; i++ {
		line := lines[i]
		if line == "" {
			t.Errorf("line %d is blank, want a counts line between the rules: %q", i+1, out)
		}
		if w := tableLineWidth(line); w > width {
			t.Errorf("counts line %d is %d columns wide, want at most %d: %q", i+1, w, width, line)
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

// TestTabularFormatQuietFiles checks a scan where nothing was found
// still lists the file it checked: its path with the Licence and
// Confidence cells left blank, not "-" or NOASSERTION, and every line
// exactly the table width. The counts line is unchanged, in the
// singular.
func TestTabularFormatQuietFiles(t *testing.T) {
	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport([]FileResult{{Path: "plain.txt"}})); err != nil {
		t.Fatal(err)
	}
	want := narrowRuleLine + `
Path                                             Licence             Confidence
` + narrowRuleLine + `
plain.txt                                                                      ` + `
` + narrowRuleLine + `
1 file checked: 0 with a licence, 1 with none
` + narrowRuleLine + `
`
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkExactNarrowWidth(t, buf.String())
}

// TestTabularNarrowHasNoNoteColumn checks the default table never
// shows a note, however the rows were found: b.txt is cut short and
// its note stays out of the table, and every table line, rule, header
// and row, is exactly the 79 columns.
func TestTabularNarrowHasNoNoteColumn(t *testing.T) {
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
	want := narrowRuleLine + `
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
a.txt                                            MIT                     100.0%
b.txt                                            MIT                     100.0%
c.txt                                            MIT                     100.0%
───────────────────────────────────────────────────────────────────────────────
3 files checked: 3 with a licence, 0 with none, 1 cut short
` + narrowRuleLine + `
`
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkNarrowWidth(t, buf.String())
	checkExactNarrowWidth(t, buf.String())
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.Contains(line, "files checked") {
			continue
		}
		if strings.Contains(line, "short") || strings.Contains(line, "Note") {
			t.Errorf("narrow table line %q shows a note, want no Note column", line)
		}
	}
}

// TestTabularFormatInherit checks the exact narrow table with the
// Inherit option: files that only inherit get one row per inherited
// id, the id in the Licence column with the confidence blank, no
// Note column, and the counts line is unchanged.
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
	want := narrowRuleLine + `
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
LICENSE                                          MIT                      96.7%
LICENSE-APACHE                                   Apache-2.0               96.7%
a.go                                             MIT                           
a.go                                             Apache-2.0                    
spdx.go                                          MIT                     100.0%
───────────────────────────────────────────────────────────────────────────────
4 files checked: 3 with a licence, 0 with none, 1 inherited
` + narrowRuleLine + `
`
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
	// The narrow Licence column is 18 wide, so the WITH expression is
	// cut at the end with "~"; the cut keeps the start of the
	// expression, "GPL-2.0-only WITH", so the exception is still
	// visibly there and never dropped for the plain id alone.
	if !strings.Contains(buf.String(), "GPL-2.0-only WITH~") {
		t.Errorf("tabular format has no inherited WITH expression cut to its column:\n%s", buf.String())
	}
	// The plain id alone must not stand where the exception belongs.
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.HasPrefix(line, "a.go") && !strings.Contains(line, " WITH") {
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
	// Without the option a.go, which only inherits, is listed with a blank
	// Licence and Confidence cell: it was checked and nothing was found in it.
	want := narrowRuleLine + `
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
LICENSE                                          MIT                      96.7%
a.go                                                                           
───────────────────────────────────────────────────────────────────────────────
2 files checked: 1 with a licence, 1 with none
` + narrowRuleLine + `
`
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkNarrowWidth(t, buf.String())
}

// TestTabularFormatInheritUnidentified checks that with the Inherit
// option a licence file that could not be identified still prints
// "unidentified": only the files that just inherit get their licence
// cell left for the inherited ids.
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
// and that the narrow table gives the inherited ids rows of their own,
// the id in the Licence column with the confidence blank and no
// Note column.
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
			if strings.HasPrefix(line, "a.go") && strings.Contains(line, id) && strings.Contains(line, " LICENSE") {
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
	want := narrowRuleLine + `
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
LICENSE                                          MIT                      96.7%
LICENSE                                          JSON                     94.4%
a.go                                             MIT                           
a.go                                             JSON                          
───────────────────────────────────────────────────────────────────────────────
2 files checked: 1 with a licence, 0 with none, 1 inherited
` + narrowRuleLine + `
`
	if buf.String() != want {
		t.Errorf("narrow tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestTabularFormatInheritWide checks the exact 109-column table with
// the Inherit option: files that only inherit get one row per
// inherited licence, the id in the Licence column with the confidence
// blank in the rightmost column, and the path of the licence file
// in the Note column before it, shortened from the front with "~" when
// it is too long for the column.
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
	want := wideRuleLine + `
Path                                 Licence                      Note                             Confidence
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
~very/deep/licenses/MIT-LICENSE      MIT                                                                96.7%
vendor/very/deep/licenses/a.go       MIT                          ~very/deep/licenses/MIT-LICENSE            
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
2 files checked: 1 with a licence, 0 with none, 1 inherited
` + wideRuleLine + `
`
	if buf.String() != want {
		t.Errorf("wide tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkWideWidth(t, buf.String())
}

// TestTabularFormatExpressions checks the exact narrow table for SPDX
// expressions: one row per distinct expression text at 100.0% in place
// of the rows of the SPDX matches, the known ids joined with ", " for
// a broken line, and no Note column, so the "unknown" and "malformed"
// notes stay out of the default table. A file stating only an unknown
// id is listed and does not count as "no licence found".
func TestTabularFormatExpressions(t *testing.T) {
	f, err := NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(spdxExpressionResults())); err != nil {
		t.Fatal(err)
	}
	want := narrowRuleLine + `
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
both.go                                          MIT OR Apache-2.0       100.0%
broken.go                                        MIT, Unlicense, G~      100.0%
cut.go                                           Apache-2.0              100.0%
dup.go                                           MIT                     100.0%
mixed.go                                         MIT OR FooBar-9         100.0%
plain.txt                                                                      
unknown.go                                       FooBar-9                100.0%
with.go                                          GPL-2.0 WITH FooE~      100.0%
───────────────────────────────────────────────────────────────────────────────
8 files checked: 7 with a licence, 1 with none, 1 cut short
` + narrowRuleLine + `
`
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
	want := narrowRuleLine + `
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
a.c                                              Apache-2.0 WITH L~      100.0%
b.c                                              Apache-2.0              100.0%
───────────────────────────────────────────────────────────────────────────────
2 files checked: 2 with a licence, 0 with none
` + narrowRuleLine + `
`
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
	checkExactWideWidth(t, buf.String())
}

// checkWideWidth checks no line of a wide table is wider than the 109
// columns the format promises.
func checkWideWidth(t *testing.T, out string) {
	t.Helper()
	for i, line := range strings.Split(out, "\n") {
		if w := tableLineWidth(line); w > wideWidth {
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
	want := narrowRuleLine + `
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
~files/some-source-file-with-a-long-name.go      MIT                     100.0%
b.go                                             Apache-2.0              100.0%
───────────────────────────────────────────────────────────────────────────────
2 files checked: 2 with a licence, 0 with none
` + narrowRuleLine + `
`
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkNarrowWidth(t, buf.String())
}

// TestTabularFormatNarrowLongLicenceID checks a licence id longer
// than the fixed 18-column Licence cell is cut at the end with "~" as
// its last character, the informative start kept, and that ids up to
// 18 characters - GPL-2.0-or-later at 16, BSD-3-Clause-Clear at 18 -
// print whole; the Licence column never moves and every table line is
// still exactly 79 columns.
func TestTabularFormatNarrowLongLicenceID(t *testing.T) {
	results := []FileResult{
		{Path: "long.go", Truncated: true, Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"GPL-2.0-with-Classpath-exception-linking"}, Score: 96.7, Method: MatchTypeText},
		}}},
		{Path: "exact.go", Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"BSD-3-Clause-Clear"}, Score: 95.0, Method: MatchTypeText},
		}}},
		{Path: "later.go", Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"GPL-2.0-or-later"}, Score: 94.0, Method: MatchTypeText},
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
	want := narrowRuleLine + `
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
exact.go                                         BSD-3-Clause-Clear       95.0%
later.go                                         GPL-2.0-or-later         94.0%
long.go                                          GPL-2.0-with-Clas~       96.7%
───────────────────────────────────────────────────────────────────────────────
3 files checked: 3 with a licence, 0 with none, 1 cut short
` + narrowRuleLine + `
`
	if buf.String() != want {
		t.Errorf("tabular format =\n%q\nwant\n%q", buf.String(), want)
	}
	checkNarrowWidth(t, buf.String())
	checkExactNarrowWidth(t, buf.String())
	// The cut id keeps its start and gains the "~" as its last
	// character; the 18-column id stands whole.
	if !strings.Contains(buf.String(), "GPL-2.0-with-Clas~") {
		t.Errorf("cut licence id not cut at the end with \"~\":\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "BSD-3-Clause-Clear") {
		t.Errorf("the 18-column licence id was cut:\n%s", buf.String())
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
	asciiRule := strings.Repeat("-", narrowWidth)
	want := asciiRule + `
Path                                             Licence             Confidence
` + asciiRule + `
a.txt                                            MIT                     100.0%
` + asciiRule + `
1 file checked: 1 with a licence, 0 with none, 1 cut short
` + asciiRule + `
`
	if buf.String() != want {
		t.Errorf("CI narrow table =\n%q\nwant\n%q", buf.String(), want)
	}
	checkExactNarrowWidth(t, buf.String())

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

// TestSummaryLineClauses checks the counts line of the table: "N files
// checked: A with a licence, B with none", then each optional clause
// only when its count is not zero, in order, singular and plural. A
// malformed SPDX line with no licence id counts as "with none"; an
// unknown SPDX id counts as "with a licence". The inherit clause shows
// only when inheritance is shown and takes the inherit-only files out
// of "with none".
func TestSummaryLineClauses(t *testing.T) {
	cases := []struct {
		name    string
		results []FileResult
		inherit bool
		want    string
	}{
		{"empty", nil, false, "0 files checked: 0 with a licence, 0 with none"},
		{"one file with none, singular", []FileResult{{}}, false,
			"1 file checked: 0 with a licence, 1 with none"},
		{"malformed SPDX line with no licence is none",
			[]FileResult{{Detection: Detection{Expressions: []Expression{{Text: "mit unlicense", Malformed: true}}}}}, false,
			"1 file checked: 0 with a licence, 1 with none"},
		{"unknown SPDX id is a licence",
			[]FileResult{{Detection: Detection{Expressions: []Expression{
				{Text: "FooBar-9", Licenses: []ExpressionID{{ID: "FooBar-9"}}, Malformed: true},
			}}}}, false,
			"1 file checked: 1 with a licence, 0 with none"},
		{"one licence file not identified, singular",
			[]FileResult{{Detection: Detection{LicenceFile: true}}}, false,
			"1 file checked: 0 with a licence, 0 with none, 1 licence file not identified"},
		{"licence files not identified, plural",
			[]FileResult{{Detection: Detection{LicenceFile: true}}, {Detection: Detection{LicenceFile: true}}}, false,
			"2 files checked: 0 with a licence, 0 with none, 2 licence files not identified"},
		{"one cut short",
			[]FileResult{{Truncated: true, Detection: Detection{Matches: []Match{
				{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
			}}}}, false,
			"1 file checked: 1 with a licence, 0 with none, 1 cut short"},
		{"one skipped (binary)", []FileResult{{Binary: true}}, false,
			"0 files checked: 0 with a licence, 0 with none, 1 skipped (binary)"},
		{"one unreadable", []FileResult{{Err: errors.New("permission denied")}}, false,
			"0 files checked: 0 with a licence, 0 with none, 1 unreadable"},
		{"one not regular file, singular", []FileResult{{NotRegular: true}}, false,
			"0 files checked: 0 with a licence, 0 with none, 1 not regular file"},
		{"not regular files, plural", []FileResult{{NotRegular: true}, {NotRegular: true}}, false,
			"0 files checked: 0 with a licence, 0 with none, 2 not regular files"},
		{"all together", sampleResults(), false,
			"10 files checked: 7 with a licence, 2 with none, 1 licence file not identified, 2 cut short, 1 skipped (binary), 1 unreadable, 1 not regular file"},
	}
	for _, tc := range cases {
		if got := summaryLine(tc.results, tc.inherit); got != tc.want {
			t.Errorf("%s: summaryLine = %q, want %q", tc.name, got, tc.want)
		}
	}

	// The inherit clause, over results whose inheritance NewReport has
	// worked out: with the option the two plain files count once each as
	// inheriting one, without it they count with none.
	inherited := NewReport([]FileResult{
		inheritLicence("LICENSE", "MIT"),
		inheritPlain("a.go"),
		inheritPlain("b.go"),
	})
	if got, want := summaryLine(inherited.Results, true), "3 files checked: 1 with a licence, 0 with none, 2 inherited"; got != want {
		t.Errorf("inherit clause = %q, want %q", got, want)
	}
	if got, want := summaryLine(inherited.Results, false), "3 files checked: 1 with a licence, 2 with none"; got != want {
		t.Errorf("inherit option off = %q, want %q", got, want)
	}
	one := NewReport([]FileResult{inheritLicence("LICENSE", "MIT"), inheritPlain("a.go")})
	if got, want := summaryLine(one.Results, true), "2 files checked: 1 with a licence, 0 with none, 1 inherited"; got != want {
		t.Errorf("singular inherit clause = %q, want %q", got, want)
	}
}

// TestSummaryLineSumRule checks the sum rule of the counts line over
// the sample result sets, with and without the inherit option: the
// files with a licence, with none, the licence files not identified and
// the files that only inherit add up to the files checked.
func TestSummaryLineSumRule(t *testing.T) {
	re := regexp.MustCompile(`(\d+) files? checked: (\d+) with a licence, (\d+) with none(?:, (\d+) licence files? not identified)?(?:, (\d+) inherited)?`)
	sets := [][]FileResult{
		sampleResults(),
		spdxExpressionResults(),
		{},
		{{}},
		{{Path: "LICENSE", Detection: Detection{LicenceFile: true}}, inheritPlain("a.go"), inheritPlain("b.go"), {Binary: true}, {Err: errors.New("no")}, {NotRegular: true}},
	}
	for _, results := range sets {
		report := NewReport(results)
		for _, inherit := range []bool{false, true} {
			line := summaryLine(report.Results, inherit)
			m := re.FindStringSubmatch(line)
			if m == nil {
				t.Fatalf("summaryLine(%v) = %q, which the sum rule cannot read", inherit, line)
			}
			num := func(s string) int {
				if s == "" {
					return 0
				}
				n, err := strconv.Atoi(s)
				if err != nil {
					t.Fatalf("bad count %q in %q", s, line)
				}
				return n
			}
			n, a, b, c, d := num(m[1]), num(m[2]), num(m[3]), num(m[4]), num(m[5])
			if a+b+c+d != n {
				t.Errorf("inherit=%v: %q: %d with a licence + %d with none + %d not identified + %d inherit != %d checked",
					inherit, line, a, b, c, d, n)
			}
		}
	}
}

// TestWrapSummary checks the counts line is wrapped at ", " boundaries
// for the table width: no line wider than the width, the lines joined
// back with ", " are the line itself, and a line that fits stands on
// one line. The 111-column line of the sample results wraps into two
// lines at both 79 and 109 columns.
func TestWrapSummary(t *testing.T) {
	long := summaryLine(sampleResults(), false)
	if w := len([]rune(long)); w <= wideWidth {
		t.Fatalf("the sample counts line is %d columns wide, want more than %d: %q", w, wideWidth, long)
	}
	for _, width := range []int{narrowWidth, wideWidth} {
		lines := wrapSummary(long, width)
		if len(lines) != 2 {
			t.Errorf("wrapSummary at %d gave %d lines, want 2: %q", width, len(lines), lines)
		}
		for i, line := range lines {
			if w := len([]rune(line)); w > width {
				t.Errorf("wrapSummary line %d at %d is %d columns wide, want at most %d: %q", i+1, width, w, width, line)
			}
		}
		if got := strings.Join(lines, ", "); got != long {
			t.Errorf("wrapSummary at %d lost text:\ngot  %q\nwant %q", width, got, long)
		}
	}
	// The narrow table breaks after "not identified"; the wide one
	// keeps "2 cut short" and breaks before "1 skipped (binary)".
	narrow := wrapSummary(long, narrowWidth)
	if want := "10 files checked: 7 with a licence, 2 with none, 1 licence file not identified"; narrow[0] != want {
		t.Errorf("narrow first line = %q, want %q", narrow[0], want)
	}
	wide := wrapSummary(long, wideWidth)
	if !strings.HasSuffix(wide[0], ", 2 cut short") || !strings.HasPrefix(wide[1], "1 skipped (binary)") {
		t.Errorf("wide wrap = %q, want the break before \"1 skipped (binary)\"", wide)
	}
	single := wrapSummary("2 files checked: 2 with a licence, 0 with none", narrowWidth)
	if len(single) != 1 || single[0] != "2 files checked: 2 with a licence, 0 with none" {
		t.Errorf("a line that fits was wrapped: %q", single)
	}
}

// TestTruncateEnd checks a cell is only touched when it is wider than
// the column: it is then cut at the end, keeping its first w-1 runes
// and gaining "~" as its last character, so the start of a licence id
// stays visible and the cell fits its column exactly.
func TestTruncateEnd(t *testing.T) {
	if got := truncateEnd("MIT", 18); got != "MIT" {
		t.Errorf("truncateEnd(\"MIT\", 18) = %q, want it unchanged", got)
	}
	exact := "BSD-3-Clause-Clear"
	if len(exact) != 18 {
		t.Fatalf("test id %q is %d runes, want 18", exact, len(exact))
	}
	if got := truncateEnd(exact, 18); got != exact {
		t.Errorf("truncateEnd(%q, 18) = %q, want it unchanged", exact, got)
	}
	long := "GPL-2.0-only WITH Classpath-exception-2.0"
	got := truncateEnd(long, 18)
	if len([]rune(got)) != 18 {
		t.Errorf("truncateEnd returned %d columns, want 18: %q", len([]rune(got)), got)
	}
	if !strings.HasSuffix(got, "~") || !strings.HasPrefix(got, "GPL-2.0-only WIT") {
		t.Errorf("truncateEnd(%q, 18) = %q, want the start kept and \"~\" at the end", long, got)
	}
	if got := truncateEnd("abcdef", 1); got != "~" {
		t.Errorf("truncateEnd(\"abcdef\", 1) = %q, want \"~\"", got)
	}
	if got := truncateEnd("abcdef", 0); got != "" {
		t.Errorf("truncateEnd(\"abcdef\", 0) = %q, want empty", got)
	}
	// A cut that would fall just past a space trims the kept part,
	// so the "~" never sits behind a trailing space.
	if got := truncateEnd("GPL-3.0-or-later is fine", 18); got != "GPL-3.0-or-later~" {
		t.Errorf("truncateEnd(\"GPL-3.0-or-later is fine\", 18) = %q, want \"GPL-3.0-or-later~\"", got)
	}
	if got := truncateEnd("MIT OR Apache-2.0 with", 19); got != "MIT OR Apache-2.0~" {
		t.Errorf("truncateEnd(\"MIT OR Apache-2.0 with\", 19) = %q, want \"MIT OR Apache-2.0~\"", got)
	}
	if got := truncateEnd("a  b", 3); got != "a~" {
		t.Errorf("truncateEnd(\"a  b\", 3) = %q, want \"a~\"", got)
	}
}

// TestTabularFormatWideCutNote checks the notes of the --wide table
// per row and every column at its fixed width, whatever the rows hold,
// so every line is still exactly 109 columns. One truncated file with
// two SPDX lines: "cut short" is the file's note, shared by every row
// of it, "malformed" belongs to the broken line alone and "unknown
// licence" to the FooBar-9 line alone. No row earns a note wider than
// the 32-column Note cell any more: the row notes that used to pile up
// into "cut short, malformed, unknown licence" were the leak of
// TestTabularNotesArePerRow, and the cut of a too-wide note is the
// truncateEnd test above.
func TestTabularFormatWideCutNote(t *testing.T) {
	r := spdxLineResult("a.c", "// SPDX-License-Identifier: mit unlicense gpl-2.0\n// SPDX-License-Identifier: FooBar-9\n")
	r.Truncated = true
	f, err := NewFormatter("tabular", FormatOptions{Wide: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport([]FileResult{r})); err != nil {
		t.Fatal(err)
	}
	checkWideWidth(t, buf.String())
	checkExactWideWidth(t, buf.String())
	if !strings.Contains(buf.String(), "cut short, malformed") {
		t.Errorf("malformed row missing its note:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "cut short, unknown licence") {
		t.Errorf("unknown row missing its note:\n%s", buf.String())
	}
	if strings.Contains(buf.String(), "cut short, malformed, unknown") {
		t.Errorf("the notes leaked across the rows of the file:\n%s", buf.String())
	}
}

// TestTabularRuleFallsBackToASCIIForWideRune checks the rule of the
// table stays one display column per character: with a CJK locale, or
// RUNEWIDTH_EASTASIAN=1, runewidth measures the "─" rule as two
// columns and a rule of 79 or 109 of them is twice as wide as the
// rows. The rule then falls back to ASCII "-", as with the CI option.
func TestTabularRuleFallsBackToASCIIForWideRune(t *testing.T) {
	saved := runewidth.DefaultCondition.EastAsianWidth
	runewidth.DefaultCondition.EastAsianWidth = true
	t.Cleanup(func() { runewidth.DefaultCondition.EastAsianWidth = saved })
	if w := runewidth.RuneWidth('─'); w == 1 {
		t.Fatalf("the test premise failed: runewidth measures \"─\" as %d columns with EastAsianWidth set", w)
	}

	for _, width := range []int{narrowWidth, wideWidth} {
		f, err := NewFormatter("tabular", FormatOptions{Wide: width == wideWidth})
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, NewReport(nil)); err != nil {
			t.Fatal(err)
		}
		first := strings.SplitN(buf.String(), "\n", 2)[0]
		if first != strings.Repeat("-", width) {
			t.Errorf("rule at width %d = %q, want %d ASCII dashes", width, first, width)
		}
	}
}

// TestTabularNotesArePerRow checks the note of a row is built for that
// row alone: a note earned by one expression or match ("malformed",
// "unknown licence", "notice") must not label the later rows of the
// same file. Only the file-level "cut short" note is shared by every
// row of the file.
func TestTabularNotesArePerRow(t *testing.T) {
	r := FileResult{Path: "a.go", Detection: Detection{Matches: []Match{
		{LicenseIDs: []string{"MIT"}, Method: MatchTypeNotice, Score: 90},
		{LicenseIDs: []string{"Apache-2.0"}, Method: MatchTypeText, Score: 95},
	}}}
	r.Truncated = true
	f, err := NewFormatter("tabular", FormatOptions{Wide: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport([]FileResult{r})); err != nil {
		t.Fatal(err)
	}
	var noticeRow, textRow string
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.Contains(line, "MIT") {
			noticeRow = line
		}
		if strings.Contains(line, "Apache-2.0") {
			textRow = line
		}
	}
	if noticeRow == "" || textRow == "" {
		t.Fatalf("table has no row for the matches:\n%s", buf.String())
	}
	if !strings.Contains(noticeRow, "cut short, notice") {
		t.Errorf("notice row = %q, want its own \"cut short, notice\" note", noticeRow)
	}
	if strings.Contains(textRow, "notice") {
		t.Errorf("text row = %q, want no \"notice\": the note leaked from the row above", textRow)
	}
	if !strings.Contains(textRow, "cut short") {
		t.Errorf("text row = %q, want the file-level \"cut short\" note", textRow)
	}
}

// TestDisplayWidthFlag checks the width of a flag and of the other wide
// clusters: a regional indicator pair is a grapheme cluster a terminal
// draws two columns wide, where runewidth gives a regional indicator a
// width of one and so counted the flag as one column, leaving the row
// of a flag a column short of its cell.
func TestDisplayWidthFlag(t *testing.T) {
	cases := []struct {
		s    string
		want int
	}{
		{"🇯🇵", 2},
		{"🇯🇵flag.md", 9},
		{"👨\u200d👩\u200d👧\u200d👦", 2},
		{"中文", 4},
		{"cafe\u0301", 4},
	}
	for _, c := range cases {
		if got := displayWidth(c.s); got != c.want {
			t.Errorf("displayWidth(%q) = %d, want %d", c.s, got, c.want)
		}
	}
}

// TestPadRightPadLeftFlag checks the padding measures by displayWidth
// and not by runewidth, so a flag cell is padded as two columns and a
// string already at least w columns wide is left alone.
func TestPadRightPadLeftFlag(t *testing.T) {
	if got := padRight("🇯🇵", 4); got != "🇯🇵  " {
		t.Errorf("padRight(flag, 4) = %q, want the flag and two spaces", got)
	}
	if got := padLeft("🇯🇵", 3); got != " 🇯🇵" {
		t.Errorf("padLeft(flag, 3) = %q, want a space and the flag", got)
	}
	if got := padRight("🇯🇵flag.md", 2); got != "🇯🇵flag.md" {
		t.Errorf("padRight(flag.md, 2) = %q, want it unchanged", got)
	}
	if got := padLeft("中文", 2); got != "中文" {
		t.Errorf("padLeft(cjk, 2) = %q, want it unchanged", got)
	}
	for _, s := range []string{"🇯🇵", "🇯🇵flag.md", "中文", "abc"} {
		for _, w := range []int{1, 4, 18, 47} {
			if w < displayWidth(s) {
				continue
			}
			if pr := padRight(s, w); displayWidth(pr) != w {
				t.Errorf("padRight(%q, %d) = %q is %d columns wide, want %d", s, w, pr, displayWidth(pr), w)
			}
			if pl := padLeft(s, w); displayWidth(pl) != w {
				t.Errorf("padLeft(%q, %d) = %q is %d columns wide, want %d", s, w, pl, displayWidth(pl), w)
			}
		}
	}
}

// TestTabularFlagColumn checks a flag path and a plain path in one
// table: the licence text of every row, and of the header, starts at
// the same display column, so the flag does not push its row a column
// right of every other row.
func TestTabularFlagColumn(t *testing.T) {
	results := []FileResult{
		{Path: "🇯🇵flag.md", Detection: Detection{Expressions: []Expression{
			{Text: "MIT", Licenses: []ExpressionID{{ID: "MIT", Known: true}}},
		}}},
		{Path: "plain.md", Detection: Detection{Expressions: []Expression{
			{Text: "MIT", Licenses: []ExpressionID{{ID: "MIT", Known: true}}},
		}}},
	}
	for _, opts := range []FormatOptions{{}, {Wide: true}, {CI: true}} {
		f, err := NewFormatter("tabular", opts)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, NewReport(results)); err != nil {
			t.Fatal(err)
		}
		want, have := -1, ""
		for _, line := range strings.Split(buf.String(), "\n") {
			var token string
			switch {
			case strings.Contains(line, "Licence"):
				token = "Licence"
			case strings.Contains(line, "MIT"):
				token = "MIT"
			default:
				continue
			}
			i := strings.Index(line, token)
			if i < 0 {
				continue
			}
			col := displayWidth(line[:i])
			if want < 0 {
				want = col
				have = token
			} else if col != want {
				t.Errorf("%v: %q starts at display column %d, %q starts at %d:\n%s", opts, token, col, have, want, buf.String())
			}
		}
		if want < 0 {
			t.Fatalf("%v: no header or row with a licence id found:\n%s", opts, buf.String())
		}
	}
}
