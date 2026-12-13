// SPDX-License-Identifier: AGPL-3.0-only

package detect

// The short notices of plan 2.6: licences stated without their full
// text, in a README or in the first comment of a source file. The header
// samples of the licence data are aligned here the way texts are, with
// the same runs, floor and rival rules; what a README says by name is
// looked for in the names and ids the data carries, never in a licence
// named in code.

import (
	"slices"
	"sort"
	"strings"
)

// The cheap test every notice pass runs first, to keep big scans fast:
// a file without any of these words holds no notice worth aligning.
var noticePrefilterWords = []string{"licen", "copyright", "permission", "redistribut"}

// commentSearchBytes is how far into a source file the first comment
// block is looked for.
const commentSearchBytes = 4096

// sourceFullTextBytes is the least a first comment block may be for the
// full matcher to run on it as well: a block that small cannot hold a
// licence text, and aligning one against the whole database for nothing
// is what would make big scans slow.
const sourceFullTextBytes = 1500

// README notice scores, agreed 2026-12-13: a notice a README states is
// a claim, not a text, so it scores at most 60; a bare name at most 40.
const (
	readmeNoticeScore = 60.0
	readmeNameScore   = 40.0
)

// noticePrefilter reports whether content holds any of the words a
// notice is made of. It is the cheap test the plan asks for, run before
// anything is cleaned or aligned.
func noticePrefilter(content []byte) bool {
	for _, w := range noticePrefilterWords {
		if ciContains(content, w) {
			return true
		}
	}
	return false
}

// ciContains reports whether the lower-case sub sits in b, ignoring
// letter case, without allocating.
func ciContains(b []byte, sub string) bool {
	n := len(sub)
	if n == 0 || n > len(b) {
		return false
	}
	for i := 0; i+n <= len(b); i++ {
		j := 0
		for j < n {
			c := b[i+j]
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != sub[j] {
				break
			}
			j++
		}
		if j == n {
			return true
		}
	}
	return false
}

// firstCommentBlock returns the first comment block of content, or nil
// when the file does not open with one: a blank line, a shebang and an
// XML declaration or doctype may come before it. The second result is
// the 1-based line of content the block's first line sits on, so a line
// read from the block maps back to the file. The block is one of a
// run of line comments all of one style (//, #, --, ; or %), a
// /* ... */ block, or a <!-- ... --> block. Only the first
// commentSearchBytes are looked at: a notice belongs to the top of a
// file.
func firstCommentBlock(content []byte) ([]byte, int) {
	if len(content) > commentSearchBytes {
		content = content[:commentSearchBytes]
	}
	lines := strings.Split(string(content), "\n")
	i := 0
	for i < len(lines) {
		t := strings.TrimSpace(lines[i])
		if t == "" || strings.HasPrefix(t, "#!") || strings.HasPrefix(t, "<?") ||
			strings.HasPrefix(strings.ToUpper(t), "<!DOCTYPE") {
			i++
			continue
		}
		break
	}
	if i >= len(lines) {
		return nil, 0
	}
	blockLine := i + 1
	first := strings.TrimSpace(lines[i])
	rest := func(closer string) []byte {
		var out []string
		for ; i < len(lines); i++ {
			out = append(out, lines[i])
			if strings.Contains(lines[i], closer) {
				return []byte(strings.Join(out, "\n"))
			}
		}
		// The block never closes: what is there is still the block a
		// reader would see, cut short.
		return []byte(strings.Join(out, "\n"))
	}
	switch {
	case strings.HasPrefix(first, "/*"):
		return rest("*/"), blockLine
	case strings.HasPrefix(first, "<!--"):
		return rest("-->"), blockLine
	}
	for _, style := range []string{"//", "#", "--", ";", "%"} {
		if !strings.HasPrefix(first, style) {
			continue
		}
		var out []string
		for ; i < len(lines); i++ {
			t := strings.TrimSpace(lines[i])
			if t == "" || !strings.HasPrefix(t, style) {
				break
			}
			out = append(out, t)
		}
		if len(out) == 0 {
			return nil, 0
		}
		return []byte(strings.Join(out, "\n")), blockLine
	}
	return nil, 0
}

// guessReadme is the answer for a README: the full matcher over the
// whole file, headers first and texts beside them, and when that finds
// nothing, what the README says by name. The whole file, not its head:
// the "License" section a README keeps at the end is where a notice
// belongs as much as anywhere, and a notice read only from the first few
// kilobytes is missed. Notices a README states score at most 60 and bare
// names at most 40, because a claim in prose is weaker than a text.
func (m *licenceMatcher) guessReadme(content []byte) []License {
	if !noticePrefilter(content) {
		return nil
	}
	pol := noticePolicy{cap: readmeNoticeScore, method: MatchTypeReadmeNotice}
	res := m.guessWithPolicy(content, pol)
	if len(res) > 0 {
		res = dropMITOrJSON(content, res)
		res = dropMIT0WithConditions(content, res)
		return m.drop0BSDButKeepISC(content, res)
	}
	return m.guessNames(content, false)
}

// guessLicenceFile is the answer for a licence file: its texts and
// notices first, and, when the file holds none of them, the licences it
// names. A licence file that only says "Creative Commons Attribution 4.0
// International License (CC BY 4.0)" and links to it states a licence as
// surely as a README does.
func (m *licenceMatcher) guessLicenceFile(content []byte) []License {
	if res := m.guess(content); len(res) > 0 {
		return res
	}
	if !noticePrefilter(content) {
		return nil
	}
	if words, _ := m.fileWords(content); len(words) > namedFileWords {
		return nil
	}
	return m.guessNames(content, true)
}

