// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// issueCase is one old bug report kept as a permanent test. The text of
// every file under testdata/issues/ was saved exactly as the reporter gave
// it in the issue (CRLF line endings included), except mit-single-copyright
// which is a control derived from the #36 text.
type issueCase struct {
	// name identifies the case in test output.
	name string
	// issue is the GitHub issue number, 0 for the control cases that
	// came with plan 2.2 rather than from an issue.
	issue int
	// file is the path of the licence text under testdata/issues/.
	file string
	// filename is the file name handed to Detect.
	filename string
	// mustReport holds ids that must be reported for the case to pass.
	mustReport []string
	// notReported holds ids that must not be reported for the case to pass.
	notReported []string
	// only makes the case require this to be the one and only match.
	only bool
	// splitLines runs one subtest per non-empty line of file, used for
	// the SPDX comment forms in #45.
	splitLines bool
	// knownFailure is "" for a case that must pass, or the number of the
	// plan that will fix it. A marked case must FAIL; if it starts to
	// pass the test fails with "now passes: remove its knownFailure mark".
	knownFailure string
}

// The texts in testdata/issues/ come from issues 36, 38, 39, 40, 41 and 45.
// #38 and #41 each gave two texts (the second in a comment), and #45 is a
// set of SPDX comment forms.
func TestOldBugReports(t *testing.T) {
	cases := []issueCase{
		{
			name: "issue-36-mit-two-copyright-lines", issue: 36,
			file: "issue-36-mit-two-copyright.txt", filename: "LICENSE",
			mustReport: []string{"MIT"}, notReported: []string{"JSON"}, only: true,
			// Reported as MIT 91.6% and also JSON 90.5%: plan 2.5.
			knownFailure: "2.5",
		},
		{
			name: "issue-38-celt-with-copyright", issue: 38,
			file: "issue-38-celt-with-copyright.txt", filename: "COPYING",
			mustReport: []string{"BSD-2-Clause"}, notReported: []string{"BSD-2-Clause-NetBSD"},
			knownFailure: "",
		},
		{
			name: "issue-38-celt-no-copyright", issue: 38,
			file: "issue-38-celt-no-copyright.txt", filename: "COPYING",
			mustReport: []string{"BSD-2-Clause"}, notReported: []string{"BSD-2-Clause-NetBSD"},
			knownFailure: "",
		},
		{
			name: "issue-39-dash", issue: 39,
			file: "issue-39-dash.txt", filename: "COPYING",
			notReported: []string{"BSD-4-Clause-UC"},
			// Still reported as BSD-4-Clause-UC 75.5%: plan 2.5.
			knownFailure: "2.5",
		},
		{
			name: "issue-40-nnn", issue: 40,
			file: "issue-40-nnn.txt", filename: "LICENSE",
			mustReport: []string{"BSD-2-Clause"}, notReported: []string{"Mup"},
			knownFailure: "",
		},
		{
			name: "issue-41-attic", issue: 41,
			file: "issue-41-attic.txt", filename: "LICENSE",
			mustReport: []string{"BSD-3-Clause"}, notReported: []string{"Sleepycat"},
			knownFailure: "",
		},
		{
			name: "issue-41-urlwatch", issue: 41,
			file: "issue-41-urlwatch.txt", filename: "COPYING",
			mustReport: []string{"BSD-3-Clause"}, notReported: []string{"Sleepycat"},
			knownFailure: "",
		},
		{
			name: "issue-45-spdx-comment-forms", issue: 45,
			file: "issue-45-spdx-forms.txt", filename: "main.c",
			mustReport: []string{"GPL-2.0"}, splitLines: true,
			knownFailure: "",
		},
		{
			// Control: an ordinary MIT licence with one copyright
			// line. Issue 36 gave no text for its single-copyright
			// case, so this is that text with the second copyright
			// line removed and nothing else changed.
			name: "mit-single-copyright-control", issue: 0,
			file: "mit-single-copyright.txt", filename: "LICENSE",
			mustReport: []string{"MIT"}, notReported: []string{"JSON"}, only: true,
			// Reported as MIT 91.6% and also JSON 90.5%: plan 2.5.
			knownFailure: "2.5",
		},
		{
			// Control: the real JSON licence, taken from its SPDX
			// JSON file at test time, must be JSON and nothing else.
			name: "json-licence-control", issue: 0,
			file: "json-licence", filename: "LICENSE",
			mustReport: []string{"JSON"}, only: true,
			// Reported as JSON 100% and also MIT 94.1%: plan 2.5.
			knownFailure: "2.5",
		},
	}

	for _, tc := range cases {
		tc := tc
		content, err := issueCaseContent(tc)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if tc.splitLines {
			lines := strings.Split(content, "\n")
			for i, line := range lines {
				line := strings.TrimRight(line, "\r")
				if line == "" {
					continue
				}
				t.Run(fmt.Sprintf("%s/form-%d", tc.name, i+1), func(t *testing.T) {
					runIssueCase(t, tc, line)
				})
			}
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			runIssueCase(t, tc, content)
		})
	}
}

// issueCaseContent reads the text of a case. The json-licence control has
// no file: its text is the licenseText of the SPDX JSON file of the JSON
// licence, read at test time as the manager ordered.
func issueCaseContent(tc issueCase) (string, error) {
	if tc.file == "json-licence" {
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
	data, err := os.ReadFile(filepath.Join("testdata", "issues", tc.file))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// runIssueCase checks one case against its expectations and applies the
// known failure rule: without a mark the case must pass, with one it must
// fail and passing is reported as "now passes: remove its knownFailure
// mark".
func runIssueCase(t *testing.T, tc issueCase, content string) {
	t.Helper()

	got := testDetector().Detect(tc.filename, []byte(content))

	reported := []string{}
	for _, m := range got.Matches {
		reported = append(reported, m.LicenseIDs...)
	}
	t.Logf("%s (%s): %+v", tc.name, describeMatches(got.Matches), reported)

	unmet := []string{}
	for _, id := range tc.mustReport {
		if !slices.Contains(reported, id) {
			unmet = append(unmet, fmt.Sprintf("must report %q, reported %v", id, reported))
		}
	}
	for _, id := range tc.notReported {
		if slices.Contains(reported, id) {
			unmet = append(unmet, fmt.Sprintf("must not report %q, reported %v", id, reported))
		}
	}
	if tc.only && len(got.Matches) != 1 {
		unmet = append(unmet, fmt.Sprintf("must be the only match, got %d: %+v", len(got.Matches), got.Matches))
	}

	if len(unmet) == 0 {
		if tc.knownFailure != "" {
			t.Fatalf("now passes: remove its knownFailure mark (plan %s)", tc.knownFailure)
		}
		return
	}
	if tc.knownFailure == "" {
		t.Errorf("case fails, expected it to pass:\n%s", strings.Join(unmet, "\n"))
		return
	}
	t.Logf("known failure, to be fixed by plan %s:\n%s", tc.knownFailure, strings.Join(unmet, "\n"))
}

func describeMatches(matches []Match) string {
	parts := make([]string, 0, len(matches))
	for _, m := range matches {
		parts = append(parts, fmt.Sprintf("%v %.1f%% (%s)", m.LicenseIDs, m.Score, m.Method))
	}
	return strings.Join(parts, "; ")
}
