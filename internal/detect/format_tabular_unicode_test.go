// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/mattn/go-runewidth"
)

// The table used to measure and pad by runes, so wide characters (CJK,
// Cyrillic quotes, emoji, zero-width-joiner sequences) broke the
// columns: a row holding 中文 counted one column per character and the
// row came out twice the promised width. Every width in the table is a
// display column now. These tests measure independently of the code
// under test, per grapheme cluster with uax29 and per rune with
// runewidth, the way scc's formatters do, and hold every table line to
// exactly 79 or 109 display columns in the default, --wide and --ci
// layouts.

// tableLineWidth returns line in terminal display columns, measured
// here from scratch: the sum over the grapheme clusters of the width of
// the cluster. Counting runes would call the family emoji below one
// column wide where it shows two, and counting graphemes without
// runewidth would count a CJK rune as one where it shows two. A
// cluster holding a regional indicator is a flag, which these terminals
// draw two columns wide even though runewidth gives a regional
// indicator a width of one, so it counts two here too.
func tableLineWidth(line string) int {
	width := 0
	for g := graphemes.FromString(line); g.Next(); {
		cluster := g.Value()
		flag := false
		for _, r := range cluster {
			if r >= 0x1F1E6 && r <= 0x1F1FF {
				flag = true
				break
			}
		}
		if flag {
			width += 2
			continue
		}
		for _, r := range cluster {
			if w := runewidth.RuneWidth(r); w > 0 {
				width += w
				break
			}
		}
	}
	return width
}

// checkExactDisplayWidth holds a whole table to its width in display
// columns: every line up to the closing rule, rules, header and rows
// alike, is exactly width columns wide; the counts lines between the
// closing rule and the final rule are at most width; the final rule is
// exactly width.
func checkExactDisplayWidth(t *testing.T, out string, width int) {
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
		t.Fatalf("output has %d rules, want at least two:\n%s", len(rules), out)
	}
	closing, final := rules[len(rules)-2], rules[len(rules)-1]
	for i, line := range lines[:closing] {
		if line == "" || strings.Trim(line, "─-") == "" {
			continue
		}
		if w := tableLineWidth(line); w != width {
			t.Errorf("line %d is %d display columns wide, want exactly %d: %q", i+1, w, width, line)
		}
	}
	for i := closing + 1; i < final; i++ {
		if w := tableLineWidth(lines[i]); w > width {
			t.Errorf("counts line %d is %d display columns wide, want at most %d: %q", i+1, w, width, lines[i])
		}
	}
	if w := tableLineWidth(lines[final]); w != width {
		t.Errorf("final rule is %d columns wide, want exactly %d", w, width)
	}
}

// unicodePaths are the file names from the bug report - the three of
// scc's issue214 - plus the other wide cases: a family emoji held
// together by zero-width joiners, a flag as a regional indicator pair,
// and a combining acute as its own rune after an e and folded into a
// precomposed é. cjkLong is long enough to be cut from the front in
// every layout.
var unicodePaths = []string{
	"issue214/" + strings.Repeat("中", 18) + ".md",
	"issue214/" + strings.Repeat("б", 21) + ".md",
	"issue214/" + strings.Repeat("Ѭ", 30) + ".md",
	"👨\u200d👩\u200d👧\u200d👦family.md",
	"🇯🇵flag.md",
	"cafe\u0301.md",
	"é.md",
	"deep/" + strings.Repeat("中文", 30) + "/文件.md",
	strings.Repeat("👨\u200d👩\u200d👧\u200d👦", 12) + "emoji.md",
}

// unicodeResults is one row per wide path, an MIT match on most of them
// and a blank row on the rest, plus one row whose SPDX expression holds
// wide ids and one blank row, so the licence cell is measured and cut
// too.
func unicodeResults() []FileResult {
	var results []FileResult
	for i, p := range unicodePaths {
		r := FileResult{Path: p}
		if i%3 != 2 {
			r.Expressions = []Expression{{Text: "MIT", Licenses: []ExpressionID{{ID: "MIT", Known: true}}}}
		}
		results = append(results, r)
	}
	results = append(results, FileResult{
		Path: "expr.md",
		Detection: Detection{Expressions: []Expression{
			{Text: "MIT AND " + strings.Repeat("中文许可 ", 8),
				Licenses: []ExpressionID{{ID: "MIT", Known: true}, {ID: "中文许可", Known: false}}},
		}},
	})
	return results
}

// TestTabularUnicodeWidth formats the wide-character rows in every
// layout - narrow, --wide, --ci, and the combinations - and holds every
// table line to exactly its width in display columns.
func TestTabularUnicodeWidth(t *testing.T) {
	for _, opts := range []FormatOptions{
		{},
		{Wide: true},
		{CI: true},
		{CI: true, Wide: true},
		{Wide: true, Inherit: true},
		{CI: true, Wide: true, Inherit: true},
	} {
		width := narrowWidth
		if opts.Wide {
			width = wideWidth
		}
		f, err := NewFormatter("tabular", opts)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, NewReport(unicodeResults())); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		checkExactDisplayWidth(t, out, width)
	}
}

