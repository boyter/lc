// SPDX-License-Identifier: AGPL-3.0-only

// Command database builds the licence data lc matches with, from the SPDX
// JSON files under licenses/, the extra samples in mit_extra.go and
// bsd_extra.go, and the standardLicenseTemplate of every licence. It
// writes licence_database.json, which generate_database.sh copies to the
// repository root and scripts/include.go embeds into the processor
// package.
//
// Everything the matcher needs is baked here with the same cleaning code
// detection uses at run time (processor.MatchWords and
// processor.MatchOptionalRanges), so the data and the file words can never
// drift apart:
//
//   - per text, the cleaned words with a harmless mark and a heading mark
//     per word, and the ranges the template marks optional;
//   - per record, the ngrams unique to that record: a word window of 3 to
//     6 words no other record's text holds, with placeholder ngrams out,
//     spread over the sizes and the length of the text.
//
// A ngram is the record's only when it is the sole owner, counted per
// text: a ngram repeated inside one licence, or in two sample texts of
// it, is still that licence's, and a ngram from a single sample would
// carry that sample's names.

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/boyter/lc/v2/processor"
)

// srcLicence is one SPDX JSON file. Deprecated records the SPDX list's
// own flag: a bare id, like "GPL-2.0", that SPDX has replaced by ids
// saying whether it is only or or-later. The text is the same.
type srcLicence struct {
	LicenseId               string `json:"licenseId"`
	LicenseText             string `json:"licenseText"`
	StandardLicenseTemplate string `json:"standardLicenseTemplate"`
	IsDeprecatedLicenseId   bool   `json:"isDeprecatedLicenseId"`
	// Name is the licence's own name, kept for the notices a README
	// states by name ("Licensed under the Apache License, Version 2.0").
	Name string `json:"name"`
	// StandardLicenseHeader is SPDX's short notice for the licence,
	// kept as a second, shorter kind of sample (plan 2.6), and
	// StandardLicenseHeaderTemplate its template, for the optional
	// ranges of the header.
	StandardLicenseHeader         string
	StandardLicenseHeaderTemplate string
}

// licenceRecord is one record on its way to the output: the ids whose
// texts are considered identical, the sample texts, and the ngrams.
type licenceRecord struct {
	licenseIds []string
	// deprecated holds the ids of this licence that SPDX has replaced.
	deprecated map[string]bool
	texts      []string
	ngrams     []string
	// templates holds, per licence id of this record, the optional word
	// ranges computed from that id's own template, in text order.
	templates map[string][][2]int
	// headers holds, per licence id of this record, its standard
	// license header and that header's template. A merged record keeps
	// the headers of every id it took in: the headers of GPL-2.0-only
	// and GPL-2.0-or-later differ, and that is how a header in a file
	// says which of the two it is.
	headers map[string][2]string
	// names holds, per licence id of this record, the SPDX name.
	names map[string]string
	// headerOut is the record's baked short notices, by buildNotices.
	headerOut []embeddedHeader
}

// ngram sizes and the spread of the kept ngrams.
const (
	startNgrams = 3
	endNgrams   = 7 // one past the end, as the windows are walked
	buckets     = 10
	capPerRecor = 300
)

// ngram is one ngram of one record while the database is built.
type ngram struct {
	text string
	size int
	ti   int // which of the record's texts
	pos  int // position of the ngram in that text's cleaned words
}

