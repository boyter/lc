// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// exceptionMatcher is a matcher holding only the combined records the
// fold looks at, by id, for the fold's own unit tests.
func exceptionMatcher() *licenceMatcher {
	return &licenceMatcher{excByLic: map[string]string{
		"Fake-2.0-with-fake-exception":  "Fake-exception",
		"Fake-2.0-with-other-exception": "Other-exception",
		"Fake-3.0-with-other-exception": "Other-exception",
	}}
}

func TestFoldCombinedWithFoldsWhenTheBaseTextIsPresent(t *testing.T) {
	m := exceptionMatcher()
	lic := []License{
		{LicenseIds: []string{"Fake-2.0-only"}, ScorePercentage: 98, MatchType: MatchTypeText},
		{LicenseIds: []string{"Fake-2.0-with-fake-exception"}, ScorePercentage: 96, MatchType: MatchTypeText},
	}
	got := m.foldCombinedWith(lic)
	if len(got) != 1 {
		t.Fatalf("want one match, got %v", got)
	}
	if !slices.Equal(got[0].LicenseIds, []string{"Fake-2.0-only"}) {
		t.Errorf("ids = %v, want [Fake-2.0-only]", got[0].LicenseIds)
	}
	if !slices.Equal(got[0].Exceptions, []string{"Fake-exception"}) {
		t.Errorf("exceptions = %v, want [Fake-exception]", got[0].Exceptions)
	}
}

func TestFoldCombinedWithNeverAnswersWithWhenTheBaseTextIsAbsent(t *testing.T) {
	m := exceptionMatcher()
	lic := []License{
		{LicenseIds: []string{"Fake-2.0-with-fake-exception"}, ScorePercentage: 96, MatchType: MatchTypeText},
	}
	got := m.foldCombinedWith(lic)
	if len(got) != 1 || len(got[0].Exceptions) != 0 {
		t.Fatalf("want the combined match left as it is, got %v", got)
	}
}

func TestFoldCombinedWithRefusesANamedBase(t *testing.T) {
	// The base licence is named in prose, not its text held: no WITH.
	m := exceptionMatcher()
	lic := []License{
		{LicenseIds: []string{"Fake-2.0-only"}, ScorePercentage: 100, MatchType: MatchTypeNamed},
		{LicenseIds: []string{"Fake-2.0-with-fake-exception"}, ScorePercentage: 96, MatchType: MatchTypeText},
	}
	got := m.foldCombinedWith(lic)
	if len(got) != 2 {
		t.Fatalf("want both matches kept, got %v", got)
	}
}

func TestFoldCombinedWithRefusesAnotherLicencesText(t *testing.T) {
	// The exception is present with the text of another licence: the
	// base of the combined id is not confirmed, so no WITH.
	m := exceptionMatcher()
	lic := []License{
		{LicenseIds: []string{"Fake-3.0-only"}, ScorePercentage: 97, MatchType: MatchTypeText},
		{LicenseIds: []string{"Fake-2.0-with-fake-exception"}, ScorePercentage: 96, MatchType: MatchTypeText},
	}
	got := m.foldCombinedWith(lic)
	if len(got) != 2 {
		t.Fatalf("want both matches kept, got %v", got)
	}
}

func TestFoldCombinedWithKeepsASingleExceptionPerBase(t *testing.T) {
	// Two different combined records of one licence, both folding into
	// the same base: SPDX allows one WITH per licence, so the base
	// keeps the single best exception — the combined record whose text
	// matched best — and never "A WITH B WITH C".
	m := exceptionMatcher()
	lic := []License{
		{LicenseIds: []string{"Fake-2.0-only"}, ScorePercentage: 98, MatchType: MatchTypeText},
		{LicenseIds: []string{"Fake-2.0-with-fake-exception"}, ScorePercentage: 90, MatchType: MatchTypeText},
		{LicenseIds: []string{"Fake-2.0-with-other-exception"}, ScorePercentage: 96, MatchType: MatchTypeText},
	}
	got := m.foldCombinedWith(lic)
	if len(got) != 1 {
		t.Fatalf("want one match, got %v", got)
	}
	if !slices.Equal(got[0].Exceptions, []string{"Other-exception"}) {
		t.Errorf("exceptions = %v, want the higher scoring [Other-exception]", got[0].Exceptions)
	}
}

