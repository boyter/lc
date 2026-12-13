// SPDX-License-Identifier: AGPL-3.0-only

package detect

// The tests of the two items of the TO-FIX "Speed" line and searchcode's
// line-number ask: a licence named in prose carries the lines of the
// words that named it, and the notice pass's pre-check totals what a
// file covers of each header sample's counts by walking the file's words
// once over the index built at load, to the same integers the sample-first
// walk always totalled.

import (
	"strings"
	"testing"
)

// TestNameTokenLinesEqualsWholeClean checks nameTokenLines gives the
// word list the naming passes have always read, strings.Fields of the
// whole cleaned content, word for word, whatever the content writes: the
// lines beside the words are new, the words are not.
func TestNameTokenLinesEqualsWholeClean(t *testing.T) {
	for _, content := range []string{
		"",
		"License: MIT\n",
		"# Widget\r\n\r\nLicensed under the Apache License,\r\nVersion 2.0.\r\n",
		"  \t spaced   out \t words  \n\n another\nline\n",
		"punctuated---words--here\nand,more;here\n",
		"Ünïcödé wörds ünter thelicense\n",
		"trailing newline at end\n\n\n",
		"no trailing newline",
	} {
		toks, lines := nameTokenLines(content)
		want := strings.Fields(LcCleanText(content))
		if len(toks) != len(want) {
			t.Fatalf("nameTokenLines(%q) gave %d words, want %d: %q", content, len(toks), len(want), toks)
		}
		for i := range toks {
			if toks[i] != want[i] {
				t.Fatalf("nameTokenLines(%q) word %d = %q, want %q", content, i, toks[i], want[i])
			}
		}
		nLines := strings.Count(content, "\n") + 1
		if content == "" {
			nLines = 1
		}
		prev := 0
		for i, l := range lines {
			if l < prev || l < 1 || l > nLines {
				t.Fatalf("nameTokenLines(%q) line of word %d = %d, out of order or range (1..%d)", content, i, l, nLines)
			}
			prev = l
		}
		if len(lines) != len(toks) {
			t.Fatalf("nameTokenLines(%q): %d words but %d lines", content, len(toks), len(lines))
		}
	}
}

// TestNamedLicenceFileCarriesLines checks a licence a licence file names
// by name carries the lines of the words that named it.
func TestNamedLicenceFileCarriesLines(t *testing.T) {
	got := testDetector().Detect("LICENSE", []byte(
		"MarionetteJS\n\nis distributed under the MIT license.\n"))
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if m.Method != MatchTypeNamed {
		t.Errorf("Method = %q, want %q", m.Method, MatchTypeNamed)
	}
	if m.LicenseIDs[0] != "MIT" {
		t.Errorf("LicenseIDs = %v, want [MIT]", m.LicenseIDs)
	}
	// The mention runs from the id to the licensing word, on line 3.
	if m.StartLine != 3 || m.EndLine != 3 {
		t.Errorf("lines = %d..%d, want 3..3", m.StartLine, m.EndLine)
	}
}

// TestNamedInReadmeCarriesLines checks a bare name a README gives carries
// the lines of the licensing word and the id beside it, and a name stated
// over two lines carries both of them.
func TestNamedInReadmeCarriesLines(t *testing.T) {
	t.Run("bare name", func(t *testing.T) {
		got := testDetector().Detect("README.md", []byte("# Widget\n\nSome prose here.\n\nLicense: MIT\n"))
		if len(got.Matches) != 1 {
			t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
		}
		m := got.Matches[0]
		if m.Method != MatchTypeReadmeName {
			t.Errorf("Method = %q, want %q", m.Method, MatchTypeReadmeName)
		}
		if m.StartLine != 5 || m.EndLine != 5 {
			t.Errorf("lines = %d..%d, want 5..5", m.StartLine, m.EndLine)
		}
	})
	t.Run("name over two lines", func(t *testing.T) {
		got := testDetector().Detect("README.md", []byte(
			"# Widget\n\nSome prose here.\n\nLicensed under the Apache\nLicense, Version 2.0.\n"))
		if len(got.Matches) != 1 {
			t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
		}
		m := got.Matches[0]
		if m.LicenseIDs[0] != "Apache-2.0" {
			t.Errorf("LicenseIDs = %v, want [Apache-2.0]", m.LicenseIDs)
		}
		// The mention starts on "Licensed" (line 5) and runs over
		// "License" and "Version" on line 6.
		if m.StartLine != 5 || m.EndLine != 6 {
			t.Errorf("lines = %d..%d, want 5..6", m.StartLine, m.EndLine)
		}
	})
}

