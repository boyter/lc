// SPDX-License-Identifier: AGPL-3.0-only

package processor

import "slices"

// Match is a single licence match found in a file.
type Match struct {
	// LicenseIDs holds the SPDX ids of the licence. There are several when
	// their texts are considered identical, for example "GPL-3.0" and
	// "GPL-3.0-or-later".
	LicenseIDs []string
	// Score is the confidence of the match in percent, 0 to 100.
	Score float64
	// Method is how the match was made, one of the MatchType constants.
	Method string
}

// Detection is everything detected in a single file.
type Detection struct {
	// LicenceFile is true when KindOf says the file is a licence file
	// (KindLicence).
	LicenceFile bool
	// Matches holds what was found, empty when nothing matched.
	Matches []Match
	// Expressions holds the parsed SPDX-License-Identifier expressions
	// found in the file, one per line, in order. SPDX lines are read in
	// every file, so this is filled whatever the kind.
	Expressions []Expression
}

// Detector runs licence detection on file contents. One Detector loads the
// licence database once and is safe to use from many goroutines at once.
type Detector struct {
	common LicenceGuesser
	full   LicenceGuesser
}

// NewDetector loads the licence data once and returns a Detector ready for
// use. Both the common and full guessers share the one loaded database.
func NewDetector() (*Detector, error) {
	common := LicenceGuesser{keyword: true, vectorspace: true, cutoffPercentage: 60}
	if err := common.loadDatabase(); err != nil {
		return nil, err
	}
	// The full guesser is a copy of the struct value with the full database
	// switched on, so the data above is loaded once and shared.
	full := common
	full.UseFullDatabase = true
	return &Detector{common: common, full: full}, nil
}

// Detect runs all detection for one file and never touches the disk. It is
// safe to call from many goroutines at once. It does not truncate content:
// callers such as Scanner decide how much to hand in.
func (d *Detector) Detect(filename string, content []byte) Detection {
	kind := KindOf(filename)
	expressions := (&SpdxDetector{}).SpdxDetect(string(content))

	// The ids of every expression, malformed ones included. These are
	// the last answer, so a text match in a licence file beats them,
	// but nothing else does.
	ids, valid := spdxMatches(expressions)

	// SPDX lines are the one answer lc can be certain of, so a valid one
	// beats any text match: report those ids and stop.
	if valid {
		return Detection{
			LicenceFile: kind == KindLicence,
			Matches:     ids,
			Expressions: expressions,
		}
	}

	// Nothing certain was found. Only real licence files are matched
	// against the licence texts; source files named like a licence and
	// READMEs are not, until short notices are handled.
	if kind != KindLicence {
		return Detection{Matches: ids, Expressions: expressions}
	}

	// Guess against the common database first, and only use the full one
	// when nothing was found
	license := d.common.GuessLicense(content)
	if len(license) == 0 {
		license = d.full.GuessLicense(content)
	}

	if len(license) == 0 {
		return Detection{LicenceFile: true, Matches: ids, Expressions: expressions}
	}

	matches := make([]Match, 0, len(license))
	for _, x := range license {
		matches = append(matches, Match{
			// Clone so a caller editing a result cannot corrupt the shared
			// licence database for everyone else.
			LicenseIDs: slices.Clone(x.LicenseIds),
			Score:      x.ScorePercentage,
			Method:     x.MatchType,
		})
	}
	return Detection{LicenceFile: true, Matches: matches, Expressions: expressions}
}

// spdxMatches turns SPDX expressions into matches, one match per known
// licence id, once each, in order. Unknown ids are shown in Expressions
// only. Malformed expressions are included too: their ids may be prose,
// so a valid expression beats them and a text match in a licence file
// beats them, but they are all lc can say about the file otherwise.
// The second result is true when at least one expression is valid: not
// malformed and holding a known licence id.
func spdxMatches(expressions []Expression) ([]Match, bool) {
	var matches []Match
	seen := map[string]bool{}
	valid := false
	for _, expr := range expressions {
		for _, id := range expr.Licenses {
			if !id.Known {
				continue
			}
			// valid is set before the seen check: an id first seen in a
			// malformed expression must not hide a later valid one.
			if !expr.Malformed {
				valid = true
			}
			if seen[id.ID] {
				continue
			}
			seen[id.ID] = true
			matches = append(matches, Match{
				LicenseIDs: []string{id.ID},
				Score:      100,
				Method:     MatchTypeSpdx,
			})
		}
	}
	return matches, valid
}
