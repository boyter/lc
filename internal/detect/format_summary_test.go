// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"strings"
	"testing"
)

const wantSummarySample = `Licence     Files
MIT         4
Apache-2.0  1
GPL-3.0     1
JSON        1
Unknown     1

10 files checked: 7 with a licence, 2 with none, 1 licence file not identified, 2 cut short, 1 skipped (binary), 1 unreadable, 1 not regular file
`

const wantSummaryEmpty = `Licence  Files
0 files checked: 0 with a licence, 0 with none
`

// TestSummaryFormat checks the summary format against the exact output the
// shared sample results must produce.
func TestSummaryFormat(t *testing.T) {
	f, err := NewFormatter("summary", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(sampleResults())); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantSummarySample {
		t.Errorf("summary format =\n%q\nwant\n%q", buf.String(), wantSummarySample)
	}
}

// TestSummaryFormatEmpty checks the summary format for an empty report, the
// empty directory case.
func TestSummaryFormatEmpty(t *testing.T) {
	f, err := NewFormatter("summary", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, emptyReport()); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantSummaryEmpty {
		t.Errorf("summary format for an empty report = %q, want %q", buf.String(), wantSummaryEmpty)
	}
}

// TestSummaryFormatWriteError checks a failing writer is reported.
func TestSummaryFormatWriteError(t *testing.T) {
	f, err := NewFormatter("summary", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	err = f.Format(failWriter{}, NewReport(sampleResults()))
	if err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Errorf("summary format error = %v, want the write failure", err)
	}
}

// TestSummaryFormatExpressions checks the exact summary for SPDX
// expressions: known ids counted as before, and each unknown licence
// id counted once per file as "FooBar-9 (unknown)". A file stating only
// an unknown id counts there, not as "no licence found". A file whose
// expression carries an exception counts the whole expression text,
// "GPL-2.0 WITH FooException-1.0", and not its licence id alone.
func TestSummaryFormatExpressions(t *testing.T) {
	f, err := NewFormatter("summary", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(spdxExpressionResults())); err != nil {
		t.Fatal(err)
	}
	want := "Licence                        Files\n" +
		"MIT                            4\n" +
		"Apache-2.0                     2\n" +
		"FooBar-9 (unknown)             2\n" +
		"GPL-2.0                        1\n" +
		"GPL-2.0 WITH FooException-1.0  1\n" +
		"Unlicense                      1\n" +
		"\n" +
		"8 files checked: 7 with a licence, 1 with none, 1 cut short\n"
	if buf.String() != want {
		t.Errorf("summary format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestSummaryFormatWithException checks the TO-FIX case of the summary:
// a file stating "Apache-2.0 WITH LLVM-exception" is counted by the
// whole expression, so the exception shows, and not by the bare
// Apache-2.0. A second file states plain Apache-2.0 and counts as it
// always did.
func TestSummaryFormatWithException(t *testing.T) {
	f, err := NewFormatter("summary", FormatOptions{})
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
	want := "Licence                         Files\n" +
		"Apache-2.0                      1\n" +
		"Apache-2.0 WITH LLVM-exception  1\n" +
		"\n" +
		"2 files checked: 2 with a licence, 0 with none\n"
	if buf.String() != want {
		t.Errorf("summary format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestSummaryFormatCountsTheTextFoundWithExpression checks the summary
// counts a match that carries an exception as the whole " BASE WITH
// EXC" answer, the way every other table shows it, and not the plain
// licence id alone.
func TestSummaryFormatCountsTheTextFoundWithExpression(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"GPL-2.0-only"}, Exceptions: []string{"Classpath-exception-2.0"},
				Score: 96.7, Method: MatchTypeText},
		}}},
	}
	f, err := NewFormatter("summary", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "GPL-2.0-only WITH Classpath-exception-2.0") {
		t.Errorf("summary format has no WITH expression:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "\n1 file checked") {
		t.Errorf("summary format lost its counts line:\n%s", buf.String())
	}
}

// TestSummaryFormatInheritClause checks the counts line honours the
// Inherit option: with it the files that only inherited a licence are
// counted as inherited, the same "N inherited" clause the tabular
// table ends with; without it they count as files with none.
func TestSummaryFormatInheritClause(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeText},
		}}},
		{Path: "a.go", Detection: Detection{}},
	}

	without, err := NewFormatter("summary", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := without.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "2 files checked: 1 with a licence, 1 with none") {
		t.Errorf("summary without Inherit has no plain counts line:\n%s", buf.String())
	}
	if strings.Contains(buf.String(), "inherited") {
		t.Errorf("summary without Inherit carries an inherited clause:\n%s", buf.String())
	}

	withInherit, err := NewFormatter("summary", FormatOptions{Inherit: true})
	if err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := withInherit.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "2 files checked: 1 with a licence, 0 with none, 1 inherited") {
		t.Errorf("summary with Inherit lacks the inherited clause of the table:\n%s", buf.String())
	}
}
