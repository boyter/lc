// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestNotEvilRuleLicences checks the issue #36 fix end to end through the
// matcher: MIT and JSON are told apart by the "not evil" sentence.
func TestNotEvilRuleLicences(t *testing.T) {
	jsonText, err := jsonLicenceText(t)
	if err != nil {
		t.Fatalf("reading the JSON licence text: %v", err)
	}
	mitText, err := os.ReadFile(filepath.Join("testdata", "issues", "mit-single-copyright.txt"))
	if err != nil {
		t.Fatalf("reading the MIT control text: %v", err)
	}

	// The "not evil" sentence split across two lines.
	splitText := strings.Replace(jsonText, "Good, not Evil.", "Good,\nnot Evil.", 1)
	if splitText == jsonText {
		t.Fatal("split variant did not change the JSON licence text")
	}
	// The whole licence in // comments.
	var comment strings.Builder
	for _, line := range strings.Split(strings.TrimRight(jsonText, "\n"), "\n") {
		comment.WriteString("// ")
		comment.WriteString(line)
		comment.WriteString("\n")
	}
	// MIT whose copyright holder is "JSON Ltd", so the id JSON appears
	// in the text only as a name.
	jsonLtdRe := regexp.MustCompile(`(?m)^Copyright \(c\).*$`)
	jsonLtdText := jsonLtdRe.ReplaceAll(mitText, []byte("Copyright (c) 1995-2002 JSON Ltd"))
	if string(jsonLtdText) == string(mitText) {
		t.Fatal("JSON Ltd variant did not change the MIT text")
	}

	cases := []struct {
		name    string
		content []byte
		want    string
	}{
		{"ordinary-mit", mitText, "MIT"},
		{"mit-two-copyright-lines", readFileOrDie(t, filepath.Join("testdata", "issues", "issue-36-mit-two-copyright.txt")), "MIT"},
		{"json-licence", []byte(jsonText), "JSON"},
		{"json-sentence-split", []byte(splitText), "JSON"},
		{"json-in-comments", []byte(comment.String()), "JSON"},
		// Capitals: the "not evil" sentence in capitals.
		{"json-sentence-in-capitals", []byte(strings.Replace(jsonText, "The Software shall be used for Good, not Evil.", "THE SOFTWARE SHALL BE USED FOR GOOD, NOT EVIL.", 1)), "JSON"},
		{"mit-holder-json-ltd", jsonLtdText, "MIT"},
	}

	lg := sharedMatcher()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := lg.guess(tc.content)
			var reported []string
			for _, m := range got {
				reported = append(reported, m.LicenseIds...)
			}
			if !slices.Equal(reported, []string{tc.want}) {
				t.Fatalf("want exactly [%s], got %v: %+v", tc.want, reported, got)
			}
		})
	}
}

// TestDropMITOrJSON checks the rule function itself with made-up
// matches.
func TestDropMITOrJSON(t *testing.T) {
	mit := License{LicenseIds: []string{"MIT"}}
	jsonLic := License{LicenseIds: []string{"JSON"}}
	bsd := License{LicenseIds: []string{"BSD-3-Clause"}}
	other := License{LicenseIds: []string{"GPL-3.0"}}
	both := License{LicenseIds: []string{"MIT", "JSON"}}

	notEvil := []byte("License. The Software shall be used for Good, not Evil.\n")
	plain := []byte("Some licence without the sentence.\n")

	cases := []struct {
		name    string
		content []byte
		in      []License
		want    []License
	}{
		{"no-sentence-drops-json", plain, []License{mit, jsonLic}, []License{mit}},
		{"no-sentence-keeps-others", plain, []License{other, mit}, []License{other, mit}},
		{"no-sentence-both-id-dropped", plain, []License{both}, nil},
		{"not-evil-drops-mit", notEvil, []License{mit, jsonLic}, []License{jsonLic}},
		{"not-evil-keeps-mit-alone", notEvil, []License{mit}, []License{mit}},
		{"not-evil-keeps-mit-and-bsd", notEvil, []License{mit, bsd}, []License{mit, bsd}},
		{"not-evil-keeps-others", notEvil, []License{other, jsonLic}, []License{other, jsonLic}},
		{"not-evil-both-id-dropped", notEvil, []License{both}, nil},
		{"neither-licence-untouched", plain, []License{other}, []License{other}},
		{"empty-list", plain, nil, nil},
		{"no-matches", notEvil, []License{}, []License{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := dropMITOrJSON(tc.content, tc.in)
			if len(got) != len(tc.want) {
				t.Fatalf("want %d matches %v, got %d: %v", len(tc.want), tc.want, len(got), got)
			}
			for i := range got {
				if !slices.Equal(got[i].LicenseIds, tc.want[i].LicenseIds) {
					t.Fatalf("match %d: want %v, got %v", i, tc.want[i].LicenseIds, got[i].LicenseIds)
				}
			}
		})
	}
}

