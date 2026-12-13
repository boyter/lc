// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDedupeStrings(t *testing.T) {
	got := dedupeStrings([]string{"b", "b", "a"})
	if len(got) != 2 || got[0] != "b" || got[1] != "a" {
		t.Errorf("got %v", got)
	}
	got = dedupeStrings(nil)
	if got != nil {
		t.Errorf("nil in, nil out, got %v", got)
	}
}

// writeLicence puts one SPDX JSON file under licenses/ in a new
// directory and returns that directory, for loadLicenses to read.
func writeLicence(t *testing.T, dir string, src srcLicence) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "licenses"), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "licenses", src.LicenseId+".json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestMergedRecordTakesOnlyItsOwnDeprecatedIds is the merge bug: the
// ids a record answers for are the ones whose text it holds, so a
// deprecated id travels with the text it was deprecated on and no
// further. The loop that gathers the flags of the merged records used to
// test the record it was filling in rather than the record it was
// reading, which is true of every record, so every deprecated id in the
// whole database landed on every merged record and a record of one text
// was left answering for ids of another.
func TestMergedRecordTakesOnlyItsOwnDeprecatedIds(t *testing.T) {
	const shared = "This is the text one licence shares under two ids.\n"
	const other = "This is the text of another licence altogether.\n"

	dir := t.TempDir()
	writeLicence(t, dir, srcLicence{LicenseId: "Shared-1.0", LicenseText: shared,
		IsDeprecatedLicenseId: true})
	writeLicence(t, dir, srcLicence{LicenseId: "Shared-1.0-only", LicenseText: shared})
	writeLicence(t, dir, srcLicence{LicenseId: "Other-1.0", LicenseText: other,
		IsDeprecatedLicenseId: true})

	t.Chdir(dir)
	licenses, err := loadLicenses(filepath.Join(dir, "licenses"))
	if err != nil {
		t.Fatal(err)
	}

	var merged, plain []licenceRecord
	for _, lic := range licenses {
		switch {
		case len(lic.licenseIds) > 1:
			merged = append(merged, lic)
		default:
			plain = append(plain, lic)
		}
	}
	if len(merged) != 1 {
		t.Fatalf("want one merged record, got %d: %+v", len(merged), idsOfAll(licenses))
	}
	if len(plain) != 1 {
		t.Fatalf("want one record of its own, got %d: %+v", len(plain), idsOfAll(licenses))
	}

	got := merged[0].deprecated
	if len(got) != 1 || !got["Shared-1.0"] {
		t.Errorf("the merged record answers for %v, want only Shared-1.0 deprecated", got)
	}
	if len(plain[0].deprecated) != 1 || !plain[0].deprecated["Other-1.0"] {
		t.Errorf("the other record answers for %v, want only Other-1.0 deprecated", plain[0].deprecated)
	}

	// And the same through to what is written out.
	out := buildDatabase(licenses)
	for _, rec := range out {
		switch rec.LicenseIds[0] {
		case "Shared-1.0", "Shared-1.0-only":
			if len(rec.Deprecated) != 1 || rec.Deprecated[0] != "Shared-1.0" {
				t.Errorf("record %v says %v is deprecated, want only Shared-1.0", rec.LicenseIds, rec.Deprecated)
			}
		default:
			if len(rec.Deprecated) != 1 || rec.Deprecated[0] != "Other-1.0" {
				t.Errorf("record %v says %v is deprecated, want only Other-1.0", rec.LicenseIds, rec.Deprecated)
			}
		}
	}
}

// idsOfAll lists the ids of every record, for the failure messages.
func idsOfAll(licenses []licenceRecord) []string {
	var out []string
	for _, lic := range licenses {
		out = append(out, lic.licenseIds...)
	}
	return out
}

