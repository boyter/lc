// SPDX-License-Identifier: AGPL-3.0-only

package detect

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

// licenceFileText turns one record's first sample text into words over
// lines, the way a licence file holds it, for a test to paste into a
// file of its own.
func licenceFileText(t *testing.T, m *licenceMatcher, id string) []byte {
	t.Helper()
	recs := m.idRecs[id]
	if len(recs) == 0 {
		t.Fatalf("no record answers with %s", id)
	}
	words := m.recs[recs[0]].texts[0].plain
	var b strings.Builder
	for i, w := range words {
		if i > 0 && i%12 == 0 {
			b.WriteString("\n")
		}
		b.WriteString(w)
		b.WriteString(" ")
	}
	return []byte(b.String())
}

// TestLicenceAfterALongerLicenceIsReportedToo is the second licence of a
// bundle whose span a longer licence's span ran over: a file holding a
// whole long licence and, after it, a short one. The long licence's span
// reaches past the head of the short one, so the words the short one is
// written on are found only if the accepted span leaves them where they
// are — the tail another candidate holds back. Both are reported, and the
// long licence alone reports only itself.
func TestLicenceAfterALongerLicenceIsReportedToo(t *testing.T) {
	m := sharedMatcher()
	long := licenceFileText(t, m, "GPL-2.0-only")
	short := licenceFileText(t, m, "MIT")
	divider := "\n\n---------------------------------\n\nThe file below is licensed under the following terms.\n\n"

	bundle := append(append([]byte{}, long...), []byte(divider)...)
	bundle = append(bundle, short...)
	ids := guessIDsOf(t, m, bundle)
	if !slices.Contains(ids, "MIT") {
		t.Fatalf("want MIT beside the long licence, got %v", ids)
	}
	if !slices.ContainsFunc(ids, func(id string) bool { return strings.HasPrefix(id, "GPL-2.0") }) {
		t.Fatalf("want the long licence too, got %v", ids)
	}

	alone := guessIDsOf(t, m, long)
	if slices.Contains(alone, "MIT") {
		t.Fatalf("the long licence alone must not report MIT, got %v", alone)
	}
}

// guessIDsOf returns the ids of every match over one content, in order.
func guessIDsOf(t *testing.T, m *licenceMatcher, content []byte) []string {
	t.Helper()
	var ids []string
	for _, match := range m.guess(content) {
		ids = append(ids, match.LicenseIds...)
	}
	slices.Sort(ids)
	return ids
}

// TestHeldBackTail is the rule that keeps the words a second licence was
// confirmed on where the search can still find them: a candidate lying
// beyond the end of the accepted span holds that tail back, while one
// covering most of the span is another reading of the same text and holds
// nothing back, and a title-only one with no ngram hit holds nothing back
// while another candidate does hold the file's lines.
func TestHeldBackTail(t *testing.T) {
	// A matcher of its own: heldBackTail reads only the titleOnly marks,
	// and the case is about the marks, not the database's.
	m := &licenceMatcher{titleOnly: []bool{false, false, true, true, false}}
	top := match{rec: 1, start: 10, end: 110}
	heldHits := []int{1, 1, 1, 1, 1}
	cases := []struct {
		name   string
		others []match
		hits   []int
		want   int
		wantOK bool
	}{
		{"none", nil, heldHits, 0, false},
		{"same record", []match{{rec: 1, start: 20, end: 120}}, heldHits, 0, false},
		{"inside the span", []match{{rec: 2, start: 20, end: 60}}, heldHits, 0, false},
		{"covers the span", []match{{rec: 2, start: 0, end: 200}}, heldHits, 0, false},
		{"starts before it", []match{{rec: 2, start: 5, end: 200}}, heldHits, 0, false},
		{"wholly beyond it", []match{{rec: 2, start: 110, end: 300}}, heldHits, 0, false},
		{"tail beyond, a little", []match{{rec: 2, start: 95, end: 200}}, heldHits, 95, true},
		// top is 100 words, so a quarter of it is 25.
		{"tail beyond, at the limit", []match{{rec: 2, start: 85, end: 200}}, heldHits, 85, true},
		{"tail beyond, one over", []match{{rec: 2, start: 84, end: 200}}, heldHits, 0, false},
		{"earliest of two", []match{{rec: 3, start: 90, end: 300}, {rec: 2, start: 98, end: 150}}, heldHits, 90, true},
		// v1x/corpus/647: a title-only candidate with no hit of its own
		// (CC-BY-NC-3.0 over GPL-3.0's tail) holds nothing back where
		// another candidate holds the file's lines (CC-BY-3.0).
		{"hitless title-only yields to a held candidate", []match{{rec: 2, start: 40, end: 300}, {rec: 4, start: 98, end: 200}}, []int{0, 1, 0, 0, 1}, 98, true},
		// v1x/corpus/1044: on its own the hitless title-only one is the
		// only reading of the words beyond the span and holds the tail
		// back as ever (HPND).
		{"hitless title-only alone holds the tail", []match{{rec: 2, start: 95, end: 200}}, []int{0, 1, 0}, 95, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := m.heldBackTail(tc.others, top, tc.hits)
			if ok != tc.wantOK || (ok && got != tc.want) {
				t.Fatalf("heldBackTail = %d, %v; want %d, %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
