// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"os"
	"strings"
	"testing"
)

// rivalExcluded are the records the matcher cannot confirm from their own
// text because a near-twin licence lands within the rival margin of the
// perfect placement and the twin rule does not collapse them: the rule
// reports nothing rather than risk a wrong answer (plan 2.5, "a miss is
// better than a wrong answer"). Any OTHER record failing this test is a
// regression, not an accepted miss; check with plan 2.5's benchmarks
// before adding to this list.
var rivalExcluded = map[string]string{
	// PSF-2.0's text lies inside Python-2.0's and MPL-1.1's lies
	// inside NPL-1.1's, each within the margin.
	"Python-2.0":                       "PSF-2.0 rival within the margin",
	"NPL-1.1":                          "MPL-1.1 rival within the margin",
	"BSD-3-Clause-No-Nuclear-Warranty": "BSD-3-Clause-No-Nuclear-License differs by one word outside any optional part",
	// The SPDX 3.29.0 data added licences that hold another licence's
	// text and then carry on: Caldera-no-preamble is Caldera without
	// its preamble, ANTLR-PD-fallback holds ANTLR-PD and then more, and
	// BSD-2-Clause-Views holds BSD-2-Clause and then the view clause.
	// The text of such a file fits both licences over the same words and
	// the two differ by more than a template marks optional, so the
	// matcher reports nothing rather than choose (plan 4.1).
	"Caldera":            "Caldera-no-preamble holds this text and carries on; the two are within the rival margin",
	"ANTLR-PD-fallback":  "ANTLR-PD holds this text over the first part of it; the two are within the rival margin",
	"BSD-2-Clause-Views": "BSD-2-Clause holds this text over the first part of it; the two are within the rival margin",
	// The other half of that pair: the two No Nuclear licences differ by
	// their copyright line and by one word, outside any optional part.
	// Under the older data each was the other's rival and only the
	// Warranty side went unanswered; in 3.29.0 both do.
	"BSD-3-Clause-No-Nuclear-License": "BSD-3-Clause-No-Nuclear-Warranty differs by two words outside any optional part",
	// LGPL-3.0 is GPL-3.0 with the library permission added, and in the
	// 3.29.0 data the GPL-3.0 text is inside it down to the last word:
	// over the same words the two are 0.002 apart, inside the rival
	// margin, and they differ by more than a template marks optional. The
	// alternative is a wrong answer: without this the GPL-3.0 record wins
	// an LGPL-3.0 file (TestLicenseGuessGpl3Only), so the LGPL family is
	// left unanswered.
	"LGPL-3.0": "GPL-3.0 holds this text over nearly all of it; the two are within the rival margin",
}

// TestEveryDatabaseTextIsFound checks the matcher knows its own data:
// every record's first text, cleaned and put back together, is either
// guessed as one of the record's ids or is on the rivalExcluded list.
// Scores run 0 to 100. This is not real accuracy: these texts are what
// the database was built from (plan/CONTEXT.md).
func TestEveryDatabaseTextIsFound(t *testing.T) {
	m := sharedMatcher()
	fail := 0
	for _, rec := range m.recs {
		if len(rec.ids) == 0 || len(rec.texts) == 0 {
			continue
		}
		text := strings.Join(rec.texts[0].plain, " ")
		got := m.guess([]byte(text))
		found := false
		for _, g := range got {
			if g.ScorePercentage < 0 || g.ScorePercentage > 100 {
				t.Errorf("record %v: score %v outside 0..100", rec.ids, g.ScorePercentage)
				fail++
			}
			for _, id := range g.LicenseIds {
				for _, want := range rec.ids {
					if id == want {
						found = true
					}
				}
			}
		}
		if found {
			continue
		}
		if len(got) == 0 {
			if _, ok := rivalExcluded[shortestID(rec.ids)]; ok {
				continue
			}
		}
		t.Errorf("record %v: expected one of its ids in %v", rec.ids, got)
		fail++
	}
	if fail != 0 {
		t.Errorf("%d records not found by their own text", fail)
	}
}

// TestRepositoryLicenceFound checks the matcher finds the repository's
// own AGPL-3.0 licence, in full. This reads the whole file: the 4 KB the
// fuzz seeds truncate to holds far less than the minPresent share of the
// licence, so it is not a candidate even with the cut-off ending forgiven
// (forgiveCutOffEnd).
func TestRepositoryLicenceFound(t *testing.T) {
	data, err := os.ReadFile("../../LICENSE")
	if err != nil {
		t.Fatalf("reading the repository licence: %v", err)
	}
	got := sharedMatcher().guess(data)
	if len(got) == 0 {
		t.Fatal("the repository licence was not found")
	}
	var ids []string
	for _, g := range got {
		ids = append(ids, g.LicenseIds...)
	}
	if !ContainsString(ids, []string{"AGPL-3.0-only"}) && !ContainsString(ids, []string{"AGPL-3.0"}) {
		t.Errorf("want AGPL-3.0 among %v", ids)
	}
}