// namedFileWords is the most words a licence file may hold and still be
// read as naming a licence rather than talking about them: "Creative
// Commons Attribution 4.0 International License (CC BY 4.0)" and a link
// is a licence stated, a page of prose naming five licences is not.
const namedFileWords = 100

// guessNames is what a file says about licences by name, once no text of
// one is confirmed in it: the SPDX names it holds, one record each, and
// the bare licence ids a "license" word introduces. A name is only a
// name: no version is read out of prose, so "released under the GPL"
// says nothing at all, and a name without its version cannot match.
// licenceFile says the file is itself the licence: it is reported as
// "named", a bare id may be read before the licensing word too, and the
// spellings of a name are read as the file writes them (nameStated).
func (m *licenceMatcher) guessNames(content []byte, licenceFile bool) []License {
	nameMethod := MatchTypeReadmeNotice
	if licenceFile {
		nameMethod = MatchTypeNamed
	}
	toks, tokLines := nameTokenLines(string(content))
	if len(toks) == 0 {
		return nil
	}

	// The names the SPDX data carries, a record each, longest first so
	// a record is named once by its fullest name.
	var found []License
	named := map[int]bool{}
	entries := make([]nameEntry, len(m.nameEntries))
	copy(entries, m.nameEntries)
	sort.Slice(entries, func(a, b int) bool { return len(entries[a].toks) > len(entries[b].toks) })
	for _, ne := range entries {
		if named[ne.rec] {
			continue
		}
		start, end := m.nameStated(toks, ne, licenceFile)
		if start < 0 {
			continue
		}
		named[ne.rec] = true
		// The match carries the lines of the words that named the
		// licence: the mention's first and last token.
		found = append(found, m.nameLicense(ne.rec, readmeNoticeScore, nameMethod,
			tokLines[start], tokLines[end-1]))
	}
	if len(found) > 0 {
		return found
	}

	// The bare ids a "license" word introduces, such as "License: MIT".
	// Only a licence file also reads them the other way round: a file
	// that is the licence says "under the MIT license" of itself, while
	// a README may say it of another project's.
	return m.bareNames(toks, tokLines, licenceFile, nameMethod)
}

// nameTokenLines cleans content into the words the naming passes read
// and, per word, the 1-based line it sits on. It is the word list
// strings.Fields(LcCleanText(content)) has always given, word for word:
// the cleaner turns every byte outside [a-z0-9] into a space, so no word
// crosses a line break and cleaning line by line gives the same words.
// The lines are what a named match carries: where the words that named
// the licence sit.
func nameTokenLines(content string) (toks []string, lines []int) {
	for i, line := range strings.Split(content, "\n") {
		ws := strings.Fields(LcCleanText(line))
		if len(ws) == 0 {
			continue
		}
		toks = append(toks, ws...)
		for range ws {
			lines = append(lines, i+1)
		}
	}
	return toks, lines
}

// nameLicense builds the match for one record named in a README or a
// licence file, carrying the lines startLine to endLine, inclusive, the
// words that named it sit on.
func (m *licenceMatcher) nameLicense(rec int, score float64, method string, startLine, endLine int) License {
	ids := slices.Clone(m.recs[rec].answer)
	sort.Strings(ids)
	return License{LicenseIds: ids, ScorePercentage: score, MatchType: method,
		StartLine: startLine, EndLine: endLine}
}

// nameGapWords are the words a name mention may skip between the words
// of a name: licensing-generic ones a README may put in without naming
// another licence ("Apache License Version 2.0" for "Apache License
// 2.0"). A word that is part of a name of its own is no gap: "ShareAlike"
// read as a gap let a name of one licence match a file stating another's.
var nameGapWords = map[string]bool{
	"version": true, "v": true, "the": true, "of": true,
}

// nameGlueMax is the most words of a name or an id one file token may
// be written as: "noncommercial" for the name's "non commercial", and
// "agplv3" for the id's "agpl v 3". Files write these spellings with
// hyphens and camel case, which the cleaning takes to one word. Only a
// licence file is read this way: see nameStated.
const nameGlueMax = 3

// noGlue is the glue limit where no spelling but the one the data
// carries is read: a README, whose prose names other things' licences.
const noGlue = 1

// glueEq reports whether t is the run of words written as one token,
// with nothing between them: "noncommercial" for ["non",
// "commercial"], "gplv3" for ["gpl", "v", "3"].
func glueEq(t string, run []string) bool {
	if len(run) < 2 {
		return len(run) == 1 && run[0] == t
	}
	n := 0
	for _, w := range run {
		n += len(w)
	}
	if n != len(t) {
		return false
	}
	var b strings.Builder
	b.Grow(n)
	for _, w := range run {
		b.WriteString(w)
	}
	return b.String() == t
}

