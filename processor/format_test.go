// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// sampleResults is the one set of results every format test formats and
// checks against, covering every kind of file a scan can produce: an
// SPDX match, two matches in one file, a match with several ids, a
// licence file nothing was identified in, a file nothing was found in,
// binary, unreadable, not regular, truncated with and without a match, a
// match with no id, and paths with a comma, a quote and a newline.
func sampleResults() []FileResult {
	return []FileResult{
		{Path: "plain.txt", Detection: Detection{}},
		{Path: "COPYING", Detection: Detection{LicenceFile: true}},
		{Path: "bin.dat", Binary: true},
		{Path: "unreadable.go", Err: errors.New("permission denied")},
		{Path: "pipe", NotRegular: true},
		{Path: "spdx.go", Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
		}}},
		{Path: "cut.go", Truncated: true, Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
		}}},
		{Path: "cutlong.txt", Truncated: true},
		{Path: "multi.txt", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 96.7, Method: MatchTypeKeyword},
			{LicenseIDs: []string{"JSON"}, Score: 94.35128, Method: MatchTypeVector},
		}}},
		{Path: "gpl.txt", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"GPL-3.0", "GPL-3.0-or-later"}, Score: 100, Method: MatchTypeKeyword},
		}}},
		{Path: `a,b.txt`, Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"Apache-2.0"}, Score: 100, Method: MatchTypeSpdx},
		}}},
		{Path: `quote"x.txt`, Detection: Detection{Matches: []Match{
			{LicenseIDs: nil, Score: 93.45, Method: MatchTypeBlended},
		}}},
		{Path: "weird\nname.go", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 80, Method: MatchTypeBlended},
		}}},
	}
}

// emptyReport is the report every format test also checks for an empty
// directory.
func emptyReport() Report {
	return NewReport(nil)
}

// TestNewFormatter checks every name is accepted in any case and with
// any options, and a bad name is rejected with the list of valid formats.
func TestNewFormatter(t *testing.T) {
	for _, options := range []FormatOptions{{}, {Inherit: true}} {
		for _, name := range FormatNames() {
			for _, variant := range []string{name, strings.ToUpper(name), strings.ToTitle(name)} {
				if _, err := NewFormatter(variant, options); err != nil {
					t.Errorf("NewFormatter(%q, %v): %v", variant, options, err)
				}
			}
		}
	}
	_, err := NewFormatter("nonsense", FormatOptions{})
	want := `unknown format "nonsense", valid formats: tabular, json, csv, summary`
	if err == nil || err.Error() != want {
		t.Errorf("NewFormatter error = %v, want %q", err, want)
	}
}

// TestFormatNames checks the formats are offered in the fixed order and
// the result is a copy the caller may change.
func TestFormatNames(t *testing.T) {
	want := []string{"tabular", "json", "csv", "summary"}
	if got := FormatNames(); !slices.Equal(got, want) {
		t.Errorf("FormatNames = %v, want %v", got, want)
	}
	got := FormatNames()
	got[0] = "changed"
	if FormatNames()[0] != "tabular" {
		t.Error("FormatNames returned its internal list, not a copy")
	}
}

// TestNewReport checks the report is sorted by path in plain byte order
// and the caller's slice is not changed.
func TestNewReport(t *testing.T) {
	results := []FileResult{
		{Path: "b.txt"},
		{Path: "a.txt"},
		{Path: "Z.txt"},
		{Path: "a,b.txt"},
	}
	report := NewReport(results)

	want := []string{"Z.txt", "a,b.txt", "a.txt", "b.txt"}
	var got []string
	for _, r := range report.Results {
		got = append(got, r.Path)
	}
	if !slices.Equal(got, want) {
		t.Errorf("report paths = %v, want %v", got, want)
	}
	if !slices.Equal([]string{results[0].Path, results[1].Path, results[2].Path, results[3].Path},
		[]string{"b.txt", "a.txt", "Z.txt", "a,b.txt"}) {
		t.Errorf("the caller's slice was changed: %v", results)
	}
}

// failWriter fails every write, so a formatter that ignores write errors
// can be caught.
type failWriter struct{}

func (failWriter) Write(p []byte) (int, error) { return 0, errors.New("write failed") }

// TestSafePath checks a path is only quoted when a terminal could act on
// it or it is not valid UTF-8.
func TestSafePath(t *testing.T) {
	for _, p := range []string{"plain.txt", "a,b.txt", "dir/file.txt"} {
		if got := safePath(p); got != p {
			t.Errorf("safePath(%q) = %q, want unchanged", p, got)
		}
	}
	for _, p := range []string{"esc\x1b.txt", "bell\a.txt", "new\nline", "\x9b", "bad\xed\xff.txt", "ctl\x80byte"} {
		got := safePath(p)
		if got == p {
			t.Errorf("safePath(%q) returned the path unchanged, want it quoted", p)
		}
		if got != strconv.Quote(p) {
			t.Errorf("safePath(%q) = %q, want %q", p, got, strconv.Quote(p))
		}
	}
}
