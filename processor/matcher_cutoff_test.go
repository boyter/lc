// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"fmt"
	"strings"
	"testing"
)

// TestCannotTellApart is the unit test of the cut-off rule: a file that
// cannot tell the winner from a near-copy rival of it names neither.
func TestCannotTellApart(t *testing.T) {
	// Two synthetic records: a holds five words, b holds those five
	// plus four more at the end, so a is a prefix and a subset of b.
	m := &licenceMatcher{recs: []licenceRecord{
		{ids: []string{"short"}, texts: []licenceText{{words: []string{"a", "b", "c", "d", "e"}}}},
		{ids: []string{"long"}, texts: []licenceText{{words: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}}}},
	}}
	rest := []string{"a", "b", "c", "d", "e"}
	// The whole of a, found at the head of the file: nothing to guess.
	full := match{rec: 0, ti: 0, start: 0, end: 5, licLen: 5, missing: 0, unexplained: 0}
	rival := match{rec: 1, ti: 0, start: 0, end: 5, licLen: 9, missing: 4.0 / 9, unexplained: 0}
	if m.cannotTellApart(full, rival, rest, rest) {
		t.Error("a whole short text with a rival over the same words is not a guess")
	}
	// The file ends inside a, a's ending is nowhere in the file, and
	// b covers the file with its ending missing: the file may be the
	// head of b, so nothing may be answered.
	cutTop := match{rec: 0, ti: 0, start: 0, end: 4, licLen: 5, missing: 0.2, unexplained: 0}
	restCut := []string{"a", "b", "c", "d"}
	cutRival := match{rec: 1, ti: 0, start: 0, end: 4, licLen: 9, missing: 5.0 / 9, unexplained: 0}
	if !m.cannotTellApart(cutTop, cutRival, restCut, restCut) {
		t.Error("a cut-off text ending inside a near-copy rival must not be guessed")
	}
	// The same cut, but the rival's alignment starts after the winner's:
	// the head of the file fits the winner, not the rival.
	cutTop.start = 1
	if !m.cannotTellApart(match{rec: 0, ti: 0, start: 1, end: 4, licLen: 5, missing: 0.2}, match{rec: 1, ti: 0, start: 0, end: 4, licLen: 9, missing: 5.0 / 9}, restCut, restCut) {
		t.Error("same geometry with the rival starting earlier must still be a guess")
	}
	if m.cannotTellApart(match{rec: 0, ti: 0, start: 1, end: 4, licLen: 5, missing: 0.2}, match{rec: 1, ti: 0, start: 2, end: 4, licLen: 9, missing: 5.0 / 9}, restCut, restCut) {
		t.Error("a rival starting after the winner leaves the file's head unexplained by it")
	}
	// The file runs on past the winner and the rival covers the rest to
	// the end of the file with its ending missing.
	longRest := []string{"a", "b", "c", "d", "e", "x", "y", "z"}
	head := match{rec: 0, ti: 0, start: 0, end: 5, licLen: 5, missing: 0, unexplained: 0}
	tail := match{rec: 1, ti: 0, start: 0, end: 8, licLen: 9, missing: 0.3, unexplained: 0}
	if !m.cannotTellApart(head, tail, longRest, longRest) {
		t.Error("a file running past the winner into the rival's cut-off text must not be guessed")
	}
	// The rival's words are scattered too differently from the file's
	// for it to explain the file as well: the file rules it out.
	noisy := match{rec: 1, ti: 0, start: 0, end: 8, licLen: 9, missing: 0.3, unexplained: 0.5}
	if m.cannotTellApart(head, noisy, longRest, longRest) {
		t.Error("a rival that explains the file much worse is ruled out by the file")
	}
	// A winner that is no near copy of the rival: the ordinary rival
	// margin, not this rule, decides.
	m.recs[0].texts[0].words = []string{"a", "b", "c", "d", "e", "z", "y", "x", "w", "v"}
	if m.cannotTellApart(head, tail, longRest, longRest) {
		t.Error("a winner that is not a subset of the rival is not this rule's business")
	}
	// A winner's tail that is in the file is a changed text, not a cut
	// one: the file ends inside a rival that starts earlier, but the
	// ending is there, so the file does fit the winner.
	m.recs[0].texts[0].words = []string{"a", "b", "c", "d", "e"}
	inFile := []string{"q", "a", "b", "c", "d", "e"}
	tailHere := match{rec: 0, ti: 0, start: 1, end: 6, licLen: 5, missing: 0.2}
	if m.cannotTellApart(tailHere, match{rec: 1, ti: 0, start: 0, end: 6, licLen: 9, missing: 0.3}, inFile, inFile) {
		t.Error("a winner whose ending is in the file is not cut off")
	}
}