// jsonLicenceText reads the licenseText of the real JSON licence from its
// SPDX JSON file, the same way issues_test.go does.
func jsonLicenceText(t *testing.T) (string, error) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "assets", "database", "licenses", "JSON.json"))
	if err != nil {
		return "", err
	}
	var spdx struct {
		LicenseText string `json:"licenseText"`
	}
	if err := json.Unmarshal(data, &spdx); err != nil {
		return "", err
	}
	return spdx.LicenseText, nil
}

func readFileOrDie(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}

// TestIscRuleLicences checks the 0BSD/ISC rule end to end through the
// matcher: four real licence files and the five SPDX texts that share the
// "provided that the above copyright notice" phrase.
func TestIscRuleLicences(t *testing.T) {
	cases := []struct {
		name string
		// path is a file under testdata; spdx is the id of an SPDX
		// licence JSON, read at test time instead.
		path string
		spdx string
		want []string
	}{
		// ISC files whose text the matcher's own passes can leave to
		// the rule.
		{"go-spew", filepath.Join("testdata", "isc", "davecgh_go-spew_v1.1.1.txt"), "", []string{"ISC"}},
		{"coder-websocket", filepath.Join("testdata", "isc", "coder_websocket_v1.8.15.txt"), "", []string{"ISC"}},
		{"secp256k1", filepath.Join("testdata", "isc", "secp256k1_v4_v4.0.1.txt"), "", []string{"ISC"}},
		// The honk LICENSE from the abandoned 2.0 branch: a short
		// preamble, then the ISC licence in // comments. Saved exactly
		// as v2_license_test.go held it. ISC and nothing else.
		{"honk-isc-preamble", filepath.Join("testdata", "isc", "honk_isc.txt"), "", []string{"ISC"}},
		// Genuine 0BSD (the xz source file). No condition sentence, so
		// the rule does not touch it. The matcher confirms 0BSD on its
		// own text; the extra ISC the old keyword pass used to add on
		// top is gone: one licence, and only that one.
		{"xz-0bsd", filepath.Join("testdata", "isc", "mikelolasagasti_xz_v1.0.1.txt"), "", []string{"0BSD"}},
		// The ISC SPDX text: only ISC.
		{"spdx-isc", "", "ISC", []string{"ISC"}},
		// The 0BSD SPDX text reports 0BSD alone: the rule only acts
		// with the condition sentence, and the matcher no longer adds
		// ISC beside a confirmed 0BSD.
		{"spdx-0bsd", "", "0BSD", []string{"0BSD"}},
		// NTP, HPND and curl share the phrase. The old common database
		// matched none of them; the matcher confirms each on its own
		// text, and the rule leaves the confirmed licence alone.
		{"spdx-ntp", "", "NTP", []string{"NTP"}},
		{"spdx-hpnd", "", "HPND", []string{"HPND"}},
		{"spdx-curl", "", "curl", []string{"curl"}},
	}

	lg := sharedMatcher()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var content []byte
			if tc.spdx != "" {
				content = spdxLicenceText(t, tc.spdx)
			} else {
				content = readFileOrDie(t, tc.path)
			}
			got := lg.guess(content)
			var reported []string
			for _, m := range got {
				reported = append(reported, m.LicenseIds...)
			}
			if !slices.Equal(reported, tc.want) {
				t.Fatalf("want exactly %v, got %v: %+v", tc.want, reported, got)
			}
		})
	}
}

