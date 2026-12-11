// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"testing"
)

// Represents what the JSON looks like on disk enough for loading
type LicenseJson struct {
	LicenseTexts []string `json:"licenseTexts"`
	LicenseIds   []string `json:"licenseIds"`
}

func loadLicences() []LicenseJson {
	// The embedded database is the same file as database_keywords.json, so
	// reuse the shared guesser's already loaded data instead of parsing the
	// database a second time.
	licenses := make([]LicenseJson, 0, len(sharedGuesser().Database))
	for _, l := range sharedGuesser().Database {
		licenses = append(licenses, LicenseJson{
			LicenseTexts: l.LicenseTexts,
			LicenseIds:   l.LicenseIds,
		})
	}
	return licenses
}

// Simple test to ensure that the stuff we are about to load actually works as we expect
func TestKeywordCommonDatabase(t *testing.T) {
	lg := testGuesser(true, false, true)
	licenses := loadLicences()
	fail := 0
	pass := 0

	for _, l := range licenses {
		if len(l.LicenseTexts) == 0 || len(l.LicenseIds) == 0 {
			continue
		}
		guesses := lg.KeyWordGuessLicence([]byte(l.LicenseTexts[0]))

		if len(guesses) == 0 {
			fail++
			t.Error("expected", l.LicenseIds[0])
			continue
		}

		if !ContainsString(guesses[0].LicenseIds, l.LicenseIds) {
			t.Error("expected", l.LicenseIds[0], "got", guesses[0].LicenseIds[0])
			fail++
		} else {
			pass++
		}
	}

	if fail != 0 {
		t.Error(pass, "passes")
		t.Error(fail, "fails")
	}
}
