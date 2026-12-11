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
		return dropMITOrJSON(content, fcommon)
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
