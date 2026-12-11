// SPDX-License-Identifier: AGPL-3.0-only

package processor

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
// shared guesser: MIT and JSON are told apart by the "not evil" sentence.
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
		// Capitals: the "not evil" sentence in capitals. The whole
		// licence in capitals is NOT tested here: it is not detected at
		// all even without this rule, because the keyword guesser's
		// Levenshtein step compares raw text (a documented trap in
		// plan/CONTEXT.md). Changing that is another plan's job.
		{"json-sentence-in-capitals", []byte(strings.Replace(jsonText, "The Software shall be used for Good, not Evil.", "THE SOFTWARE SHALL BE USED FOR GOOD, NOT EVIL.", 1)), "JSON"},
		{"mit-holder-json-ltd", jsonLtdText, "MIT"},
	}

	lg := sharedGuesser()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := lg.GuessLicense(tc.content)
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
	data, err := os.ReadFile(filepath.Join("..", "assets", "database", "licenses", "JSON.json"))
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
