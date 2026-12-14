// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"encoding/csv"
	"slices"
	"strings"
	"testing"
)

const wantCsvSample = `path,licenses,confidence,start_line,end_line,expressions,license_file,truncated,binary,not_regular,inherited_licenses,inherited_from,error
COPYING,,,,,,true,false,false,false,,,
"a,b.txt",Apache-2.0,100.0,,,,false,false,false,false,,,
bin.dat,,,,,,false,false,true,false,,,
cut.go,MIT,100.0,,,,false,true,false,false,,,
cutlong.txt,,,,,,false,true,false,false,GPL-3.0|GPL-3.0-or-later; MIT; JSON; MIT,"gpl.txt; multi.txt; multi.txt; weird
name.go",
gpl.txt,GPL-3.0|GPL-3.0-or-later,100.0,,,,true,false,false,false,,,
multi.txt,MIT; JSON,96.7; 94.4,; ,; ,,true,false,false,false,,,
pipe,,,,,,false,false,false,true,,,
plain.txt,,,,,,false,false,false,false,GPL-3.0|GPL-3.0-or-later; MIT; JSON; MIT,"gpl.txt; multi.txt; multi.txt; weird
name.go",
"quote""x.txt",Unknown,93.5,,,,false,false,false,false,,,
spdx.go,MIT,100.0,,,,false,false,false,false,,,
unreadable.go,,,,,,false,false,false,false,,,permission denied
"weird
name.go",MIT,80.0,,,,true,false,false,false,,,
`

const wantCsvEmpty = `path,licenses,confidence,start_line,end_line,expressions,license_file,truncated,binary,not_regular,inherited_licenses,inherited_from,error
`

// TestCsvFormat checks the csv format against the exact output the
// shared sample results must produce.
func TestCsvFormat(t *testing.T) {
	f, err := NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(sampleResults())); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantCsvSample {
		t.Errorf("csv format =\n%q\nwant\n%q", buf.String(), wantCsvSample)
	}
}

// TestCsvFormatEmpty checks the csv format for an empty report, the
// empty directory case.
func TestCsvFormatEmpty(t *testing.T) {
	f, err := NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, emptyReport()); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantCsvEmpty {
		t.Errorf("csv format for an empty report = %q, want %q", buf.String(), wantCsvEmpty)
	}
}

// TestCsvFormatWriteError checks a failing writer is reported.
func TestCsvFormatWriteError(t *testing.T) {
	f, err := NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	err = f.Format(failWriter{}, NewReport(sampleResults()))
	if err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Errorf("csv format error = %v, want the write failure", err)
	}
}

// TestCSVFormatReadBack reads the CSV output back with encoding/csv and
// compares it with the rows the sample results must give, checking in
// particular that file names with a comma, a quote and a newline survive
// the round trip.
func TestCSVFormatReadBack(t *testing.T) {
	f, err := NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(sampleResults())); err != nil {
		t.Fatal(err)
	}

	rows, err := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	if err != nil {
		t.Fatalf("output is not valid CSV: %v", err)
	}

	want := [][]string{
		{"path", "licenses", "confidence", "start_line", "end_line", "expressions", "license_file", "truncated", "binary", "not_regular", "inherited_licenses", "inherited_from", "error"},
		{"COPYING", "", "", "", "", "", "true", "false", "false", "false", "", "", ""},
		{"a,b.txt", "Apache-2.0", "100.0", "", "", "", "false", "false", "false", "false", "", "", ""},
		{"bin.dat", "", "", "", "", "", "false", "false", "true", "false", "", "", ""},
		{"cut.go", "MIT", "100.0", "", "", "", "false", "true", "false", "false", "", "", ""},
		{"cutlong.txt", "", "", "", "", "", "false", "true", "false", "false", "GPL-3.0|GPL-3.0-or-later; MIT; JSON; MIT", "gpl.txt; multi.txt; multi.txt; weird\nname.go", ""},
		{"gpl.txt", "GPL-3.0|GPL-3.0-or-later", "100.0", "", "", "", "true", "false", "false", "false", "", "", ""},
		{"multi.txt", "MIT; JSON", "96.7; 94.4", "; ", "; ", "", "true", "false", "false", "false", "", "", ""},
		{"pipe", "", "", "", "", "", "false", "false", "false", "true", "", "", ""},
		{"plain.txt", "", "", "", "", "", "false", "false", "false", "false", "GPL-3.0|GPL-3.0-or-later; MIT; JSON; MIT", "gpl.txt; multi.txt; multi.txt; weird\nname.go", ""},
		{`quote"x.txt`, "Unknown", "93.5", "", "", "", "false", "false", "false", "false", "", "", ""},
		{"spdx.go", "MIT", "100.0", "", "", "", "false", "false", "false", "false", "", "", ""},
		{"unreadable.go", "", "", "", "", "", "false", "false", "false", "false", "", "", "permission denied"},
		{"weird\nname.go", "MIT", "80.0", "", "", "", "true", "false", "false", "false", "", "", ""},
	}
	if !slices.EqualFunc(rows, want, func(a, b []string) bool { return slices.Equal(a, b) }) {
		t.Errorf("CSV read back as\n%q\nwant\n%q", rows, want)
	}
}

