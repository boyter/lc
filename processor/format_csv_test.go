// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"bytes"
	"encoding/csv"
	"slices"
	"strings"
	"testing"
)

const wantCsvSample = `path,licenses,confidence,license_file,truncated,binary,not_regular,error
COPYING,,,true,false,false,false,
"a,b.txt",Apache-2.0,100.0,false,false,false,false,
bin.dat,,,false,false,true,false,
cut.go,MIT,100.0,false,true,false,false,
cutlong.txt,,,false,true,false,false,
gpl.txt,GPL-3.0|GPL-3.0-or-later,100.0,true,false,false,false,
multi.txt,MIT; JSON,96.7; 94.4,true,false,false,false,
pipe,,,false,false,false,true,
plain.txt,,,false,false,false,false,
"quote""x.txt",Unknown,93.5,false,false,false,false,
spdx.go,MIT,100.0,false,false,false,false,
unreadable.go,,,false,false,false,false,permission denied
"weird
name.go",MIT,80.0,true,false,false,false,
`

const wantCsvEmpty = `path,licenses,confidence,license_file,truncated,binary,not_regular,error
`

// TestCsvFormat checks the csv format against the exact output the
// shared sample results must produce.
func TestCsvFormat(t *testing.T) {
	f, err := NewFormatter("csv")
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
	f, err := NewFormatter("csv")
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
	f, err := NewFormatter("csv")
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
	f, err := NewFormatter("csv")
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
		{"path", "licenses", "confidence", "license_file", "truncated", "binary", "not_regular", "error"},
		{"COPYING", "", "", "true", "false", "false", "false", ""},
		{"a,b.txt", "Apache-2.0", "100.0", "false", "false", "false", "false", ""},
		{"bin.dat", "", "", "false", "false", "true", "false", ""},
		{"cut.go", "MIT", "100.0", "false", "true", "false", "false", ""},
		{"cutlong.txt", "", "", "false", "true", "false", "false", ""},
		{"gpl.txt", "GPL-3.0|GPL-3.0-or-later", "100.0", "true", "false", "false", "false", ""},
		{"multi.txt", "MIT; JSON", "96.7; 94.4", "true", "false", "false", "false", ""},
		{"pipe", "", "", "false", "false", "false", "true", ""},
		{"plain.txt", "", "", "false", "false", "false", "false", ""},
		{`quote"x.txt`, "Unknown", "93.5", "false", "false", "false", "false", ""},
		{"spdx.go", "MIT", "100.0", "false", "false", "false", "false", ""},
		{"unreadable.go", "", "", "false", "false", "false", "false", "permission denied"},
		{"weird\nname.go", "MIT", "80.0", "true", "false", "false", "false", ""},
	}
	if !slices.EqualFunc(rows, want, func(a, b []string) bool { return slices.Equal(a, b) }) {
		t.Errorf("CSV read back as\n%q\nwant\n%q", rows, want)
	}
}
