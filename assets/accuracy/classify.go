// SPDX-License-Identifier: AGPL-3.0-only

package main

import "slices"

// Outcome is what happened for one case.
type Outcome int

const (
	// OutcomeRight means exactly one match and it is the expected licence,
	// or nothing matched and none was expected.
	OutcomeRight Outcome = iota
	// OutcomeExtra means the expected licence was found, together with
	// other licences as well.
	OutcomeExtra
	// OutcomeWrong means something matched but the expected licence was
	// not among the matches.
	OutcomeWrong
	// OutcomeMissed means a licence was expected but nothing matched.
	OutcomeMissed
)

// String returns the name used in the table and the JSON.
func (o Outcome) String() string {
	switch o {
	case OutcomeRight:
		return "right"
	case OutcomeExtra:
		return "extra"
	case OutcomeWrong:
		return "wrong"
	case OutcomeMissed:
		return "missed"
	default:
		return "unknown"
	}
}

// classifies reports what happened for one case. expected is the SPDX id
// that should be found, or "" when no licence should be found at all. A
// match counts as the expected one when its LicenseIDs contains the id, so
// identical-text ids such as GPL-3.0-only and GPL-3.0-or-later count as the
// same.
func classifies(matches []licenceMatch, expected string) Outcome {
	if expected == "" {
		// A negative: any answer at all is a false positive.
		if len(matches) == 0 {
			return OutcomeRight
		}
		return OutcomeWrong
	}
	if len(matches) == 0 {
		return OutcomeMissed
	}
	found := false
	for _, m := range matches {
		if slices.Contains(m.LicenseIDs, expected) {
			found = true
			break
		}
	}
	if !found {
		return OutcomeWrong
	}
	if len(matches) == 1 {
		return OutcomeRight
	}
	return OutcomeExtra
}

// topIsExpected reports whether the highest scoring match is the expected
// licence. This counts the first match with the highest score when scores
// tie, so the answer depends only on the order Detect returned. For a
// negative it is true when nothing matched.
func topIsExpected(matches []licenceMatch, expected string) bool {
	if len(matches) == 0 {
		return expected == ""
	}
	best := 0
	for i := 1; i < len(matches); i++ {
		if matches[i].Score > matches[best].Score {
			best = i
		}
	}
	if expected == "" {
		return false
	}
	return slices.Contains(matches[best].LicenseIDs, expected)
}

// licenceMatch is the part of a processor.Match the benchmark uses. Keeping
// it here means the tests do not need to import the detector at all.
type licenceMatch struct {
	// LicenseIDs holds the SPDX ids of the licence, more than one when the
	// texts are considered identical.
	LicenseIDs []string
	// Score is the confidence of the match in percent.
	Score float64
}
