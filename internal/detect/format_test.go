// SPDX-License-Identifier: AGPL-3.0-only

package detect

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
			{LicenseIDs: []string{"MIT"}, Score: 96.7, Method: MatchTypeText},
			{LicenseIDs: []string{"JSON"}, Score: 94.35128, Method: MatchTypeVector},
		}}},
		{Path: "gpl.txt", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"GPL-3.0", "GPL-3.0-or-later"}, Score: 100, Method: MatchTypeText},
		}}},
		{Path: `a,b.txt`, Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"Apache-2.0"}, Score: 100, Method: MatchTypeSpdx},
		}}},
		{Path: `quote"x.txt`, Detection: Detection{Matches: []Match{
			{LicenseIDs: nil, Score: 93.45, Method: MatchTypeAmbiguous},
		}}},
		{Path: "weird\nname.go", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 80, Method: MatchTypeAmbiguous},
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
	want := `unknown format "nonsense", valid formats: tabular, json, csv, summary, spdx, spdx-json`
	if err == nil || err.Error() != want {
		t.Errorf("NewFormatter error = %v, want %q", err, want)
	}
}

// TestFormatNames checks the formats are offered in the fixed order and
// the result is a copy the caller may change.
func TestFormatNames(t *testing.T) {
	want := []string{"tabular", "json", "csv", "summary", "spdx", "spdx-json"}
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
	for _, p := range []string{
		"plain.txt",
		"a,b.txt",
		"dir/file.txt",
		"\U0001F468\u200D\U0001F469\u200D\U0001F467\u200D\U0001F466family.md",
		"\U0001F1EF\U0001F1F5flag.md",
		"caf\u0065\u0301.md",
		"zw\u200Cnj.txt",
		"\U0001F3F4\U000E0067\U000E0062\U000E0073\U000E0063\U000E0074\U000E007Ftag.md",
		"a\u0301bc",
		"\U0001F44D\U0001F3FB.md",
	} {
		if got := safePath(p); got != p {
			t.Errorf("safePath(%q) = %q, want unchanged", p, got)
		}
	}
	for _, p := range []string{
		"esc\x1b.txt",
		"bell\a.txt",
		"new\nline",
		"\x9b",
		"bad\xed\xff.txt",
		"ctl\x80byte",
		"rlo\u202Eevil.txt",
		"iso\u2068late.txt",
		"line\u2028sep.txt",
		"\u0301abc",
		"\u05A4",
		"\u200Dx",
		"\U0001F3FBhand",
	} {
		got := safePath(p)
		if got == p {
			t.Errorf("safePath(%q) returned the path unchanged, want it quoted", p)
		}
		if got != strconv.Quote(p) {
			t.Errorf("safePath(%q) = %q, want %q", p, got, strconv.Quote(p))
		}
	}
}

// spdxExpressionResults is the one set of results the SPDX expression
// format tests format and check against: a file stating "MIT OR
// Apache-2.0", one stating only an unknown id, one stating a known and
// an unknown id together, one with a malformed line, one with the same
// expression twice, one stating an unknown exception, a truncated file
// with an expression, and a plain file stating nothing.
func spdxExpressionResults() []FileResult {
	// mk detects the content the way a scan would: SpdxDetect for the
	// expressions and, as Detector.Detect does for a file that is not a
	// licence file, one SPDX match per known id across all the
	// expressions, once each, in order.
	mk := func(path, content string) FileResult {
		exprs := (&SpdxDetector{}).SpdxDetect(content)
		var matches []Match
		seen := map[string]bool{}
		for _, e := range exprs {
			for _, id := range e.Licenses {
				if !id.Known || seen[id.ID] {
					continue
				}
				seen[id.ID] = true
				matches = append(matches, Match{
					LicenseIDs: []string{id.ID},
					Score:      100,
					Method:     MatchTypeSpdx,
				})
			}
		}
		return FileResult{Path: path, Detection: Detection{Matches: matches, Expressions: exprs}}
	}
	cut := mk("cut.go", "// SPDX-License-Identifier: Apache-2.0\n")
	cut.Truncated = true
	return []FileResult{
		mk("both.go", "// SPDX-License-Identifier: MIT OR Apache-2.0\n"),
		mk("broken.go", "// SPDX-License-Identifier: mit unlicense gpl-2.0\n"),
		cut,
		mk("dup.go", "// SPDX-License-Identifier: MIT\n// SPDX-License-Identifier: MIT\n"),
		mk("mixed.go", "// SPDX-License-Identifier: MIT OR FooBar-9\n"),
		{Path: "plain.txt"},
		mk("unknown.go", "// SPDX-License-Identifier: FooBar-9\n"),
		mk("with.go", "// SPDX-License-Identifier: GPL-2.0 WITH FooException-1.0\n"),
	}
}

// spdxLineResult builds the FileResult a scan gives a file whose only
// licence is the SPDX line in content, the way Detector.Detect does for
// a file that is not a licence file: the parsed expressions, and one
// SPDX match per known id across them, once each.
func spdxLineResult(path, content string) FileResult {
	exprs, lines := (&SpdxDetector{}).spdxDetectWithLines(content, false)
	matches, _ := spdxMatches(exprs, lines)
	return FileResult{Path: path, Detection: Detection{Matches: matches, Expressions: exprs}}
}

// TestStates checks what counts as a file stating a licence: a match by
// any method, or any expression holding a licence id, known or not. An
// expression with no ids at all does not.
func TestStates(t *testing.T) {
	cases := []struct {
		r    FileResult
		want bool
	}{
		{FileResult{}, false},
		{FileResult{Detection: Detection{Matches: []Match{{LicenseIDs: []string{"MIT"}}}}}, true},
		{FileResult{Detection: Detection{Expressions: []Expression{
			{Text: "FooBar-9", Licenses: []ExpressionID{{ID: "FooBar-9"}}},
		}}}, true},
		{FileResult{Detection: Detection{Expressions: []Expression{
			{Text: "MIT", Licenses: []ExpressionID{{ID: "MIT", Known: true}}},
		}}}, true},
		{FileResult{Detection: Detection{Expressions: []Expression{{Text: "MIT"}}}}, false},
	}
	for _, c := range cases {
		if got := states(c.r); got != c.want {
			t.Errorf("states(%+v) = %v, want %v", c.r, got, c.want)
		}
	}
}

// TestMatchDisplayQuoting checks the licence cell the tables and the
// summary print through matchDisplay: an id holding a control byte
// arrives quoted, as safePath quotes a path, while a plain id with an
// exception shows as "MIT WITH ..." unchanged.
func TestMatchDisplayQuoting(t *testing.T) {
	got := matchDisplay(Match{LicenseIDs: []string{"a\x00b"}})
	if want := strconv.Quote("a\x00b"); got != want {
		t.Errorf("matchDisplay of a NUL id = %q, want %q", got, want)
	}
	got = matchDisplay(Match{LicenseIDs: []string{"MIT"}, Exceptions: []string{"Classpath-exception-2.0"}})
	if want := "MIT WITH Classpath-exception-2.0"; got != want {
		t.Errorf("matchDisplay with an exception = %q, want %q", got, want)
	}
}
