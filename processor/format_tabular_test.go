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
	f, err := NewFormatter("tabular")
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
	f, err := NewFormatter("tabular")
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
	f, err := NewFormatter("tabular")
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
	f, err := NewFormatter("tabular")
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
	f, err := NewFormatter("tabular")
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
