// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// guessIDs returns the ids of every match, in order, as one flat list.
func guessIDs(t *testing.T, m *licenceMatcher, path string) []string {
	t.Helper()
	content := readFileOrDie(t, path)
	var ids []string
	for _, match := range m.guess(content) {
		ids = append(ids, match.LicenseIds...)
	}
	return ids
}

// TestMultipleLicencesOneFile checks plan 2.7: a file holding several
// licences reports each of them, each on its own text, as a list with no
// operator between them, because the file rarely says which applies. The
// order is the spans' place in the file; the test checks the set.
func TestMultipleLicencesOneFile(t *testing.T) {
	m := sharedMatcher()
	cases := []struct {
		name string
		path string
		want []string
	}{
		{"mit-and-apache", filepath.Join("testdata", "multiple", "mit-apache"), []string{"Apache-2.0", "MIT"}},
		{"bsd-apache-mit", filepath.Join("testdata", "multiple", "bsd-apache-mit"), []string{"Apache-2.0", "BSD-3-Clause", "MIT"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := guessIDs(t, m, tc.path)
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("want exactly %v, got %v", tc.want, got)
			}
		})
	}
}

// TestLicencePastedTwiceReportedOnce checks the same licence twice in
// one file is reported once: the second copy covers the same licence, not
// different text, so it adds nothing.
func TestLicencePastedTwiceReportedOnce(t *testing.T) {
	m := sharedMatcher()
	got := guessIDs(t, m, filepath.Join("testdata", "multiple", "bsd3-twice"))
	if !slices.Equal(got, []string{"BSD-3-Clause"}) {
		t.Fatalf("want exactly [BSD-3-Clause], got %v", got)
	}
}

// TestScoresWithinBounds checks every match of every multi-licence file
// scores between 0 and 100 exactly.
func TestScoresWithinBounds(t *testing.T) {
	m := sharedMatcher()
	for _, name := range []string{"mit-apache", "bsd-apache-mit", "bsd3-twice"} {
		content := readFileOrDie(t, filepath.Join("testdata", "multiple", name))
		for _, match := range m.guess(content) {
			if match.ScorePercentage < 0 || match.ScorePercentage > 100 {
				t.Errorf("%s: score %v outside 0..100", name, match.ScorePercentage)
			}
		}
	}
}

// TestNoOperatorBetweenLicences checks the report is a list with no AND
// or OR spliced into the ids (plan 2.7, question 1).
func TestNoOperatorBetweenLicences(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("testdata", "multiple", "mit-apache"))
	if err != nil {
		t.Fatal(err)
	}
	for _, match := range sharedMatcher().guess(content) {
		for _, id := range match.LicenseIds {
			if strings.Contains(strings.ToUpper(id), " AND ") || strings.Contains(strings.ToUpper(id), " OR ") {
				t.Errorf("id %q carries an operator", id)
			}
		}
	}
}
