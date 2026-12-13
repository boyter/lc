// SPDX-License-Identifier: AGPL-3.0-only

package processor

// The cleaning and word marking every part of the matching pipeline shares:
// what assets/database bakes into the licence data and what the matcher
// does to a file at run time. One implementation, so the data the builder
// writes and the words detection compares can never drift apart.

import (
	"regexp"
	"strings"
)

// MatchWords cleans licence text or file content into words, and marks,
// per word, whether a harmless difference may explain it (a heading, list
// numbering or a rights-reserved notice) and whether the word sits on a
// heading line. Lines that are only a copyright notice are dropped; a
// wrapped licence clause that happens to begin "copyright" stays. The
// builder calls this for every licence text and the matcher for every
// file, so the words of the two always line up.
func MatchWords(content string) (words []string, harm []bool, head []bool) {
	words, harm, head, _ = matchWordsOffsets(content)
	return words, harm, head
}

// matchWordsOffsets is MatchWords with one more result: per word, the
// byte offset in content of the start of the line the word sits on, so
// a span of words maps back to the lines it was found in. The offset is
// the line's, not the word's: cleaning rewrites a line, and a span of
// words covers whole lines either way.
func matchWordsOffsets(content string) (words []string, harm []bool, head []bool, offs []int) {
	pos := 0
	for _, line := range strings.Split(content, "\n") {
		// Drop leading comment marks before looking at the text.
		t := strings.TrimSpace(strings.TrimLeft(line, "/*#>;=-+ \t"))
		// Only a notice goes, never a line of the licence text that
		// happens to begin "copyright" or "(c)": see noticeLine.
		if noticeLine(t) {
			pos += len(line) + 1
			continue
		}
		clean := LcCleanText(t)
		if clean == "" {
			pos += len(line) + 1
			continue
		}
		ws := strings.Fields(clean)
		h := harmlessLine(t, ws)
		hd := headingLine(t, ws)
		for range ws {
			words = append(words, "")
			harm = append(harm, h)
			head = append(head, hd)
			offs = append(offs, pos)
		}
		copy(words[len(words)-len(ws):], ws)
		pos += len(line) + 1
	}
	return words, harm, head, offs
}

// wordSpanLines returns the 1-based, inclusive lines the word span
// [from, to] of matchWordsOffsets covers in content: the line of the
// first word and the line of the last. It gives 0, 0 for an empty or
// out-of-range span.
func wordSpanLines(content string, offs []int, from, to int) (int, int) {
	if from < 0 || to < from || to >= len(offs) {
		return 0, 0
	}
	return lineOfOffset(content, offs[from]), lineOfOffset(content, offs[to])
}

// lineOfOffset returns the 1-based line number of a byte offset in
// content. A line ends at \n; a file with \r line endings alone is one
// line, as the SPDX lines are read too.
func lineOfOffset(content string, off int) int {
	off = max(0, min(off, len(content)))
	return 1 + strings.Count(content[:off], "\n")
}

// setLines maps the word spans the matcher recorded on res to the lines
// of content they sit on, and clears the spans: it runs at the entry
// point that holds the file content. lineBase is added to every line:
// 0 for words cleaned from the whole content, and the number of lines
// before a comment block for words cleaned from a block of it.
func setLines(res []License, content string, offs []int, lineBase int) {
	for i := range res {
		if res[i].wordFrom <= 0 || res[i].wordTo < res[i].wordFrom || res[i].wordTo > len(offs) {
			continue
		}
		res[i].StartLine, res[i].EndLine = wordSpanLines(content, offs, res[i].wordFrom-1, res[i].wordTo-1)
		res[i].StartLine += lineBase
		res[i].EndLine += lineBase
		res[i].wordFrom, res[i].wordTo = 0, 0
	}
}

// shiftLines adds delta to the lines of every match that has them, for
// a line set against a region of the file rather than the whole file.
func shiftLines(res []License, delta int) {
	for i := range res {
		if res[i].StartLine > 0 {
			res[i].StartLine += delta
			res[i].EndLine += delta
		}
	}
}

// headingWords: a line of at most this many words whose letters are mostly
// capital is a heading, not a term.
const headingWords = 12

