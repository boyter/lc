// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"strings"
	"testing"
)

// twinRecords returns the records of the data that answer several ids for
// one identical text and are not an only/or-later pair, with their index.
// Which licences those are comes from the data, so none is named here.
func twinRecords(m *licenceMatcher) []int {
	var out []int
	for i := range m.recs {
		if m.recs[i].twins.base != "" && len(m.recs[i].texts) > 0 {
			out = append(out, i)
		}
	}
	return out
}

// TestBareTwinTextAnswersBaseID checks a bare text of a record holding
// several ids that are not an only/or-later pair answers the one base id,
// the shortest: where two ids have identical text and template, lc reports
// the base and no other.
func TestBareTwinTextAnswersBaseID(t *testing.T) {
	m := sharedMatcher()
	recs := twinRecords(m)
	if len(recs) == 0 {
		t.Fatal("the data holds no record answering several ids for one text")
	}
	for _, i := range recs {
		text := strings.Join(m.recs[i].texts[0].plain, " ")
		got := m.guess([]byte(text))
		if len(got) == 0 {
			// Nothing found at all is not what this test is about; the
			// records the matcher cannot confirm are listed in
			// matcher_full_test.go.
			continue
		}
		if len(got) > 1 {
			t.Errorf("%v: bare text gave %d matches, want one", m.recs[i].ids, len(got))
			continue
		}
		if len(got[0].LicenseIds) != 1 {
			t.Errorf("%v: bare text gave %v, want one id", m.recs[i].ids, got[0].LicenseIds)
			continue
		}
		if got[0].LicenseIds[0] != m.recs[i].twins.base {
			t.Errorf("%v: bare text gave %s, want the base %s",
				m.recs[i].ids, got[0].LicenseIds[0], m.recs[i].twins.base)
		}
	}
}

// TestTwinWordsAnswerTheTwinID checks a file that carries another id's
// distinguishing words as one run outside the licence text answers that id
// instead of the base, and that a bare text never does: the distinguishing
// words of the licence's own text are licence text, not the file's.
func TestTwinWordsAnswerTheTwinID(t *testing.T) {
	m := sharedMatcher()
	recs := twinRecords(m)
	if len(recs) == 0 {
		t.Fatal("the data holds no record answering several ids for one text")
	}
	for _, i := range recs {
		tw := m.recs[i].twins
		if len(tw.alts) == 0 {
			continue
		}
		alt := tw.alts[0]
		text := strings.Join(m.recs[i].texts[0].plain, " ")
		// The words of the file's own choice, after the licence text.
		note := "This project states the following: " + strings.Join(alt.words, " ") + "."
		got := m.guess([]byte(text + "\n\n" + note))
		if len(got) == 0 {
			continue
		}
		if len(got) > 1 || len(got[0].LicenseIds) != 1 {
			t.Errorf("%v: text with the words gave %v, want one id", m.recs[i].ids, got)
			continue
		}
		if got[0].LicenseIds[0] != alt.id {
			t.Errorf("%v: text with the words gave %s, want %s",
				m.recs[i].ids, got[0].LicenseIds[0], alt.id)
		}
	}
}

// TestTwinOf checks the choice is built from the ids and nothing else.
func TestTwinOf(t *testing.T) {
	tests := []struct {
		name     string
		answer   []string
		wantBase string
		wantAlts int
	}{
		{name: "one id, no choice", answer: []string{"X-1.0"}, wantBase: ""},
		{name: "a twin pair", answer: []string{"X-1.0", "X-1.0-long-exception"},
			wantBase: "X-1.0", wantAlts: 1},
		{name: "three ids", answer: []string{"X-1.0", "X-1.0-a", "X-1.0-b"},
			wantBase: "X-1.0", wantAlts: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tw := twinOf(tt.answer)
			if tw.base != tt.wantBase {
				t.Errorf("twinOf(%v).base = %q, want %q", tt.answer, tw.base, tt.wantBase)
			}
			if len(tw.alts) != tt.wantAlts {
				t.Errorf("twinOf(%v) holds %d alts, want %d", tt.answer, len(tw.alts), tt.wantAlts)
			}
		})
	}
	tw := twinOf([]string{"X-1.0", "X-1.0-long-exception"})
	if len(tw.alts) == 1 {
		got := strings.Join(tw.alts[0].words, " ")
		if got != "long exception" {
			t.Errorf("distinguishing words = %q, want %q", got, "long exception")
		}
	}
}

// TestRunUncovered checks the run rule: the words must appear one after
// another, at positions no licence was aligned onto. Scattered words are
// the file's prose, not the id's phrase.
func TestRunUncovered(t *testing.T) {
	words := []string{"a", "b", "c", "d"}
	none := make([]bool, len(words))
	coveredCD := []bool{false, false, true, true}
	tests := []struct {
		name    string
		covered []bool
		want    []string
		ok      bool
	}{
		{"uncovered run", none, []string{"c"}, true},
		{"uncovered run of two", none, []string{"b", "c"}, true},
		{"scattered words are not a run", none, []string{"a", "c"}, false},
		{"wrong order", none, []string{"c", "b"}, false},
		{"run over the covered mask", coveredCD, []string{"a", "b"}, true},
		{"run on the covered mask", coveredCD, []string{"c", "d"}, false},
		{"run partly covered", coveredCD, []string{"b", "c"}, false},
		{"longer than the file", none, []string{"a", "b", "c", "d", "e"}, false},
		{"nothing wanted", none, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := runUncovered(words, tt.covered, tt.want); got != tt.ok {
				t.Errorf("runUncovered(%v, %v) = %v, want %v", words, tt.want, got, tt.ok)
			}
		})
	}
}
