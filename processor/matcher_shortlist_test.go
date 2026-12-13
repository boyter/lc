// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"slices"
	"strings"
	"testing"
)

// TestShortlistRescueFindsOFLOverItsDrop checks the shortlist rescue: a
// record the zero-hit drop would remove, holding several ids for one
// text, is kept when its words are the file's best explanation and no
// other record ties it. A font file carries the OFL-1.1 text but not the
// lines its distinctive ngrams come from, so nothing hits: without the
// rescue the record is dropped and the file goes unreported.
//
// SPDX 3.29.0 changed that data. The OFL text used to open with the
// words every one of the record's unique ngrams was made of, so a file
// starting after that head had no hit and reached the drop naturally;
// now the text carries them throughout and no file holding a workable
// part of it has none. The file below is therefore a font file in the
// way that matters — its own copyright line and the licence text a font
// ships — with the record's hits taken away by hand to put it in the
// state a file lacking those lines is in. Nothing else is put in: the
// coverage that proposes the record and every other record's hits are
// computed from the file.
//
// The rescue is the only way into the shortlist of a record with no hit
// and at least ngMin unique ngrams, the drop taking out every such
// record however it got there, so its presence in the result is the
// rescue's own doing.
func TestShortlistRescueFindsOFLOverItsDrop(t *testing.T) {
	m := sharedMatcher()
	rec := -1
	for i, r := range m.recs {
		if len(r.answer) > 1 && slices.Contains(r.answer, "OFL-1.1") {
			rec = i
			break
		}
	}
	if rec < 0 {
		t.Fatal("the data holds no record answering OFL-1.1 among several ids")
	}
	if m.ngCount[rec] < ngMin {
		t.Fatalf("record %v defines %d unique ngrams, under the drop floor", m.recs[rec].answer, m.ngCount[rec])
	}

	// What a font file carries: its own copyright line, then the licence.
	var sb strings.Builder
	sb.WriteString("Copyright (c) 2009--2019, The Cantarell Authors\n\n")
	sb.WriteString(strings.Join(m.recs[rec].texts[0].plain, "\n"))
	content := []byte(sb.String())
	words, _ := m.fileWords(content)
	hits := m.ngramHits(words)
	if !slices.Contains(m.shortlist(words, hits), rec) {
		t.Fatalf("record %v is not proposed for a file holding its whole text", m.recs[rec].answer)
	}

	// The state of a file that lacks the lines those ngrams come from.
	noHit := slices.Clone(hits)
	noHit[rec] = 0
	if !slices.Contains(m.shortlist(words, noHit), rec) {
		t.Errorf("record %v was dropped although the rescue should keep it: %d unique ngrams, %d ids",
			m.recs[rec].answer, m.ngCount[rec], len(m.recs[rec].answer))
	}

	// And the fault Ben saw on held files stays fixed: the file answers.
	got := m.guess(content)
	if len(got) != 1 {
		t.Fatalf("the font file gave %d matches, want one: %v", len(got), got)
	}
	if !slices.Contains(got[0].LicenseIds, "OFL-1.1") {
		t.Errorf("the font file gave %v, want OFL-1.1", got[0].LicenseIds)
	}
}