// harmlessLine reports whether a raw line is a heading, list numbering or
// a rights-reserved notice rather than a term.
func harmlessLine(raw string, words []string) bool {
	upper, lower := 0, 0
	for _, r := range raw {
		switch {
		case r >= 'A' && r <= 'Z':
			upper++
		case r >= 'a' && r <= 'z':
			lower++
		}
	}
	if upper+lower >= 4 && upper*2 >= lower && len(words) <= headingWords {
		return true
	}
	if len(words) > 0 && len(words) <= 4 && allNumbering(words) {
		return true
	}
	joined := strings.Join(words, " ")
	return strings.Contains(joined, "all rights reserved") ||
		strings.Contains(joined, "all rights are reserved")
}

// headingLine reports whether a raw line is a heading: mostly caps, a run
// of capitals or title case, in at most headingWords words. A missing run
// that begins on such a line at the end of a licence is an appendix left
// off, not a term left out, so the runs measure where the heading boundary
// is. The marks stay beside the harm marks: a heading is not skipped for
// anything else.
func headingLine(raw string, words []string) bool {
	fs := strings.Fields(raw)
	if len(fs) == 0 || len(fs) > headingWords {
		return false
	}
	upper, lower := 0, 0
	capRun, bestRun := 0, 0
	for _, r := range raw {
		switch {
		case r >= 'A' && r <= 'Z':
			upper++
			capRun++
			if capRun > bestRun {
				bestRun = capRun
			}
		case r >= 'a' && r <= 'z':
			lower++
			capRun = 0
		}
	}
	capsed := 0
	for _, w := range fs {
		t := strings.TrimLeft(w, "(`\"'[-*# ")
		if len(t) >= 3 && t[0] >= 'A' && t[0] <= 'Z' {
			capsed++
		}
	}
	if upper+lower >= 4 && upper*2 >= lower {
		return true
	}
	if bestRun >= 4 {
		return true
	}
	return len(fs) >= 3 && capsed*3 >= len(fs)*2
}

// allNumbering reports whether every word is a list number, such as "1",
// "2.1", "a", "iv" or a bare bullet.
func allNumbering(words []string) bool {
	for _, w := range words {
		dot := strings.Count(w, ".")
		if dot > 2 {
			return false
		}
		bad := false
		for _, r := range w {
			if (r < '0' || r > '9') && r != '.' {
				bad = true
				break
			}
		}
		if !bad {
			continue
		}
		roman := true
		for _, r := range strings.ToLower(w) {
			if !strings.ContainsRune("ivxlcm", r) {
				roman = false
				break
			}
		}
		if !roman {
			return false
		}
	}
	return true
}

