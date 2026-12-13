// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// wordsNamed returns n distinct words.
func wordsNamed(n int) []string {
	w := make([]string, n)
	for i := range w {
		w[i] = "word" + strconv.Itoa(i)
	}
	return w
}

// extraWords returns n words the licence's own words never hold.
func extraWords(n int) []string {
	w := make([]string, n)
	for i := range w {
		w[i] = "extra" + strconv.Itoa(i)
	}
	return w
}

// inserted returns lic with ins spliced in after the half-way word.
func inserted(lic, ins []string) []string {
	half := len(lic) / 2
	out := make([]string, 0, len(lic)+len(ins))
	out = append(out, lic[:half]...)
	out = append(out, ins...)
	return append(out, lic[half:]...)
}

// TestMidRunForgivesSingleRun checks the forgiveness of a run over the
// limit on texts made for it: one mid-text run with the rest of the text
// matched at very high coverage is forgiven; a second run over the limit,
// or coverage under forgiveSum, is not. The synthetic record has no
// near copy, so only the coverage and the single-run rules act here.
func TestMidRunForgivesSingleRun(t *testing.T) {
	forgive := func(lic, span []string) bool {
		m := syntheticMatcher(t, lic, nil, nil)
		// Every licence word is present in the span: nothing missing.
		const missing = 0.0
		unexplained := 1 - float64(len(lic))/float64(len(span))
		if missing+unexplained > forgiveSum {
			// Not even a candidate the forgiveness could reach.
			return false
		}
		return m.midRunForgives(0, 0, lic, span, nil, missing, unexplained)
	}
	lic := wordsNamed(100)
	one := extraWords(18)
	// One 18-word insertion in a 100-word licence: a single run over
	// runLimit, 15% of the span unexplained, forgiven.
	if !forgive(lic, inserted(lic, one)) {
		t.Error("a single mid-text run over the limit should be forgiven")
	}
	// A second run over the limit: not a single run, not forgiven.
	two := extraWords(30)
	if forgive(lic, inserted(lic, two)) {
		t.Error("two runs over the limit must not be forgiven")
	}
	// An 18-word insertion in a 20-word licence: over half the span is
	// unexplained, over forgiveSum, not forgiven.
	small := wordsNamed(20)
	if forgive(small, inserted(small, extraWords(18))) {
		t.Error("a placement under forgiveSum coverage must not be forgiven")
	}
}

// mitRecords returns the indices of the records answering MIT.
func mitRecords(m *licenceMatcher) []int {
	var out []int
	for i, rec := range m.recs {
		if slices.Contains(rec.answer, "MIT") {
			out = append(out, i)
		}
	}
	return out
}

// TestMidRunInsertionForgiven checks the case the forgiveness is for: an
// MIT copy with a sentence of its own spliced into the middle of the text
// is reported as MIT (dataset/MagicalRecord, 2026-12).
func TestMidRunInsertionForgiven(t *testing.T) {
	m := sharedMatcher()
	mitText := string(spdxLicenceText(t, "MIT"))
	anchor := strings.Index(mitText, "The above copyright notice")
	if anchor < 0 {
		t.Fatal("the MIT text has no notice clause to splice after")
	}
	content := mitText[:anchor] +
		"The application may link to the project repository at the usual " +
		"place in the credits section of your own application.\n\n" +
		mitText[anchor:]
	var gotMIT bool
	for _, g := range m.guess([]byte(content)) {
		if slices.Contains(g.LicenseIds, "MIT") {
			gotMIT = true
		}
	}
	if !gotMIT {
		t.Error("an MIT copy with one sentence inserted in the middle should be MIT")
	}
}

// TestMidRunOmissionNotForgiven checks the near-copy rule on the run: an
// MIT copy missing the notice clause - the words that tell MIT from
// MIT-0, its near copy - is not forgiven, so the file is not MIT
// (dataset/fabric.js, 2026-12; a miss is better than a wrong answer).
func TestMidRunOmissionNotForgiven(t *testing.T) {
	m := sharedMatcher()
	mitText := string(spdxLicenceText(t, "MIT"))
	j := strings.Index(mitText, "The above copyright notice")
	if j < 0 {
		t.Fatal("the MIT text has no notice clause")
	}
	end := "portions of the Software."
	k := strings.Index(mitText[j:], end)
	if k < 0 {
		t.Fatal("the notice clause has no end")
	}
	content := []byte(mitText[:j] + mitText[j+k+len(end):])

	words, meta, _ := m.fileWordsOffsets(content)
	fidx := trigramIndex(words)
	measured := false
	for _, i := range mitRecords(m) {
		for ti, lw := range m.recs[i].texts {
			start, end, ov, ok := align(fidx, words, lw.words)
			if !ok || !presentEnough(ov, len(lw.words)) {
				continue
			}
			var sm []bool
			if meta != nil {
				sm = meta[start:end]
			}
			if !m.veto(i, ti, lw.words, words[start:end], sm) {
				continue
			}
			measured = true
			missing := 1 - float64(ov)/float64(len(lw.words))
			unexplained := 1 - float64(ov)/float64(end-start)
			if m.midRunForgives(i, ti, lw.words, words[start:end], sm, missing, unexplained) {
				t.Error("a missing run on the words that tell MIT from MIT-0 must not be forgiven")
			}
		}
	}
	if !measured {
		t.Error("no vetoed MIT placement was measured")
	}
	for _, g := range m.guess(content) {
		if slices.Contains(g.LicenseIds, "MIT") {
			t.Error("an MIT copy missing its notice clause was reported as MIT")
		}
	}
}