func main() {
	t0 := time.Now()
	licenses := loadLicenses()
	fmt.Println("load licences:", time.Since(t0))

	out := buildDatabase(licenses)
	data, err := json.Marshal(out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile("licence_database.json", data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote licence_database.json:", len(data), "bytes")
}

// loadLicenses reads the SPDX JSON files, adds the extra samples and
// merges records whose texts are identical, so the ids of one licence
// share one record.
func loadLicenses() []licenceRecord {
	files, _ := os.ReadDir("./licenses/")

	fmt.Println("loading licenses")

	var licenses []licenceRecord
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		bytes, _ := os.ReadFile(filepath.Join("./licenses/", f.Name()))

		var src srcLicence
		if err := json.Unmarshal(bytes, &src); err != nil || src.LicenseId == "" {
			continue
		}
		rec := licenceRecord{
			licenseIds: []string{src.LicenseId},
			texts:      []string{src.LicenseText},
			templates:  map[string][][2]int{},
			headers:    map[string][2]string{},
			names:      map[string]string{},
		}
		if h := strings.TrimSpace(src.StandardLicenseHeader); h != "" && h != "null" {
			rec.headers[src.LicenseId] = [2]string{h, src.StandardLicenseHeaderTemplate}
		}
		if n := strings.TrimSpace(src.Name); n != "" {
			rec.names[src.LicenseId] = n
		}
		if src.IsDeprecatedLicenseId {
			rec.deprecated = map[string]bool{src.LicenseId: true}
		}
		if ranges := processor.MatchOptionalRanges(src.LicenseText, src.StandardLicenseTemplate); len(ranges) > 0 {
			rec.templates[src.LicenseId] = ranges
		}

		// MIT and BSD-3-Clause carry extra samples of themselves.
		if src.LicenseId == "MIT" {
			fmt.Println("adding extra to MIT")
			rec.texts = append(rec.texts, mitExtra...)
		}
		if src.LicenseId == "BSD-3-Clause" {
			fmt.Println("adding extra to BSD-3-Clause")
			rec.texts = append(rec.texts, bsd3ClauseExtra...)
		}

		licenses = append(licenses, rec)
	}

	// Clean each text once and merge the records whose first texts are
	// identical: they are one licence under two or more ids.
	cleaned := make([]string, len(licenses))
	for i, lic := range licenses {
		cleaned[i] = processor.LcCleanText(lic.texts[0])
	}
	textCount := map[string]int{}
	for _, c := range cleaned {
		textCount[c]++
	}
	fmt.Println("the following are duplicates...")
	for k, v := range textCount {
		if v == 1 {
			continue
		}
		var d []string
		for i, lic := range licenses {
			if cleaned[i] == k {
				d = append(d, lic.licenseIds[0])
			}
		}
		for i := range licenses {
			if cleaned[i] == k {
				licenses[i].licenseIds = d
				// The merged ids bring their headers and names with
				// them, each kept under its own id: the headers of
				// GPL-2.0-only and GPL-2.0-or-later differ, and that
				// is how a header in a file says which of the two it
				// is.
				if licenses[i].headers == nil {
					licenses[i].headers = map[string][2]string{}
				}
				if licenses[i].names == nil {
					licenses[i].names = map[string]string{}
				}
				for j := range licenses {
					if cleaned[j] == k {
						for id, h := range licenses[j].headers {
							licenses[i].headers[id] = h
						}
						for id, n := range licenses[j].names {
							licenses[i].names[id] = n
						}
					}
				}
				// The merged ids bring their own deprecation flags
				// with them: the record now answers for all of them.
				for j := range licenses {
					if cleaned[j] == k && licenses[j].deprecated != nil {
						if licenses[i].deprecated == nil {
							licenses[i].deprecated = map[string]bool{}
						}
						for id := range licenses[j].deprecated {
							licenses[i].deprecated[id] = true
						}
					}
				}
				fmt.Printf("\t%v %v duplicates %v\n", licenses[i].licenseIds[0], len(d), d)
			}
		}
	}

	// Remove the records that were merged into another.
	var deduplicated []licenceRecord
	var seenIds []string
	for _, l := range licenses {
		seen := false
		if len(l.licenseIds) != 0 {
			for _, s := range seenIds {
				if l.licenseIds[0] == s {
					seen = true
				}
			}
		}
		seenIds = append(seenIds, l.licenseIds...)
		if !seen {
			deduplicated = append(deduplicated, l)
		}
	}
	fmt.Println("from", len(licenses), "licences to", len(deduplicated))
	return deduplicated
}

// embeddedText is one text as the processor's licenceMatcher reads it.
type embeddedText struct {
	Words []string `json:"words"`
	Harm  string   `json:"harm,omitempty"`
	Opt   [][2]int `json:"opt,omitempty"`
}

// embeddedHeader is one short notice of one licence, baked the same way
// as a text: the cleaned words with a harm mark per word and the ranges
// its template marks optional. LicenseId is the id the header came from,
// so a header of GPL-2.0-only never answers for GPL-2.0-or-later; Phrase
// marks a notice derived from the licence text itself, for the licences
// SPDX gives no standard header.
type embeddedHeader struct {
	LicenseId string   `json:"licenseId"`
	Words     []string `json:"words"`
	Harm      string   `json:"harm,omitempty"`
	Opt       [][2]int `json:"opt,omitempty"`
	Phrase    bool     `json:"phrase,omitempty"`
}

// embeddedRecord is one record as the processor's licenceMatcher reads
// it: the ids, the ngrams unique to this record, every sample text, the
// short notices, the SPDX names, and which of the ids SPDX has deprecated.
type embeddedRecord struct {
	LicenseIds []string         `json:"licenseIds"`
	Ngrams     []string         `json:"ngrams,omitempty"`
	Texts      []embeddedText   `json:"texts"`
	Headers    []embeddedHeader `json:"headers,omitempty"`
	// Names are the SPDX names of the record's ids, for the notices a
	// README states by name.
	Names []string `json:"names,omitempty"`
	// Deprecated are this record's ids that SPDX has replaced. They are
	// kept so the alternatives stay listed, and left out of the answer
	// while a current id of the same record holds the same text.
	Deprecated []string `json:"deprecated,omitempty"`
}

// buildDatabase turns the loaded records into the embedded form: ngrams
// selected per record and every text cleaned and marked.
func buildDatabase(licenses []licenceRecord) []embeddedRecord {
	buildNotices(licenses)
	t := time.Now()
	fmt.Println("building ngrams")
	type recNgrams struct {
		seen  map[string]ngram
		words [][]string // cleaned words per text
	}
	// owners maps each ngram that appears in EVERY text of its record to
	// the records holding it that way.
	owners := map[string][]int{}

	perRecord := make([]recNgrams, len(licenses))
	for j, lic := range licenses {
		r := recNgrams{seen: map[string]ngram{}}
		// perText counts, for each ngram, in how many of the record's
		// texts it appears. A ngram kept for the record must appear in
		// every text: one from a single sample would carry that sample's
		// names and wording, and no ordinary file of the licence would
		// ever hold it.
		perText := map[string]int{}
		for ti, text := range lic.texts {
			// Clean exactly as detection does.
			words, _, _ := processor.MatchWords(text)
			r.words = append(r.words, words)
			n := len(words)
			inText := map[string]bool{}
			for size := startNgrams; size < endNgrams; size++ {
				for i := 0; i+size <= n; i++ {
					ng := strings.Join(words[i:i+size], " ")
					if !inText[ng] {
						inText[ng] = true
						perText[ng]++
						if _, ok := r.seen[ng]; !ok {
							r.seen[ng] = ngram{text: ng, size: size, ti: ti, pos: i}
						}
					}
				}
			}
		}
		for ng, count := range perText {
			if count == len(lic.texts) {
				owners[ng] = append(owners[ng], j)
			}
		}
		perRecord[j] = r
	}
	fmt.Println("count:", time.Since(t))

	// Select the unique ngrams of each record: placeholder ngrams out,
	// then a spread over sizes and positions instead of the first N from
	// the top of the text.
	t = time.Now()
	type cell struct {
		list []ngram
		next int
	}
	noNgrams := 0
	for j, r := range perRecord {
		cells := map[[2]int]*cell{}
		textLen := make([]int, len(r.words))
		for i, words := range r.words {
			textLen[i] = len(words)
		}
		for _, g := range r.seen {
			if len(owners[g.text]) != 1 || owners[g.text][0] != j {
				continue
			}
			if processor.MatchNgramHasPlaceholder(g.text) {
				continue
			}
			bucket := 0
			if textLen[g.ti] > 0 {
				bucket = g.pos * buckets / textLen[g.ti]
			}
			key := [2]int{g.size, bucket}
			c, ok := cells[key]
			if !ok {
				c = &cell{}
				cells[key] = c
			}
			c.list = append(c.list, g)
		}
		// Deterministic order inside each cell.
		keys := make([][2]int, 0, len(cells))
		for key := range cells {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(a, b int) bool {
			if keys[a][0] != keys[b][0] {
				return keys[a][0] < keys[b][0]
			}
			return keys[a][1] < keys[b][1]
		})
		for _, key := range keys {
			list := cells[key].list
			sort.Slice(list, func(a, b int) bool { return list[a].pos < list[b].pos })
		}
		// Round-robin over the cells so every size and every part of the
		// text is covered, up to the cap.
		var out []string
		for len(out) < capPerRecor {
			progressed := false
			for _, key := range keys {
				if len(out) >= capPerRecor {
					break
				}
				c := cells[key]
				if c.next >= len(c.list) {
					continue
				}
				out = append(out, c.list[c.next].text)
				c.next++
				progressed = true
			}
			if !progressed {
				break
			}
		}
		if len(out) == 0 {
			noNgrams++
		}
		licenses[j].ngrams = out
	}
	fmt.Println("select:", time.Since(t), "records with no unique ngrams:", noNgrams)

	// Assemble the output: the texts cleaned and marked, and the
	// optional ranges looked up under every id of the record, not only
	// the first, because a merged record may lead with an id no template
	// was written under.
	t = time.Now()
	out := make([]embeddedRecord, len(licenses))
	total := 0
	for j, lic := range licenses {
		var optFirst [][2]int
		for _, id := range lic.licenseIds {
			if e, ok := lic.templates[id]; ok {
				optFirst = e
				break
			}
		}
		er := embeddedRecord{LicenseIds: dedupeStrings(lic.licenseIds), Ngrams: lic.ngrams}
		var names []string
		for _, id := range er.LicenseIds {
			if n := lic.names[id]; n != "" {
				names = append(names, n)
			}
		}
		er.Names = dedupeStrings(names)
		if len(lic.deprecated) > 0 {
			var dep []string
			for _, id := range er.LicenseIds {
				if lic.deprecated[id] {
					dep = append(dep, id)
				}
			}
			sort.Strings(dep)
			er.Deprecated = dep
		}
		for ti, text := range lic.texts {
			words, harm, head := processor.MatchWords(text)
			var marks strings.Builder
			marks.Grow(len(words))
			for i, w := range words {
				switch {
				case harm[i] && head[i]:
					marks.WriteByte('b')
				case harm[i]:
					marks.WriteByte('h')
				case head[i]:
					marks.WriteByte('d')
				default:
					marks.WriteByte('.')
				}
				_ = w
			}
			et := embeddedText{Words: words, Harm: marks.String()}
			if ti == 0 {
				et.Opt = optFirst
			}
			er.Texts = append(er.Texts, et)
			total += len(words)
		}
		// The short notices: SPDX's standard header of every id that
		// has one, or, for a licence with none, a notice derived from
		// the licence text itself. Baked by buildNotices above.
		er.Headers = lic.headerOut
		out[j] = er
	}
	fmt.Println("assemble:", time.Since(t), "words:", total)
	return out
}

// dedupeStrings removes repeats, deterministically.
func dedupeStrings(s []string) []string {
	if len(s) < 2 {
		return s
	}
	out := s[:0]
	var prev string
	for i, v := range s {
		if i > 0 && v == prev {
			continue
		}
		out = append(out, v)
		prev = v
	}
	return out
}

// Phrase length limits for the notices derived from a licence text: the
// head of the text, at most phraseWords words, and nothing at all under
// phraseMinWords, which is too short to be a notice of anything.
const (
	phraseWords    = 60
	phraseMinWords = 8
)

// buildNotices bakes the short notices of every record: SPDX's standard
// license header of each id of the record that has one, or, for a record
// no id of which has one, a single notice derived from the head of the
// licence's own text. The derived notices are the plan 2.6 answer for
// the licences SPDX gives no header, like MIT and the BSDs: a phrase
// taken from the data, never a licence named in code.
//
// A derived notice has to be one licence's own. Two notices that share
// nearly all their 3-word sequences are one notice held by two texts,
// and a notice whose words another record's text holds is a sentence
// licence families share ("This software is provided 'as-is'..." of the
// MIT and BSD families). Neither belongs to either record, so both are
// dropped and their records are left without a derived notice: a miss is
// better than one licence answering for another, which is what handing a
// shared phrase to one record and not the other would do.
func buildNotices(licenses []licenceRecord) {
	// The standard headers, each under the id it came from.
	for j := range licenses {
		lic := &licenses[j]
		var ids []string
		for id := range lic.headers {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			hv := lic.headers[id]
			er := bakeHeader(id, hv[0], hv[1], false)
			if er != nil {
				lic.headerOut = append(lic.headerOut, *er)
			}
		}
	}

	// The derived notices, for the records no id of which has a header.
	type cand struct {
		j     int
		words []string
		tri   map[string]int
		// shared says the notice is dropped: another record holds the
		// same words, or another notice of the data is the same notice.
		shared bool
	}
	var cands []cand
	for j := range licenses {
		if len(licenses[j].headers) > 0 {
			continue
		}
		if w := derivedPhrase(licenses[j].texts[0]); w != nil {
			cands = append(cands, cand{j: j, words: w, tri: phraseTrigrams(w)})
		}
	}

	// A notice whose every 3-word sequence another record's text holds
	// is a sentence that record has too: it is not this licence's to
	// answer with. Each record's own text is out of the comparison, as
	// the notice came from it.
	textTri := make([]map[string]int, len(licenses))
	for j, lic := range licenses {
		set := map[string]int{}
		for _, text := range lic.texts {
			words, _, _ := processor.MatchWords(text)
			for k, v := range phraseTrigrams(words) {
				set[k] = v
			}
		}
		textTri[j] = set
	}
	for i := range cands {
		for j := range licenses {
			if j == cands[i].j {
				continue
			}
			if trigramsHeld(textTri[j], cands[i].tri) {
				cands[i].shared = true
				break
			}
		}
	}

	// Two notices of the data that are the same notice belong to
	// neither: the two records are left without one.
	for i := range cands {
		if cands[i].shared {
			continue
		}
		for k := i + 1; k < len(cands); k++ {
			if cands[k].shared {
				continue
			}
			if trigramShare(cands[i].tri, cands[k].tri) < sharedPhraseShare {
				continue
			}
			cands[i].shared = true
			cands[k].shared = true
		}
	}

	for _, c := range cands {
		if c.shared {
			continue
		}
		lic := &licenses[c.j]
		er := bakeHeader(idOf(lic), strings.Join(c.words, " "), "", true)
		if er != nil {
			// The words are already cleaned; re-baking would clean
			// the joined words again, which is the same cleaning, so
			// keep it and only record that it is a derived phrase.
			er.Phrase = true
			lic.headerOut = append(lic.headerOut, *er)
		}
	}
}

// sharedPhraseShare is the share of the 3-word sequences two derived
// notices may share and still be one notice: the same figure dupSim uses
// for two texts of one licence in the matcher.
const sharedPhraseShare = 0.92

// trigramsHeld reports whether want holds no 3-word sequence that hold
// does not: the notice made of want would be found in hold's text too.
func trigramsHeld(hold, want map[string]int) bool {
	if len(want) == 0 {
		return false
	}
	for k := range want {
		if _, ok := hold[k]; !ok {
			return false
		}
	}
	return true
}

// idOf returns the id a record's notices are baked under when there is
// no SPDX header to take one from: the record's first id.
func idOf(lic *licenceRecord) string {
	if len(lic.licenseIds) == 0 {
		return ""
	}
	return lic.licenseIds[0]
}

// bakeHeader cleans one header the way a text is cleaned: the words with
// a harm mark per word, and the optional ranges of its template. It
// returns nil when the header cleans to nothing worth aligning.
func bakeHeader(id, text, tmpl string, phrase bool) *embeddedHeader {
	if text == "" {
		return nil
	}
	// The variable slots of a header that take any text, such as the
	// "one line to give the program's name" of the GPL headers or the
	// copyright line of the Apache one, are whatever the file writes
	// there and not terms of the notice: out of the sample they go. A
	// slot whose own match pattern lists its original among the texts
	// it takes, like the "no Invariant Sections" of the GFDL header,
	// is a term of the notice when a file writes it, and stays, marked
	// optional. Taking every slot's words out left a notice short of
	// words real files carry, and a notice of one licence then read
	// worse than a rival that holds them.
	text = stripHeaderVars(text, tmpl)
	var words []string
	var marks strings.Builder
	if phrase {
		// A derived phrase is already cleaned words.
		for _, w := range strings.Fields(text) {
			words = append(words, w)
			marks.WriteByte('.')
		}
	} else {
		ws, harm, head := processor.MatchWords(text)
		words = ws
		for i, w := range words {
			switch {
			case harm[i] && head[i]:
				marks.WriteByte('b')
			case harm[i]:
				marks.WriteByte('h')
			case head[i]:
				marks.WriteByte('d')
			default:
				marks.WriteByte('.')
			}
			_ = w
		}
	}
	if len(words) < 5 {
		return nil
	}
	er := &embeddedHeader{LicenseId: id, Words: words, Harm: marks.String(), Phrase: phrase}
	if !phrase {
		if ranges := processor.MatchOptionalRangesWithVars(text, tmpl); len(ranges) > 0 {
			er.Opt = ranges
		}
	}
	return er
}

// derivedPhrase returns the head of a licence text as the words of its
// derived notice: the cleaned words with the title lines, the copyright
// notices and the SPDX placeholder lines out, at most phraseWords of
// them, cut at the first placeholder that survives. It returns nil when
// too few are left. The lines with a placeholder out are the ones that
// say "<year>" or "[yyyy]": a real file fills those in, so a notice
// taken through one would carry words no file ever holds.
func derivedPhrase(text string) []string {
	var kept []string
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(strings.TrimLeft(line, "/*#>;=-+ \t"))
		if t == "" {
			continue
		}
		low := strings.ToLower(t)
		if strings.HasPrefix(low, "copyright") || strings.HasPrefix(low, "(c)") ||
			strings.HasPrefix(low, "\u00a9") || strings.Contains(t, "<") {
			continue
		}
		// A title line carrying the copyright with it, such as "ISC
		// License Copyright (c) 2004-2010 by ...", is a banner, not
		// the notice: a line whose first words are a copyright marker
		// goes, a line that speaks of the copyright notice later, as
		// the permission sentence does, stays.
		if head := strings.Fields(processor.LcCleanText(t)); len(head) > 0 {
			n := min(3, len(head))
			banner := false
			for _, w := range head[:n] {
				if w == "copyright" || w == "(c)" || w == "\u00a9" || w == "c" {
					banner = true
					break
				}
			}
			if banner {
				continue
			}
		}
		kept = append(kept, t)
	}
	words, harm, _ := processor.MatchWords(strings.Join(kept, "\n"))
	i := 0
	for i < len(words) && harm[i] {
		i++
	}
	if i >= len(words) {
		return nil
	}
	w := words[i:]
	if len(w) > phraseWords {
		w = w[:phraseWords]
	}
	// Cut at the first placeholder word that survives the line filter,
	// so a notice never carries a "year" or a "name of" into the data.
	for n := 1; n <= len(w); n++ {
		end := min(n+3, len(w))
		if processor.MatchNgramHasPlaceholder(strings.Join(w[n-1:end], " ")) {
			w = w[:n-1]
			break
		}
	}
	if len(w) < phraseMinWords {
		return nil
	}
	return w
}