// TestDrop0BSDButKeepISC checks the rule function itself with made-up
// matches.
func TestDrop0BSDButKeepISC(t *testing.T) {
	lg := sharedMatcher()

	zeroBSD := License{LicenseIds: []string{"0BSD"}}
	isc := License{LicenseIds: []string{"ISC"}}
	other := License{LicenseIds: []string{"MIT"}}

	// No condition sentence at all: the rule must not act.
	plain := []byte("Permission to use, copy, modify and/or distribute.\n")
	// The short phrase only, without ISC's fuller wording or the
	// warranty disclaimer: NTP, HPND and curl territory.
	shortPhrase := []byte("must retain provided that the above copyright notice appears.\n")
	// The fuller condition but no disclaimer.
	fullerOnly := []byte("with or without fee is hereby granted provided that the above copyright notice and this permission notice appear in all copies\n")
	// ISC's fuller wording and the disclaimer, but far from ISC itself:
	// its vector-space score is below the cutoff. The passage after them
	// has to be long: the ISC text of the SPDX 3.29.0 data is 70 words
	// once its placeholders are out, so ISC's own wording alone already
	// scores about two thirds of the cutoff.
	notISC := []byte(fullerWithWarranty() + unrelatedPassage())
	// Real ISC text (go-spew): scores well above the cutoff.
	realISC := readFileOrDie(t, filepath.Join("testdata", "isc", "davecgh_go-spew_v1.1.1.txt"))

	cases := []struct {
		name    string
		content []byte
		in      []License
		want    []string
		wantISC bool // expect a MatchTypeVector ISC appended
		// farFromISC says the case is only meaningful while the content
		// scores below the cutoff, so the score is checked as well.
		farFromISC bool
	}{
		{"no-phrase-untouched", plain, []License{zeroBSD, isc}, []string{"0BSD", "ISC"}, false, false},
		{"no-phrase-0bsd-kept", plain, []License{zeroBSD}, []string{"0BSD"}, false, false},
		{"phrase-drops-0bsd-adds-nothing", shortPhrase, []License{zeroBSD}, nil, false, false},
		{"phrase-keeps-other-match", shortPhrase, []License{zeroBSD, other}, []string{"MIT"}, false, false},
		{"phrase-fuller-only-adds-nothing", fullerOnly, []License{zeroBSD}, nil, false, false},
		{"phrase-isc-present-no-add", realISC, []License{zeroBSD, isc}, []string{"ISC"}, false, false},
		{"phrase-below-cutoff-adds-nothing", notISC, []License{zeroBSD}, nil, false, true},
		{"adds-isc-by-vector-score", realISC, []License{zeroBSD, other}, []string{"MIT", "ISC"}, true, false},
		{"no-0bsd-untouched", realISC, []License{other}, []string{"MIT"}, false, false},
		{"empty-list", realISC, nil, nil, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := lg.drop0BSDButKeepISC(tc.content, tc.in)
			var ids []string
			for _, m := range got {
				ids = append(ids, m.LicenseIds...)
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("want exactly %v, got %v: %+v", tc.want, ids, got)
			}
			if tc.farFromISC {
				// The case is "the score is below the cutoff, so
				// nothing is added". Say so when the data has moved
				// the score back over the cutoff.
				con := BuildConcordance(strings.Split(LcCleanText(string(tc.content)), " "))
				if score := Relation(con, lg.net.iscCon) * 100; score >= iscCutoff {
					t.Fatalf("the content scores %.2f, at or above the cutoff %.2f: it no longer tests the cutoff", score, iscCutoff)
				}
			}
			if tc.wantISC {
				last := got[len(got)-1]
				if last.MatchType != MatchTypeVector {
					t.Errorf("added ISC: want MatchType %s, got %s", MatchTypeVector, last.MatchType)
				}
				if last.ScorePercentage < 60 {
					t.Errorf("added ISC: score %f below the cutoff", last.ScorePercentage)
				}
			}
		})
	}
}

// unrelatedPassage is prose with nothing to do with any licence, long
// enough to push a vector-space score well below iscCutoff.
func unrelatedPassage() string {
	return "The municipal council publishes a table of parking tariffs every spring, " +
		"and the railway keeps a timetable of night buses through the winter. " +
		"A gardener keeps notes on which rows of bulbs flowered best last year, " +
		"while the baker records the price of flour each month at the market. " +
		"None of it is a licence, and none of it shares a term with one.\n"
}

// fullerWithWarranty is ISC's fuller wording and the warranty sentence on
// their own.
func fullerWithWarranty() string {
	return "with or without fee is hereby granted provided that the above copyright notice and this permission notice appear in all copies. " +
		"The author disclaims all warranties with regard to this software.\n"
}