// nameMentionedEnd reports whether toks hold a name's words in order,
// with a short gap of a licensing-generic word between them ("Apache
// License Version 2.0" for "Apache License 2.0") and a licensing word
// not far before: a name spoken of in passing, far from any word of
// licensing, is the false positive the plan warns of. It returns the
// span of the mention in toks, first and last token plus one: the end is
// the index of the token after the mention, the first token the mention
// did not read, and -1, -1 when the name is not mentioned. glue is how many of
// the name's words one file token may be written as, so a word may be
// written joined with the word after it ("Attribution-NonCommercial"
// for "Attribution Non Commercial"): nameGlueMax in a licence file,
// noGlue anywhere else (nameStated).
func nameMentionedEnd(toks, name []string, glue int) (int, int) {
	for start := 0; start < len(toks); start++ {
		head := 0
		for g := 1; g <= glue && g <= len(name); g++ {
			if glueEq(toks[start], name[:g]) {
				head = g
				break
			}
		}
		if head == 0 {
			continue
		}
		if !licensingWordNear(toks, start) {
			continue
		}
		// The head consumed one file token, how many words of the
		// name soever it wrote.
		i, skips, j := start+1, 0, head
		ok := true
		for j < len(name) {
			matched := false
			for k := 0; k <= 2 && i+k < len(toks); k++ {
				for g := 1; g <= glue && j+g <= len(name); g++ {
					if glueEq(toks[i+k], name[j:j+g]) {
						i += k + 1
						skips += k
						j += g
						matched = true
						break
					}
				}
				if matched {
					break
				}
				if !nameGapWords[toks[i+k]] {
					break
				}
			}
			if !matched {
				ok = false
				break
			}
		}
		if ok && skips <= 4 {
			return start, i
		}
	}
	return -1, -1
}

// allDigits reports whether t is one or more digits and nothing else.
func allDigits(t string) bool {
	if t == "" {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] < '0' || t[i] > '9' {
			return false
		}
	}
	return true
}

// idVersionForms returns the spellings of a cleaned licence id with
// its version written on as "v" + the version's numbers: "AGPL-3.0"
// as the words "agpl v 3", and again with the whole version "agpl v
// 3 0". A trailing 0 of the version is left off the shorter one, as
// files write "GPLv3" for GPL-3.0. Ids whose numbers are not a version
// at all ("BSD-3-Clause") give nothing: only an id that is a stem
// followed by nothing but numbers has a version to spell.
func idVersionForms(id string) [][]string {
	toks := strings.Fields(LcCleanText(id))
	i := 0
	for i < len(toks) && !allDigits(toks[i]) {
		i++
	}
	if i == 0 || i == len(toks) {
		return nil
	}
	for _, t := range toks[i:] {
		if !allDigits(t) {
			return nil
		}
	}
	full := make([]string, 0, len(toks)+1)
	full = append(full, toks[:i]...)
	full = append(full, "v")
	full = append(full, toks[i:]...)
	out := [][]string{full}
	if len(toks) > i+1 && toks[len(toks)-1] == "0" {
		short := slices.Clone(full)
		out = append(out, short[:len(short)-1])
	}
	return out
}

// leadVersionForm returns the name with its version moved to the
// front, for the files that write "version 2.0 of the Apache License"
// rather than "Apache License, Version 2.0": the word "version", the
// version's numbers, then the name's words before the version, with
// the tail after it ("only", "or later") dropped: a mention need not
// say which of a licence's versions it is, and the answer carries
// both. It returns nil when the name holds no version to move.
func leadVersionForm(name []string) []string {
	for i := 0; i < len(name); i++ {
		if name[i] != "v" && name[i] != "version" {
			continue
		}
		j := i + 1
		for j < len(name) && allDigits(name[j]) {
			j++
		}
		if j == i+1 || i == 0 {
			continue
		}
		form := make([]string, 0, len(name)+1)
		form = append(form, "version")
		form = append(form, name[i+1:j]...)
		form = append(form, name[:i]...)
		return form
	}
	if len(name) > 1 && allDigits(name[len(name)-1]) {
		i := len(name)
		for i > 0 && allDigits(name[i-1]) {
			i--
		}
		if i == 0 || i == len(name) {
			return nil
		}
		form := make([]string, 0, len(name)+1)
		form = append(form, "version")
		form = append(form, name[i:]...)
		form = append(form, name[:i]...)
		return form
	}
	return nil
}

// nameStated reports whether toks state the licence the name entry is
// the name of: the name itself, the name with its version moved to the
// front ("version 2.0 of the Apache License"), or one of the record's
// ids with its version glued on ("GNU AGPLv3", "GPLv3", "LGPLv2.1").
// Every spelling still carries the version: a name without one states
// nothing, as it never did. It returns the span of the mention it
// accepted, first and last token plus one, or -1, -1 when nothing is
// stated: the words that named the licence, for the match's lines.
//
// Only a licence file gets the other spellings. A README is prose, and
// its prose names licences that are not the project's own: a dependency's
// ("jsartoolkit5 is under LGPLv3"), a logo's, a badge's. A file that is
// the licence, by contrast, states one licence and nothing else, so its
// spellings are read as it writes them. In any other file only the
// SPDX names written the way the data writes them count, as before.
func (m *licenceMatcher) nameStated(toks []string, ne nameEntry, licenceFile bool) (int, int) {
	glue := noGlue
	if licenceFile {
		glue = nameGlueMax
	}
	if start, end := nameMentionedEnd(toks, ne.toks, glue); start >= 0 {
		return start, end
	}
	if !licenceFile {
		return -1, -1
	}
	if form := leadVersionForm(ne.toks); form != nil {
		if start, end := nameMentionedEnd(toks, form, glue); start >= 0 {
			return start, end
		}
	}
	for _, form := range m.idSpellings[ne.rec] {
		start, end := nameMentionedEnd(toks, form, glue)
		if start < 0 {
			continue
		}
		// The version the file writes does not go on past the
		// mention: "LGPLv2.1" is LGPL-2.1 and not LGPL-2.0 with a
		// stray 1, so a spelling whose last word a digit follows is
		// not this record's.
		if end < len(toks) && allDigits(toks[end]) {
			continue
		}
		return start, end
	}
	return -1, -1
}