// numericWord reports whether a cleaned word is only a number, such as a
// year ("2004") or a list number. A run made only of those is not licence
// wording a file failed to explain: SPDX texts list years, and files fill
// the lists in differently. The matcher does not count them in a run.
func numericWord(w string) bool {
	if w == "" {
		return false
	}
	for _, r := range w {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// noticeLine reports whether a line is only a copyright notice rather than
// a line of the licence text. "Copyright ..." and lines carrying the
// copyright sign are candidates when they hold a year, a "(c)" or a
// rights-reserved phrase; a line that only opens with "(c)" is a candidate
// when what follows is a year, since a licence writes its list items that
// way. A candidate goes only when the WHOLE line is a notice: notice
// markers, years, names and rights-reserved wording and nothing else. A
// line that carries a notice and then licence words, a wrapped clause such
// as "Portions Copyright (c) 2002-2004 ... This product includes software
// ...", is licence text and stays.
func noticeLine(line string) bool {
	low := strings.ToLower(strings.TrimSpace(line))
	switch {
	case strings.HasPrefix(low, "(c)"):
		if !hasYear(strings.TrimSpace(low[len("(c)"):])) && !strings.Contains(low, "rights reserved") && !strings.Contains(low, "\u00a9") {
			return false
		}
	case strings.HasPrefix(low, "copyright") || strings.Contains(low, "\u00a9"):
		if !strings.Contains(low, "rights reserved") && !strings.Contains(low, "(c)") && !hasYear(low) {
			return false
		}
	default:
		return false
	}
	return onlyNotice(line)
}

// noticeWords are function words and licence verbs no name or notice
// wording carries. One of them left in a line after the notice grammar is
// taken out means the line holds licence wording too, so it is not a
// notice. Words that can be a name or a month (May, Will, Can) or a word
// of a company name (Software, Work) stay out.
var noticeWords = map[string]bool{
	"the": true, "of": true, "to": true, "in": true, "on": true, "at": true,
	"by": true, "for": true, "from": true, "with": true, "within": true,
	"without": true, "under": true, "over": true, "above": true, "below": true,
	"into": true, "upon": true, "per": true, "via": true, "is": true,
	"was": true, "were": true, "be": true, "been": true, "being": true,
	"am": true, "must": true, "shall": true, "should": true, "could": true,
	"would": true, "not": true, "nor": true, "if": true, "then": true,
	"as": true, "its": true, "you": true, "your": true,
	"thou": true, "thy": true, "we": true, "our": true, "ours": true,
	"us": true, "they": true, "them": true, "their": true, "his": true,
	"her": true, "any": true, "each": true, "every": true, "such": true,
	"also": true, "has": true, "have": true, "had": true, "having": true,
	"does": true, "did": true, "done": true, "both": true, "either": true,
	"neither": true, "during": true, "before": true, "after": true,
	"between": true, "through": true, "against": true, "about": true,
	"according": true, "following": true, "follows": true, "pursuant": true,
	"regarding": true, "concerning": true, "including": true, "includes": true,
	"include": true, "included": true, "provided": true, "provides": true,
	"provide": true, "granted": true, "grants": true, "given": true,
	"distributed": true, "distribute": true, "distributes": true,
	"distribution": true, "distributions": true, "redistribute": true,
	"redistribution": true, "copy": true, "copies": true, "copying": true,
	"use": true, "uses": true, "using": true, "used": true, "modify": true,
	"modifies": true, "modification": true, "modifications": true,
	"modified": true, "derivative": true, "derivatives": true, "subject": true,
	"written": true, "free": true, "charge": true, "liability": true,
	"liable": true, "warranty": true, "warranties": true, "warranted": true,
	"condition": true, "conditions": true, "term": true, "terms": true,
	"hereby": true, "herein": true, "hereto": true, "thereby": true,
	"therefore": true, "thereof": true, "means": true, "specified": true,
	"damage": true, "damages": true, "license": true, "licenses": true,
	"licenced": true, "licensed": true, "program": true, "programs": true,
	"source": true, "code": true, "documentation": true, "product": true,
	"products": true, "this": true, "that": true, "these": true,
	"those": true, "which": true, "what": true, "when": true, "where": true,
	"whereby": true, "wherein": true, "whereas": true, "whereof": true,
	"there": true, "here": true,
}

// onlyNotice reports whether a whole line is a notice: the markers, years,
// names and rights-reserved wording of one, and nothing else.
func onlyNotice(line string) bool {
	for _, tok := range strings.Fields(line) {
		t := strings.Trim(strings.ToLower(tok), ".,;:()[]\"'!?*_~")
		switch {
		case t == "" || noticeMarker(t) || noticeYear(t) || rightsWord(t):
			continue
		case noticeWords[t]:
			return false
		}
	}
	return true
}

// noticeMarker reports whether a cleaned token is a notice marker.
func noticeMarker(t string) bool {
	switch t {
	case "copyright", "(c)", "\u00a9", "c":
		return true
	}
	return false
}

// rightsWord reports whether a cleaned token is wording of a rights
// reservation: "all rights reserved", "all rights are reserved", "some
// rights reserved".
func rightsWord(t string) bool {
	switch t {
	case "all", "some", "rights", "reserved", "are":
		return true
	}
	return false
}

// noticeYear reports whether a cleaned token is a year or a year range,
// such as "2002", "2002-2004" or the bare "-" between two of them.
func noticeYear(t string) bool {
	if t == "" {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] != '-' && (t[i] < '0' || t[i] > '9') {
			return false
		}
	}
	if strings.Trim(t, "-") == "" {
		return true
	}
	for i := 0; i+4 <= len(t); i++ {
		if (t[i] == '1' || t[i] == '2') &&
			t[i+1] >= '0' && t[i+1] <= '9' &&
			t[i+2] >= '0' && t[i+2] <= '9' &&
			t[i+3] >= '0' && t[i+3] <= '9' {
			return true
		}
	}
	return false
}

// hasYear reports whether text holds a four digit year.
func hasYear(text string) bool {
	for i := 0; i+4 <= len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			continue
		}
		digits := true
		for j := i; j < i+4; j++ {
			if text[j] < '0' || text[j] > '9' {
				digits = false
				break
			}
		}
		if digits && (text[i] == '1' || text[i] == '2') {
			return true
		}
	}
	return false
}

