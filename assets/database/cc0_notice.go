// SPDX-License-Identifier: AGPL-3.0-only

package main

// The human-readable waiver of CC0, as notice data for CC0-1.0.
//
// The licence files a project leaves for CC0 are often READMEs carrying
// the CC0 badge and the waiver CC0's own site gives people to write:
//
//     To the extent possible under law, <name> has waived all copyright
//     and related or neighboring rights to this work.
//
// That sentence is not in SPDX's CC0-1.0 text, so no notice derived
// from the text carries it and a README stating it said nothing lc knew.
// It is notice data of CC0-1.0 and of no other licence: the name of the
// person waiving is a slot the template marks as taking any text, so
// the baked notice carries the sentence with the name out and a file
// filling the name in still holds every word of it.

const (
	cc0WaiverID = "CC0-1.0"

	// cc0WaiverHeader is the waiver with the name of the person
	// waiving written as a placeholder the template takes out.
	cc0WaiverHeader = "To the extent possible under law, THE PERSON WAIVING has waived all copyright and related or neighboring rights to this work."

	// cc0WaiverTemplate marks the placeholder as a slot taking any
	// text, so stripHeaderVars takes it out of the baked notice and
	// MatchOptionalRangesWithVars would mark it optional.
	cc0WaiverTemplate = `To the extent possible under law, <<var name="Copyright Statement";original="THE PERSON WAIVING";match=".*">> has waived all copyright and related or neighboring rights to this work.`
)
