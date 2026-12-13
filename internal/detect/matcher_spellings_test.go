// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"strings"
	"testing"
)

// The tests of the name spellings TO-FIX asks for: the CC0 human
// readable waiver as notice data, and the licences named in the
// spellings files really use — "version 2.0 of the Apache License",
// "GNU AGPLv3", "GPLv3", "LGPLv2.1", "Attribution-NonCommercial".
// Every spelling still carries its version: a name without one states
// nothing, as before.

// idsOf returns the ids of the matches of one Detect run.
func idsOf(got Detection) []string {
	var out []string
	for _, m := range got.Matches {
		out = append(out, m.LicenseIDs...)
	}
	return out
}

func hasID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

// TestCC0WaiverREADME checks the CC0 badge and waiver READMEs: the
// sentence CC0's own site gives people to write, which SPDX's CC0-1.0
// text does not hold, is CC0-1.0's notice data.
func TestCC0WaiverREADME(t *testing.T) {
	body := "# Awesome thing\n\nA list of awesome things.\n\n## License\n\n" +
		"[![CC0](http://i.creativecommons.org/p/zero/1.0/88x31.png)](http://creativecommons.org/publicdomain/zero/1.0/)\n\n" +
		"To the extent possible under law, Jane Doe has waived all copyright and related or neighboring rights to this work.\n"
	got := testDetector().Detect("README.md", []byte(body))
	ids := idsOf(got)
	if !hasID(ids, "CC0-1.0") {
		t.Fatalf("want CC0-1.0, got %v (%+v)", ids, got.Matches)
	}
	for _, m := range got.Matches {
		if m.Score > 60 {
			t.Errorf("a README claim scores at most 60, got %v", m.Score)
		}
	}
}

// TestNameSpellings checks the versions written the way files write
// them: glued onto the stem ("AGPLv3"), a version at the front of the
// name ("version 2.0 of the Apache License") and words joined where
// the SPDX name holds them apart ("Attribution-NonCommercial"). Only
// in a licence file: a licence file states one licence and nothing
// else, while a README's prose names other things' licences, which
// TestNameSpellingsInAREADME checks.
func TestNameSpellings(t *testing.T) {
	cases := []struct {
		name, file, body, want string
		notWant                []string
	}{
		{"AGPLv3", "LICENSE", "This project is licensed under GNU AGPLv3.\n", "AGPL-3.0-only", nil},
		{"GPLv3", "LICENSE", "The license is GPLv3 for all parts.\n", "GPL-3.0-only", nil},
		{"GPLv2", "LICENSE", "This code is released under the GPLv2 license.\n", "GPL-2.0-only", nil},
		{"LGPLv2.1", "LICENSE", "Licensed under LGPLv2.1 or later.\n", "LGPL-2.1-only",
			[]string{"LGPL-2.0-only"}},
		{"version at the front", "LICENSE",
			"This project is released under version 2.0 of the Apache License.\n", "Apache-2.0", nil},
		{"joined words", "LICENSE",
			"Licensed under a Creative Commons Attribution-NonCommercial 4.0 International License.\n",
			"CC-BY-NC-4.0", nil},
		{"bare glued version", "LICENSE", "License: GPLv3\n", "GPL-3.0-only", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := testDetector().Detect(c.file, []byte(c.body))
			ids := idsOf(got)
			if !hasID(ids, c.want) {
				t.Fatalf("want %s, got %v", c.want, ids)
			}
			for _, bad := range c.notWant {
				if hasID(ids, bad) {
					t.Errorf("got %s too: %v", bad, ids)
				}
			}
		})
	}
}