// licensingWords are the words a name mention needs near it: the name
// of a licence spoken of as such, not merely present.
var licensingWords = map[string]bool{
	"licensed": true, "license": true, "licenses": true,
	"licence": true, "licences": true, "licenced": true,
	"under": true, "released": true, "distributed": true,
	"available": true, "governed": true, "covered": true,
	"terms": true,
}

// licensingWordNear reports whether a licensing word sits within six
// tokens before a name mention starting at start.
func licensingWordNear(toks []string, start int) bool {
	lo := max(0, start-6)
	for _, t := range toks[lo:start] {
		if licensingWords[t] {
			return true
		}
	}
	return false
}

// bareNameGap is how far from the licensing word a bare id may sit,
// tokens, on either side of it.
const bareNameGap = 4

// toksGlued reports whether toks hold want's words between from and
// stop, in order, each its own token or, where a file writes them as
// one word ("License: GPLv3"), written joined with the words after
// it, and returns the index of the token after the run, or -1 when the
// words are not there. stop may be len(toks); for the id before a
// licensing word it is that word's position, so the id ends where the
// word begins. glue is how many of want's words one token may be
// written as: a README gets noGlue, a licence file nameGlueMax
// (nameStated). The index is the run's end, for the match's lines.
func toksGlued(toks []string, from, stop int, want []string, glue int) int {
	if from < 0 || stop > len(toks) || from > stop {
		return -1
	}
	pos, j := from, 0
	for j < len(want) {
		if pos >= stop {
			return -1
		}
		matched := false
		for g := 1; g <= glue && j+g <= len(want); g++ {
			if glueEq(toks[pos], want[j:j+g]) {
				j += g
				pos++
				matched = true
				break
			}
		}
		if !matched {
			return -1
		}
	}
	return pos
}

// isBareNameWord reports whether t is a word that makes the id beside it
// the name of the licence the file is under.
func isBareNameWord(t string) bool {
	switch t {
	case "license", "licenses", "licensed", "licence", "licences", "licenced":
		return true
	}
	return false
}

// bareNames finds the licence ids a "license" word gives in a README or
// a licence file: "License: MIT", "licensed under Apache-2.0", and the
// same words the other way round, "under the MIT license", which is how
// most files say it. The ids are the ones the SPDX list knows, cleaned
// the way the data is, so no licence is named here; a bare name scores
// 40 and says only that the file is named after the licence. nameMethod
// is how the hit is reported, licenceFile whether the id may also be
// read before the licensing word, and lines, per token of toks, the line
// it sits on: the match carries the lines of the licensing word and the
// id beside it.
func (m *licenceMatcher) bareNames(toks []string, lines []int, licenceFile bool, nameMethod string) []License {
	if len(m.idList) == 0 {
		return nil
	}
	glue := noGlue
	if licenceFile {
		glue = nameGlueMax
	}
	type hit struct {
		rec      int
		from, to int
	}
	var hits []hit
	seen := map[int]bool{}
	for i, t := range toks {
		if !isBareNameWord(t) {
			continue
		}
		// The id follows the word within four tokens, longest first so
		// "Apache-2.0" is not read as a shorter id. In a licence file a
		// version glued on the stem counts too ("License: GPLv3"). The
		// mention runs from the licensing word to the last token of the
		// id, for the match's lines.
		end := min(len(toks), i+5)
		for _, e := range m.idList {
			if len(e.toks) > end-i-1 {
				continue
			}
			pos := toksGlued(toks, i+1, len(toks), e.toks, glue)
			if pos < 0 {
				continue
			}
			if seen[e.rec] {
				continue
			}
			seen[e.rec] = true
			hits = append(hits, hit{rec: e.rec, from: i, to: pos - 1})
			break
		}
		// And the id may come before the word instead, "under the MIT
		// license", within the same four tokens. Only a licence file
		// reads it that way: a README that says "MIT licensed" of
		// another project's software is not naming itself. The mention
		// runs from the id's first token to the licensing word.
		if !licenceFile {
			continue
		}
		lo := max(0, i-bareNameGap)
		for start := i - 1; start >= lo; start-- {
			for _, e := range m.idList {
				if toksGlued(toks, start, i, e.toks, glue) < 0 {
					continue
				}
				if seen[e.rec] {
					continue
				}
				seen[e.rec] = true
				hits = append(hits, hit{rec: e.rec, from: start, to: i})
			}
		}
	}
	if len(hits) == 0 {
		return nil
	}
	method := MatchTypeReadmeName
	if nameMethod == MatchTypeNamed {
		method = MatchTypeNamed
	}
	var out []License
	for _, h := range hits {
		out = append(out, m.nameLicense(h.rec, readmeNameScore, method, lines[h.from], lines[h.to]))
	}
	return out
}