func TestFoldCombinedWithBreaksATieOnTheLowestExceptionID(t *testing.T) {
	// The scores tie: the lowest exception id is the one kept, so the
	// answer is the same whatever order the matches arrive in.
	m := exceptionMatcher()
	lic := []License{
		{LicenseIds: []string{"Fake-2.0-only"}, ScorePercentage: 98, MatchType: MatchTypeText},
		{LicenseIds: []string{"Fake-2.0-with-other-exception"}, ScorePercentage: 95, MatchType: MatchTypeText},
		{LicenseIds: []string{"Fake-2.0-with-fake-exception"}, ScorePercentage: 95, MatchType: MatchTypeText},
	}
	got := m.foldCombinedWith(lic)
	if len(got) != 1 {
		t.Fatalf("want one match, got %v", got)
	}
	if !slices.Equal(got[0].Exceptions, []string{"Fake-exception"}) {
		t.Errorf("exceptions = %v, want the lowest id [Fake-exception]", got[0].Exceptions)
	}
}

func TestFoldCombinedWithKeepsTheTextFoundException(t *testing.T) {
	// The base already carries the exception the text pass found in the
	// file's own words: it stays the one exception, and the combined
	// record that would add a second is left as it is.
	m := exceptionMatcher()
	lic := []License{
		{LicenseIds: []string{"Fake-2.0-only"}, ScorePercentage: 98, MatchType: MatchTypeText,
			Exceptions: []string{"Fake-exception"}},
		{LicenseIds: []string{"Fake-2.0-with-other-exception"}, ScorePercentage: 96, MatchType: MatchTypeText},
	}
	got := m.foldCombinedWith(lic)
	if len(got) != 2 {
		t.Fatalf("want the base and the left-as-it-is combined record, got %v", got)
	}
	if !slices.Equal(got[0].Exceptions, []string{"Fake-exception"}) {
		t.Errorf("exceptions = %v, want the text-found [Fake-exception] kept", got[0].Exceptions)
	}
}

func TestFoldCombinedWithMergesSeveralExceptionsIntoOneBase(t *testing.T) {
	m := exceptionMatcher()
	lic := []License{
		{LicenseIds: []string{"Fake-2.0-only"}, ScorePercentage: 98, MatchType: MatchTypeText},
		{LicenseIds: []string{"Fake-2.0-with-fake-exception"}, ScorePercentage: 96, MatchType: MatchTypeText},
		{LicenseIds: []string{"Fake-2.0-with-fake-exception"}, ScorePercentage: 90, MatchType: MatchTypeText},
	}
	got := m.foldCombinedWith(lic)
	if len(got) != 1 {
		t.Fatalf("want one match, got %v", got)
	}
	if len(got[0].Exceptions) != 1 || got[0].Exceptions[0] != "Fake-exception" {
		t.Errorf("exceptions = %v, want the exception once", got[0].Exceptions)
	}
}

// embeddedRecordWithID returns the record of the embedded database that
// answers the id, decoded straight from the data.
func embeddedRecordWithID(t *testing.T, id string) embeddedRecord {
	t.Helper()
	var db embeddedDatabase
	if err := json.Unmarshal(licenceDatabase, &db); err != nil {
		t.Fatal(err)
	}
	for _, r := range db.Records {
		if slices.Contains(r.LicenseIds, id) {
			return r
		}
	}
	t.Fatalf("the embedded data holds no record with the id %s", id)
	return embeddedRecord{}
}

func TestDetectFoldsAClasspathSectionIntoAWithExpression(t *testing.T) {
	// A file holding the licence of a deprecated combined record beside
	// the record's own exception text: the pair is answered as one WITH
	// expression, with the exception recognised from the data.
	gpl := embeddedRecordWithID(t, "GPL-2.0-only")
	combined := embeddedRecordWithID(t, "GPL-2.0-with-classpath-exception")
	if combined.Exception == "" {
		t.Fatal("the embedded data tags the combined record with no exception")
	}
	content := strings.Join(gpl.Texts[0].Words, "\n") + "\n\n" +
		strings.Join(combined.Texts[0].Words, "\n")
	d := NewDetector()
	res := d.Detect("LICENSE", []byte(content))
	if err := d.Err(); err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Matches {
		if slices.Contains(m.LicenseIDs, "GPL-2.0-with-classpath-exception") {
			t.Errorf("the deprecated combined id is still answered: %v", res.Matches)
		}
	}
	var folded int
	for _, m := range res.Matches {
		if len(m.Exceptions) > 0 {
			folded++
			if !slices.Equal(m.Exceptions, []string{combined.Exception}) {
				t.Errorf("exceptions = %v, want [%s]", m.Exceptions, combined.Exception)
			}
			if !slices.Contains(m.LicenseIDs, "GPL-2.0-only") {
				t.Errorf("the folded match carries %v, want GPL-2.0-only among the ids", m.LicenseIDs)
			}
			if m.Method != MatchTypeText {
				t.Errorf("method = %q, want Text", m.Method)
			}
		}
	}
	if folded != 1 {
		t.Errorf("want one match with the exception folded in, got %d in %v", folded, res.Matches)
	}
}