// TestNoticeIndexTotalsTheSampleWalk checks the pre-check's inverted walk
// totals, per header sample, exactly what the sample-first walk it
// replaced totals: for word sets made from the data itself and from real
// source, the per-sample covered counts of the two walks are equal, and
// the flat sample list holds the samples the pass has always tried, in
// the order it tries them.
func TestNoticeIndexTotalsTheSampleWalk(t *testing.T) {
	m := sharedMatcher()

	// The flat list: every sample the pass tries, in record and header
	// order, with the record's collapsed and deprecated headers left
	// out the way guessNotice has always left them out.
	var want []noticeSample
	for i := range m.recs {
		if len(m.recs[i].texts) == 0 {
			continue
		}
		hasCurrent := false
		for _, h := range m.recs[i].headers {
			if !h.deprecated {
				hasCurrent = true
				break
			}
		}
		for hi := range m.recs[i].headers {
			if m.recs[i].headers[hi].deprecated && hasCurrent {
				continue
			}
			want = append(want, noticeSample{rec: int32(i), hi: int32(hi)})
		}
	}
	if len(m.noticeSamples) != len(want) {
		t.Fatalf("noticeSamples holds %d samples, want %d", len(m.noticeSamples), len(want))
	}
	for i := range want {
		if m.noticeSamples[i] != want[i] {
			t.Fatalf("noticeSamples[%d] = %+v, want %+v", i, m.noticeSamples[i], want[i])
		}
	}

	// Word sets to total: the words of some header samples themselves,
	// and the words of real first comment blocks.
	sets := [][]string{}
	for _, id := range []string{"MIT", "Apache-2.0", "GPL-3.0-only", "ISC", "BSD-3-Clause"} {
		for i := range m.recs {
			if hasID(m.recs[i].ids, id) {
				for hi := range m.recs[i].headers {
					sets = append(sets, m.recs[i].headers[hi].text.words)
				}
				break
			}
		}
	}
	sets = append(sets,
		strings.Fields("copyright 2009 the go authors all rights reserved use of this source code is governed by a bsd style license that can be found in the license file"),
		strings.Fields("todo fix this later"),
		strings.Fields("package detect does the detection of licences"),
	)

	for _, words := range sets {
		fileCount := make(map[string]int, len(words))
		for _, w := range words {
			fileCount[w]++
		}
		got := make([]int, len(m.noticeSamples))
		for w, r := range fileCount {
			for _, e := range m.noticeWordIndex[w] {
				c := min(r, int(e.count))
				got[e.sample] += c
			}
		}
		// The sample-first walk: what guessNotice used to do per file.
		wantCounts := make([]int, len(m.noticeSamples))
		for si, smp := range m.noticeSamples {
			h := &m.recs[smp.rec].headers[smp.hi]
			matched := 0
			for w, c := range h.text.con {
				if r := fileCount[w]; r > 0 {
					matched += min(r, int(c))
				}
			}
			wantCounts[si] = matched
		}
		for si := range wantCounts {
			if got[si] != wantCounts[si] {
				t.Fatalf("pre-check totals %d for sample %d, the sample-first walk totals %d", got[si], si, wantCounts[si])
			}
		}
	}
}