// TestCsvFormatInherited checks the two inherited columns of the CSV
// format: the licences and the licence files they come from, joined
// with "; " like the licenses column.
func TestCsvFormatInherited(t *testing.T) {
	results := []FileResult{
		inheritLicence("LICENSE", "MIT"),
		inheritLicence("LICENSE-APACHE", "Apache-2.0", "Apache-2.0"), // two ids, joined with "|"
		inheritPlain("a.go"),
	}
	f, err := NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	// Sorted by path in plain byte order: "LICENSE" and "LICENSE-APACHE"
	// before "a.go".
	want := "path,licenses,confidence,start_line,end_line,expressions,license_file,truncated,binary,not_regular,inherited_licenses,inherited_from,error\n" +
		"LICENSE,MIT,96.7,,,,true,false,false,false,,,\n" +
		"LICENSE-APACHE,Apache-2.0|Apache-2.0,96.7,,,,true,false,false,false,,,\n" +
		"a.go,,,,,,false,false,false,false,MIT; Apache-2.0|Apache-2.0,LICENSE; LICENSE-APACHE,\n"
	if buf.String() != want {
		t.Errorf("csv format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestCsvFormatInheritedKeepsException checks an inherited match shows
// its exception in inherited_licenses, in the same " WITH " shape the
// licenses column uses, so inheriting never drops the exception.
func TestCsvFormatInheritedKeepsException(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"GPL-2.0-only"}, Exceptions: []string{"Classpath-exception-2.0"},
				Score: 96.7, Method: MatchTypeText},
		}}},
		inheritPlain("a.go"),
	}
	f, err := NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	want := "path,licenses,confidence,start_line,end_line,expressions,license_file,truncated,binary,not_regular,inherited_licenses,inherited_from,error\n" +
		"LICENSE,GPL-2.0-only WITH Classpath-exception-2.0,96.7,,,,true,false,false,false,,,\n" +
		"a.go,,,,,,false,false,false,false,GPL-2.0-only WITH Classpath-exception-2.0,LICENSE,\n"
	if buf.String() != want {
		t.Errorf("csv format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestCsvFormatInheritedAllMatches checks that every match of an
// inherited licence file gets its own entry in inherited_licenses and
// its path repeated in inherited_from, so both columns have the same
// number of entries.
func TestCsvFormatInheritedAllMatches(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 96.7, Method: MatchTypeText},
			{LicenseIDs: []string{"JSON"}, Score: 94.4, Method: MatchTypeVector},
		}}},
		inheritPlain("a.go"),
	}
	f, err := NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	want := "path,licenses,confidence,start_line,end_line,expressions,license_file,truncated,binary,not_regular,inherited_licenses,inherited_from,error\n" +
		"LICENSE,MIT; JSON,96.7; 94.4,; ,; ,,true,false,false,false,,,\n" +
		"a.go,,,,,,false,false,false,false,MIT; JSON,LICENSE; LICENSE,\n"
	if buf.String() != want {
		t.Errorf("csv format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestCsvFormatExpressions checks the exact CSV for SPDX expressions:
// the expressions column, the texts in
// order joined with "; ", and empty for a file without any.
func TestCsvFormatExpressions(t *testing.T) {
	f, err := NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(spdxExpressionResults())); err != nil {
		t.Fatal(err)
	}
	want := "path,licenses,confidence,start_line,end_line,expressions,license_file,truncated,binary,not_regular,inherited_licenses,inherited_from,error\n" +
		"both.go,MIT; Apache-2.0,100.0; 100.0,; ,; ,MIT OR Apache-2.0,false,false,false,false,,,\n" +
		"broken.go,MIT; Unlicense; GPL-2.0,100.0; 100.0; 100.0,; ; ,; ; ,mit unlicense gpl-2.0,false,false,false,false,,,\n" +
		"cut.go,Apache-2.0,100.0,,,Apache-2.0,false,true,false,false,,,\n" +
		"dup.go,MIT,100.0,,,MIT; MIT,false,false,false,false,,,\n" +
		"mixed.go,MIT,100.0,,,MIT OR FooBar-9,false,false,false,false,,,\n" +
		"plain.txt,,,,,,false,false,false,false,,,\n" +
		"unknown.go,,,,,FooBar-9,false,false,false,false,,,\n" +
		"with.go,GPL-2.0,100.0,,,GPL-2.0 WITH FooException-1.0,false,false,false,false,,,\n"
	if buf.String() != want {
		t.Errorf("csv format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestCsvFormatWithException checks the TO-FIX case of the CSV: the
// expressions column carries the whole expression, "Apache-2.0 WITH
// LLVM-exception", exception and all.
func TestCsvFormatWithException(t *testing.T) {
	f, err := NewFormatter("csv", FormatOptions{})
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
	want := "path,licenses,confidence,start_line,end_line,expressions,license_file,truncated,binary,not_regular,inherited_licenses,inherited_from,error\n" +
		"a.c,Apache-2.0,100.0,1,1,Apache-2.0 WITH LLVM-exception,false,false,false,false,,,\n" +
		"b.c,Apache-2.0,100.0,1,1,Apache-2.0,false,false,false,false,,,\n"
	if buf.String() != want {
		t.Errorf("csv format =\n%q\nwant\n%q", buf.String(), want)
	}
}