// Placeholder phrases and words of the SPDX texts, in cleaned form. The
// builder leaves ngrams holding one out and the matcher drops them from
// both sides before measuring, so a filled-in value never counts as
// missing and never counts against the licence.
var placeholderPhrases = [][]string{
	{"name", "of", "author"},
	{"name", "of", "copyright", "owner"},
	{"name", "of", "copyright", "holder"},
	{"name", "of", "the", "authors"},
	{"copyright", "holder"},
	{"copyright", "holders"},
	{"copyright", "owner"},
	{"copyright", "owners"},
	{"signature", "of", "ty", "coon"},
	{"software", "name"},
}

var placeholderTokens = map[string]bool{
	"year":         true,
	"years":        true,
	"yyyy":         true,
	"xxxx":         true,
	"owner":        true,
	"owners":       true,
	"holder":       true,
	"holders":      true,
	"ty":           true,
	"coon":         true,
	"organization": true,
	"organisation": true,
}

// ngramPlaceholderWords are the words that survive cleaning of the
// copyright and name placeholders SPDX texts use, such as "<year>",
// "[yyyy]", "<copyright holders>", "<name of author>",
// "$date-of-software" or "<signature of Ty Coon>". A ngram holding one of
// them can never match a file whose placeholders were filled in.
var ngramPlaceholderWords = []string{
	"yyyy", "xxxx", "year", "date of software", "name of",
	"software name", "copyright owner", "ty coon",
}

// MatchNgramHasPlaceholder reports whether a cleaned ngram holds a
// placeholder word, such as the "year" of "<year>" or the "name of" of
// "<name of author>". The builder uses it to leave placeholder ngrams out.
func MatchNgramHasPlaceholder(ng string) bool {
	for _, w := range ngramPlaceholderWords {
		if strings.Contains(ng, w) {
			return true
		}
	}
	return false
}

// hasPlaceholder reports whether words hold a placeholder phrase or word.
func hasPlaceholder(words []string) bool {
	for i, w := range words {
		if placeholderTokens[w] {
			return true
		}
		for _, ph := range placeholderPhrases {
			if i+len(ph) <= len(words) && equalSlice(words[i:i+len(ph)], ph) {
				return true
			}
		}
	}
	return false
}

