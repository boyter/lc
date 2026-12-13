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
	// The record's text opens with the words its distinctive ngrams are
	// made of; a real font file lacks them, so the file here starts
	// after they end and carries its own copyright line.
	w := m.recs[rec].texts[0].plain
	cut := len(w)
	for i := 0; i+3 < len(w); i++ {
		if w[i] == "this" && w[i+1] == "font" && w[i+2] == "software" && w[i+3] == "is" {
			cut = i
			break
		}
	}
	if cut >= len(w) {
		t.Fatal("the record's text holds no body start")
	}
	var sb strings.Builder
	sb.WriteString("Copyright (c) 2009--2019, The Cantarell Authors\n\n")
	sb.WriteString(strings.Join(w[cut:], "\n"))
	content := []byte(sb.String())
	words, _ := m.fileWords(content)
	if m.ngramHits(words)[rec] != 0 {
		t.Skip("the data changed: this text now hits the record's ngrams")
	}
	got := m.guess(content)
	if len(got) != 1 {
		t.Fatalf("the font file gave %d matches, want one: %v", len(got), got)
	}
	if !slices.Contains(got[0].LicenseIds, "OFL-1.1") {
		t.Errorf("the font file gave %v, want OFL-1.1", got[0].LicenseIds)
	}
}