// spdxLicenceTextPath is where an SPDX licence JSON file lives.
func spdxLicenceTextPath(id string) string {
	return filepath.Join("..", "..", "assets", "database", "licenses", id+".json")
}

// spdxLicenceText reads the licenseText of a real licence from its SPDX
// JSON file.
func spdxLicenceText(t *testing.T, id string) []byte {
	t.Helper()
	data := readFileOrDie(t, spdxLicenceTextPath(id))
	var spdx struct {
		LicenseText string `json:"licenseText"`
	}
	if err := json.Unmarshal(data, &spdx); err != nil {
		t.Fatalf("reading %s: %v", id, err)
	}
	return []byte(spdx.LicenseText)
}

// TestDropMIT0WithConditions checks the MIT-0 rule with made-up matches:
// the lead-in of a conditions paragraph drops the MIT-0 match, and no
// other licence is touched.
func TestDropMIT0WithConditions(t *testing.T) {
	mit0 := License{LicenseIds: []string{"MIT-0"}}
	mit := License{LicenseIds: []string{"MIT"}}
	other := License{LicenseIds: []string{"GPL-3.0"}}

	conditions := []byte("Permission is granted, subject to the following conditions:\n")
	plain := []byte("Permission is hereby granted, free of charge.\n")

	cases := []struct {
		name    string
		content []byte
		in      []License
		want    []License
	}{
		{"conditions-drop-mit0", conditions, []License{mit0}, nil},
		{"conditions-keeps-others", conditions, []License{other, mit}, []License{other, mit}},
		{"no-conditions-keeps-mit0", plain, []License{mit0}, []License{mit0}},
		{"no-conditions-keeps-all", plain, []License{mit0, mit, other}, []License{mit0, mit, other}},
		{"empty-list", conditions, nil, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := dropMIT0WithConditions(tc.content, tc.in)
			if len(got) != len(tc.want) {
				t.Fatalf("want %d matches %v, got %d: %v", len(tc.want), tc.want, len(got), got)
			}
			for i := range got {
				if !slices.Equal(got[i].LicenseIds, tc.want[i].LicenseIds) {
					t.Fatalf("match %d: want %v, got %v", i, tc.want[i].LicenseIds, got[i].LicenseIds)
				}
			}
		})
	}
}

// TestMIT0RuleEndToEnd checks the rule on real files: a copy of MIT-0
// alone still answers MIT-0, and a copy of MIT missing its conditions
// paragraph but keeping the lead-in of one names nothing (a miss is
// better than a wrong answer, the shape of the fabric.js LICENSE).
func TestMIT0RuleEndToEnd(t *testing.T) {
	mit0 := readSpdxLicence(t, "MIT-0")
	d := NewDetector()
	got := d.Detect("LICENSE", []byte(mit0.LicenseText))
	found := false
	for _, m := range got.Matches {
		if slices.Contains(m.LicenseIDs, "MIT-0") {
			found = true
		}
	}
	if !found {
		t.Errorf("the whole MIT-0 text must still answer MIT-0, got %v", got.Matches)
	}

	// MIT with the conditions paragraph taken out keeps the lead-in
	// only: the dangling "subject to the following conditions:" the
	// fabric.js LICENSE holds. The paragraph runs from "The above
	// copyright notice" to the end of its sentence, wherever the wrap
	// falls.
	mit := readSpdxLicence(t, "MIT")
	start := strings.Index(mit.LicenseText, "The above copyright notice")
	end := strings.Index(mit.LicenseText[start:], "Software.")
	if start < 0 || end < 0 {
		t.Skip("MIT's text no longer holds the conditions paragraph as expected")
	}
	text := mit.LicenseText[:start] + mit.LicenseText[start+end+len("Software."):]
	if strings.Contains(LcCleanText(text), "the above copyright notice and this permission notice shall be included") {
		t.Fatalf("the conditions paragraph was not taken out")
	}
	got = d.Detect("LICENSE", []byte(text))
	for _, m := range got.Matches {
		for _, id := range m.LicenseIDs {
			if id == "MIT-0" {
				t.Errorf("a file stating conditions MIT-0 does not have answered MIT-0: %v", got.Matches)
			}
		}
	}
}
