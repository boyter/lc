// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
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
	licenses := loadLicenses()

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
	licenses := loadLicenses()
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
	licenses := loadLicenses()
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
	licenses := loadLicenses()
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
