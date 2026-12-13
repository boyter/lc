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
//
// SPDX allows one WITH per licence, so a base match carries at most one
// exception, and a file holding two combined records of one licence —
// the GPL-2.0 text with the GCC and the Bison exception records, say —
// never answers "A WITH B WITH C". The single exception kept on the base
// is the best of the ones that fold into it: the combined record whose
// text matched best, the highest score, the lowest exception id on a
// tie. A base that already carries an exception — the text pass,
// foldTextExceptions, runs before this fold and chooses the exception
// the file holds the most words of — keeps it, and the combined record
// that would add a second is left as it is.
func (m *licenceMatcher) foldCombinedWith(lic []License) []License {
	if m == nil || len(lic) < 2 || len(m.excByLic) == 0 {
		return lic
	}
	dropped := make([]bool, len(lic))
	// folded keeps, per base match, the single exception that folds into
	// it, by the rule above.
	type fold struct {
		exc   string
		score float64
	}
	folded := make(map[int]fold)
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
		if len(lic[j].Exceptions) > 0 {
			// The base already carries the exception the file's
			// own words proved: it stays the one exception, and
			// this combined record is left as it is.
			continue
		}
		dropped[i] = true
		if best, ok := folded[j]; !ok ||
			lic[i].ScorePercentage > best.score ||
			(lic[i].ScorePercentage == best.score && exc < best.exc) {
			folded[j] = fold{exc: exc, score: lic[i].ScorePercentage}
		}
	}
	if !slices.Contains(dropped, true) {
		return lic
	}
	for j, f := range folded {
		lic[j].Exceptions = []string{f.exc}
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

// minExceptionFileCover is the share of an exception's cleaned words that
// must lie, in order, in a file's words outside the spans a licence text
// was aligned onto for the exception to be taken as the one the file
// holds. A miss is better than a wrong answer, so the bar is high: what
// falls short is wording that differs, not a different exception sitting
// in the file.
const minExceptionFileCover = 0.9

// exceptionSample is one SPDX exception prepared for the file pass: its
// cleaned words, their counts for the cheap bound, and the lowercased
// bases SPDX's data ties it to. Built in newLicenceMatcher, read only
// after.
type exceptionSample struct {
	id    string
	words []string
	count map[string]int
	bases []string
}

// foldTextExceptions looks for the text of any SPDX exception in the
// part of the file a licence's span does not cover, and when one is
// found there at high coverage with the base licence's text also
// matched in the file, pastes the exception onto that match: the answer
// becomes the WITH expression, in the shape foldCombinedWith gives. The
// bases come from the data where SPDX names them — the deprecated
// combined records — and where SPDX names none, any text match the
// exception sits on may take it. WITH is never answered on a match that
// is not a text match: a notice or a name in prose carries no confirmed
// licence text for the exception to join.
func (m *licenceMatcher) foldTextExceptions(words []string, covered []bool, out []License) []License {
	if m == nil || len(m.exceptions) == 0 || len(out) == 0 {
		return out
	}
	hasText := false
	for i := range out {
		if out[i].MatchType == MatchTypeText {
			hasText = true
			break
		}
	}
	if !hasText {
		return out
	}
	// The words no licence span covers, each with its place in the
	// words of the whole file: where an exception pasted beside the
	// licence's text sits, and where a span found there is measured
	// against the spans of the matches.
	var uwords []string
	uidx := make([]int, 0, len(words))
	for i := range words {
		if i < len(covered) && covered[i] {
			continue
		}
		uwords = append(uwords, words[i])
		uidx = append(uidx, i)
	}
	if len(uwords) < ngMinSize+2 {
		return out
	}
	fidx := trigramIndex(uwords)
	uct := countWords(uwords)
	// best is the exception the file holds the most of, as the build's
	// findException picks one for a combined record: the most words in
	// the file wins — the file holds that exception more than a shorter
	// variant of it — then the greatest coverage, then the longest text,
	// then the lowest id.
	type found struct {
		j       int
		uStart  int // in the uncovered words
		uEnd    int // one past the last word, in the uncovered words
		overlap int
		cov     float64
	}
	best := found{overlap: -1}
	for j := range m.exceptions {
		e := &m.exceptions[j]
		// Cheap upper bound first, as a licence text's is: the share of
		// the exception's words in what is uncovered at all.
		matched := 0
		for w, c := range e.count {
			if r := uct[w]; r > 0 {
				if r < c {
					matched += r
				} else {
					matched += c
				}
			}
		}
		if float64(matched)/float64(len(e.words)) < minExceptionFileCover {
			continue
		}
		// Then the placement itself: the words in order, at high
		// coverage, like a licence text match.
		start, end, ov, ok := align(fidx, uwords, e.words)
		if !ok {
			continue
		}
		cov := float64(ov) / float64(len(e.words))
		if cov < minExceptionFileCover {
			continue
		}
		if ov > best.overlap ||
			(ov == best.overlap && cov > best.cov) ||
			(ov == best.overlap && cov == best.cov && len(e.words) > len(m.exceptions[best.j].words)) ||
			(ov == best.overlap && cov == best.cov && len(e.words) == len(m.exceptions[best.j].words) &&
				e.id < m.exceptions[best.j].id) {
			best = found{j: j, uStart: start, uEnd: min(end, len(uwords)), overlap: ov, cov: cov}
		}
	}
	if best.overlap < 0 {
		return out
	}
	e := &m.exceptions[best.j]
	k := m.exceptionBaseMatch(out, *e, words, uidx, best.uStart, best.uEnd)
	if k < 0 {
		return out
	}
	if !slices.Contains(out[k].Exceptions, e.id) {
		out[k].Exceptions = append(out[k].Exceptions, e.id)
	}
	return out
}

// exceptionBaseMatch finds the match that carries the base licence of an
// exception found in the uncovered words [uStart, uEnd), or -1 when the
// file confirms none. The match is always a text match — never a notice,
// a name in prose, or an uncertain reading.
//
// The exception must sit on the licence it joins: its text touches the
// licence's span, or the words between the two are the licence's own —
// the span can end short of the licence's tail, and the exception is
// still pasted after the licence's text. What may not sit between is
// anything else: in the bundle files a licence section pasted without
// its text beside the exception made the nearest match the wrong one,
// and a miss is better than a wrong answer.
//
// The distance counts the uncovered words between the two spans. The
// spans of the matches are covered, so a match sits as a point among the
// uncovered words, and an exception that reaches into that point touches
// it at no distance at all: the LLVM LICENSE.TXT has its exception
// heading inside the Apache text's span, and the exception still belongs
// to that text.
//
// When SPDX's data names the exception's bases, the match must be one of
// them; when it names none, any text match may take the exception, and
// of the ones the exception sits on the highest scoring wins.
func (m *licenceMatcher) exceptionBaseMatch(out []License, e exceptionSample, words []string, uidx []int, uStart, uEnd int) int {
	// cum[i] is the number of uncovered words before the word i of the
	// whole file, so a covered span maps to a point among them.
	cum := make([]int, len(words)+1)
	uncov := make([]bool, len(words))
	for _, i := range uidx {
		uncov[i] = true
	}
	for i := range words {
		cum[i+1] = cum[i]
		if uncov[i] {
			cum[i+1]++
		}
	}
	textSet := map[string]map[string]bool{}
	best, bestScore := -1, 0.0
	for k := range out {
		if out[k].MatchType != MatchTypeText {
			continue
		}
		if len(e.bases) > 0 {
			ok := false
			for _, b := range e.bases {
				if holdsBaseID(out[k].LicenseIds, b, m.excByLic) {
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
		}
		// The uncovered words between the exception's span and the
		// match's span. The match's span is covered, so it maps to the
		// point cum[wordFrom-1] to cum[wordTo].
		onText := false
		if out[k].wordFrom > 0 {
			ms, me := cum[out[k].wordFrom-1], cum[min(out[k].wordTo, len(words))]
			gapFrom, gapTo := -1, -1
			switch {
			case uEnd <= ms:
				// The exception sits before the match's span.
				gapFrom, gapTo = uidx[min(uEnd, len(uidx))-1]+1, out[k].wordFrom-1
			case uStart >= me:
				// The exception sits after the match's span.
				gapFrom, gapTo = out[k].wordTo, uidx[uStart]
			default:
				// The exception's span reaches into the match's point:
				// it sits on the licence's own text.
				onText = true
			}
			if !onText {
				// The gap may hold the licence's own words and nothing
				// else: the span can end short of the licence's tail,
				// but no other licence's or prose's words may lie
				// between the two.
				onText = m.gapIsOwnText(out[k].LicenseIds, words, uncov, gapFrom, gapTo, textSet)
			}
		} else if len(e.bases) > 0 {
			// No span to sit on; the data's base is the whole test.
			onText = true
		}
		if !onText {
			continue
		}
		if best < 0 || out[k].ScorePercentage > bestScore {
			best, bestScore = k, out[k].ScorePercentage
		}
	}
	return best
}

// gapIsOwnText reports whether every uncovered word of words[gapFrom:gapTo]
// is a word of the texts of the records answering ids: the licence's own
// tail, and nothing else.
func (m *licenceMatcher) gapIsOwnText(ids []string, words []string, uncov []bool, gapFrom, gapTo int, sets map[string]map[string]bool) bool {
	if gapFrom >= gapTo {
		return true
	}
	set, ok := sets[idsKey(ids)]
	if !ok {
		set = map[string]bool{}
		for _, id := range ids {
			for _, r := range m.idRecs[id] {
				// The plain words, optional tails included: the
				// licence's text is the licence's, whether the
				// matcher aligned the optional part or not.
				for ti := range m.recs[r].texts {
					for _, w := range m.recs[r].texts[ti].plain {
						set[w] = true
					}
				}
			}
		}
		sets[idsKey(ids)] = set
	}
	for i := gapFrom; i < gapTo && i < len(words); i++ {
		if uncov[i] && !set[words[i]] {
			return false
		}
	}
	return true
}

// idsKey is a map key of a list of ids.
func idsKey(ids []string) string { return strings.Join(ids, "\x00") }
