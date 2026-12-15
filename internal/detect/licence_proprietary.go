// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"strings"
)

// Proprietary statements: a licence-named file that says all rights are
// reserved and grants nothing is not "no licence found", it is a
// proprietary statement (plan 5.2, item 4). searchcode ran lc over about
// 470 repositories and such files came back with nothing at all.
//
// The rule is deliberately narrow. It runs on a KindLicence file only,
// after everything else for that file, and only when the file holds no
// match and no SPDX expression: the match below is the whole answer for
// the file. Only licence files are looked at, because "all rights
// reserved" sits in the copyright line of nearly every BSD and MIT file,
// where the licence is named and found all the same.

// proprietaryLicenseRefID is the id such a file is answered with:
// ScanCode's reference id for a proprietary statement, lc carrying no
// licence text for it. It is in the list of ids lc knows, so an SPDX
// line naming it is read as known, but it is not in the licence
// database and no text is matched against it.
const proprietaryLicenseRefID = "LicenseRef-scancode-proprietary-license"

// proprietaryLicenseRefName and proprietaryLicenseRefText are what the
// SPDX writers declare for that id: SPDX 2.3 asks for a
// hasExtractedLicensingInfos entry, with a name and a text, for every
// LicenseRef a document uses, and there is no licence text to give here
// because there is no licence.
const (
	proprietaryLicenseRefName = "Proprietary license"
	proprietaryLicenseRefText = "lc found a statement reserving all rights, with no licence granted."
)

// proprietaryLicenseRefInfos holds the entries above by id, for
// spdxLicenseRefMapper.extractedLicences to declare beside the licences
// lc carries from assets/database/licenseref, which have texts of their
// own.
var proprietaryLicenseRefInfos = map[string]licenceRefInfo{
	proprietaryLicenseRefID: {Name: proprietaryLicenseRefName, Text: proprietaryLicenseRefText},
}

// allRightsReservedPhrase is the phrase the statement has to hold, and
// proprietaryPhrases the ones that make it proprietary rather than a
// copyright line: a reservation of rights only says what a licence's own
// copyright line says too. The wording is the list plan 5.2, item 4 gives,
// lower-cased.
const allRightsReservedPhrase = "all rights reserved"

var proprietaryPhrases = []string{
	"proprietary",
	"confidential",
	"unauthorized copying",
	"unauthorised copying",
	"without the prior written permission",
	"without prior written permission",
	"without the express written permission",
	"without express written permission",
	"may not be copied",
	"may not be reproduced",
	"may not be distributed",
	"may not be used",
	"not be redistributed",
}

// proprietaryStatement looks for a proprietary statement in content and
// returns it as the file's one match, or false when the file holds none.
//
// A statement is one paragraph: the run of consecutive lines no blank
// line breaks. Its own text, lower-cased with the whitespace collapsed,
// has to reserve all rights and hold at least one of the proprietary
// wordings, and both halves have to be in that one paragraph: the match
// carries the first and the last line of it, and the first such paragraph
// wins.
//
// A file too short to hold a statement and a wording both, but holding
// nothing but the reservation, is answered by shortProprietaryFile.
//
// The paragraph, and not the whole file, is the statement because the
// wordings are common inside licence texts that lc simply failed to
// identify: "may not be used" is the Apache-2.0 endorsement clause and
// "All Rights Reserved" is the CMU/UCD copyright line, and Net-SNMP's
// text holds both, a quarter cut off, so a file-wide test answers that
// cut text as proprietary and the accuracy baseline counts it as a wrong
// answer. A paragraph test names nothing in ./dataset (of 905 licence
// files 36 had nothing found; dataset/nuclide/LICENSE holds the two
// halves in different paragraphs and is not named). The whole file is
// wider and wrong more often; the trade is reported, not decided here.
func proprietaryStatement(content string) (Match, bool) {
	lines := strings.Split(content, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		j := i
		for j < len(lines) && strings.TrimSpace(lines[j]) != "" {
			j++
		}
		text := strings.ToLower(strings.Join(lines[i:j], " "))
		if holdsProprietaryStatement(text) {
			// The lines are 1-based and inclusive, so the paragraph
			// runs from i+1 to j: lines[j] is the blank line after it,
			// or the end of the file.
			return Match{
				LicenseIDs: []string{proprietaryLicenseRefID},
				Score:      100,
				Method:     MatchTypeProprietary,
				StartLine:  i + 1,
				EndLine:    j,
			}, true
		}
		i = j - 1
	}
	return shortProprietaryFile(lines)
}

// shortProprietaryWords is the most words a whole file may hold and still
// be answered as a proprietary statement without proprietary wording.
const shortProprietaryWords = 50

// proprietaryGrantWords are the wordings that say something was granted,
// which a reservation of rights does not. A file holding any of them is
// not a statement that grants nothing, so it is left as unidentified
// rather than called proprietary.
var proprietaryGrantWords = []string{
	"permission",
	"permitted",
	"granted",
	"grant",
	"licensed under",
	"license to",
	"licence to",
	"you may",
	"free software",
	"open source",
	"public domain",
	"redistribution",
	"redistribute",
}

// shortProprietaryFile answers a file that only reserves rights: the whole
// text, lower-cased with the whitespace collapsed, holds "all rights
// reserved", is at most shortProprietaryWords words long and grants
// nothing.
//
// A licence file that only reserves rights grants nothing, so the code
// under it is proprietary: "Copyright (c) 2020 Acme Corp. All rights
// reserved." on its own is the whole of that file's answer, and no
// paragraph rule can reach it, because there is no proprietary wording to
// find in it (plan 5.2, item 4). The word limit and the grant words are
// what keeps a cut or an unknown licence text from being called
// proprietary: a real licence, however short, and any licence text lc
// merely failed to match, is longer than fifty words or grants something.
//
// The match carries the file's first and last non-blank line, since the
// statement is the file.
func shortProprietaryFile(lines []string) (Match, bool) {
	first, last := -1, -1
	words := 0
	var builder strings.Builder
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if first == -1 {
			first = i
		}
		last = i
		if builder.Len() > 0 {
			builder.WriteByte(' ')
		}
		for _, f := range fields {
			builder.WriteString(strings.ToLower(f))
			builder.WriteByte(' ')
			words++
		}
	}
	if first == -1 {
		return Match{}, false
	}
	text := builder.String()
	if !strings.Contains(text, allRightsReservedPhrase) || words > shortProprietaryWords {
		return Match{}, false
	}
	for _, word := range proprietaryGrantWords {
		if strings.Contains(text, word) {
			return Match{}, false
		}
	}
	// The lines are 1-based and inclusive, and the statement is the
	// whole file down to its last line with text in it.
	return Match{
		LicenseIDs: []string{proprietaryLicenseRefID},
		Score:      100,
		Method:     MatchTypeProprietary,
		StartLine:  first + 1,
		EndLine:    last + 1,
	}, true
}

// holdsProprietaryStatement reports whether one text reserves all rights
// and says something proprietary. The caller lower-cases the text and
// collapses the whitespace, so the phrases are matched as plain
// substrings.
func holdsProprietaryStatement(text string) bool {
	return strings.Contains(text, allRightsReservedPhrase) && holdsProprietaryPhrase(text)
}

// holdsProprietaryPhrase reports whether one text holds any of the
// proprietary wordings.
func holdsProprietaryPhrase(text string) bool {
	for _, phrase := range proprietaryPhrases {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}