// TestDerivedPhraseSharedByTwoRecordsBelongsToNeither is the TO-FIX item:
// the drop rule of buildNotices had no test. A derived notice is the head
// of a licence's own text; when another record's text holds every 3-word
// sequence of that head, the head is a notice one record shares with the
// other and belongs to neither, so both records are left without a
// derived notice rather than one of them answering with a phrase that is
// not its own. Here the two texts are the same for their whole head and
// part again, and diverge only after the notice would end.
func TestDerivedPhraseSharedByTwoRecordsBelongsToNeither(t *testing.T) {
	// The head runs past the 60 words a derived notice takes, so the two
	// notices are the same words and the texts diverge after them.
	const head = "Permission is granted to use copy modify and distribute this " +
		"software and its documentation for any purpose without fee, provided that " +
		"the notice above appears in all copies and in supporting documentation, " +
		"and that the name of the author or of any contributor not be used in " +
		"advertising or publicity pertaining to distribution of the work without " +
		"specific written prior permission from the author named above."
	const tailA = "Licence alpha goes on to say a great deal more about the " +
		"warranty of the merchantable quality and the fitness for a particular " +
		"purpose of the work it covers, at some length indeed."
	const tailB = "Licence beta goes on to say a great deal more about the " +
		"liability of the author for any claim damages or other liability arising " +
		"from the use of the work it covers, at some length indeed."

	dir := t.TempDir()
	writeLicence(t, dir, srcLicence{LicenseId: "Alpha-1.0", LicenseText: head + "\n\n" + tailA})
	writeLicence(t, dir, srcLicence{LicenseId: "Beta-1.0", LicenseText: head + "\n\n" + tailB})

	t.Chdir(dir)
	licenses, err := loadLicenses(filepath.Join(dir, "licenses"))
	if err != nil {
		t.Fatal(err)
	}
	if len(licenses) != 2 {
		t.Fatalf("want two records, got %d: %+v", len(licenses), idsOfAll(licenses))
	}
	buildNotices(licenses)
	for _, lic := range licenses {
		for _, h := range lic.headerOut {
			t.Errorf("record %v kept the derived notice %q that both records share",
				lic.licenseIds, strings.Join(h.Words[:min(8, len(h.Words))], " "))
		}
	}
}

// TestDerivedPhraseNearTwinsBelongToNeither is the other half of the drop
// rule: two notices of the data that are the same notice, sharing all but
// a word or two of their 3-word sequences, belong to neither record. Here
// the two texts differ in their first word, so neither text holds every
// sequence of the other's notice, and the notices meet on the pairwise
// share instead.
func TestDerivedPhraseNearTwinsBelongToNeither(t *testing.T) {
	const body = " hereby grants to any person obtaining a copy of this software " +
		"and associated documentation files the rights to use copy modify and " +
		"merge the work without fee and to permit persons the work is furnished " +
		"to to do the same in the terms set out below in this licence text."

	dir := t.TempDir()
	writeLicence(t, dir, srcLicence{LicenseId: "Alpha-1.0", LicenseText: "Alpha " + body})
	writeLicence(t, dir, srcLicence{LicenseId: "Beta-1.0", LicenseText: "Beta " + body})

	t.Chdir(dir)
	licenses, err := loadLicenses(filepath.Join(dir, "licenses"))
	if err != nil {
		t.Fatal(err)
	}
	if len(licenses) != 2 {
		t.Fatalf("want two records, got %d: %+v", len(licenses), idsOfAll(licenses))
	}
	buildNotices(licenses)
	for _, lic := range licenses {
		for _, h := range lic.headerOut {
			t.Errorf("record %v kept the derived notice %q that is the other record's notice too",
				lic.licenseIds, strings.Join(h.Words[:min(8, len(h.Words))], " "))
		}
	}
}

// TestDerivedPhraseOfOneRecordAloneIsKept is the other half of the rule:
// a record whose head no other record holds keeps its derived notice, so
// the drop rule does not drop everything.
func TestDerivedPhraseOfOneRecordAloneIsKept(t *testing.T) {
	const head = "Permission is granted to use copy modify and distribute this " +
		"software and its documentation for any purpose without fee."
	const tailA = "Licence alpha continues with its own terms about the warranty " +
		"of the merchantable quality and the fitness for a particular purpose of the work."
	const other = "A completely different licence speaks of the redistribution " +
		"and the conditions under which the source and the binary forms may be shared."

	dir := t.TempDir()
	writeLicence(t, dir, srcLicence{LicenseId: "Alpha-1.0", LicenseText: head + "\n\n" + tailA})
	writeLicence(t, dir, srcLicence{LicenseId: "Other-1.0", LicenseText: other})

	t.Chdir(dir)
	licenses, err := loadLicenses(filepath.Join(dir, "licenses"))
	if err != nil {
		t.Fatal(err)
	}
	buildNotices(licenses)
	var kept bool
	for _, lic := range licenses {
		if lic.licenseIds[0] == "Alpha-1.0" && len(lic.headerOut) > 0 {
			kept = true
		}
	}
	if !kept {
		t.Errorf("the record whose head no other record holds lost its derived notice")
	}
}

