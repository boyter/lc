// SPDX-License-Identifier: AGPL-3.0-only

package processor

// The two safety nets that came before the matcher and stay after it:
// the "not evil" rule (plan 2.5.1) and the 0BSD/ISC rule (plan 2.5.2).
// Both are exact on the words they look at and neither can be wrong about
// what it checks, so they run last on whatever the matcher found.

import (
	"strings"
)

// iscCutoff: the vector-space share the ISC safety net (2.5.2) needs
// before it may bring ISC in from the database.
const iscCutoff = 60.0

// netFallback holds, for the named safety-net rules below, the word
// counts of the record the rule scores a file against when the matcher
// itself found nothing, and whether that record was found at all. The
// rules name their licences here, so the matcher itself names none.
type netFallback struct {
	// iscCon is the word counts of the ISC record's first text, cleaned
	// the way the 0BSD/ISC rule always has, for the rule to fall back on.
	iscCon Concordance
	hasISC bool
}

// initNetFallback finds the record the 0BSD/ISC safety net (2.5.2) falls
// back on and prepares its word counts the way that rule has always
// scored them. Called once when the matcher is built.
func (m *licenceMatcher) initNetFallback() {
	for i := range m.recs {
		if ContainsString(m.recs[i].ids, []string{"ISC"}) && len(m.recs[i].texts) > 0 {
			m.net.iscCon = BuildConcordance(m.recs[i].texts[0].plain)
			m.net.hasISC = true
			return
		}
	}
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

// mit0ConditionsLeadIn is the lead-in MIT gives its conditions
// paragraph, and a phrase MIT-0's text never holds.
const mit0ConditionsLeadIn = "subject to the following conditions"

// dropMIT0WithConditions applies the shape of the 0BSD rule to MIT-0:
// MIT-0 is MIT with its conditions paragraph taken out, so a file that
// states the lead-in of a conditions paragraph holds conditions MIT-0
// does not have, and its MIT-0 matches are dropped. A copy of MIT-0
// alone never holds the phrase, so the rule cannot touch one; a file
// that holds it and matches MIT-0 is a hybrid or a MIT copy missing its
// paragraph, and a miss is better than a wrong answer. Like the 0BSD
// rule this looks only at the exact words and cannot be wrong about
// what it checks.
func dropMIT0WithConditions(content []byte, matches []License) []License {
	if !strings.Contains(LcCleanText(string(content)), mit0ConditionsLeadIn) {
		return matches
	}
	filtered := make([]License, 0, len(matches))
	for _, mat := range matches {
		if ContainsString(mat.LicenseIds, []string{"MIT-0"}) {
			continue
		}
		filtered = append(filtered, mat)
	}
	return filtered
}

// drop0BSDButKeepISC applies the 0BSD/ISC rule. 0BSD is ISC without its
// condition, "provided that the above copyright notice and this permission
// notice appear in all copies". When the cleaned text says "provided that
// the above copyright notice" it is not 0BSD, so every match carrying 0BSD
// is dropped, and if no match carries ISC then ISC is not found: the
// matcher may miss ISC entirely on texts its proposals never reach (for
// example go-spew). ISC is then added from the database, scored by its own
// vector-space score, and only when that reaches the cutoff. But other
// licences share the first phrase (NTP, HPND, curl), so ISC is added only
// on ISC's fuller wording, the full condition plus the warranty
// disclaimer. When 0BSD was listed along with ISC only ISC stays of the
// two. Other matches are left alone and scores and order are untouched.
func (m *licenceMatcher) drop0BSDButKeepISC(content []byte, matches []License) []License {
	clean := LcCleanText(string(content))
	if !strings.Contains(clean, "provided that the above copyright notice") {
		return matches
	}

	dropped0BSD := false
	hasISC := false
	filtered := make([]License, 0, len(matches))
	for _, mat := range matches {
		if ContainsString(mat.LicenseIds, []string{"0BSD"}) {
			dropped0BSD = true
			continue
		}
		if ContainsString(mat.LicenseIds, []string{"ISC"}) {
			hasISC = true
		}
		filtered = append(filtered, mat)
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
	if !m.net.hasISC {
		return filtered
	}
	con := BuildConcordance(strings.Split(clean, " "))
	score := Relation(con, m.net.iscCon) * 100
	if score >= iscCutoff {
		return append(filtered, License{
			LicenseIds:      []string{"ISC"},
			ScorePercentage: clampScore(score),
			MatchType:       MatchTypeVector,
		})
	}
	return filtered
}