// filterPlaceholders drops the placeholder phrases and words from words,
// keeping the marks of the words that survive. harm, head, opt and offs
// may be nil; when one is given it is aligned with words. It returns the
// words left and the marks of what survived.
func filterPlaceholders(words []string, harm, head, opt []bool, offs []int) (fw []string, fh []bool, fhd []bool, fo []bool, foffs []int) {
	for i := 0; i < len(words); {
		matched := false
		for _, ph := range placeholderPhrases {
			if i+len(ph) <= len(words) && equalSlice(words[i:i+len(ph)], ph) {
				i += len(ph)
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		if placeholderTokens[words[i]] {
			i++
			continue
		}
		var h, hd, o bool
		if harm != nil {
			h = harm[i]
		}
		if head != nil {
			hd = head[i]
		}
		if opt != nil && i < len(opt) {
			o = opt[i]
		}
		fw = append(fw, words[i])
		fh = append(fh, h)
		if head != nil {
			fhd = append(fhd, hd)
		}
		if opt != nil {
			fo = append(fo, o)
		}
		if offs != nil {
			foffs = append(foffs, offs[i])
		}
		i++
	}
	return fw, fh, fhd, fo, foffs
}

func equalSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// MatchOptionalRanges returns, for one licence, the ranges of cleaned word
// indexes that its standardLicenseTemplate marks as optional: the words
// between beginOptional and endOptional, an appendix or a closing set of
// instructions a file may leave off or hold without counting. The words
// come from MatchWords of the licence text, so the ranges are indexes into
// those words. template may be empty, which gives no ranges.
func MatchOptionalRanges(licenceText, template string) [][2]int {
	return matchOptionalRanges(licenceText, template, false)
}

// MatchOptionalRangesWithVars is MatchOptionalRanges for a short notice
// baked from a licence's standard license header: like it, but the
// original text of every <<var>> slot is marked optional as well. The
// sample keeps the slot's words: a file that fills the slot with text of
// its own does not hold them and they are optional, so they rule nothing
// out, and a file that writes the original does hold them and they are
// explained. Stripping them out instead left the sample short of words
// real files carry, and a notice of one licence then read worse than a
// rival that holds them.
func MatchOptionalRangesWithVars(licenceText, template string) [][2]int {
	return matchOptionalRanges(licenceText, template, true)
}

// MatchVarRanges returns, for one licence, the ranges of cleaned word
// indexes that the <<var>> slots of its standardLicenseTemplate hold: the
// text a file writes itself, such as a copyright line, a title or a name,
// which the SPDX text carries as a placeholder or as one sample of it.
//
// The builder leaves ngrams that overlap one of these ranges out. Such a
// ngram holds words no file need hold: a file writes its own copyright
// line, so it holds none of the placeholder words, and a ngram straddling
// one is evidence of nothing. template may be empty, which gives no
// ranges.
func MatchVarRanges(licenceText, template string) [][2]int {
	if template == "" {
		return nil
	}
	tw, _, tv := templateWordsMarked(template, false)
	if len(tw) == 0 {
		return nil
	}
	clean, _, _ := MatchWords(licenceText)
	return optRanges(optionalMask(clean, tw, tv))
}

func matchOptionalRanges(licenceText, template string, varsOptional bool) [][2]int {
	if template == "" {
		return nil
	}
	tw, to := templateWords(template, varsOptional)
	if len(tw) == 0 {
		return nil
	}
	clean, _, _ := MatchWords(licenceText)
	ms := optionalMask(clean, tw, to)
	return optRanges(ms)
}

var varAttr = regexp.MustCompile(`(?s)name="([^"]*)"(?:;original="([^"]*)")?`)

// templateWords returns the words of the template with the optional state
// they sit in. Literal text and the original of a var tag both give words.
// When varsOptional is set, the original of a var tag is optional whatever
// state the walk is in: a slot a file may fill with its own text.
func templateWords(tmpl string, varsOptional bool) ([]string, []bool) {
	words, opt, _ := templateWordsMarked(tmpl, varsOptional)
	return words, opt
}

// templateWordsMarked is templateWords with a third slice marking, per
// word, the words the original of a <<var>> slot gave: the text a file
// writes itself.
func templateWordsMarked(tmpl string, varsOptional bool) ([]string, []bool, []bool) {
	var words []string
	var opt []bool
	var vars []bool
	in := false
	// inVar says the words being flushed are the original of a <<var>>
	// slot. It is set whatever varsOptional is: the marking of the slot
	// words is asked for whether or not they are also optional.
	inVar := false
	flush := func(s string, forceOpt bool) {
		if s == "" {
			return
		}
		ws, _, _ := MatchWords(s)
		for _, w := range ws {
			words = append(words, w)
			opt = append(opt, in || forceOpt)
			vars = append(vars, inVar)
		}
	}
	rest := tmpl
	for {
		i := strings.Index(rest, "<<")
		if i < 0 {
			flush(rest, false)
			break
		}
		flush(rest[:i], false)
		j := strings.Index(rest[i:], ">>")
		if j < 0 {
			break
		}
		tag := rest[i : i+j+2]
		rest = rest[i+j+2:]
		switch {
		case strings.Contains(tag, "beginOptional"):
			in = true
		case strings.Contains(tag, "endOptional"):
			in = false
		case strings.HasPrefix(tag, "<<var"):
			if m := varAttr.FindStringSubmatch(tag); m != nil {
				inVar = true
				flush(m[2], varsOptional)
				inVar = false
			}
		}
	}
	return words, opt, vars
}

// optionalMask walks the cleaned licence words over the template words and
// marks which of them sit in an optional part. The template holds the
// licence text in order, so a forward walk with a short lookahead lines
// them up.
func optionalMask(clean, tw []string, to []bool) []bool {
	m := make([]bool, len(clean))
	t := 0
	for i, w := range clean {
		found := -1
		for k := 0; k <= 12 && t+k < len(tw); k++ {
			if tw[t+k] == w {
				found = t + k
				break
			}
		}
		if found < 0 {
			continue
		}
		last := false
		for k := t; k <= found; k++ {
			if to[k] {
				last = true
			}
		}
		m[i] = last
		t = found + 1
	}
	return m
}

// optRanges turns an optional mask into its ranges.
func optRanges(ms []bool) [][2]int {
	var out [][2]int
	for i := 0; i < len(ms); {
		if !ms[i] {
			i++
			continue
		}
		j := i
		for j < len(ms) && ms[j] {
			j++
		}
		out = append(out, [2]int{i, j})
		i = j
	}
	return out
}
