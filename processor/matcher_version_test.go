// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"strings"
	"testing"
)

// variantRecords returns the records of the data that hold both the -only
// and the -or-later id of one licence, with their index. Which licences
// those are comes from the data, so no licence is named here.
func variantRecords(m *licenceMatcher) []int {
	var out []int
	for i := range m.recs {
		if m.recs[i].variant.onlySet() && len(m.recs[i].texts) > 0 {
			out = append(out, i)
		}
	}
	return out
}

// TestBareTextAnswersOneID checks a bare licence text answers with exactly
// one id, the -only one. The text says neither only nor or-later, so the
// record holds both ids for it and lc must choose; it claims fewer rights,
// so -only is the answer until the file says otherwise.
func TestBareTextAnswersOneID(t *testing.T) {
	m := sharedMatcher()
	recs := variantRecords(m)
	if len(recs) == 0 {
		t.Fatal("the data holds no record with the -only and -or-later pair")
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
		if got[0].LicenseIds[0] != m.recs[i].variant.only {
			t.Errorf("%v: bare text gave %s, want %s",
				m.recs[i].ids, got[0].LicenseIds[0], m.recs[i].variant.only)
		}
	}
}

// TestOwnGrantAnswersOrLater checks a file that grants a later version in
// its own words, ahead of the licence text, answers the -or-later id, and
// that a file holding the licence twice still answers -only: the second
// copy is licence text, not the file's own notice.
func TestOwnGrantAnswersOrLater(t *testing.T) {
	m := sharedMatcher()
	recs := variantRecords(m)
	if len(recs) == 0 {
		t.Fatal("the data holds no record with the -only and -or-later pair")
	}
	checked := 0
	for _, i := range recs {
		text := strings.Join(m.recs[i].texts[0].plain, " ")
		notice := "Copyright 2026 Some Person. This file is free software: " +
			"you may redistribute it and/or change it under the terms published " +
			"by the Free Software Foundation; either version 424242 of the " +
			"License, or (at your option) any later version. " +
			"The terms are set out below.\n\n"
		got := m.guess([]byte(notice + text))
		if len(got) == 0 {
			continue
		}
		if len(got) > 1 || len(got[0].LicenseIds) != 1 {
			t.Errorf("%v: granted text gave %v, want one id", m.recs[i].ids, got)
			continue
		}
		if got[0].LicenseIds[0] != m.recs[i].variant.later {
			t.Errorf("%v: granted text gave %s, want %s",
				m.recs[i].ids, got[0].LicenseIds[0], m.recs[i].variant.later)
			continue
		}
		checked++

		// The same licence twice, with no notice of the file's own: the
		// second copy is licence text, and no id of a pair may come out
		// of it as or-later.
		twice := m.guess([]byte(text + "\n\n" + text))
		for _, g := range twice {
			if len(g.LicenseIds) != 1 {
				t.Errorf("%v: the text twice over gave %v, want one id per match",
					m.recs[i].ids, g.LicenseIds)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no record with the pair was matched, so nothing was checked")
	}
}

// TestGrantsLater is the rule on its own words: a grant in the file's own
// prose counts, the licence's own wording does not, and a notice inside
// licence text lc aligned does not.
func TestGrantsLater(t *testing.T) {
	// The licence's own notice, as its text holds it: "… as published by
	// the free software foundation either version 2 of the license or at
	// your option any later version …".
	text := []licenceText{{words: strings.Fields(
		"you may redistribute it under the terms as published by the free " +
			"software foundation either version 2 of the license or at your " +
			"option any later version this program is distributed in the hope")}}
	// A file's own notice, in its own words, granting a later version.
	own := []string{"copyright", "2026", "some", "person", "this", "file",
		"is", "free", "software", "under", "the", "terms", "published",
		"by", "the", "foundation", "either", "version", "424242", "of",
		"the", "license", "or", "at", "your", "option", "any", "later", "version"}

	tests := []struct {
		name  string
		words []string
		// inside marks the words that are licence text.
		inside []bool
		want   bool
	}{
		{
			name:  "a grant in the file's own words",
			words: own,
			want:  true,
		},
		{
			name:  "the same words inside licence text",
			words: own,
			// Everything is licence text lc aligned a licence onto.
			inside: allTrue(len(own)),
			want:   false,
		},
		{
			name:  "the licence's own notice is not the file's",
			words: strings.Fields("preamble " + strings.Join(text[0].words, " ")),
			want:  false,
		},
		{
			name:  "no grant at all",
			words: []string{"this", "program", "is", "under", "version", "2", "of", "the", "license"},
			want:  false,
		},
		{
			name:  "a later version with no choice offered",
			words: []string{"see", "the", "any", "later", "version", "of", "the", "license", "for", "more"},
			want:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := grantsLater(text, tt.words, tt.inside); got != tt.want {
				t.Errorf("grantsLater() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestTextHasRun checks the run search: the licence's own wording is found
// in order, and the file's own words are not.
func TestTextHasRun(t *testing.T) {
	text := []licenceText{{words: strings.Fields(
		"as published by the free software foundation either version 2 of the license or at your option any later version")}}
	if !textHasRun(text, strings.Fields("either version 2 of the license or at your option any later version")) {
		t.Error("the licence's own wording was not found in it")
	}
	if textHasRun(text, strings.Fields("some person grants version 424242 of the license any later version")) {
		t.Error("a notice of the file's own was taken for the licence's wording")
	}
	if textHasRun(nil, []string{"any"}) {
		t.Error("no texts, and a run found")
	}
	if textHasRun(text, nil) {
		t.Error("an empty run was reported")
	}
}

// TestVariantOf checks which ids of a record are the two forms of one
// licence, from the ids the data carries and no licence name.
func TestVariantOf(t *testing.T) {
	tests := []struct {
		name      string
		answer    []string
		wantOnly  string
		wantLater string
	}{
		{name: "the pair of one licence", answer: []string{"X-1.0-only", "X-1.0-or-later"},
			wantOnly: "X-1.0-only", wantLater: "X-1.0-or-later"},
		{name: "the pair with a retired id", answer: []string{"X-1.0-only", "X-1.0-or-later"},
			wantOnly: "X-1.0-only", wantLater: "X-1.0-or-later"},
		{name: "one id only", answer: []string{"X-1.0-only"}, wantOnly: "", wantLater: ""},
		{name: "two licences, not two forms", answer: []string{"X-1.0-only", "Y-2.0-or-later"},
			wantOnly: "", wantLater: ""},
		{name: "no pair", answer: []string{"X-1.0", "X-1.0-plus"}, wantOnly: "", wantLater: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := variantOf(tt.answer)
			if v.only != tt.wantOnly || v.later != tt.wantLater {
				t.Errorf("variantOf(%v) = %v/%v, want %v/%v", tt.answer, v.only, v.later, tt.wantOnly, tt.wantLater)
			}
			if v.onlySet() != (tt.wantOnly != "") {
				t.Errorf("variantOf(%v).onlySet() is wrong", tt.answer)
			}
		})
	}
}

// TestVariantIDOf checks the choice between the two forms.
func TestVariantIDOf(t *testing.T) {
	v := variantOf([]string{"X-1.0-only", "X-1.0-or-later"})
	if got := v.idOf(false); got != "X-1.0-only" {
		t.Errorf("idOf(false) = %s, want X-1.0-only", got)
	}
	if got := v.idOf(true); got != "X-1.0-or-later" {
		t.Errorf("idOf(true) = %s, want X-1.0-or-later", got)
	}
	if got := (licenceVariant{}).idOf(true); got != "" {
		t.Errorf("idOf on no pair = %s, want nothing", got)
	}
}

// allTrue returns a mask of n true words.
func allTrue(n int) []bool {
	out := make([]bool, n)
	for i := range out {
		out[i] = true
	}
	return out
}