// TestNearCopyFullTextStillAnswers is the regression the cut-off rule
// must not break: a whole text of a record that is a near copy of a
// longer record still answers its own licence. Which records are near
// copies of which comes from the data; no licence is named here.
func TestNearCopyFullTextStillAnswers(t *testing.T) {
	m := sharedMatcher()
	// Each record whose text is a near copy of a longer record is tried
	// once, against the first rival it finds; the pairs are many and
	// one file per record is enough to hold the line.
	tried := 0
	for i := range m.recs {
		if len(m.recs[i].texts) == 0 {
			continue
		}
		a := m.recs[i].texts[0]
		rival := -1
		for j := range m.recs {
			if i == j || len(m.recs[j].texts) == 0 {
				continue
			}
			b := m.recs[j].texts[0]
			if len(a.words) <= len(b.words) && nearCopyOf(a.words, b.words) {
				rival = j
				break
			}
		}
		if rival < 0 {
			continue
		}
		tried++
		text := strings.Join(a.plain, " ")
		got := m.guess([]byte(text))
		if len(got) == 0 {
			// Nothing found at all is not what this test is about;
			// the records the matcher cannot confirm are listed in
			// matcher_full_test.go.
			continue
		}
		found := false
		for _, l := range got {
			for _, id := range l.LicenseIds {
				for _, want := range m.recs[i].answer {
					if id == want {
						found = true
					}
				}
			}
		}
		if !found {
			t.Errorf("the whole text of %v, a near copy of %v, answered %v",
				m.recs[i].ids, m.recs[rival].ids, got)
		}
	}
	if tried == 0 {
		t.Fatal("the data holds no record whose text is a near copy of another")
	}
}

// nearCopyOf reports whether most of a's words sit in b's text and a is
// no longer than b: the near-copy relation the cut-off rule uses.
func nearCopyOf(a, b []string) bool {
	if len(a) > len(b) {
		return false
	}
	counts := make(map[string]int, len(b))
	for _, w := range b {
		counts[w]++
	}
	shared := 0
	for _, w := range a {
		if counts[w] > 0 {
			counts[w]--
			shared++
		}
	}
	return float64(shared)/float64(len(a)) >= nearCopyFloor
}

// TestNearCopyRivalNeedsItsOwnWords is the unit test of the mirror of
// the cut-off rule: a candidate whose text is a near copy of a rival's
// may only answer when the file holds the candidate's distinguishing
// words; without them the rival answers when the file holds one of the
// rival's, and nothing answers when it holds neither.
func TestNearCopyRivalNeedsItsOwnWords(t *testing.T) {
	// Two synthetic records: the candidate a holds forty words the
	// rival b also holds, then four of its own the rival lacks; b
	// holds those forty, then six of its own the candidate lacks.
	// Forty of a's forty-four words sit in b, so a is a near copy.
	mk := func(from, to int) []string {
		w := make([]string, 0, to-from)
		for i := from; i < to; i++ {
			w = append(w, fmt.Sprintf("s%d", i))
		}
		return w
	}
	// The candidate's words sit at its head, where a clause a file may
	// lack is found: a real clause sits among shared words, not at the
	// very end, and the cut-off tail is a different case (below).
	a := append([]string{"k0", "k1", "k2", "k3"}, mk(0, 40)...)
	b := append(mk(0, 40), "r0", "r1", "r2", "r3", "r4", "r5")
	m := &licenceMatcher{recs: []licenceRecord{
		{ids: []string{"cand"}, texts: []licenceText{{words: a}}},
		{ids: []string{"rival"}, texts: []licenceText{{words: b}}},
	}}
	top := match{rec: 0, ti: 0, start: 0, licLen: len(a)}
	rival := match{rec: 1, ti: 0, start: 0, licLen: len(b)}
	// The file holds the rival's words but not the candidate's: the
	// candidate cannot answer, the rival can.
	file := append(mk(0, 40), "r0", "r1", "r2", "r3", "r4", "r5")
	top.end, rival.end = len(file), len(file)
	if v := m.nearCopyRival(top, rival, file, file); v != nearCopyAnswer {
		t.Errorf("a file without the candidate's words but with the rival's: got %d, want nearCopyAnswer", v)
	}
	// The file holds neither: nothing answers.
	file = mk(0, 40)
	top.end, rival.end = len(file), len(file)
	if v := m.nearCopyRival(top, rival, file, file); v != nearCopyDrop {
		t.Errorf("a file without either side's words: got %d, want nearCopyDrop", v)
	}
	// The file holds the candidate's words: the rule is silent and the
	// candidate stands.
	file = append([]string{"k0", "k1", "k2", "k3"}, mk(0, 40)...)
	top.end, rival.end = len(file), len(file)
	if v := m.nearCopyRival(top, rival, file, file); v != nearCopySilent {
		t.Errorf("a file with the candidate's words: got %d, want nearCopySilent", v)
	}
	// The candidate is no near copy of the rival: the ordinary rules
	// decide, not this one.
	m.recs[0].texts[0].words = append([]string{"k0", "k1", "k2", "k3", "k4", "k5", "k6", "k7"}, mk(0, 40)...)
	file = append(mk(0, 40), "r0", "r1", "r2", "r3", "r4", "r5")
	top.end, rival.end = len(file), len(file)
	if v := m.nearCopyRival(top, rival, file, file); v != nearCopySilent {
		t.Errorf("a candidate that is no near copy: got %d, want nearCopySilent", v)
	}
}

