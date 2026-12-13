// SPDX-License-Identifier: AGPL-3.0-only

package detect

// License is one licence a file was matched against: the SPDX ids whose
// texts are considered identical, for example "GPL-3.0" and
// "GPL-3.0-or-later", how confident the match is, and how it was made.
type License struct {
	LicenseIds []string
	// Exceptions holds the SPDX exception ids of a WITH expression found
	// in the text: the licence of LicenseIds with these exceptions pasted
	// after it, in the shape SPDX retired the combined ids for. Set on a
	// text match only, when the exception's text was found in the file
	// beside the licence's own (matcher_exception.go).
	Exceptions      []string
	ScorePercentage float64 // 0 to 100
	MatchType       string  // one of the MatchType constants
	// StartLine and EndLine are the 1-based, inclusive lines of the
	// file the match was found in: the first and last line of the span
	// its text or notice was aligned onto. They are 0 when lc cannot
	// say where the match sits, as with a licence named in prose. The
	// lines are of the content the matcher was given, which for a file
	// cut by the size limit is the cut part.
	StartLine int
	EndLine   int
	// wordFrom and wordTo are where the matcher found the match in the
	// cleaned words of the file region it read: the 1-based positions
	// of the first and last word of the span, 0 when unknown. The
	// entry point holding the file content maps them to StartLine and
	// EndLine with setLines before answering.
	wordFrom, wordTo int
}
