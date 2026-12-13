// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// spdxLicenceJSON is one file of the SPDX list assets/database is built
// from. Only the two fields this test needs are read.
type spdxLicenceJSON struct {
	LicenseId             string `json:"licenseId"`
	LicenseText           string `json:"licenseText"`
	IsDeprecatedLicenseId bool   `json:"isDeprecatedLicenseId"`
}

func readSpdxLicence(t *testing.T, id string) spdxLicenceJSON {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "assets", "database", "licenses", id+".json"))
	if err != nil {
		t.Fatalf("reading the SPDX text of %s: %v", id, err)
	}
	var lic spdxLicenceJSON
	if err := json.Unmarshal(raw, &lic); err != nil {
		t.Fatalf("parsing %s.json: %v", id, err)
	}
	if lic.LicenseText == "" {
		t.Fatalf("%s.json holds no licence text", id)
	}
	return lic
}

// TestDeprecatedGNUTextsReportOnlyID checks the fault Ben saw on held
// files: a bare GNU licence text, which says neither only nor or-later,
// used to lead with the deprecated bare id ("GPL-2.0"), because that is
// the shortest of the merged record's ids. It reports the -only id
// instead and no deprecated id at all, the alternatives still listed
// beside it (plan 2.5, question 3).
func TestDeprecatedGNUTextsReportOnlyID(t *testing.T) {
	for _, want := range []string{"GPL-2.0-only", "LGPL-2.1-only"} {
		id := strings.TrimSuffix(want, "-only")
		lic := readSpdxLicence(t, id)
		if !lic.IsDeprecatedLicenseId {
			t.Fatalf("%s is not marked deprecated in the SPDX list, so the test proves nothing", id)
		}
		deprecated := sharedMatcher().deprecatedIDs()

		got := sharedMatcher().guess([]byte(lic.LicenseText))
		if len(got) != 1 {
			t.Fatalf("%s text: want one licence, got %v", id, got)
		}
		if len(got[0].LicenseIds) == 0 || got[0].LicenseIds[0] != want {
			t.Errorf("%s text: want %s first, got %v", id, want, got[0].LicenseIds)
		}
		if !slices.Contains(got[0].LicenseIds, want) {
			t.Errorf("%s text: want %s among %v", id, want, got[0].LicenseIds)
		}
		for _, gotID := range got[0].LicenseIds {
			if slices.Contains(deprecated, gotID) {
				t.Errorf("%s text: reports the deprecated id %s: %v", id, gotID, got[0].LicenseIds)
			}
		}
	}
}

// deprecatedIDs is the set of ids the built database marks deprecated,
// for the tests to check an answer against.
func (m *licenceMatcher) deprecatedIDs() []string {
	var out []string
	for _, rec := range m.recs {
		out = append(out, rec.deprecated...)
	}
	return out
}

// TestAnswerIDsDropsDeprecated checks the rule on its own: a merged
// record answers under its current ids, and a record whose every id is
// deprecated still answers under them, because a missing answer is worse
// than an old name.
func TestAnswerIDsDropsDeprecated(t *testing.T) {
	tests := []struct {
		name       string
		ids        []string
		deprecated []string
		want       []string
	}{
		{"no deprecation", []string{"Apache-2.0"}, nil, []string{"Apache-2.0"}},
		{"bare id out", []string{"GPL-2.0-only", "GPL-2.0-or-later", "GPL-2.0"},
			[]string{"GPL-2.0"}, []string{"GPL-2.0-only", "GPL-2.0-or-later"}},
		{"several out", []string{"GPL-3.0+", "GPL-3.0-only", "GPL-3.0-or-later", "GPL-3.0"},
			[]string{"GPL-3.0+", "GPL-3.0"}, []string{"GPL-3.0-only", "GPL-3.0-or-later"}},
		{"all deprecated", []string{"Nunit"}, []string{"Nunit"}, []string{"Nunit"}},
		{"deprecated id not in the record", []string{"MIT"}, []string{"GPL-2.0"}, []string{"MIT"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := answerIDs(tt.ids, tt.deprecated)
			if !slices.Equal(got, tt.want) {
				t.Errorf("answerIDs(%v, %v) = %v, want %v", tt.ids, tt.deprecated, got, tt.want)
			}
		})
	}
}