// guessSourceComment is the answer for a source file: the licences whose
// short notices sit in its first comment block. Headers are aligned
// first; a block big enough to hold a whole licence is also run through
// the full matcher, for the files that paste one into a comment.
func (m *licenceMatcher) guessSourceComment(content []byte) []License {
	if !noticePrefilter(content) {
		return nil
	}
	block, blockLine := firstCommentBlock(content)
	if block == nil {
		return nil
	}
	words, harm, _, offs := matchWordsOffsets(string(block))
	fw, _, _, _, foffs := filterPlaceholders(words, harm, nil, nil, offs)
	if len(fw) < minSearch {
		return nil
	}
	pol := noticePolicy{cap: 90, method: MatchTypeNotice}
	res := m.guessHeaderSamples(fw, pol)
	if len(res) > 0 {
		// The notice sits on a span of the block's words: map it to
		// the block's lines, then on to the file's.
		setLines(res, string(block), foffs, blockLine-1)
		return res
	}
	// A block big enough to hold a whole licence is also run through
	// the texts: the files that paste one into a comment. Their lines
	// were mapped onto the block already; shift them onto the file.
	if len(block) >= sourceFullTextBytes {
		res = m.guessTexts(block)
		if len(res) > 0 {
			shiftLines(res, blockLine-1)
			res = dropMITOrJSON(block, res)
			res = dropMIT0WithConditions(block, res)
			return m.drop0BSDButKeepISC(block, res)
		}
	}
	return nil
}

// nameWinLen is the length, in words, of the run of another licence's
// name that rules a notice out: four words of a name ("gnu lesser
// general", "lesser general public") is the name spoken, three is too
// little to tell one GNU licence from another ("general public license"
// is every GNU licence's).
const nameWinLen = 4

// nameWinCommon is how many names may hold a word before the word is no
// longer one that tells a name from another: "license" sits in 282 names
// and "version" in 14, neither tells anything, while "lesser" sits in 8
// and "library" in 12 and are those licences' own. A run of a name only
// rules a notice out when it carries a word below this count, and a
// merged notice is only believed when it carries one of its own.
const nameWinCommon = 13

// nameStopWords are the English words a name run may not lean on to be
// distinctive: "the license of with" is every name's tail and head, not
// a name. Licensing-generic words, as nameGapWords are for the README
// passes; no licence is named here.
var nameStopWords = map[string]bool{
	"the": true, "of": true, "with": true, "and": true, "or": true,
	"in": true, "for": true, "to": true, "a": true, "an": true,
	"on": true, "v": true, "version": true,
}

// winDistinct reports whether a run of a name carries a word that tells
// the name from another licence's: a word few names hold and no English
// stop word.
func winDistinct(win []string, freq map[string]int) bool {
	for _, w := range win {
		if nameStopWords[w] {
			continue
		}
		if freq[w] < nameWinCommon {
			return true
		}
	}
	return false
}

// twinKey is the pair of records a twin question is asked of, ordered.
type twinKey struct{ a, b int }

// isTwin reports whether two records are twins: nearly the same text
// under two ids, one licence, so neither rules the other out.
func (m *licenceMatcher) isTwin(a, b int) bool {
	if a == b {
		return true
	}
	k := twinKey{a, b}
	if a > b {
		k = twinKey{b, a}
	}
	m.twinMu.Lock()
	defer m.twinMu.Unlock()
	if v, ok := m.twinCache[k]; ok {
		return v
	}
	v := m.twinAt(a, 0, -1, b, 0, -1)
	m.twinCache[k] = v
	return v
}

// nameConflict reports whether a span aligned onto a header sample holds
// a run of another record's name that the sample's own record cannot
// hold: a notice that names another licence. The GPL-3.0 header fits an
// LGPL notice a word at a time, "lesser" the only difference, and the
// run "gnu lesser general public" in the span is the LGPL name spoken
// in full, so the GPL notice is refused and nothing is reported rather
// than the wrong licence. Only a run carrying a word few names carry
// counts (winDistinct): "license version 2 0" is every licence's tail
// and tells nothing, while "lesser general public" is the LGPL name's.
// A run the candidate's own names hold rules nothing out either, and
// twins are one licence under two names and never conflict.
func (m *licenceMatcher) nameConflict(rec int, span []string) bool {
	if len(m.nameWins) == 0 || len(span) < nameWinLen {
		return false
	}
	own := m.ownWins[rec]
	for i := 0; i+nameWinLen <= len(span); i++ {
		w := strings.Join(span[i:i+nameWinLen], " ")
		for _, r := range m.nameWins[w] {
			if r == rec || own[w] {
				continue
			}
			if !m.isTwin(rec, r) {
				return true
			}
		}
	}
	return false
}

// guessHeaderSamples aligns every header sample of every record against
// one file's words and reports the best, with the runs, the floor and
// the rival rule of the full matcher applied to it. It is the pass
// source files get: cheap enough for every file, because the word count
// bound turns most samples away before anything is aligned. Two records
// whose notices land on the same span without one clearly ahead report
// nothing: a miss beats a wrong answer.
func (m *licenceMatcher) guessHeaderSamples(words []string, pol noticePolicy) []License {
	res, _, _, _ := m.guessNotice(words, pol, false)
	return res
}

