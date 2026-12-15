// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"slices"
	"strings"
	"testing"
)

// recAnswering finds the one record of the shared database that answers
// with an id.
func recAnswering(m *licenceMatcher, id string) int {
	for i, r := range m.recs {
		if slices.Contains(r.answer, id) {
			return i
		}
	}
	return -1
}

// TestTitleOnlyMarksRecordsWhoseNgramsAreAllOptional checks the load-time
// mark: a record whose every unique ngram lies inside a range its sample
// template marks optional — the title lines, an appendix, boilerplate a
// file may leave off — is marked titleOnly, and one with a ngram in its
// body is not. Apache-2.0 is the case the mark was made for: all 32 of
// its unique ngrams come from the title line and the appendix head, so a
// file with a shortened title and no appendix holds none of them. SHL-0.5,
// whose text embeds Apache's but carries its own body wording, is not.
func TestTitleOnlyMarksRecordsWhoseNgramsAreAllOptional(t *testing.T) {
	m := sharedMatcher()
	apache := recAnswering(m, "Apache-2.0")
	if apache < 0 {
		t.Fatal("the data holds no Apache-2.0 record")
	}
	if !m.titleOnly[apache] {
		t.Errorf("the Apache-2.0 record is not marked titleOnly: its %d unique ngrams all come from optional lines", m.ngCount[apache])
	}
	if m.ngCount[apache] < ngMin {
		t.Fatalf("the Apache-2.0 record defines %d unique ngrams, under the drop floor: the fault this guards is no longer reachable", m.ngCount[apache])
	}
	if shl := recAnswering(m, "SHL-0.5"); shl < 0 || m.titleOnly[shl] {
		t.Errorf("SHL-0.5 (record %d) is marked titleOnly: its ngrams must not all be optional", shl)
	}
	// A record with no ngrams at all cannot be marked: the drop never
	// reaches it, and the mark says the drop would be wrong.
	for i := range m.recs {
		if m.ngCount[i] == 0 && m.titleOnly[i] {
			t.Errorf("record %v is marked titleOnly with no unique ngrams", m.recs[i].answer)
		}
	}
}

// apacheWithoutTitle builds a file in the state of v1x/corpus/1127: the
// Apache-2.0 terms up to their own closing, with the title shortened so
// none of the record's title ngrams can hit, and the optional appendix
// left off.
func apacheWithoutTitle(m *licenceMatcher, rec int) []byte {
	plain := m.recs[rec].texts[0].plain
	// The appendix head: the last "appendix" of the text, where the
	// template's optional ending begins.
	optStart := len(plain)
	for i := range plain {
		if plain[i] == "appendix" {
			optStart = i
		}
	}
	words := plain[:optStart]
	// The shortened title: "Apache License - 2.0" in place of the
	// version, date and URL the record's ngrams were made of.
	cut := 0
	for cut < len(words) && words[cut] != "terms" {
		cut++
	}
	body := []string{"apache", "license", "-", "2.0"}
	body = append(body, words[cut:]...)
	return []byte(strings.Join(body, " \n"))
}

// TestApacheWithShortenedTitleGuessesApache checks v1x/corpus/1127: the
// Apache-2.0 terms with the title shortened to "Apache License - 2.0"
// and the appendix cut. The record's ngrams all sit in those lines, so
// the file holds none of them; the drop must not take the record out,
// and alignment must prefer it to SHL-0.5, whose text embeds Apache's
// but holds words this file does not.
func TestApacheWithShortenedTitleGuessesApache(t *testing.T) {
	m := sharedMatcher()
	apache := recAnswering(m, "Apache-2.0")
	content := apacheWithoutTitle(m, apache)
	words, _ := m.fileWords(content)
	hits := m.ngramHits(words)
	if hits[apache] != 0 {
		t.Fatalf("the shortened-title file holds %d ngram hits of the Apache-2.0 record, want none: the test no longer reproduces the fault", hits[apache])
	}
	if !slices.Contains(m.shortlist(words, hits), apache) {
		t.Fatal("the Apache-2.0 record was dropped from the shortlist for its missing title ngrams")
	}
	got := m.guess(content)
	if len(got) != 1 {
		t.Fatalf("the file gave %d matches, want one: %v", len(got), got)
	}
	if !slices.Contains(got[0].LicenseIds, "Apache-2.0") {
		t.Errorf("the file gave %v, want Apache-2.0", got[0].LicenseIds)
	}
}

