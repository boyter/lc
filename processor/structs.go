// SPDX-License-Identifier: AGPL-3.0-only

package processor

// License is one licence a file was matched against: the SPDX ids whose
// texts are considered identical, for example "GPL-3.0" and
// "GPL-3.0-or-later", how confident the match is, and how it was made.
type License struct {
	LicenseIds      []string
	ScorePercentage float64 // 0 to 100
	MatchType       string  // one of the MatchType constants
}
