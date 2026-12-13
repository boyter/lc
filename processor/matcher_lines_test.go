// SPDX-License-Identifier: AGPL-3.0-only

package processor

// The tests of plan 4.7 step 2: every match carries the lines it was
// found in. An SPDX line is its own line; a licence text or a notice
// carries the first and last line of the span it was aligned onto, which
// the alignment widens a few words on each side, so a span may reach one
// line past the text itself. Inherited matches carry none: they come
// from another file.

import (
	"bytes"
	"strings"
	"testing"
)

// preambleLicence builds a file of 20 lines of preamble prose with one
// licence text after it: the licence text sits on lines 21 to
// 20+nlines, and returns the content and the number of its lines.
func preambleLicence(t *testing.T, id string) (string, int) {
	t.Helper()
	var b strings.Builder
	for i := 1; i <= 20; i++ {
		b.WriteString("preamble prose line ")
		b.WriteString(strings.Repeat("x", i))
		b.WriteByte('\n')
	}
	lic := string(licenceFileText(t, sharedMatcher(), id))
	b.WriteString(lic)
	content := b.String()
	return content, strings.Count(content, "\n") + 1
}

// TestMatchLinesAfterPreamble checks a licence found after a preamble
// carries the lines of its own text, not of the file's head.
func TestMatchLinesAfterPreamble(t *testing.T) {
	content, nLines := preambleLicence(t, "MIT")
	got := testDetector().Detect("LICENSE", []byte(content))
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	// The text sits on lines 21 to nLines; the span may reach at most
	// the words before it, one line of preamble at most, and it ends on
	// the text's last line.
	if m.StartLine < 20 || m.StartLine > 21 {
		t.Errorf("StartLine = %d, want 20 or 21 (the text starts on line 21)", m.StartLine)
	}
	if m.EndLine < nLines-1 || m.EndLine > nLines {
		t.Errorf("EndLine = %d, want %d or %d (the text ends on line %d)", m.EndLine, nLines-1, nLines, nLines)
	}
}

// TestMatchLinesCRLF checks a file with CRLF line endings carries the
// same lines as the same file with LF: a line ends at \n either way.
func TestMatchLinesCRLF(t *testing.T) {
	content, nLines := preambleLicence(t, "MIT")
	crlf := strings.ReplaceAll(content, "\n", "\r\n")
	got := testDetector().Detect("LICENSE", []byte(crlf))
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if m.StartLine < 20 || m.StartLine > 21 {
		t.Errorf("StartLine = %d, want 20 or 21", m.StartLine)
	}
	if m.EndLine < nLines-1 || m.EndLine > nLines {
		t.Errorf("EndLine = %d, want %d or %d", m.EndLine, nLines-1, nLines)
	}
}

// TestMatchLinesTwoLicencesOneFile checks a file holding two licences
// apart gives each its own lines, in order and not overlapping: the
// divider between them carries words, so the spans widened a few words
// on each side reach the divider and not one another.
func TestMatchLinesTwoLicencesOneFile(t *testing.T) {
	m := sharedMatcher()
	divider := "\n\nThe file below is licensed under the following terms as well.\n" +
		"It is stated here in full, for the record of this file.\n\n"
	content := string(licenceFileText(t, m, "MIT")) + divider + string(licenceFileText(t, m, "Apache-2.0"))
	nLines := strings.Count(content, "\n") + 1
	got := testDetector().Detect("LICENSE", []byte(content))
	if len(got.Matches) != 2 {
		t.Fatalf("want two matches, got %d: %+v", len(got.Matches), got.Matches)
	}
	byID := map[string]Match{}
	for _, x := range got.Matches {
		byID[x.LicenseIDs[0]] = x
	}
	mit, apache := byID["MIT"], byID["Apache-2.0"]
	if mit.StartLine < 1 || apache.EndLine > nLines {
		t.Fatalf("MIT %d..%d, Apache %d..%d over %d lines: %+v",
			mit.StartLine, mit.EndLine, apache.StartLine, apache.EndLine, nLines, got.Matches)
	}
	// MIT first, Apache after, and the two spans do not overlap.
	if mit.EndLine >= apache.StartLine {
		t.Errorf("MIT %d..%d overlaps Apache %d..%d", mit.StartLine, mit.EndLine, apache.StartLine, apache.EndLine)
	}
	if mit.StartLine > 2 {
		t.Errorf("MIT starts at line %d, want the head of the file", mit.StartLine)
	}
	if apache.EndLine < nLines-1 {
		t.Errorf("Apache ends at line %d, want the tail of the file (line %d)", apache.EndLine, nLines)
	}
}