// TestNearCopyCutTailIsNotAbsent pins the forgiveness the cut-off rule
// needs on this side too: a file cut off at the end loses the run at
// the end of the candidate's text, and that loss is the cut, not a
// rival's answer.
func TestNearCopyCutTailIsNotAbsent(t *testing.T) {
	mk := func(from, to int) []string {
		w := make([]string, 0, to-from)
		for i := from; i < to; i++ {
			w = append(w, fmt.Sprintf("s%d", i))
		}
		return w
	}
	// The candidate's distinguishing words are at its end.
	a := append(mk(0, 40), "k0", "k1", "k2", "k3")
	b := mk(0, 46)
	m := &licenceMatcher{recs: []licenceRecord{
		{ids: []string{"cand"}, texts: []licenceText{{words: a}}},
		{ids: []string{"rival"}, texts: []licenceText{{words: b}}},
	}}
	// The file is the candidate cut before its ending.
	file := mk(0, 36)
	top := match{rec: 0, ti: 0, start: 0, end: len(file), licLen: len(a)}
	rival := match{rec: 1, ti: 0, start: 0, end: len(file), licLen: len(b)}
	if v := m.nearCopyRival(top, rival, file, file); v != nearCopySilent {
		t.Errorf("a cut-off candidate ending past the file's end: got %d, want nearCopySilent", v)
	}
}

// TestDistinctRunsAndMissing pins the run grouping and the majority
// test on words alone: a few words gone is not a run gone, most of them
// gone is.
func TestDistinctRunsAndMissing(t *testing.T) {
	a := []string{"p", "q", "r", "s", "w", "x", "y", "z", "k0", "k1", "k2", "k3"}
	b := []string{"p", "q", "r", "s", "w", "x", "y", "z"}
	runs := distinctRuns(a, b)
	if len(runs) != 1 || len(runs[0].words) != 4 || runs[0].last != len(a)-1 {
		t.Errorf("the four unshared words at the end should be one run: %v", runs)
	}
	// A shared word ends the run it breaks only when the gap is too
	// wide: close together, the leftovers are one run.
	gap := []string{"u", "v", "k0", "w", "x", "y", "z", "k1", "k2", "k3"}
	if runs := distinctRuns(gap, []string{"u", "v", "w", "x", "y", "z"}); len(runs) != 1 {
		t.Errorf("unshared words close together should be one run: %v", runs)
	}
	// Four words, three of them gone: the run is gone.
	if !runMissing([]string{"w", "x", "y"}, distinctRun{words: []string{"k0", "k1", "k2", "k3"}}) {
		t.Error("a run more than half gone should be missing")
	}
	// Four words, two gone: the run is held.
	if runMissing([]string{"w", "x", "k2", "k3"}, distinctRun{words: []string{"k0", "k1", "k2", "k3"}}) {
		t.Error("a run half held should not be missing")
	}
}

// TestNearCopyRuleHasWorkInData pins that the data holds the relation
// the rule was made for, without naming a licence: a record whose text
// is a near copy of a longer record's text, the shorter text holding a
// run of distinctRunWords or more words the longer lacks, and the longer
// text holding a run the shorter lacks too — the rival that may then
// answer.
func TestNearCopyRuleHasWorkInData(t *testing.T) {
	m := sharedMatcher()
	found := false
	for i := range m.recs {
		if len(m.recs[i].texts) == 0 {
			continue
		}
		a := m.recs[i].texts[0].words
		for j := range m.recs {
			if i == j || len(m.recs[j].texts) == 0 {
				continue
			}
			b := m.recs[j].texts[0].words
			if len(a) > len(b) || !nearCopyShare(a, b) {
				continue
			}
			// The candidate's distinguishing run and the rival's.
			cand, riv := 0, 0
			for _, run := range distinctRuns(a, b) {
				if len(run.words) >= distinctRunWords {
					cand++
				}
			}
			for _, run := range distinctRuns(b, a) {
				if len(run.words) >= distinctRunWords {
					riv++
				}
			}
			if cand > 0 && riv > 0 {
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("the data holds no near-copy pair with distinguishing words on both sides")
	}
}