// TestNameSpellingsInAREADME checks the spellings are not read in a
// README, whose prose names licences that are not the project's own.
// Every body here is a line a real project's README carries about
// something other than its own licence: a dependency's, a logo's, a
// badge's. A README still gets what the SPDX names state as the data
// writes them (TestCC0WaiverREADME) and what it states by notice.
func TestNameSpellingsInAREADME(t *testing.T) {
	cases := []struct{ name, body string }{
		// AR.js's README, on jsartoolkit5.
		{"a dependency's licence", "# Licenses\n\nIt is all open source ! jsartoolkit5 is under LGPLv3 license.\n"},
		// rubocop's README, on its logo.
		{"a logo's licence", "## Logo\n\nThe logo is licensed under a\n" +
			"[Creative Commons Attribution-NonCommercial 4.0 International License](http://creativecommons.org/licenses/by-nc/4.0/).\n"},
		// syncthing's README, on its own code, which the labels do
		// not carry for a README.
		{"the project's own, glued", "## License\n\nAll code is licensed under the [MPLv2 License][7].\n"},
		// ijkplayer's README, on itself, against its own label.
		{"the project's own, versioned", "# Thing\n\nLicensed under LGPLv2.1 or later\n"},
		{"a bare glued id", "# Thing\n\nLicense: GPLv3\n"},
		{"a version at the front", "# Thing\n\nThis project is released under version 2.0 of the Apache License.\n"},
		{"joined words", "# Thing\n\nLicensed under a Creative Commons Attribution-ShareAlike 4.0 International License.\n"},
		{"the SPDX name, no version", "# Thing\n\n## License\n\nGNU Affero General Public License\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := testDetector().Detect("README.md", []byte(c.body))
			if len(got.Matches) != 0 {
				t.Errorf("a README spelling should answer nothing, got %v (%+v)", idsOf(got), got.Matches)
			}
		})
	}
}

// TestGluedSpellingWithoutVersionStatesNothing checks a spelling of
// the stem with no version on it says nothing, as a name without a
// version never did. Both files are asked: a licence file, where the
// spellings are read at all, and a README, where none are.
func TestGluedSpellingWithoutVersionStatesNothing(t *testing.T) {
	for _, body := range []string{
		"# Thing\n\n## License\n\nGNU AGPL\n",
		"# Thing\n\n## License\n\nReleased under version 2.0 of the\n",
		"# Thing\n\nLicense\n\nversion of the Apache\n",
		"GNU AGPL\n",
		"This code is released under version 2.0 of the\n",
		"version of the Apache\n",
	} {
		for _, file := range []string{"README.md", "LICENSE"} {
			got := testDetector().Detect(file, []byte(body))
			if len(got.Matches) != 0 {
				t.Errorf("%s: a name without a version should answer nothing, got %v (%+v)",
					file, idsOf(got), got.Matches)
			}
		}
	}
}

// TestVersionAfterSpellingIsNotStray checks "LGPLv2.1" is LGPL-2.1
// and not LGPL-2.0 with a stray 1: the digits after the glued version
// belong to the version, so LGPL-2.0's spelling "lgpl v 2" is not
// mentioned by "licensed under lgplv2 1".
func TestVersionAfterSpellingIsNotStray(t *testing.T) {
	m := sharedMatcher()
	toks := strings.Fields(LcCleanText("licensed under lgplv2 1"))
	var lgpl20, lgpl21 int
	for i := range m.recs {
		switch {
		case hasID(m.recs[i].ids, "LGPL-2.0-only"):
			lgpl20 = i
		case hasID(m.recs[i].ids, "LGPL-2.1-only"):
			lgpl21 = i
		}
	}
	for i := range m.recs {
		for _, ne := range nameEntriesFor(m, i) {
			start, _ := m.nameStated(toks, ne, true)
			if i == lgpl20 && start >= 0 {
				t.Errorf("LGPL-2.0 stated by \"lgplv2 1\": %v", ne.toks)
			}
			if i == lgpl21 && start < 0 {
				t.Errorf("LGPL-2.1 not stated by \"lgplv2 1\": %v", ne.toks)
			}
		}
	}
}

// nameEntriesFor returns the name entries of one record.
func nameEntriesFor(m *licenceMatcher, rec int) []nameEntry {
	var out []nameEntry
	for _, ne := range m.nameEntries {
		if ne.rec == rec {
			out = append(out, ne)
		}
	}
	return out
}