// TestLoadLicensesStopsOnTheFirstError checks step 6 of plan 4.1: the
// builder used to carry on past a file it could not read and write a
// database of whatever it did read. Every kind of bad input must now stop
// it, and name the file.
func TestLoadLicensesStopsOnTheFirstError(t *testing.T) {
	const good = "This is the text of a licence nobody has retired.\n"

	cases := []struct {
		name string
		// write adds the files of the case to dir.
		write func(t *testing.T, dir string)
		want  string // what the error must say
	}{
		{"no-directory", func(t *testing.T, _ string) {}, "run scripts/fetch_spdx.sh first"},
		{"broken-json", func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "licenses", "Broken.json"), []byte("{not json"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, "Broken.json"},
		{"no-id", func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "licenses", "NoId.json"), []byte(`{"licenseText":"x"}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}, "NoId.json: no licenseId"},
		{"no-text", func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "licenses", "NoText.json"), []byte(`{"licenseId":"No-Text"}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}, "NoText.json: no licenseText"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeLicence(t, dir, srcLicence{LicenseId: "Good-1.0", LicenseText: good})
			tc.write(t, dir)
			if tc.name == "no-directory" {
				if err := os.RemoveAll(filepath.Join(dir, "licenses")); err != nil {
					t.Fatal(err)
				}
			}
			_, err := loadLicenses(filepath.Join(dir, "licenses"))
			if err == nil {
				t.Fatalf("want an error naming %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

// TestLoadExceptionsStopsOnTheFirstError is the same for the exception
// list the detector reads.
func TestLoadExceptionsStopsOnTheFirstError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Bad.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadExceptions(dir); err == nil || !strings.Contains(err.Error(), "Bad.json") {
		t.Errorf("want an error naming Bad.json, got %v", err)
	}

	empty := t.TempDir()
	if _, err := loadExceptions(empty); err == nil {
		t.Error("want an error when there are no exceptions at all")
	}
}

// TestMergeRetiredIdsFoldsARetiredText checks the fold that keeps the
// GPL-3.0 family answerable: a licence whose every id SPDX has retired
// joins the licence whose text it is, and a current licence is never
// folded into another.
func TestMergeRetiredIdsFoldsARetiredText(t *testing.T) {
	// longBody is a licence long enough that one word at its end barely
	// moves the share of its 3-word sequences.
	const longBody = "The licence text runs on for a good many words so that a single word at the end of it " +
		"is a very small part indeed of all the sequences of three words it holds together."
	retired := licenceRecord{
		licenseIds: []string{"Old-1.0+"},
		texts:      []string{longBody + " retired"},
		deprecated: map[string]bool{"Old-1.0+": true},
		names:      map[string]string{"Old-1.0+": "Old One"},
	}
	current := licenceRecord{
		licenseIds: []string{"New-1.0"},
		texts:      []string{longBody + " current"},
		names:      map[string]string{"New-1.0": "New One"},
	}
	other := licenceRecord{
		licenseIds: []string{"Apart-1.0"},
		texts:      []string{"A licence of quite a different shape and length, with words of its own that no other record holds at all."},
	}

	got, err := mergeRetiredIds([]licenceRecord{retired, current, other})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want the retired record folded into the current one, got %d records: %v", len(got), idsOfAll(got))
	}
	found := false
	for _, rec := range got {
		if !Contains(rec.licenseIds, "Old-1.0+") {
			continue
		}
		found = true
		if !Contains(rec.licenseIds, "New-1.0") {
			t.Errorf("Old-1.0+ went to %v, not to a record with a current id", rec.licenseIds)
		}
		if !rec.deprecated["Old-1.0+"] {
			t.Errorf("the record %v does not say Old-1.0+ is retired", rec.licenseIds)
		}
		if rec.names["Old-1.0+"] != "Old One" {
			t.Errorf("the name of the retired id went missing: %v", rec.names)
		}
		if rec.texts[0] != longBody+" current" {
			t.Errorf("the record kept the retired text, not the current one")
		}
	}
	if !found {
		t.Errorf("Old-1.0+ is in no record: %v", idsOfAll(got))
	}
}

// TestMergeRetiredIdsLeavesCurrentLicencesAlone checks the other half: a
// licence that still answers for a current id is never folded, however
// near its text is to another's.
func TestMergeRetiredIdsLeavesCurrentLicencesAlone(t *testing.T) {
	const head = "The licence text runs on for a good many words here."
	a := licenceRecord{
		licenseIds: []string{"Twin-1.0-only"},
		texts:      []string{head + " One word differs here."},
	}
	b := licenceRecord{
		licenseIds: []string{"Twin-1.0-or-later"},
		texts:      []string{head + " One word differs there."},
	}
	got, err := mergeRetiredIds([]licenceRecord{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Errorf("two current licences were folded into one: %v", idsOfAll(got))
	}
}

// TestIdListSourceAndVersionFile check the version record the fetch
// script writes and the generated file built from it.
func TestIdListSourceAndVersionFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "spdx-version")
	if err := os.WriteFile(path, []byte("# a comment\nversion=3.29.0\nreleaseDate=2026-09-16\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v, err := readVersionFile(path)
	if err != nil || v != "3.29.0" {
		t.Fatalf("readVersionFile = %q, %v", v, err)
	}
	if _, err := readVersionFile(filepath.Join(dir, "nope")); err == nil {
		t.Error("want an error when there is no version record")
	}
	if err := os.WriteFile(path, []byte("releaseDate=2026-09-16\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readVersionFile(path); err == nil {
		t.Error("want an error when the record holds no version")
	}

	src := idListSource("3.29.0",
		[]licenceRecord{{licenseIds: []string{"MIT"}, texts: []string{"x"}},
			{licenseIds: []string{"Apache-2.0"}, texts: []string{"y"}}},
		[]string{"GCC-exception-3.1", "LLVM-exception"})
	for _, want := range []string{"package processor", `const spdxLicenceDataVersion = "3.29.0"`, `"Apache-2.0"`, `"LLVM-exception"`, "DO NOT EDIT"} {
		if !strings.Contains(src, want) {
			t.Errorf("the generated file does not hold %q", want)
		}
	}
}

// Contains reports whether a slice holds a string.
func Contains(hay []string, needle string) bool {
	for _, s := range hay {
		if s == needle {
			return true
		}
	}
	return false
}

// TestRequiredHead checks the second shape of a text whose template
// makes most of itself optional: the words before the big optional
// block are baked as a text of their own, so a file holding only that
// part can be proposed. A text without such a block keeps one shape, and
// a block too small or too near the head bakes nothing.
func TestRequiredHead(t *testing.T) {
	n := 200
	words := make([]string, n)
	for i := range words {
		words[i] = fmt.Sprintf("w%d", i)
	}
	marks := strings.Repeat(".", n)

	// One block covering 150 of the 200 words, after fifty required
	// ones.
	head, ok := requiredHead(words, marks, [][2]int{{0, 2}, {50, 200}})
	if !ok {
		t.Fatal("a text with a block of 75% must be baked a second time")
	}
	if len(head.Words) != 50 || head.Words[0] != "w0" || head.Words[49] != "w49" {
		t.Errorf("want the fifty words before the block, got %d words", len(head.Words))
	}
	if head.Harm != strings.Repeat(".", 50) {
		t.Errorf("the marks must line up with the words, got %q", head.Harm)
	}
	if head.Opt != nil {
		t.Errorf("the head is required words only, got opt %v", head.Opt)
	}

	// No block big enough: one text only.
	if _, ok := requiredHead(words, marks, [][2]int{{0, 2}, {50, 140}}); ok {
		t.Error("a block of 45% must not bake a second text")
	}
	// The block starts the text: nothing to bake.
	if _, ok := requiredHead(words, marks, [][2]int{{0, 160}}); ok {
		t.Error("a block from the head leaves no required head")
	}
	// Too little of the text before the block.
	if _, ok := requiredHead(words, marks, [][2]int{{30, 200}}); ok {
		t.Error("a head of thirty words is below the floor")
	}
	// No blocks at all.
	if _, ok := requiredHead(words, marks, nil); ok {
		t.Error("a text with no optional block keeps one shape")
	}
}

// TestLGPLThreeZeroTextHoldsTwoShapes pins the data fact the LGPL fix
// stands on: the 3.29.0 LGPL-3.0-only text is one text whose template
// makes most of it optional (the incorporated GPL body), and the record
// is baked both with and without that block, so a file holding only the
// LGPL part answers the licence.
func TestLGPLThreeZeroTextHoldsTwoShapes(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("licenses", "LGPL-3.0-only.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "licenses"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "licenses", "LGPL-3.0-only.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	licenses, err := loadLicenses(filepath.Join(dir, "licenses"))
	if err != nil {
		t.Fatal(err)
	}
	built := buildDatabase(licenses)
	if len(built) != 1 {
		t.Fatalf("want one record, got %d", len(built))
	}
	if len(built[0].Texts) != 2 {
		t.Fatalf("want the text baked twice, got %d texts", len(built[0].Texts))
	}
	full, head := built[0].Texts[0], built[0].Texts[1]
	if len(full.Words) <= len(head.Words) {
		t.Fatalf("the head must be shorter than the whole text: %d and %d", len(head.Words), len(full.Words))
	}
	optional := 0
	for _, r := range full.Opt {
		optional += r[1] - r[0]
	}
	if float64(optional)/float64(len(full.Words)) < bigOptionalShare {
		t.Errorf("the whole text is no longer mostly optional: %d of %d", optional, len(full.Words))
	}
	for i := range head.Words {
		if head.Words[i] != full.Words[i] {
			t.Fatalf("the head must be the words before the block, word %d differs", i)
		}
	}
}