// TestCoreTailWordsSkipsTheOptionalEnding checks the tail a cut-off
// file is measured by: the words of the ending the template leaves
// unmarked optional, not the optional appendix or boilerplate no file
// holds, and the whole text when nothing is marked.
func TestCoreTailWordsSkipsTheOptionalEnding(t *testing.T) {
	words := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}
	opt := []bool{false, false, false, false, false, false, false, true, true, true}
	if got := coreTailWords(words, opt); !slices.Equal(got, []string{"a", "b", "c", "d", "e", "f", "g"}) {
		t.Errorf("coreTailWords gave %v, want the last words up to the optional ending", got)
	}
	if got := coreTailWords(words, nil); !slices.Equal(got, []string{"c", "d", "e", "f", "g", "h", "i", "j"}) {
		t.Errorf("coreTailWords with no marks gave %v, want tailWords of the whole text", got)
	}
	all := []bool{true, true}
	if got := coreTailWords([]string{"x", "y"}, all); !slices.Equal(got, []string{"x", "y"}) {
		t.Errorf("coreTailWords of an all-optional text gave %v, want tailWords of it", got)
	}
}

// cutQuarther returns the words of a record's text with their last
// quarter cut, the way the accuracy set's cut case truncates a paste.
func cutQuarther(plain []string) []byte {
	return []byte(strings.Join(plain[:len(plain)*3/4], " "))
}

// TestTitleOnlyRivalDoesNotVetoAHeldWinner checks the AFL-2.0/cut loss:
// the AFL-2.1 record is titleOnly and gives the cut file no hit, so the
// keep holds it in the shortlist, but the file holds AFL-2.0's own lines
// and AFL-2.1 holds none of the file's. AFL-2.1 must not veto AFL-2.0
// over the near copies of its text.
func TestTitleOnlyRivalDoesNotVetoAHeldWinner(t *testing.T) {
	m := sharedMatcher()
	afl20 := recAnswering(m, "AFL-2.0")
	afl21 := recAnswering(m, "AFL-2.1")
	if afl20 < 0 || afl21 < 0 {
		t.Fatal("the data holds no AFL-2.0 or AFL-2.1 record")
	}
	content := cutQuarther(m.recs[afl20].texts[0].plain)
	words, _ := m.fileWords(content)
	hits := m.ngramHits(words)
	if !m.titleOnly[afl21] || hits[afl21] != 0 {
		t.Fatalf("AFL-2.1 is titleOnly=%v with %d hits on the cut file; the test no longer reproduces the veto", m.titleOnly[afl21], hits[afl21])
	}
	if hits[afl20] == 0 {
		t.Fatal("the cut file holds no hit of AFL-2.0; the test no longer reproduces the held winner")
	}
	got := m.guess(content)
	if len(got) != 1 || !slices.Contains(got[0].LicenseIds, "AFL-2.0") {
		t.Errorf("the cut file gave %v, want AFL-2.0", got)
	}
}

// TestHitlessTitleOnlyTopYieldsToAHeldRival checks the AFL-2.1/cut loss:
// the cut file of AFL-2.1 aligns AFL-2.0's shorter text over its own, but
// the file holds AFL-2.1's unique lines and none of AFL-2.0's. The
// hitless title-only top must yield to the rival the hits name.
func TestHitlessTitleOnlyTopYieldsToAHeldRival(t *testing.T) {
	m := sharedMatcher()
	afl20 := recAnswering(m, "AFL-2.0")
	afl21 := recAnswering(m, "AFL-2.1")
	if afl20 < 0 || afl21 < 0 {
		t.Fatal("the data holds no AFL-2.0 or AFL-2.1 record")
	}
	content := cutQuarther(m.recs[afl21].texts[0].plain)
	words, _ := m.fileWords(content)
	hits := m.ngramHits(words)
	if !m.titleOnly[afl20] || hits[afl20] != 0 {
		t.Fatalf("AFL-2.0 is titleOnly=%v with %d hits on the cut file; the test no longer reproduces the false top", m.titleOnly[afl20], hits[afl20])
	}
	if hits[afl21] == 0 {
		t.Fatal("the cut file holds no hit of AFL-2.1; the test no longer reproduces the held rival")
	}
	got := m.guess(content)
	if len(got) != 1 || !slices.Contains(got[0].LicenseIds, "AFL-2.1") {
		t.Errorf("the cut file gave %v, want AFL-2.1", got)
	}
}