// guessNotice is guessHeaderSamples with more to say. bundle says the
// file is a bundle: its texts confirmed a licence and left a big part of
// the file unexplained, so the file holds the licence it states beside
// the texts and prose of the code it covers, as a NOTICE file does. The
// leftovers rule then does not refuse a confirmed notice for a leftover
// that is licence text: the leftover is the bundle's own content, not a
// text the notice is a guess at. The other results say the notice sits
// at the head of the file, the licence the file declares rather than one
// among others, and the span of the file's words the notice was aligned
// onto, so a caller can tell a notice that lies on text a licence was
// already confirmed on from one beside it.
func (m *licenceMatcher) guessNotice(words []string, pol noticePolicy, bundle bool) ([]License, bool, int, int) {
	if len(words) < minSearch {
		return nil, false, 0, 0
	}
	fidx := trigramIndex(words)
	fileCount := make(map[string]int, len(words))
	for _, w := range words {
		fileCount[w]++
	}
	// The pre-check, the cheap test that keeps a scan over ordinary
	// source fast: what the file's words cover of each sample's counts
	// is totalled by walking the file's own words once over the index
	// the data was built with (buildNoticeIndex), instead of walking
	// every sample's counts once per file. The two walks total the same
	// integers, so the bound below refuses and keeps exactly the
	// samples it always did. A sample the file holds none of totals
	// nothing and is refused without a word of it being read: that is
	// the case an ordinary source file's first comment block is, and
	// the case that used to cost the walk.
	covered := make([]int, len(m.noticeSamples))
	for w, r := range fileCount {
		for _, e := range m.noticeWordIndex[w] {
			c := min(r, int(e.count))
			covered[e.sample] += c
		}
	}
	type cand struct {
		rec, hi              int
		start, end           int
		missing, unexplained float64
	}
	var cands []cand
	// The samples in the order they have always been tried: a record
	// with no text of its own is out, and a deprecated header does not
	// compete while its record holds a current one (buildNoticeIndex
	// left those out, in this same order).
	for si, smp := range m.noticeSamples {
		h := &m.recs[smp.rec].headers[smp.hi]
		matched := covered[si]
		if matched == 0 {
			continue
		}
		if 1-float64(matched)/float64(len(h.text.words)) > sumAllow*tentativeMul {
			continue
		}
		start, end, ov, ok := align(fidx, words, h.text.words)
		if !ok || !presentEnough(ov, len(h.text.words)) {
			continue
		}
		span := words[start:end]
		if m.vetoFor(h.text.words, h.text.harm, h.text.opt, h.text.head, span, nil) {
			continue
		}
		// A header that names a different licence version than the
		// span does is a header of another licence: old boilerplate
		// of one version fits another version's header a word at a
		// time, and the version the file names is its own.
		if versionConflict(h.text.words, span) {
			continue
		}
		if m.nameConflict(int(smp.rec), span) {
			continue
		}
		cands = append(cands, cand{rec: int(smp.rec), hi: int(smp.hi), start: start, end: end,
			missing:     1 - float64(ov)/float64(len(h.text.words)),
			unexplained: 1 - float64(ov)/float64(end-start)})
	}
	if len(cands) == 0 {
		return nil, false, 0, 0
	}
	sort.Slice(cands, func(a, b int) bool {
		sa, sb := cands[a].missing+cands[a].unexplained, cands[b].missing+cands[b].unexplained
		if sa != sb {
			return sa < sb
		}
		// A header of a deprecated id is the same words as a header of
		// a current id: the current one is the answer.
		da := m.recs[cands[a].rec].headers[cands[a].hi].deprecated
		db := m.recs[cands[b].rec].headers[cands[b].hi].deprecated
		if da != db {
			return !da
		}
		return cands[a].rec < cands[b].rec
	})
	top := cands[0]
	for _, c := range cands[1:] {
		// Rivals on one span: nothing is reported unless the winner is
		// clearly the best of them, as in the full matcher. Two spans
		// are rivals when half of the smaller one lies inside the
		// other, so notices side by side are not rivals.
		if c.rec == top.rec {
			continue
		}
		lo, hi := max(c.start, top.start), min(c.end, top.end)
		if hi <= lo {
			continue
		}
		smaller := min(c.end-c.start, top.end-top.start)
		if float64(hi-lo) >= 0.5*float64(smaller) &&
			c.missing+c.unexplained-top.missing-top.unexplained < rivalMargin {
			if m.twinAt(top.rec, -1, top.hi, c.rec, -1, c.hi) {
				continue
			}
			return nil, false, 0, 0
		}
	}
	// crowdOnSpan counts the candidates that read the winner's span as
	// another licence: a different record, not a twin of the winner,
	// whose span overlaps the winner's by at least half of the smaller,
	// the rival rule's own measure of one text read twice. It also
	// returns how close the best of them is to the winner, the same
	// missing-plus-unexplained difference the rival rule reads.
	crowdOnSpan := func() (int, float64) {
		seen := map[int]bool{}
		gap := -1.0
		for _, c := range cands {
			if c.rec == top.rec || seen[c.rec] {
				continue
			}
			lo, hi := max(c.start, top.start), min(c.end, top.end)
			if hi <= lo {
				continue
			}
			smaller := min(c.end-c.start, top.end-top.start)
			if float64(hi-lo) < 0.5*float64(smaller) {
				continue
			}
			if m.twinAt(top.rec, -1, top.hi, c.rec, -1, c.hi) {
				continue
			}
			seen[c.rec] = true
			if d := c.missing + c.unexplained - top.missing - top.unexplained; gap < 0 || d < gap {
				gap = d
			}
		}
		return len(seen), gap
	}
	// A notice whose span never names its own licence is a coin toss
	// when the boilerplate of many records lands on one span and none
	// of them is clearly ahead: a doc quoting a grant clause fits the
	// shared words of every licence of the family a word at a time,
	// and the winner is then whichever sample happens to align best,
	// not a licence the file states. When crowdMin such records
	// compete on the span within crowdGap of the winner, the span must
	// carry a word of the winner's own names or ids, as a notice
	// merged beside confirmed texts must. A file holding one licence's
	// notice cut short leaves a crowd too, but its own record stands
	// well ahead of them, so the rule does not touch it.
	if !m.nameEndorsed(top.rec, words[top.start:top.end]) {
		if n, gap := crowdOnSpan(); n >= crowdMin && gap < crowdGap {
			return nil, false, 0, 0
		}
	}
	// The leftover rule, as in the full matcher: the words the notice
	// does not cover are looked at next. When they are the whole text
	// of a licence, the file is a licence text with a notice in it, not
	// a notice file, and the notice's licence is a guess at the text
	// rather than its answer: a sibling's header inside a related
	// licence's text lands here, and silence beats a wrong name.
	var rest []string
	rest = append(rest, words[:top.start]...)
	rest = append(rest, words[top.end:]...)
	h := &m.recs[top.rec].headers[top.hi]
	if m.leftoverIsLicenceText(rest, len(h.text.words)) {
		// In a bundle the leftover may be the bundle's own content:
		// the texts and prose of the code the NOTICE file covers. The
		// notice stands unless the file is in fact the text of the
		// notice's own licence, which makes the notice a guess at
		// that text after all.
		if !bundle {
			return nil, false, 0, 0
		}
	}
	// A notice merged beside confirmed texts is a second answer, so it
	// is held to the acceptance share and to naming its own licence:
	// the span must carry a word of the record's names or ids that few
	// names hold. A bundle holds the texts of the code it covers, and
	// their boilerplate fits a sibling's header a word at a time: the
	// Mesa and OpenColorIO bundles' MIT and BSD paragraphs fit the ICU,
	// Imlib2 and Open-MPI headers, and the notice is the sibling's text
	// read as a header unless the notice says its own name.
	if bundle {
		share := top.missing + top.unexplained
		if share > sumAllow || !m.nameEndorsed(top.rec, words[top.start:top.end]) {
			return nil, false, 0, 0
		}
	}
	ids := slices.Clone(m.recs[top.rec].answer)
	sort.Strings(ids)
	if !h.deprecated {
		v := m.recs[top.rec].variant
		id := v.headerID(h.licenseId)
		// The header samples of an only/or-later pair are the same
		// words but for the grant, and a file may state the grant in
		// its own wording, which the samples do not carry: "the GNU
		// General Public License v.2, or (at your option) any later
		// version". The file's own words decide, as they do for a
		// licence text (chooseVersion).
		if v.onlySet() && noticeGrantsLater(words, top.start, top.end, v.only) {
			id = v.later
		}
		ids = []string{id}
	}
	score := clampScore(100 * (1 - (top.missing+top.unexplained)/2))
	if score > pol.cap {
		score = pol.cap
	}
	// The span the notice was aligned onto, in the words the caller
	// cleaned, for its setLines to map to lines.
	return []License{{LicenseIds: ids, ScorePercentage: score, MatchType: pol.method,
			wordFrom: top.start + 1, wordTo: top.end}},
		top.start <= headWords, top.start, top.end
}

