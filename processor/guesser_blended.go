// SPDX-License-Identifier: AGPL-3.0-only

package processor

import "strings"

// GuessLicense tries to guess the licence for this content based on whatever heuristics are set on the
// guesser itself, note that this is a multi stage approach where it mixes each one together
func (l *LicenceGuesser) GuessLicense(content []byte) []License {
	// now it gets tricky, the vector space will always return results
	// but unless its very confident we should always cross check against keywords
	// which allows us to get an averaged rank

	// try keywords first, and if we get anything of high confidence we should assume it was correct
	keyWordGuessLicence := l.KeyWordGuessLicence(content)
	fkeyWordGuessLicence := l.filterByPercentage(keyWordGuessLicence)

	if len(fkeyWordGuessLicence) != 0 {
		// at this point lets get the vector space guesses and see if there is any overlap between the two
		// with a high level of confidence
		vectorSpaceGuessLicence := l.VectorSpaceGuessLicence(content)
		fvectorSpaceGuessLicence := l.filterByPercentage(vectorSpaceGuessLicence)

		// right now lets check both lists to see if anything is common
		var common []License

		for _, x := range fkeyWordGuessLicence {
			for _, y := range fvectorSpaceGuessLicence {
				if ContainsString(x.LicenseIds, y.LicenseIds) {
					x.ScorePercentage = (x.ScorePercentage + y.ScorePercentage) / 2
					x.MatchType = MatchTypeBlended
					common = append(common, x)
				}
			}
		}

		fcommon := l.filterByPercentage(common)
		return l.drop0BSDButKeepISC(content, dropMITOrJSON(content, fcommon))
	}

	return nil
}

func (l *LicenceGuesser) filterByPercentage(keyWordGuessLicence []License) []License {
	// filter out anything below our cutoff %
	var filteredKeywordGuessLicence []License
	for _, x := range keyWordGuessLicence {
		if x.ScorePercentage >= l.cutoffPercentage {
			filteredKeywordGuessLicence = append(filteredKeywordGuessLicence, x)
		}
	}

	return filteredKeywordGuessLicence
}

// dropMITOrJSON applies the issue #36 fix, brought back from v1. The
// JSON licence is MIT plus "The Software shall be used for Good, not Evil.",
// so without this rule every MIT file is also reported as JSON. If the
// content does not contain the "not evil" sentence it cannot be the JSON
// licence, so JSON matches are dropped; if it does, MIT is the redundant
// one and is dropped, but only when some match carries the JSON licence,
// so a file is never left with no licence at all. Order and scores are
// otherwise untouched.
func dropMITOrJSON(content []byte, matches []License) []License {
	notEvil := strings.Contains(LcCleanText(string(content)), "not evil")
	hasJSON := false
	for _, m := range matches {
		if ContainsString(m.LicenseIds, []string{"JSON"}) {
			hasJSON = true
			break
		}
	}
	filtered := make([]License, 0, len(matches))
	for _, m := range matches {
		if notEvil && hasJSON && ContainsString(m.LicenseIds, []string{"MIT"}) {
			continue
		}
		if !notEvil && ContainsString(m.LicenseIds, []string{"JSON"}) {
			continue
		}
		filtered = append(filtered, m)
	}
	return filtered
}

// drop0BSDButKeepISC applies the 0BSD/ISC rule, the same way as the
// MIT/JSON one above. 0BSD is ISC without its condition, "provided that
// the above copyright notice and this permission notice appear in all
// copies". When the cleaned text says "provided that the above copyright
// notice" it is not 0BSD, so every match carrying 0BSD is dropped, and if
// no match carries ISC then ISC is not found: the keyword guesser may miss
// ISC entirely on texts the vector space likes (for example go-spew). ISC
// is then added from the database, scored by its own vector-space score as
// VectorSpaceGuessLicence does, and only when that reaches the cutoff. But
// other licences share the first phrase (NTP, HPND, curl), so ISC is added
// only on ISC's fuller wording, the full condition plus the warranty
// disclaimer. When 0BSD was listed along with ISC only ISC stays of the
// two. Other matches are left alone and scores and order are untouched.
func (l *LicenceGuesser) drop0BSDButKeepISC(content []byte, matches []License) []License {
	clean := LcCleanText(string(content))
	if !strings.Contains(clean, "provided that the above copyright notice") {
		return matches
	}

	dropped0BSD := false
	hasISC := false
	filtered := make([]License, 0, len(matches))
	for _, m := range matches {
		if ContainsString(m.LicenseIds, []string{"0BSD"}) {
			dropped0BSD = true
			continue
		}
		if ContainsString(m.LicenseIds, []string{"ISC"}) {
			hasISC = true
		}
		filtered = append(filtered, m)
	}
	if !dropped0BSD || hasISC {
		return filtered
	}

	// Only ISC's fuller wording tells it from the licences sharing the
	// short phrase, so only it may bring ISC in.
	if !strings.Contains(clean, "with or without fee is hereby granted provided that the above copyright notice and this permission notice appear in all copies") ||
		!strings.Contains(clean, "disclaims all warranties with regard to this software") {
		return filtered
	}

	db := l.CommonDatabase
	if l.UseFullDatabase {
		db = l.Database
	}
	con := BuildConcordance(strings.Split(clean, " "))
	for _, lic := range db {
		if !ContainsString(lic.LicenseIds, []string{"ISC"}) {
			continue
		}
		score := Relation(con, lic.Concordance) * 100
		if score >= l.cutoffPercentage {
			lic.ScorePercentage = score
			lic.MatchType = MatchTypeVector
			return append(filtered, lic)
		}
	}
	return filtered
}