func TestDetectNeverFoldsWhenOnlyTheExceptionIsPresent(t *testing.T) {
	// The exception text alone, with no licence text beside it: no WITH
	// is answered however the file is matched.
	combined := embeddedRecordWithID(t, "GPL-2.0-with-classpath-exception")
	content := strings.Join(combined.Texts[0].Words, "\n")
	res := NewDetector().Detect("LICENSE", []byte(content))
	for _, m := range res.Matches {
		if len(m.Exceptions) > 0 {
			t.Errorf("a WITH was answered with no base licence text: %v", res.Matches)
		}
	}
}

func TestEveryTaggedRecordIsCombinedAndItsExceptionIsKnown(t *testing.T) {
	// The data rule the fold relies on: only deprecated
	// "-with-...-exception" records carry an exception, and every
	// exception id it carries is one SPDX lists.
	var db embeddedDatabase
	if err := json.Unmarshal(licenceDatabase, &db); err != nil {
		t.Fatal(err)
	}
	recs := db.Records
	known := map[string]bool{}
	for _, id := range spdxExceptionIds {
		known[id] = true
	}
	tagged := 0
	for _, r := range recs {
		if r.Exception == "" {
			continue
		}
		tagged++
		if !known[r.Exception] {
			t.Errorf("%v carries the exception %s, which SPDX does not list", r.LicenseIds, r.Exception)
		}
		var combined bool
		for _, id := range r.LicenseIds {
			l := strings.ToLower(id)
			if strings.Contains(l, "-with-") && strings.HasSuffix(l, "-exception") {
				combined = true
			}
		}
		if !combined {
			t.Errorf("%v carries an exception but is not a combined id", r.LicenseIds)
		}
	}
	if tagged == 0 {
		t.Error("no record of the embedded data carries an exception")
	}
}

func TestMatchDisplayWithExceptions(t *testing.T) {
	m := Match{LicenseIDs: []string{"Fake-2.0-only"}, Exceptions: []string{"Fake-exception"}}
	if got := matchDisplay(m); got != "Fake-2.0-only WITH Fake-exception" {
		t.Errorf("matchDisplay = %q", got)
	}
	plain := Match{LicenseIDs: []string{"MIT"}}
	if got := matchDisplay(plain); got != "MIT" {
		t.Errorf("matchDisplay = %q, want the id alone", got)
	}
}

func TestFormatsShowTheTextFoundWithExpression(t *testing.T) {
	res := FileResult{
		Path: "LICENSE",
		Detection: Detection{
			LicenceFile: true,
			Matches: []Match{{
				LicenseIDs: []string{"Fake-2.0-only"},
				Exceptions: []string{"Fake-exception"},
				Score:      98,
				Method:     MatchTypeText,
			}},
		},
	}
	report := NewReport([]FileResult{res})

	var buf strings.Builder
	f, err := NewFormatter("json", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Format(&buf, report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"exceptions": [`) || !strings.Contains(buf.String(), `"Fake-exception"`) {
		t.Errorf("json has no exceptions:\n%s", buf.String())
	}

	buf.Reset()
	f, err = NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Format(&buf, report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Fake-2.0-only WITH Fake-exception") {
		t.Errorf("csv has no WITH expression:\n%s", buf.String())
	}

	buf.Reset()
	f, err = NewFormatter("tabular", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Format(&buf, report); err != nil {
		t.Fatal(err)
	}
	// The narrow Licence column is 18 wide, so the WITH expression is
	// cut at the end with "~"; its start, and so the exception, is
	// still visibly there.
	if !strings.Contains(buf.String(), "Fake-2.0-only WIT~") {
		t.Errorf("tabular has no WITH expression cut to its column:\n%s", buf.String())
	}
}