// TestGpl2SpanDoesNotSwallowGpl3 pins v1x/corpus/647: a file holding the
// GPL-2.0 terms, then the GPL-3.0 terms, then CC-BY-3.0. The title-only
// keep holds records like CC-BY-NC-3.0 in the shortlist; one of them can
// align over the GPL-3.0 text and lie beyond the end of the span the
// search accepts there, and were it to hold that tail back, the words
// left for the next round would let the GPL-2.0 span run over the
// GPL-3.0 text. Every span must end on its own text: the GPL-2.0 span
// ends within the lines its own text occupies, before the GPL-3.0 text
// begins.
func TestGpl2SpanDoesNotSwallowGpl3(t *testing.T) {
	m := sharedMatcher()
	gpl2 := licenceFileText(t, m, "GPL-2.0-or-later")
	gpl3 := licenceFileText(t, m, "GPL-3.0-only")
	byacc := licenceFileText(t, m, "CC-BY-3.0")
	gpl2End := strings.Count(string(gpl2), "\n") + 1
	gpl3Start := gpl2End + 2
	content := string(gpl2) + "\n" + string(gpl3) + "\n" + string(byacc)
	got := testDetector().Detect("LICENSE", []byte(content))
	// One match per licence. A GNU text match carries both ids of the
	// pair, so the count is of matches and not of the ids inside them,
	// and one match may hold the ids of only one of the three.
	var g2, g3, cc Match
	n := 0
	for _, x := range got.Matches {
		h2, h3, hcc := false, false, false
		for _, id := range x.LicenseIDs {
			switch {
			case strings.HasPrefix(id, "GPL-2.0"):
				g2, h2 = x, true
			case strings.HasPrefix(id, "GPL-3.0"):
				g3, h3 = x, true
			case strings.HasPrefix(id, "CC-BY-3.0"):
				cc, hcc = x, true
			}
		}
		held := 0
		for _, has := range []bool{h2, h3, hcc} {
			if has {
				held++
			}
		}
		switch held {
		case 1:
			n++
		case 0:
			t.Errorf("a match holds none of GPL-2.0, GPL-3.0 and CC-BY-3.0: %+v", x)
		default:
			t.Errorf("one match holds two of GPL-2.0, GPL-3.0 and CC-BY-3.0: %+v", x)
		}
	}
	if n != 3 {
		t.Fatalf("want GPL-2.0, GPL-3.0 and CC-BY-3.0, got %d matches: %+v", n, got.Matches)
	}
	// The alignment widens a span a few words on each side, so the
	// GPL-2.0 span may reach the lines after its own text, but not the
	// GPL-3.0 text's.
	if g2.EndLine > gpl2End+5 {
		t.Errorf("the GPL-2.0 span ends at line %d, its own text ends at line %d: it runs over the GPL-3.0 text that starts at line %d", g2.EndLine, gpl2End, gpl3Start)
	}
	if g3.StartLine <= g2.EndLine {
		t.Errorf("the GPL-3.0 span starts at line %d inside the GPL-2.0 span that ends at line %d", g3.StartLine, g2.EndLine)
	}
	if g2.StartLine > 2 {
		t.Errorf("the GPL-2.0 span starts at line %d, want the head of the file", g2.StartLine)
	}
	if cc.EndLine < strings.Count(content, "\n")-1 {
		t.Errorf("the CC-BY-3.0 span ends at line %d, want the tail of the file", cc.EndLine)
	}
}
