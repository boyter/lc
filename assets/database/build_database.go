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
				// The merged ids bring their own deprecation flags
				// with them: the record now answers for all of them.
				for _, lic := range licenses {
					if cleaned[i] == k && lic.deprecated != nil {
						if licenses[i].deprecated == nil {
							licenses[i].deprecated = map[string]bool{}
						}
						for id := range lic.deprecated {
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

// embeddedRecord is one record as the processor's licenceMatcher reads
// it: the ids, the ngrams unique to this record, every sample text, and
// which of the ids SPDX has deprecated.
type embeddedRecord struct {
	LicenseIds []string       `json:"licenseIds"`
	Ngrams     []string       `json:"ngrams,omitempty"`
	Texts      []embeddedText `json:"texts"`
	// Deprecated are this record's ids that SPDX has replaced. They are
	// kept so the alternatives stay listed, and left out of the answer
	// while a current id of the same record holds the same text.
	Deprecated []string `json:"deprecated,omitempty"`
}

// buildDatabase turns the loaded records into the embedded form: ngrams
// selected per record and every text cleaned and marked.
func buildDatabase(licenses []licenceRecord) []embeddedRecord {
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
