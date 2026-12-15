// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"slices"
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

// TestBareTextAnswersBothIDs checks a bare licence text answers with both
// ids of the pair, the -only one first: the text says neither only nor
// or-later, so both are claims the file makes, and which one it is can
// only be settled by another file or a human.
func TestBareTextAnswersBothIDs(t *testing.T) {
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
		want := []string{m.recs[i].variant.only, m.recs[i].variant.later}
		if !slices.Equal(got[0].LicenseIds, want) {
			t.Errorf("%v: bare text gave %v, want %v",
				m.recs[i].ids, got[0].LicenseIds, want)
		}
	}
}

// TestOwnGrantAnswersOrLater checks a file that grants a later version in
// its own words, ahead of the licence text, answers the -or-later id
// alone, and that a file holding the licence twice still answers the pair
// and not -or-later: the second copy is licence text, not the file's own
// notice.
func TestOwnGrantAnswersOrLater(t *testing.T) {
	m := sharedMatcher()
	recs := variantRecords(m)
	if len(recs) == 0 {
		t.Fatal("the data holds no record with the -only and -or-later pair")
	}
	checked := 0
	for _, i := range recs {
		text := strings.Join(m.recs[i].texts[0].plain, " ")
		// The grant must name the licence found: its family by the
		// words the data's family table holds and its version number
		// from the id. Both are read from the data, so no licence is
		// named here.
		family, version := idForm(m.recs[i].variant.only)
		licence := "the License"
		for _, fw := range familyOfWord {
			if fw.family == family {
				licence = "the GNU " + strings.ToTitle(fw.word) + " License"
			}
		}
		notice := "Copyright 2026 Some Person. This file is free software: " +
			"you may redistribute it and/or change it under the terms published " +
			"by the Free Software Foundation; either version " + version + " of " +
			licence + ", or (at your option) any later version. " +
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
		pair := []string{m.recs[i].variant.only, m.recs[i].variant.later}
		for _, g := range twice {
			if !slices.Equal(g.LicenseIds, pair) {
				t.Errorf("%v: the text twice over gave %v, want %v per match",
					m.recs[i].ids, g.LicenseIds, pair)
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
	// A file's own notice, in its own words, granting a later version of
	// the licence found. The id is the one the data holds for the pair.
	own := []string{"copyright", "2026", "some", "person", "this", "file",
		"is", "free", "software", "under", "the", "terms", "published",
		"by", "the", "foundation", "either", "version", "2", "of",
		"the", "license", "or", "at", "your", "option", "any", "later", "version"}
	// The same grant for another version, family and no version at all.
	otherVersion := []string{"copyright", "2026", "some", "person", "this",
		"file", "is", "free", "software", "under", "the", "terms",
		"published", "by", "the", "foundation", "either", "version", "3",
		"of", "the", "license", "or", "at", "your", "option", "any",
		"later", "version"}
	lesserFamily := []string{"copyright", "2026", "some", "person", "this",
		"file", "is", "free", "software", "under", "the", "gnu", "lesser",
		"general", "public", "license", "either", "version", "2", "1", "of",
		"the", "license", "or", "at", "your", "option", "any", "later", "version"}
	noVersion := []string{"copyright", "2026", "some", "person", "this",
		"file", "is", "free", "software", "under", "the", "terms",
		"published", "by", "the", "foundation", "or", "at", "your",
		"option", "any", "later", "version"}

	tests := []struct {
		name  string
		words []string
		// id is the -only id of the licence found, as the data holds it.
		id string
		// inside marks the words that are licence text.
		inside []bool
		want   bool
	}{
		{
			name:  "a grant in the file's own words",
			words: own,
			id:    "GPL-2.0-only",
			want:  true,
		},
		{
			name:  "the same words inside licence text",
			words: own,
			id:    "GPL-2.0-only",
			// Everything is licence text lc aligned a licence onto.
			inside: allTrue(len(own)),
			want:   false,
		},
		{
			name:  "the licence's own notice is not the file's",
			words: strings.Fields("preamble " + strings.Join(text[0].words, " ")),
			id:    "GPL-2.0-only",
			want:  false,
		},
		{
			name:  "no grant at all",
			words: []string{"this", "program", "is", "under", "version", "2", "of", "the", "license"},
			id:    "GPL-2.0-only",
			want:  false,
		},
		{
			name:  "a later version with no choice offered",
			words: []string{"see", "the", "any", "later", "version", "of", "the", "license", "for", "more"},
			id:    "GPL-2.0-only",
			want:  false,
		},
		{
			name:  "a grant of another version",
			words: otherVersion,
			id:    "GPL-2.0-only",
			want:  false,
		},
		{
			name:  "a grant of another version, the id at .0",
			words: own,
			id:    "GPL-3.0-only",
			want:  false,
		},
		{
			name:  "a grant naming another family",
			words: lesserFamily,
			id:    "GPL-2.0-only",
			want:  false,
		},
		{
			name:  "a grant of the same family and version",
			words: lesserFamily,
			id:    "LGPL-2.1-only",
			want:  true,
		},
		{
			name:  "a grant with no version number in it",
			words: noVersion,
			id:    "GPL-2.0-only",
			want:  false,
		},
		{
			name:  "an id with no version in it",
			words: own,
			id:    "GPL-only",
			want:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := grantsLater(text, tt.words, tt.inside, tt.id); got != tt.want {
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

// TestVariantIDsOf checks the ids a text match answers for the two
// forms: both when the file states no grant, the -or-later one alone when
// it does.
func TestVariantIDsOf(t *testing.T) {
	v := variantOf([]string{"X-1.0-only", "X-1.0-or-later"})
	if got := v.idsOf(false); !slices.Equal(got, []string{"X-1.0-only", "X-1.0-or-later"}) {
		t.Errorf("idsOf(false) = %v, want [X-1.0-only X-1.0-or-later]", got)
	}
	if got := v.idsOf(true); !slices.Equal(got, []string{"X-1.0-or-later"}) {
		t.Errorf("idsOf(true) = %v, want [X-1.0-or-later]", got)
	}
	if got := (licenceVariant{}).idsOf(true); got != nil {
		t.Errorf("idsOf on no pair = %v, want nothing", got)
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

// TestIDForm checks the family and version read out of an id, from the id
// the data holds and no list of licences.
func TestIDForm(t *testing.T) {
	tests := []struct {
		id          string
		wantFamily  string
		wantVersion string
	}{
		{id: "GPL-2.0-only", wantFamily: "GPL", wantVersion: "2"},
		{id: "GPL-3.0-or-later", wantFamily: "GPL", wantVersion: "3"},
		{id: "LGPL-2.1-only", wantFamily: "LGPL", wantVersion: "2.1"},
		{id: "AGPL-3.0-only", wantFamily: "AGPL", wantVersion: "3"},
		{id: "GFDL-1.3-only", wantFamily: "GFDL", wantVersion: "1.3"},
		{id: "X-only", wantFamily: "X", wantVersion: ""},
		{id: "", wantFamily: "", wantVersion: ""},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			family, version := idForm(tt.id)
			if family != tt.wantFamily || version != tt.wantVersion {
				t.Errorf("idForm(%q) = %q, %q, want %q, %q",
					tt.id, family, version, tt.wantFamily, tt.wantVersion)
			}
		})
	}
}

// TestGrantOfAnotherLicenceStaysOnly checks the fault the grant is read
// against the licence found: a file holding one licence's text and a
// grant of another licence's family or version keeps the pair and never
// answers the -or-later id on its own. The licence and the grant are both
// named here because the fault is about two particular licences; the ids
// lc answers come from the data.
func TestGrantOfAnotherLicenceStaysOnly(t *testing.T) {
	m := sharedMatcher()
	// The record of a licence the data names "Lesser" in its id family
	// and "2.1" in its version, read from the ids and not hardcoded.
	rec := -1
	for _, i := range variantRecords(m) {
		family, version := idForm(m.recs[i].variant.only)
		if grantFamily(strings.Fields("lesser")) == family && version == "2.1" {
			rec = i
			break
		}
	}
	if rec < 0 {
		t.Fatal("the data holds no record with the family and version named")
	}
	text := strings.Join(m.recs[rec].texts[0].plain, " ")
	// A file that grants a later version of another licence: "GPL version
	// 3 or any later version" over a licence of another family and
	// version.
	grant := "This library is free software; you can redistribute it and/or " +
		"modify it under the terms of the GNU General Public License as " +
		"published by the Free Software Foundation; either version 3 of the " +
		"License, or (at your option) any later version.\n\n"
	got := m.guess([]byte(grant + text))
	pair := []string{m.recs[rec].variant.only, m.recs[rec].variant.later}
	for _, g := range got {
		if slices.Contains(g.LicenseIds, m.recs[rec].variant.later) && !slices.Equal(g.LicenseIds, pair) {
			t.Errorf("%v: a grant of another licence turned it into %v, want the text to answer %v",
				m.recs[rec].ids, g.LicenseIds, pair)
		}
	}
}

// TestNoticeGrantsLater is the notice side of the same choice: a notice
// that states the licence in wording the data's header samples do not
// carry, and offers a later version of it in the file's own words. The
// rule reads the same three things as the text side does — a "later
// version" tail, a choice offered before it, and the family and version
// the grant names — and no licence is named.
func TestNoticeGrantsLater(t *testing.T) {
	// The words of a header in the file's own wording, "… the GNU General
	// Public License v.2, or (at your option) any later version …", with
	// the notice's span marked over the part that states the licence.
	own := strings.Fields("copyright 2023 someone this material may be " +
		"redistributed subject to the terms and conditions of the gnu " +
		"general public license v 2 or at your option any later version " +
		"this program is distributed in the hope that it will be useful")
	span := []int{7, 27}
	// The same header spelling the version out.
	spelled := strings.ReplaceAll(strings.Join(own, " "), "v 2 or", "version 2 or")
	// A grant of another version, of another family, and none at all.
	otherVersion := strings.Fields(strings.ReplaceAll(strings.Join(own, " "), "v 2 or", "v 3 or"))
	lesser := strings.Fields(strings.ReplaceAll(strings.Join(own, " "),
		"the gnu general public license", "the gnu lesser general public license"))
	none := strings.Fields(strings.ReplaceAll(strings.Join(own, " "),
		"v 2 or at your option any later version", "v 2"))
	// A grant stated far from the notice: past grantLook words after it.
	far := append(strings.Fields("this material may be redistributed under the gnu general public license v 2"),
		strings.Repeat("x ", 40)+"or at your option any later version")

	tests := []struct {
		name       string
		words      []string
		start, end int
		id         string
		want       bool
	}{
		{name: "a grant in the notice's own words", words: own, start: span[0], end: span[1],
			id: "GPL-2.0-only", want: true},
		{name: "the same grant with the version spelled out", words: strings.Fields(spelled),
			start: span[0], end: span[1], id: "GPL-2.0-only", want: true},
		{name: "a grant of another version", words: otherVersion, start: span[0], end: span[1],
			id: "GPL-2.0-only", want: false},
		{name: "a grant of another family", words: lesser, start: span[0], end: span[1],
			id: "GPL-2.0-only", want: false},
		{name: "the same words under the id of that family", words: lesser,
			start: span[0], end: span[1], id: "LGPL-2.0-only", want: true},
		{name: "that family at another version", words: lesser,
			start: span[0], end: span[1], id: "LGPL-2.1-only", want: false},
		{name: "no grant at all", words: none, start: span[0], end: span[1],
			id: "GPL-2.0-only", want: false},
		{name: "a grant far from the notice", words: far, start: 0, end: 12,
			id: "GPL-2.0-only", want: false},
		{name: "an id with no version in it", words: own, start: span[0], end: span[1],
			id: "GPL-only", want: false},
		{name: "no words at all", words: nil, start: 0, end: 0,
			id: "GPL-2.0-only", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := noticeGrantsLater(tt.words, tt.start, tt.end, tt.id); got != tt.want {
				t.Errorf("noticeGrantsLater() = %v, want %v", got, tt.want)
			}
		})
	}
}
