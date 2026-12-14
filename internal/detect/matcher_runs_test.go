// SPDX-License-Identifier: AGPL-3.0-only

package detect

// runs and runsWith are used by the tests only, which is why they live
// here and not in matcher.go: the production code calls runsFor and
// runsWithFor, and these two only look the marks up in a record's text.

// runs measures the longest run of consecutive words of the span the
// licence does not explain and of consecutive words of the licence missing
// from the span. Harmless words do not count and do not break a run, and
// neither does a word that is only a number: a list of years or numbers
// is not a term either side failed to explain. A missing run at the end of
// the licence, after the last word the file matched, that begins at a
// heading is an appendix left off and does not count; with
// forgiveCutOffEnd, any missing run at the end does not count. Other
// cut-off endings are measured as they are.
func (m *licenceMatcher) runs(rec, ti int, lw, span []string, meta []bool) (int, int) {
	t := &m.recs[rec].texts[ti]
	return m.runsWithFor(lw, t.harm, t.opt, t.head, span, meta, forgiveCutOffEnd)
}

// runsWith measures the runs with the end-of-licence forgiveness given
// instead of the forgiveCutOffEnd constant, so both settings can be
// tested.
func (m *licenceMatcher) runsWith(rec, ti int, lw, span []string, meta []bool, forgiveTail bool) (int, int) {
	t := &m.recs[rec].texts[ti]
	return m.runsWithFor(lw, t.harm, t.opt, t.head, span, meta, forgiveTail)
}
