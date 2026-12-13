// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"slices"
	"strings"
	"sync"
	"testing"
)

// TestTailMissing checks the count of a licence's cut-off ending: the
// words at the very end the span does not hold, and nothing else. Words
// missing in the middle of the licence are not a cut-off ending.
func TestTailMissing(t *testing.T) {
	cases := []struct {
		name string
		lw   []string
		span []string
		want int
	}{
		{"whole tail gone", []string{"a", "b", "c", "d", "e", "f"}, []string{"a", "b", "c"}, 3},
		{"nothing missing", []string{"a", "b", "c"}, []string{"a", "b", "c"}, 0},
		{"all missing", []string{"a", "b", "c"}, []string{"x", "y", "z"}, 3},
		{"gap in the middle", []string{"a", "b", "x", "c"}, []string{"a", "b", "c"}, 0},
		{"a tail word still held stops the count", []string{"a", "b", "c", "d"}, []string{"a", "b", "d"}, 0},
		{"empty span", []string{"a", "b"}, nil, 2},
	}
	for _, tc := range cases {
		if got := tailMissing(tc.lw, tc.span); got != tc.want {
			t.Errorf("%s: tailMissing(%q, %q) = %d, want %d", tc.name, tc.lw, tc.span, got, tc.want)
		}
	}
}

// TestTruncatedLicenceAnswersItself checks a copy cut off at the end, the
// way a truncated paste drops its last quarter, still answers the licence
// it is: the missing tail does not count against it, so a shorter licence
// whose text the kept part happens to hold does not take the answer. This
// was a miss before the cut-off ending was forgiven in the score, not
// only in the veto (Beerware/cut on the benchmark).
//
// Two of the three licences this test once covered answer nothing on the
// SPDX 3.29.0 data, and that is the decided near-copy rule, not a fault:
//
//   - BSD-2-Clause's text is a word-for-word prefix of BSD-2-Clause-Views'
//     (the Views licence is BSD-2-Clause with one more sentence at the
//     end). A copy of BSD-2-Clause cut before that sentence is the very
//     bytes of BSD-2-Clause-Views cut at the same place, so no reader of
//     the file can tell the two: the file cannot confirm the rest of
//     either, and lc names neither.
//   - Nunit's text is a subset of zlib-acknowledgement's words and their
//     heads are the same words in the same order, so a cut of
//     zlib-acknowledgement inside the shared head is read as Nunit as
//     readily as a cut of itself, and the cut copy names neither.
//
// TestNearCopyCutsNameNeither pins the data facts underneath.
func TestTruncatedLicenceAnswersItself(t *testing.T) {
	for _, id := range []string{"Beerware"} {
		lic := readSpdxLicence(t, id)
		cut := lic.LicenseText[:len(lic.LicenseText)*3/4]
		d := NewDetector()
		got := d.Detect("LICENSE", []byte(cut))
		if len(got.Matches) != 1 {
			t.Errorf("%s cut to three quarters: want one match, got %v", id, got.Matches)
			continue
		}
		if !slices.Contains(got.Matches[0].LicenseIDs, id) {
			t.Errorf("%s cut to three quarters: want %s, got %v", id, id, got.Matches[0].LicenseIDs)
		}
	}
}

// TestNearCopyCutsNameNeither checks the two cuts the 3.29.0 data makes
// indistinguishable name nothing, and the data facts the reason stands
// on: BSD-2-Clause's words are a prefix of BSD-2-Clause-Views', and
// Nunit's words all sit in zlib-acknowledgement's.
func TestNearCopyCutsNameNeither(t *testing.T) {
	// The words as the matcher sees them, placeholders out.
	matcherWords := func(text string) []string {
		w, _ := sharedMatcher().fileWords([]byte(text))
		return w
	}
	bsd2 := readSpdxLicence(t, "BSD-2-Clause")
	views := readSpdxLicence(t, "BSD-2-Clause-Views")
	b2 := matcherWords(bsd2.LicenseText)
	vw := matcherWords(views.LicenseText)
	if len(b2) == 0 || len(vw) <= len(b2) {
		t.Fatalf("the data no longer holds BSD-2-Clause shorter than BSD-2-Clause-Views")
	}
	if !slices.Equal(b2, vw[:len(b2)]) {
		t.Errorf("BSD-2-Clause is no longer a prefix of BSD-2-Clause-Views; the cut below may be tellable apart again")
	}

	zla := readSpdxLicence(t, "zlib-acknowledgement")
	nunit := readSpdxLicence(t, "Nunit")
	za := matcherWords(zla.LicenseText)
	nu := matcherWords(nunit.LicenseText)
	counts := map[string]int{}
	for _, w := range za {
		counts[w]++
	}
	for _, w := range nu {
		if counts[w] > 0 {
			counts[w]--
		} else {
			t.Fatalf("Nunit is no longer a subset of zlib-acknowledgement's words")
		}
	}

	for _, id := range []string{"BSD-2-Clause", "zlib-acknowledgement"} {
		lic := readSpdxLicence(t, id)
		cut := lic.LicenseText[:len(lic.LicenseText)*3/4]
		d := NewDetector()
		got := d.Detect("LICENSE", []byte(cut))
		if len(got.Matches) != 0 {
			t.Errorf("%s cut to three quarters names neither licence now, got %v", id, got.Matches)
		}
	}
}

