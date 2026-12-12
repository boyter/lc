// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"slices"
	"strings"
	"testing"
)

// syntheticMatcher builds a matcher with one record of the given words so
// the run rule can be measured on texts made for it.
func syntheticMatcher(t *testing.T, words []string, opt []bool, head []bool) *licenceMatcher {
	t.Helper()
	harm := make([]bool, len(words))
	if opt == nil {
		opt = make([]bool, len(words))
	}
	if head == nil {
		head = make([]bool, len(words))
	}
	return &licenceMatcher{
		recs: []licenceRecord{{
			ids: []string{"SYNTHETIC"},
			texts: []licenceText{{
				words: words, harm: harm, head: head, opt: opt, plain: words,
			}},
		}},
	}
}

// TestNumericRunsDoNotCountUnexplained checks a run made only of numbers
// or years is not an unexplained run: a PSF-2.0 file was vetoed by a list
// of years once (plan 2.5).
func TestNumericRunsDoNotCountUnexplained(t *testing.T) {
	lic := []string{"the", "licence", "grants", "rights", "to", "copy"}
	m := syntheticMatcher(t, lic, nil, nil)
	// The file holds the licence and a list of years the licence does
	// not explain: not an unexplained run.
	span := []string{"the", "licence", "grants", "rights", "to", "copy", "1990", "2001", "2024", "3"}
	unexp, _ := m.runs(0, 0, lic, span, nil)
	if unexp != 0 {
		t.Errorf("a run of numbers counted as %d unexplained words, want 0", unexp)
	}
	// Words around the numbers still count, and the numbers do not
	// break the run either.
	span2 := []string{"the", "licence", "grants", "extra", "1990", "wordy", "rights", "to", "copy"}
	unexp2, _ := m.runs(0, 0, lic, span2, nil)
	if unexp2 != 2 {
		t.Errorf("want the 2 words around the number counted as one run, got %d", unexp2)
	}
}

// TestMissingEndRun checks a missing run at the very end of the licence
// after the last matched word: forgiven under an appendix heading, and,
// since Ben decided on 2026-12-13 ("cut off is still fine so long as most
// of it is there"), forgiven everywhere with forgiveCutOffEnd true.
func TestMissingEndRun(t *testing.T) {
	// A licence whose last four words are a closing clause.
	lic := []string{"a", "b", "c", "d", "e", "the", "closing", "clause", "here"}
	// The file holds everything up to "the" and stops.
	span := []string{"a", "b", "c", "d", "e", "the"}
	m := syntheticMatcher(t, lic, nil, nil)
	// With the forgiveness turned off for the measurement, the missing
	// clause counts: "closing clause here", three words.
	_, miss := m.runsWith(0, 0, lic, span, nil, false)
	if miss != 3 {
		t.Errorf("want the 3 missing end words measured, got %d", miss)
	}
	// With forgiveCutOffEnd on, which is the constant runs uses, they
	// do not.
	if !forgiveCutOffEnd {
		t.Error("forgiveCutOffEnd should be true: Ben, 2026-12-13")
	}
	_, missTail := m.runsWith(0, 0, lic, span, nil, true)
	if missTail != 0 {
		t.Errorf("with forgiveness the end run should not count, got %d", missTail)
	}
	_, missConst := m.runs(0, 0, lic, span, nil)
	if missConst != 0 {
		t.Errorf("the constant should forgive the end run, got %d", missConst)
	}
	// A missing run that begins at a heading after the last matched
	// word is an appendix left off, forgiven either way.
	head := make([]bool, len(lic))
	head[5] = true // "the" sits on a heading line
	mh := syntheticMatcher(t, lic, nil, head)
	_, missHead := mh.runsWith(0, 0, lic, span, nil, false)
	if missHead != 0 {
		t.Errorf("an appendix run should not count, got %d", missHead)
	}
	// A missing run in the MIDDLE is never forgiven.
	span3 := []string{"a", "b", "e", "the", "closing", "clause", "here"}
	_, missMid := m.runsWith(0, 0, lic, span3, nil, false)
	if missMid == 0 {
		t.Error("a missing run in the middle must count without forgiveness")
	}
	_, missMidForgiven := m.runsWith(0, 0, lic, span3, nil, true)
	if missMidForgiven == 0 {
		t.Error("a missing run in the middle must count even with forgiveness")
	}
}

// TestPresentFloor checks the hard floor on the share of a licence that
// must be present: 60% since the sweep of 2026-12-13, the lowest value
// above half that changed no measurement, and above half as Ben asked.
func TestPresentFloor(t *testing.T) {
	if presentEnough(60, 100) != true {
		t.Error("60% present should clear the floor")
	}
	if presentEnough(59, 100) != false {
		t.Error("under 60% present must not clear the floor")
	}
	if presentEnough(0, 100) != false {
		t.Error("nothing present must not clear the floor")
	}
}

// TestIdenticalTextShortestID checks two records whose texts and templates
// are identical are one licence under two ids and the shortest id is the
// one that leads: MPL-2.0 and MPL-2.0-no-copyleft-exception in the real
// data.
func TestIdenticalTextShortestID(t *testing.T) {
	m := sharedMatcher()
	var mpl, twin = -1, -1
	for i, rec := range m.recs {
		if ContainsString(rec.ids, []string{"MPL-2.0"}) {
			mpl = i
		}
		if ContainsString(rec.ids, []string{"MPL-2.0-no-copyleft-exception"}) {
			twin = i
		}
	}
	if mpl < 0 {
		t.Fatal("no MPL-2.0 record in the database")
	}
	if twin >= 0 && twin != mpl {
		t.Error("MPL-2.0-no-copyleft-exception is a record of its own; it should share the record or be collapsed")
	}
	// The record's ids, sorted ascending as they are reported, lead with
	// the shortest: MPL-2.0 before MPL-2.0-no-copyleft-exception.
	ids := slices.Clone(m.recs[mpl].ids)
	slices.Sort(ids)
	if ids[0] != "MPL-2.0" {
		t.Errorf("want the shortest id MPL-2.0 first, got %v", ids)
	}
	// The guess on the MPL-2.0 text reports MPL-2.0 and never a match
	// whose only id is the longer twin.
	content := spdxLicenceText(t, "MPL-2.0")
	got := m.guess(content)
	if len(got) == 0 {
		t.Fatal("MPL-2.0 text reported nothing")
	}
	for _, g := range got {
		if slices.Equal(g.LicenseIds, []string{"MPL-2.0-no-copyleft-exception"}) {
			t.Error("the longer twin id was reported on its own")
		}
	}
}

// TestNumericWord checks the word rule itself.
func TestNumericWord(t *testing.T) {
	for _, w := range []string{"1990", "2024", "3", "12345"} {
		if !numericWord(w) {
			t.Errorf("%q should be a number", w)
		}
	}
	for _, w := range []string{"", "19a0", "a", "2004-", "license"} {
		if numericWord(w) {
			t.Errorf("%q should not be a number", w)
		}
	}
}

// TestMatchWordsDropsNoticeLines checks the shared cleaning drops a whole
// copyright line and keeps a wrapped clause that carries one.
func TestMatchWordsDropsNoticeLines(t *testing.T) {
	words, _, _ := MatchWords("Copyright (c) 2004 Someone\nPortions Copyright (c) 2002 This product includes software\n")
	joined := strings.Join(words, " ")
	if strings.Contains(joined, "someone") {
		t.Error("a whole copyright notice line should be dropped")
	}
	if !strings.Contains(joined, "this product includes software") {
		t.Error("a clause carrying a notice is licence text and must stay")
	}
}