// phraseTrigrams counts the 3-word sequences of words.
func phraseTrigrams(words []string) map[string]int {
	out := map[string]int{}
	for i := 0; i+2 < len(words); i++ {
		out[words[i]+" "+words[i+1]+" "+words[i+2]]++
	}
	return out
}

// trigramShare is the share of the 3-word sequences two lists have in
// common, over the ones either holds.
func trigramShare(a, b map[string]int) float64 {
	inter := 0
	for k := range a {
		if _, ok := b[k]; ok {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// headerVarAttr pulls the name, original text and match pattern out of a
// <<var>> tag.
var headerVarAttr = regexp.MustCompile(`name="([^"]*)"(?:;original="([^"]*)")?(?:;match="([^"]*)")?`)

// stripHeaderVars removes from a header the text of the <<var>> slots of
// its template that take any text: a slot whose match pattern takes
// anything, such as a copyright line, is whatever the file writes there,
// and a sample holding it would miss it in every file that writes its
// own. A slot whose match pattern lists its own original among the texts
// it takes is a term of the notice when a file writes the original, and
// the words stay in the sample.
func stripHeaderVars(header, tmpl string) string {
	for {
		i := strings.Index(tmpl, "<<var")
		if i < 0 {
			return header
		}
		j := strings.Index(tmpl[i:], ">>")
		if j < 0 {
			return header
		}
		tag := tmpl[i : i+j+2]
		tmpl = tmpl[i+j+2:]
		m := headerVarAttr.FindStringSubmatch(tag)
		if m == nil || m[2] == "" {
			continue
		}
		if slotTakesOriginal(m[2], m[3]) {
			continue
		}
		header = strings.ReplaceAll(header, m[2], "")
	}
}

// slotTakesOriginal reports whether a slot's match pattern lists its
// original text among the texts the slot takes: the pattern's
// alternatives, compared one by one, exact.
func slotTakesOriginal(original, match string) bool {
	if match == "" {
		return false
	}
	for _, alt := range strings.Split(match, "|") {
		if strings.TrimSpace(alt) == original {
			return true
		}
	}
	return false
}