// TestNearIdenticalTextNotRuledOut checks a file that is exactly one
// licence's text answers it even when another record's text is nearly the
// same: BSD-3-Clause-No-Nuclear-Warranty and BSD-3-Clause-No-Nuclear-
// License differ by a few words, and the near twin used to rule the whole
// file out as ambiguous, so the exact text answered nothing (the spdx set
// and the copyright, slashes, block and surrounded changes of
// BSD-3-Clause-No-Nuclear-Warranty on the benchmark). A winner that
// explains every word cannot be ruled out.
func TestNearIdenticalTextNotRuledOut(t *testing.T) {
	lic := readSpdxLicence(t, "BSD-3-Clause-No-Nuclear-Warranty")
	d := NewDetector()
	got := d.Detect("LICENSE", []byte(lic.LicenseText))
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %v", got.Matches)
	}
	if !slices.Contains(got.Matches[0].LicenseIDs, "BSD-3-Clause-No-Nuclear-Warranty") {
		t.Errorf("want BSD-3-Clause-No-Nuclear-Warranty, got %v", got.Matches[0].LicenseIDs)
	}
}

// TestSpdxNamesOfOneLicenceFallToTheText checks a file holding several
// SPDX lines that are all names of one record of the database: the lines
// then say nothing about which name, and the texts decide. CAL-1.0's own
// text shows a sample notice under both of its ids, so every copy of it
// used to answer with both ids, one of them always an extra.
func TestSpdxNamesOfOneLicenceFallToTheText(t *testing.T) {
	for _, id := range []string{"CAL-1.0", "CAL-1.0-Combined-Work-Exception"} {
		lic := readSpdxLicence(t, id)
		if strings.Count(lic.LicenseText, "SPDX-License-Identifier:") < 2 {
			t.Fatalf("%s no longer holds several SPDX lines, so the test proves nothing", id)
		}
		d := NewDetector()
		got := d.Detect("LICENSE", []byte(lic.LicenseText))
		if len(got.Matches) != 1 {
			t.Errorf("%s text: want one match, got %v", id, got.Matches)
			continue
		}
		if !slices.Contains(got.Matches[0].LicenseIDs, "CAL-1.0") {
			t.Errorf("%s text: want CAL-1.0, got %v", id, got.Matches[0].LicenseIDs)
		}
		if len(got.Expressions) < 2 {
			t.Errorf("%s text: the SPDX lines must still be reported, got %v", id, got.Expressions)
		}
	}
}

// TestSpdxSeveralLicencesAllReported checks the other side: SPDX lines
// naming licences of different records are a file holding several
// licences, and every line is still the answer, as before.
func TestSpdxSeveralLicencesAllReported(t *testing.T) {
	content := []byte("Some prose.\n\nSPDX-License-Identifier: MIT\nSPDX-License-Identifier: Apache-2.0\n")
	d := NewDetector()
	got := d.Detect("NOTICE", content)
	if len(got.Matches) != 2 {
		t.Fatalf("want two matches, got %v", got.Matches)
	}
	ids := map[string]bool{}
	for _, m := range got.Matches {
		for _, id := range m.LicenseIDs {
			ids[id] = true
		}
	}
	for _, want := range []string{"MIT", "Apache-2.0"} {
		if !ids[want] {
			t.Errorf("want %s among the answers, got %v", want, got.Matches)
		}
	}
}

// TestDetectConcurrentTwinCache checks Detect is safe on many goroutines
// when the files drive the twin cache: a fatal concurrent map access
// took a scan down once the SPDX pass stopped answering early and more
// files reached the matcher (the cache in isTwin fills as they go).
func TestDetectConcurrentTwinCache(t *testing.T) {
	lic := readSpdxLicence(t, "CAL-1.0")
	other := readSpdxLicence(t, "Apache-2.0")
	// A README naming one licence from inside another's notice drives
	// nameConflict, the other way into the twin cache.
	readme := []byte("Licensed under the " + strings.Join(splitID("Apache-2.0"), " ") +
		" License, Version 2.0. See the CAL-1.0 text for the rest.\n\n" + lic.LicenseText)
	d := NewDetector()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 4; j++ {
				d.Detect("LICENSE", []byte(lic.LicenseText))
				d.Detect("README.md", readme)
				d.Detect("LICENSE", []byte(other.LicenseText))
			}
		}()
	}
	wg.Wait()
}

// splitID splits an id into its cleaned words, for a notice that names
// the licence by its SPDX name.
func splitID(id string) []string { return strings.Fields(LcCleanText(id)) }