// crowdMin and crowdGap are the two halves of the coin-toss test:
// crowdMin is how many records that are not twins of the winner, each
// aligned on a span overlapping the winner's by half of the smaller,
// make one span many readings, and crowdGap is how close the best of
// them may be before the winner is only the boilerplate that happened
// to align best. Measured on the sets (2026-12-14): a doc quoting BSD
// boilerplate puts 38 records on one span with the best 0.029 behind,
// while a licence's own notice cut short leaves its record 0.099 or
// more ahead of the crowd. The cut-offs sit between the two, and a
// span that names the winner's own licence passes whatever the crowd.
const (
	crowdMin = 5
	crowdGap = 0.05
)

// nameEndorsed reports whether the span carries the notice's own name:
// a word of the record's SPDX names or ids that few names hold, "apache"
// in an Apache notice, "library" in an LGPL one, and no stop word. The
// word may sit anywhere in the span: the notice states the licence, and
// the words that state it are the licence's own.
func (m *licenceMatcher) nameEndorsed(rec int, span []string) bool {
	inSpan := make(map[string]bool, len(span))
	for _, w := range span {
		inSpan[w] = true
	}
	seen := map[string]bool{}
	add := func(toks []string) bool {
		for _, w := range toks {
			if seen[w] || nameStopWords[w] || m.nameTokFreq[w] >= nameWinCommon {
				continue
			}
			seen[w] = true
			if inSpan[w] {
				return true
			}
		}
		return false
	}
	for _, ne := range m.nameEntries {
		if ne.rec == rec && add(ne.toks) {
			return true
		}
	}
	for _, id := range m.recs[rec].answer {
		if add(strings.Fields(LcCleanText(id))) {
			return true
		}
	}
	return false
}

// leftoverLicenceRel is the least the vector comparison of the words
// outside a notice with any licence text may reach and still call those
// words licence text. Measured over the two ends of the range it has to
// sit in: prose that only speaks of licences reaches 0.69 at its most,
// and a file that states one licence beside prose about another reaches
// 0.74, while a fragment of a real licence text starts at 0.79.
const leftoverLicenceRel = 0.75

