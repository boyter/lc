// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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