// TestTabularUnicodeScan scans the fixture directory under
// testdata/unicode - the three file names from scc's issue214 plus the
// emoji, flag and combining-mark names - with the real scanner and
// formats the report, holding every table line to exactly its width in
// display columns. The point is the file names as they come off the
// disk, in wide characters, through the whole pipeline.
func TestTabularUnicodeScan(t *testing.T) {
	dir := filepath.Join("testdata", "unicode")
	scanner := newTestScanner(t, dir)
	var mu sync.Mutex
	var results []FileResult
	err := scanner.Scan(context.Background(), func(r FileResult) {
		mu.Lock()
		defer mu.Unlock()
		results = append(results, r)
	})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != len(entries) {
		t.Fatalf("scanned %d files under %s, want %d", len(results), dir, len(entries))
	}
	for _, opts := range []FormatOptions{{}, {Wide: true}, {CI: true}} {
		width := narrowWidth
		if opts.Wide {
			width = wideWidth
		}
		f, err := NewFormatter("tabular", opts)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, NewReport(results)); err != nil {
			t.Fatal(err)
		}
		checkExactDisplayWidth(t, buf.String(), width)
	}
}

// TestShortenPathUnicode checks the front-cut of a wide path: the
// result fits its column in display columns, keeps the end, and never
// cuts through a grapheme cluster, so no row of the table can hold a
// dangling joiner or half an emoji.
func TestShortenPathUnicode(t *testing.T) {
	for w := 1; w <= 40; w++ {
		got := shortenPath(strings.Repeat("中", 20)+"/文件.md", w)
		if gotw := tableLineWidth(got); gotw > w {
			t.Errorf("shortenPath(cjk, %d) = %q is %d display columns wide", w, got, gotw)
		}
		got = shortenPath(strings.Repeat("👨\u200d👩\u200d👧\u200d👦", 6)+"x.md", w)
		if gotw := tableLineWidth(got); gotw > w {
			t.Errorf("shortenPath(zwj, %d) = %q is %d display columns wide", w, got, gotw)
		}
		got = shortenPath("cafe\u0301/"+strings.Repeat("б", 30)+".md", w)
		if gotw := tableLineWidth(got); gotw > w {
			t.Errorf("shortenPath(combining, %d) = %q is %d display columns wide", w, got, gotw)
		}
	}
	// The cluster is kept whole: a ZWJ family emoji cut from the front
	// leaves either the whole emoji or nothing of it, never the joiner
	// and a stranded person.
	got := shortenPath(strings.Repeat("👨\u200d👩\u200d👧\u200d👦", 4)+"x.md", 3)
	if strings.Contains(got, "\u200d") && !strings.Contains(got, "👨") {
		t.Errorf("shortenPath cut through a ZWJ cluster: %q", got)
	}
}

// TestTruncateEndUnicode checks the end-cut of a wide id or note: the
// result fits its column in display columns and ends with "~", cut at a
// cluster boundary.
func TestTruncateEndUnicode(t *testing.T) {
	cases := []struct {
		name, s string
		w       int
	}{
		{"cjk", strings.Repeat("中文许可 ", 8), 18},
		{"cjk1", strings.Repeat("中", 20), 1},
		{"zwj", strings.Repeat("👨\u200d👩\u200d👧\u200d👦", 3), 3},
		{"combining", "cafe\u0301" + strings.Repeat("x", 30), 18},
		{"cyrillic", strings.Repeat("б", 40), 18},
	}
	for _, c := range cases {
		got := truncateEnd(c.s, c.w)
		if gotw := tableLineWidth(got); gotw > c.w {
			t.Errorf("truncateEnd(%s, %d) = %q is %d display columns wide", c.name, c.w, got, gotw)
		}
		if c.w > 1 && !strings.HasSuffix(got, "~") {
			t.Errorf("truncateEnd(%s, %d) = %q, want \"~\" at the end", c.name, c.w, got)
		}
	}
	// A ZWJ family emoji is never cut through: 3 columns hold the
	// whole two-column emoji plus the "~".
	if got := truncateEnd("👨\u200d👩\u200d👧\u200d👦👨\u200d👩\u200d👧\u200d👦", 3); got != "👨\u200d👩\u200d👧\u200d👦~" {
		t.Errorf("truncateEnd(zwj, 3) = %q, want one whole emoji and \"~\"", got)
	}
}

// TestWrapSummaryUnicode checks the counts line wraps at display
// columns, so a counts line holding wide characters still fits inside
// the table rules.
func TestWrapSummaryUnicode(t *testing.T) {
	line := strings.Repeat("中, ", 60) + "end"
	for _, width := range []int{narrowWidth, wideWidth} {
		for _, l := range wrapSummary(line, width) {
			if w := tableLineWidth(l); w > width {
				t.Errorf("wrapped counts line %q is %d display columns wide, want at most %d", l, w, width)
			}
		}
	}
}