// leftoverHalf is the share of the notice's own length the words outside
// it may make before they are "many". The notice samples of the data run
// 8 to 280 words with a median of 60, and a notice file leaves a line or
// two beside the notice, where a licence text with its head taken out
// leaves the rest of itself.
const leftoverHalf = 0.5

// leftoverIsLicenceText reports whether the words outside a notice are
// the text of a licence. It is the leftovers rule of the full matcher,
// read loosely twice over: a text need only be there, not be confirmed,
// because the file already failed the strict pass, and when even that
// fails the words outside are still looked at, because a licence text
// that has been cut leaves a fragment of its own that aligns to nothing
// and passes the strict rule.
//
// So the answer is nothing when the words outside are many, at least
// leftoverHalf of the notice's own length, and they look like licence
// text, however no licence is confirmed in them: the file is a licence
// text this matcher could not place, and the notice found in it is a
// guess at the head of a text, not its answer. noticeWords is the length
// of the notice itself, for that bound.
//
// The records are ranked by the vector comparison over the leftover, the
// same ranking the shortlist starts from: the ngram filter of the
// shortlist would drop exactly the records this has to look at, the ones
// whose words are all shared with a sibling licence.
func (m *licenceMatcher) leftoverIsLicenceText(rest []string, noticeWords int) bool {
	if len(rest) < minSearch {
		return false
	}
	rels := m.vectorRanks(rest)
	order := make([]int, len(m.recs))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool {
		if rels[order[a]] != rels[order[b]] {
			return rels[order[a]] > rels[order[b]]
		}
		return order[a] < order[b]
	})
	if len(order) > shortN {
		order = order[:shortN]
	}
	idx := trigramIndex(rest)
	for _, i := range order {
		if len(m.recs[i].texts) == 0 {
			continue
		}
		for ti := range m.recs[i].texts {
			lw := m.recs[i].texts[ti].words
			_, _, ov, ok := align(idx, rest, lw)
			if ok && presentEnough(ov, len(lw)) {
				return true
			}
		}
	}
	// Nothing confirmed: the words outside are still licence text when
	// there are many of them and the vector comparison says so.
	if float64(len(rest)) < leftoverHalf*float64(noticeWords) {
		return false
	}
	for _, r := range rels {
		if r >= leftoverLicenceRel {
			return true
		}
	}
	return false
}

// versionConflict reports whether the sample and the file span each name
// a licence version, and name different ones: a "version 1" header read
// against a span that says "version 2". The numbers are the words the
// headers carry anyway, so this needs no data of its own. Only the
// first number after each version word is read: the first one the header
// and the file lead with is the one they are under. The version word is
// "version" or its abbreviation "v", as noticeGrantsLater reads them, so
// a span that spells the version "v.3" (cleaned to "v 3") conflicts with
// a "version 2" header of another licence, and that header is refused.
func versionConflict(sample, span []string) bool {
	sv, ok1 := firstVersion(sample)
	fv, ok2 := firstVersion(span)
	return ok1 && ok2 && sv != fv
}

// firstVersion returns the licence number a word run states after its
// first version word, "version" or the abbreviation "v" (versionWords),
// with the punctuation MatchWords leaves out.
func firstVersion(words []string) (string, bool) {
	for i, w := range words {
		if !versionWords[w] || i+1 >= len(words) {
			continue
		}
		n := words[i+1]
		if n == "" || (n[0] < '0' || n[0] > '9') {
			continue
		}
		return n, true
	}
	return "", false
}

// versionWords are the words a file uses to name the version a grant
// offers: "version 2", and the abbreviation "v.2" a notice may spell it
// with. Both are cleaned to one word each, so a grant's version is read
// from either without a licence being named.
var versionWords = map[string]bool{"version": true, "v": true}

// noticeGrantsLater reports whether the words around a notice offer a
// version of the licence later than the one the notice names: the tail
// "later version", with a choice offered before it ("or", "either") and,
// when the words name a version, that same version as the licence's. The
// window is the notice's own span and grantLook words either side of it,
// so a grant stated elsewhere in the file cannot turn this notice into
// or-later. The family and the version are read from the -only id the
// data holds (idForm, grantFamily, grantVersion) and a grant lc cannot
// read leaves the -only answer standing, which claims fewer rights. No
// licence is named here.
func noticeGrantsLater(words []string, start, end int, id string) bool {
	family, version := idForm(id)
	if family == "" || version == "" || len(words) == 0 {
		return false
	}
	lo := max(0, start-grantLook)
	hi := min(len(words), end+grantLook)
	for i := lo; i+1 < hi; i++ {
		if words[i] != "later" || words[i+1] != "version" {
			continue
		}
		var or, either bool
		versionAt := -1
		for j := i - 1; j >= lo; j-- {
			switch words[j] {
			case "or":
				or = true
			case "either":
				either = true
			}
			if versionAt < 0 && versionWords[words[j]] {
				// The version nearest the grant, the one the grant
				// offers the choice about.
				versionAt = j
			}
		}
		// A choice is offered by "or", or by "either" once a version
		// has been named for it to choose between.
		choice := or || (either && versionAt >= 0)
		if !choice {
			continue
		}
		if grantFamily(words[lo:i+2]) != family {
			continue
		}
		if versionAt < 0 {
			// No version named near the grant: the licence the
			// notice named is the one the grant is about.
			return true
		}
		if grantVersion(words, versionAt, i) != version {
			continue
		}
		return true
	}
	return false
}
