// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"slices"
	"strings"
)

// The deprecated combined records. SPDX retired the ids that paste a
// licence and one of its exceptions into a single licence — the
// "-with-...-exception" ids — and says in their place to use an
// expression of the licence WITH the exception. The build recognises
// each such record's exception by text (combinedExceptions in
// assets/database) and bakes it into the record; a match on such a
// record is the file holding that exception. When the licence's own text
// is confirmed in the file beside it, the two are one licence: the pair
// is folded into the one WITH expression. Nothing here names a licence:
// the records, the exception ids and the base id all come from the data.

// foldCombinedWith turns the matches of a file into its answer when the
// file holds a deprecated combined record and the licence the record
// combines with an exception: the combined match and the licence's own
// text match become one match of the licence with the exception carried
// in Exceptions, a text-found WITH expression in the shape the SPDX-line
// path uses. A combined match whose licence's text is not also confirmed
// in the file is left as it is: WITH is never answered when the base
// licence's text is absent.
func (m *licenceMatcher) foldCombinedWith(lic []License) []License {
	if m == nil || len(lic) < 2 || len(m.excByLic) == 0 {
		return lic
	}
	dropped := make([]bool, len(lic))
	for i := range lic {
		exc, id := m.exceptionOf(lic[i].LicenseIds)
		if exc == "" {
			continue
		}
		j := m.baseMatch(lic, dropped, i, id)
		if j < 0 {
			// The base licence's text is not in the file: the
			// combined record's own id stays the answer.
			continue
		}
		if !slices.Contains(lic[j].Exceptions, exc) {
			lic[j].Exceptions = append(lic[j].Exceptions, exc)
		}
		dropped[i] = true
	}
	if !slices.Contains(dropped, true) {
		return lic
	}
	out := make([]License, 0, len(lic))
	for i := range lic {
		if !dropped[i] {
			out = append(out, lic[i])
		}
	}
	return out
}

// exceptionOf returns the exception id one of ids carries on a combined
// record, and the id it was found under, or "" when no id is one.
func (m *licenceMatcher) exceptionOf(ids []string) (exc, id string) {
	for _, x := range ids {
		if e, ok := m.excByLic[x]; ok {
			return e, x
		}
	}
	return "", ""
}

// baseMatch finds the match that confirms the text of the licence a
// combined record combines with an exception: a text match whose ids
// carry the combined id's base, the part before "-with-". It is the
// highest scoring such match, the earliest in the file on a tie, or -1
// when the file confirms none.
func (m *licenceMatcher) baseMatch(lic []License, dropped []bool, skip int, combinedID string) int {
	cut := strings.Index(strings.ToLower(combinedID), "-with-")
	if cut <= 0 {
		return -1
	}
	prefix := strings.ToLower(combinedID[:cut])
	best, bestScore := -1, 0.0
	for k := range lic {
		if k == skip || dropped[k] {
			continue
		}
		if lic[k].MatchType != MatchTypeText {
			continue
		}
		if !holdsBaseID(lic[k].LicenseIds, prefix, m.excByLic) {
			continue
		}
		if best < 0 || lic[k].ScorePercentage > bestScore {
			best, bestScore = k, lic[k].ScorePercentage
		}
	}
	return best
}

// holdsBaseID reports whether ids carry the licence of a combined record
// whose id begins prefix: the base itself or an id under it, such as its
// only or or-later form. Another combined record's id does not count,
// however much it begins like the base.
func holdsBaseID(ids []string, prefix string, excByLic map[string]string) bool {
	for _, id := range ids {
		if _, combined := excByLic[id]; combined {
			continue
		}
		l := strings.ToLower(id)
		if l == prefix || strings.HasPrefix(l, prefix+"-") {
			return true
		}
	}
	return false
}