// TestMatchLinesCommentHeaders checks a notice in a source file's first
// comment carries the lines of the header inside it, both in a C block
// comment and in line comments.
func TestMatchLinesCommentHeaders(t *testing.T) {
	cases := []struct {
		name, file, body string
		start, end       int
	}{
		// The header text of the /* */ case sits on lines 4 to 8:
		// "/*", the copyright, a bare " *", then the three paragraphs
		// on lines 4, 6 and 8.
		{"C block", "a.c",
			"/*\n * Copyright (C) 2023 Someone\n *\n * " + gpl2OrLaterHeader + "\n */\n\nint main(void){return 0;}\n",
			4, 8},
		// The licence part of the // case sits on lines 3 to 7: the
		// copyright and a bare "//", then the paragraphs on 3, 5, 7.
		{"line comments", "a.go",
			prefixedLines("//", "Copyright (C) 2023 Someone\n\n"+gpl2OrLaterHeader) + "\n\npackage main\n",
			3, 7},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := testDetector().Detect(c.file, []byte(c.body))
			if len(got.Matches) != 1 {
				t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
			}
			m := got.Matches[0]
			if m.StartLine != c.start || m.EndLine != c.end {
				t.Errorf("lines = %d..%d, want %d..%d (%+v)",
					m.StartLine, m.EndLine, c.start, c.end, got.Matches)
			}
		})
	}
}

// TestMatchLinesSpdxLine checks an SPDX match carries its own line: the
// marker on line 3 gives lines 3 to 3.
func TestMatchLinesSpdxLine(t *testing.T) {
	content := "// one\n// two\n// SPDX-License-Identifier: MIT\nfunc main() {}\n"
	got := testDetector().Detect("a.go", []byte(content))
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if m.StartLine != 3 || m.EndLine != 3 {
		t.Errorf("lines = %d..%d, want 3..3", m.StartLine, m.EndLine)
	}
}

// TestMatchLinesMaxSizeCut checks a file cut by MaxSize carries lines of
// the cut content, the part lc read: the SPDX line on line 11 is found
// with its line, and a licence text cut short ends inside the cut.
func TestMatchLinesMaxSizeCut(t *testing.T) {
	dir := t.TempDir()
	marker := "// SPDX-License-Identifier: MIT\n"
	cutBody := strings.Repeat("preamble line\n", 10) + marker + strings.Repeat("tail\n", 20)
	path := scanFile(t, dir, "cut.txt", []byte(cutBody))

	// A licence file the limit cuts into its tail: the match answers,
	// and its lines stay inside the part lc read.
	text, _ := preambleLicence(t, "MIT")
	text += "\nSome trailing prose after the licence text here.\nMore prose.\n"

	scanner := &Scanner{Options: Options{Paths: []string{dir}, MaxSize: int64(len(cutBody) - 20)}, detector: testDetector()}
	results, err := scanResults(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	r := results[path]
	if !r.Truncated {
		t.Fatalf("cut.txt is not Truncated: %+v", r)
	}
	if len(r.Matches) != 1 {
		t.Fatalf("want the marker inside the cut found, got %+v", r.Matches)
	}
	m := r.Matches[0]
	if m.StartLine != 11 || m.EndLine != 11 {
		t.Errorf("lines = %d..%d, want 11..11", m.StartLine, m.EndLine)
	}

	// The text file in its own scan, cut where the licence still has
	// enough of itself to be found.
	dir2 := t.TempDir()
	path2 := scanFile(t, dir2, "LICENSE", []byte(text))
	maxSize := int64(len(text) - 30)
	scanner = &Scanner{Options: Options{Paths: []string{dir2}, MaxSize: maxSize}, detector: testDetector()}
	results, err = scanResults(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	rt := results[path2]
	if !rt.Truncated {
		t.Fatalf("LICENSE is not Truncated: %+v", rt)
	}
	if len(rt.Matches) != 1 {
		t.Fatalf("want the cut licence text found, got %+v", rt.Matches)
	}
	mt := rt.Matches[0]
	if mt.StartLine < 20 || mt.StartLine > 21 {
		t.Errorf("StartLine = %d, want 20 or 21", mt.StartLine)
	}
	// The cut ends in the tail: the line count of what lc read bounds it.
	readLines := strings.Count(text[:maxSize], "\n") + 1
	if mt.EndLine < 1 || mt.EndLine > readLines {
		t.Errorf("EndLine = %d, want inside 1..%d (the cut content)", mt.EndLine, readLines)
	}
}

// TestMatchLinesJSON checks the JSON shape carries the lines of a match
// that has them, and leaves them out of one that has none.
func TestMatchLinesJSON(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 96.7, Method: MatchTypeText, StartLine: 3, EndLine: 40},
			{LicenseIDs: []string{"Apache-2.0"}, Score: 40, Method: MatchTypeNamed},
		}}},
	}
	f, err := NewFormatter("json", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `"start_line": 3`) || !strings.Contains(out, `"end_line": 40`) {
		t.Errorf("json output lacks the lines of the first match:\n%s", out)
	}
	if strings.Count(out, `"start_line"`) != 1 {
		t.Errorf("json output gives lines to a match without them:\n%s", out)
	}
}

// TestMatchLinesCSV checks the CSV carries the lines beside the
// confidence, joined in the order of the matches, and an empty entry
// where a match has none.
func TestMatchLinesCSV(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 96.7, Method: MatchTypeText, StartLine: 3, EndLine: 40},
			{LicenseIDs: []string{"Apache-2.0"}, Score: 40, Method: MatchTypeNamed},
		}}},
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
		"LICENSE,MIT; Apache-2.0,96.7; 40.0,3; ,40; ,,true,false,false,false,,,\n"
	if buf.String() != want {
		t.Errorf("csv format =\n%q\nwant\n%q", buf.String(), want)
	}
}
