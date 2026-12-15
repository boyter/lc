// SPDX-License-Identifier: AGPL-3.0-only

// Command database builds the licence data lc matches with, from the SPDX
// JSON files under assets/database/licenses (a release of spdx/license-
// list-data, fetched by scripts/fetch_spdx.sh and recorded in
// assets/database/spdx-version), the exception JSON under
// assets/database/spdx-exceptions, the extra samples in mit_extra.go and
// bsd_extra.go, and the standardLicenseTemplate of every licence.
//
// Run it from the repository root, as ./generate_database.sh does:
//
//	go run ./assets/database
//
// It writes two files and stops at the first error it meets, so a half
// built database is never left behind:
//
//   - licence_database.json, which scripts/include.go copies into the
//     detect package to be embedded;
//   - internal/detect/spdx_ids.go, the lists of SPDX licence
//     and exception ids
//     the detector reads, so those come from the same data as the
//     database and are never pasted by hand again;
//   - internal/detect/spdx_text_records.go, the ids whose texts are
//     the same, by the record holding the text, which lets detection
//     answer an SPDX line without loading the licence data.
//
// Everything the matcher needs is baked here with the same cleaning code
// detection uses at run time (detect.MatchWords and
// detect.MatchOptionalRanges), so the data and the file words can never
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
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/boyter/lc/v2/internal/detect"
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
	// vars holds, per licence id, the word ranges that id's template
	// marks as a <<var>> slot: the text a file writes itself.
	vars map[string][][2]int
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
	root := flag.String("root", ".", "the repository root, the directory holding assets/")
	flag.Parse()

	if err := run(*root); err != nil {
		fmt.Fprintln(os.Stderr, "database:", err)
		os.Exit(1)
	}
}

// run builds everything from the data under root. Every step reports the
// first problem it meets and stops: a database that is missing files, or
// written from half the licences, is worse than none.
func run(root string) error {
	dir := filepath.Join(root, "assets", "database")
	version, err := readVersionFile(filepath.Join(dir, "spdx-version"))
	if err != nil {
		return err
	}

	t0 := time.Now()
	licenses, err := loadLicenses(filepath.Join(dir, "licenses"))
	if err != nil {
		return err
	}
	// The licences lc carries from outside the SPDX licence list, kept
	// apart from the download and read as records like any other.
	refs, err := loadLicenseRefs(filepath.Join(dir, "licenseref"))
	if err != nil {
		return err
	}
	licenses = append(licenses, refs...)
	fmt.Println("load licences:", time.Since(t0), "of which", len(refs), "not in the SPDX list")

	// The ids of the rules lc has and no licence text for, known ids
	// with no place in the database (id_list.go).
	if err := checkRuleOnlyLicenseRefs(ruleOnlyLicenseRefIDs); err != nil {
		return err
	}

	exceptions, err := loadExceptions(filepath.Join(dir, "spdx-exceptions"))
	if err != nil {
		return err
	}

	out := buildDatabase(licenses)
	tagCombinedExceptions(licenses, out, exceptions)
	excs := exceptionSamples(licenses, out, exceptions)
	data, err := json.Marshal(embeddedDatabase{Records: out, Exceptions: excs})
	if err != nil {
		return fmt.Errorf("encoding the database: %w", err)
	}
	dbPath := filepath.Join(root, "licence_database.json")
	if err := os.WriteFile(dbPath, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", dbPath, err)
	}
	fmt.Printf("wrote %s: %d bytes, %d records\n", dbPath, len(data), len(out))

	excIDs := make([]string, 0, len(exceptions))
	for _, e := range exceptions {
		excIDs = append(excIDs, e.LicenseExceptionId)
	}
	idsPath := filepath.Join(root, "internal", "detect", "spdx_ids.go")
	src := idListSource(version, licenses, excIDs, ruleOnlyLicenseRefIDs...)
	if err := os.WriteFile(idsPath, []byte(src), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", idsPath, err)
	}
	fmt.Printf("wrote %s: %d licence ids, %d exception ids, SPDX %s\n",
		idsPath, len(licenceIDs(licenses, ruleOnlyLicenseRefIDs)), len(exceptions), version)

	refPath := filepath.Join(root, "internal", "detect", "licenseref_data.go")
	src = licenceRefSource(refs)
	if err := os.WriteFile(refPath, []byte(src), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", refPath, err)
	}
	fmt.Printf("wrote %s: %d licences lc carries itself\n", refPath, len(refs))

	recPath := filepath.Join(root, "internal", "detect", "spdx_text_records.go")
	src = textRecordsSource(out)
	if err := os.WriteFile(recPath, []byte(src), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", recPath, err)
	}
	fmt.Printf("wrote %s: %d records\n", recPath, len(out))
	return nil
}

// readVersionFile reads assets/database/spdx-version, the record
// scripts/fetch_spdx.sh leaves of the SPDX release the data came from. It
// returns the version, which is written into the generated id list so
// "lc --version" can name the data it carries.
func readVersionFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading the SPDX version record, run scripts/fetch_spdx.sh first: %w", err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if version, ok := strings.CutPrefix(line, "version="); ok {
			if v := strings.TrimSpace(version); v != "" {
				return v, nil
			}
		}
	}
	return "", fmt.Errorf("%s holds no version= line", path)
}

// loadLicenses reads the SPDX JSON files in dir, adds the extra samples
// and merges records whose texts are identical, so the ids of one licence
// share one record. It stops at the first file it cannot read.
func loadLicenses(dir string) ([]licenceRecord, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading the SPDX licences in %s, run scripts/fetch_spdx.sh first: %w", dir, err)
	}

	fmt.Println("loading licenses")

	var licenses []licenceRecord
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, f.Name())
		bytes, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}

		var src srcLicence
		if err := json.Unmarshal(bytes, &src); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", path, err)
		}
		if src.LicenseId == "" {
			return nil, fmt.Errorf("%s: no licenseId", path)
		}
		if src.LicenseText == "" {
			return nil, fmt.Errorf("%s: no licenseText, the database is built from it", path)
		}
		rec := licenceRecord{
			licenseIds: []string{src.LicenseId},
			texts:      []string{src.LicenseText},
			templates:  map[string][][2]int{},
			vars:       map[string][][2]int{},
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
		if ranges := detect.MatchOptionalRanges(src.LicenseText, src.StandardLicenseTemplate); len(ranges) > 0 {
			rec.templates[src.LicenseId] = ranges
		}
		// The words of the slots a file fills in itself: a copyright
		// line, a title, a name. Ngrams holding them are no file's
		// evidence, so they are left out below.
		if ranges := detect.MatchVarRanges(src.LicenseText, src.StandardLicenseTemplate); len(ranges) > 0 {
			rec.vars[src.LicenseId] = ranges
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
	if len(licenses) == 0 {
		return nil, fmt.Errorf("no licences found in %s", dir)
	}
	merged, err := mergeRecords(licenses)
	if err != nil {
		return nil, err
	}
	return mergeRetiredIds(merged)
}

// retiredTwinShare is how much of its 3-word sequences a licence whose
// ids SPDX has all retired must share with another licence for the two to
// be one licence under a retired name. It is the figure dupSim uses in the
// matcher for two texts of one licence, so the two agree.
const retiredTwinShare = 0.92

// mergeRetiredIds folds a record whose ids SPDX has ALL retired into the
// record of the licence its text is, so the two stop being rivals.
//
// SPDX keeps the old text of a retired id. GPL-3.0+ is one such: its text
// is GPL-3.0-only's and GPL-3.0-or-later's down to a single word, an FSF
// address, and as two records a file holding that text matches both, and
// the matcher reports nothing rather than guess which of the two it is
// (plan 2.5: a miss is better than a wrong answer). That lost the whole
// GPL-3.0 and LGPL-3.0 families when the data was refreshed to 3.29.0.
//
// Only a record whose every id is retired is folded, and only into a
// record that still answers for a current id, so no current licence is
// ever folded into another. The ids go to the record that holds the text;
// the retired record itself is dropped.
func mergeRetiredIds(licenses []licenceRecord) ([]licenceRecord, error) {
	if len(licenses) < 2 {
		return licenses, nil
	}
	words := make([][]string, len(licenses))
	for i := range licenses {
		words[i] = strings.Fields(detect.LcCleanText(licenses[i].texts[0]))
	}
	// The 3-word sequences of the records, computed for the records that
	// need them: comparing every pair would cost more than the build.
	tri := map[int]map[string]int{}
	set := func(i int) map[string]int {
		if t, ok := tri[i]; ok {
			return t
		}
		t := phraseTrigrams(words[i])
		tri[i] = t
		return t
	}

	drop := make([]bool, len(licenses))
	for i := range licenses {
		if !onlyRetired(licenses[i]) {
			continue
		}
		best, bestShare := -1, 0.0
		for j := range licenses {
			if j == i || drop[j] || !hasCurrentID(licenses[j]) {
				continue
			}
			// A licence of a very different length is not this
			// licence under a retired name.
			if len(words[j])*100 < len(words[i])*95 || len(words[j])*100 > len(words[i])*105 {
				continue
			}
			if share := trigramShare(set(i), set(j)); share > bestShare {
				best, bestShare = j, share
			}
		}
		if best < 0 || bestShare < retiredTwinShare {
			continue
		}
		dst := &licenses[best]
		dst.licenseIds = append(dst.licenseIds, licenses[i].licenseIds...)
		dst.licenseIds = dedupeStrings(dst.licenseIds)
		if dst.deprecated == nil {
			dst.deprecated = map[string]bool{}
		}
		for id := range licenses[i].deprecated {
			dst.deprecated[id] = true
		}
		for id, n := range licenses[i].names {
			if dst.names == nil {
				dst.names = map[string]string{}
			}
			dst.names[id] = n
		}
		for id, h := range licenses[i].headers {
			if dst.headers == nil {
				dst.headers = map[string][2]string{}
			}
			dst.headers[id] = h
		}
		for id, r := range licenses[i].templates {
			if dst.templates == nil {
				dst.templates = map[string][][2]int{}
			}
			dst.templates[id] = r
		}
		drop[i] = true
		fmt.Printf("\t%v is %v under a retired name (%.3f of its 3-word sequences), one licence with %v\n",
			licenses[i].licenseIds, licenses[i].licenseIds, bestShare, dst.licenseIds)
	}
	if !slices.Contains(drop, true) {
		return licenses, nil
	}
	var out []licenceRecord
	for i := range licenses {
		if !drop[i] {
			out = append(out, licenses[i])
		}
	}
	return out, nil
}

// onlyRetired reports whether every id of a record is one SPDX has
// retired, so the record answers for no current name.
func onlyRetired(lic licenceRecord) bool {
	if len(lic.licenseIds) == 0 || len(lic.deprecated) == 0 {
		return false
	}
	for _, id := range lic.licenseIds {
		if !lic.deprecated[id] {
			return false
		}
	}
	return true
}

// hasCurrentID reports whether a record answers for an id SPDX has not
// retired.
func hasCurrentID(lic licenceRecord) bool {
	for _, id := range lic.licenseIds {
		if !lic.deprecated[id] {
			return true
		}
	}
	return false
}

// mergeRecords merges the records whose texts are identical: they are one
// licence under two or more ids.
func mergeRecords(licenses []licenceRecord) ([]licenceRecord, error) {
	// Clean each text once and merge the records whose first texts are
	// identical: they are one licence under two or more ids.
	cleaned := make([]string, len(licenses))
	for i, lic := range licenses {
		cleaned[i] = detect.LcCleanText(lic.texts[0])
	}
	textCount := map[string]int{}
	for _, c := range cleaned {
		textCount[c]++
	}
	// The duplicated texts are reported in a fixed order: the map order
	// would change from run to run and make two builds impossible to
	// compare.
	var dupTexts []string
	for k, v := range textCount {
		if v > 1 {
			dupTexts = append(dupTexts, k)
		}
	}
	sort.Slice(dupTexts, func(a, b int) bool {
		return firstID(licenses, cleaned, dupTexts[a]) < firstID(licenses, cleaned, dupTexts[b])
	})

	fmt.Println("the following are duplicates...")
	for _, k := range dupTexts {
		var d []string
		for i, lic := range licenses {
			if cleaned[i] == k {
				d = append(d, lic.licenseIds[0])
			}
		}
		for i := range licenses {
			if cleaned[i] != k {
				continue
			}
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
			// The merged ids bring their own deprecation flags
			// with them: the record now answers for all of them.
			for j := range licenses {
				if cleaned[j] == k {
					for id, h := range licenses[j].headers {
						licenses[i].headers[id] = h
					}
					for id, n := range licenses[j].names {
						licenses[i].names[id] = n
					}
					if licenses[j].deprecated != nil {
						if licenses[i].deprecated == nil {
							licenses[i].deprecated = map[string]bool{}
						}
						for id := range licenses[j].deprecated {
							licenses[i].deprecated[id] = true
						}
					}
				}
			}
			fmt.Printf("\t%v %v duplicates %v\n", licenses[i].licenseIds[0], len(d), d)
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
	return deduplicated, nil
}

// firstID returns the first id of the record holding text t, for the
// fixed order of the duplicate report.
func firstID(licenses []licenceRecord, cleaned []string, t string) string {
	for i := range licenses {
		if cleaned[i] == t {
			return licenses[i].licenseIds[0]
		}
	}
	return ""
}

// srcException is one SPDX exception JSON file, as far as lc cares: its
// id, which goes into the list the detector reads, and its text, which
// tells a deprecated combined licence record which exception its text
// carries (combinedExceptions).
type srcException struct {
	LicenseExceptionId   string `json:"licenseExceptionId"`
	LicenseExceptionText string `json:"licenseExceptionText"`
}

// loadExceptions reads the SPDX exception ids in dir, in order. The
// detector uses the list to tell an exception from prose, so every id of
// the release is in it, the deprecated ones too: a file may still name one
// that has since been retired, and lc reports what it was given.
func loadExceptions(dir string) ([]srcException, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading the SPDX exceptions in %s, run scripts/fetch_spdx.sh first: %w", dir, err)
	}
	var out []srcException
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, f.Name())
		bytes, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
		var src srcException
		if err := json.Unmarshal(bytes, &src); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", path, err)
		}
		if src.LicenseExceptionId == "" {
			return nil, fmt.Errorf("%s: no licenseExceptionId", path)
		}
		out = append(out, src)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no exceptions found in %s", dir)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].LicenseExceptionId < out[b].LicenseExceptionId })
	return out, nil
}

// minExceptionWords is the fewest words an exception text may hold to be
// recognised as the one a combined record's text carries: a run of a few
// common words sits, in order, in almost any long text, and only a text
// long enough to be an exception of its own can be told from one.
const minExceptionWords = 40

// minExceptionCover is the share of an exception's cleaned words that
// must appear, in order, in a combined record's cleaned words for the
// exception to be recognised as the one the record carries. The record
// holds the exception's text whole, after its own licence's text, so
// what falls short is wording that differs, not a different exception.
const minExceptionCover = 0.95

// isCombinedID reports whether id is the id of a record SPDX has
// deprecated as a licence and an exception pasted into one: a deprecated
// "-with-...-exception" id. No licence is named here: the shape of the id
// and the deprecation are all SPDX says about it.
func isCombinedID(deprecated map[string]bool, id string) bool {
	l := strings.ToLower(id)
	return deprecated[id] && strings.Contains(l, "-with-") && strings.HasSuffix(l, "-exception")
}

// combinedExceptions recognises, for every deprecated combined record,
// the SPDX exception its text carries, by text: the exception whose
// cleaned words lie, in order, in the record's cleaned words with the
// greatest coverage, of the longest text, ties broken by id. The result
// maps the combined id to the exception id, and holds no entry for a
// combined record whose exception cannot be recognised: lc then keeps
// answering the record as it is, and nothing is guessed.
func combinedExceptions(licenses []licenceRecord, exceptions []srcException) map[string]string {
	out := map[string]string{}
	for _, lic := range licenses {
		var combined []string
		for _, id := range lic.licenseIds {
			if isCombinedID(lic.deprecated, id) {
				combined = append(combined, id)
			}
		}
		if len(combined) == 0 {
			continue
		}
		rec, _, _ := detect.MatchWords(lic.texts[0])
		for _, id := range combined {
			if exc := findException(rec, exceptions); exc != "" {
				out[id] = exc
			}
		}
	}
	return out
}

// findException returns the id of the exception of exceptions whose text
// lies in the record's cleaned words rec, under the rules of
// combinedExceptions, or "" when none does.
func findException(rec []string, exceptions []srcException) string {
	bestID, bestCover, bestWords := "", 0.0, 0
	for _, e := range exceptions {
		ew, _, _ := detect.MatchWords(e.LicenseExceptionText)
		if len(ew) < minExceptionWords {
			continue
		}
		// How much of the exception's words lie in the record's words,
		// in order: the record holds the exception's text whole.
		i := 0
		for _, w := range rec {
			if i < len(ew) && w == ew[i] {
				i++
			}
		}
		cover := float64(i) / float64(len(ew))
		if cover < minExceptionCover {
			continue
		}
		if cover > bestCover || (cover == bestCover && len(ew) > bestWords) ||
			(cover == bestCover && len(ew) == bestWords && e.LicenseExceptionId < bestID) {
			bestID, bestCover, bestWords = e.LicenseExceptionId, cover, len(ew)
		}
	}
	return bestID
}

// tagCombinedExceptions sets the Exception of every output record that
// carries a recognised combined id, so the detector can answer a file
// holding the exception beside its licence's text as a WITH expression.
func tagCombinedExceptions(licenses []licenceRecord, out []embeddedRecord, exceptions []srcException) {
	exc := combinedExceptions(licenses, exceptions)
	if len(exc) == 0 {
		return
	}
	for i := range out {
		for _, id := range out[i].Deprecated {
			if e, ok := exc[id]; ok {
				out[i].Exception = e
				break
			}
		}
	}
}

// embeddedException is one SPDX exception as the processor's
// licenceMatcher reads it: the cleaned words of its text, and the base
// licences SPDX's own data ties it to. Bases holds the ids of the
// deprecated combined records — the "-with-...-exception" ids — whose
// text carries this exception, cut at "-with-": a deprecated combined
// record is SPDX saying which licence an exception joins. Empty when no
// combined record carries the exception, and the matcher then lets any
// licence whose text matched in the same file take it.
type embeddedException struct {
	LicenseExceptionId string   `json:"licenseExceptionId"`
	Words              []string `json:"words"`
	Bases              []string `json:"bases,omitempty"`
}

// embeddedDatabase is the whole licence_database.json: the licence
// records, and the SPDX exception texts baked by the same cleaning code
// detection uses at run time.
type embeddedDatabase struct {
	Records    []embeddedRecord    `json:"records"`
	Exceptions []embeddedException `json:"exceptions,omitempty"`
}

// exceptionSamples bakes the SPDX exception texts the run-time matcher
// looks for beside a licence: every exception with at least
// minExceptionWords cleaned words, cleaned as detection cleans. A
// shorter text sits, in order, in almost any long text, and only a text
// long enough to be an exception of its own can be told from one. Each
// carries the bases from the deprecated combined records whose text
// holds it, as SPDX itself ties the two together.
func exceptionSamples(licenses []licenceRecord, out []embeddedRecord, exceptions []srcException) []embeddedException {
	exc := combinedExceptions(licenses, exceptions)
	bases := map[string][]string{}
	for combinedID, excID := range exc {
		cut := strings.Index(strings.ToLower(combinedID), "-with-")
		if cut <= 0 {
			continue
		}
		b := combinedID[:cut]
		if !slices.Contains(bases[excID], b) {
			bases[excID] = append(bases[excID], b)
		}
	}
	for _, bs := range bases {
		sort.Strings(bs)
	}
	var samples []embeddedException
	for _, e := range exceptions {
		w, _, _ := detect.MatchWords(e.LicenseExceptionText)
		if len(w) < minExceptionWords {
			continue
		}
		samples = append(samples, embeddedException{
			LicenseExceptionId: e.LicenseExceptionId,
			Words:              w,
			Bases:              bases[e.LicenseExceptionId],
		})
	}
	return samples
}

// idSet returns every licence id of the records, deprecated ones included,
// in order.
func idSet(licenses []licenceRecord) []string {
	var ids []string
	for _, lic := range licenses {
		ids = append(ids, lic.licenseIds...)
	}
	sort.Strings(ids)
	return dedupeStrings(ids)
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
	// Exception is the SPDX exception id the record's text carries, set
	// only for a deprecated combined record whose exception has been
	// recognised by text (combinedExceptions): the record's text is the
	// licence's text with this exception pasted after it, so a file
	// matched onto it holds the exception, and with the licence's own
	// text beside it the two are one WITH expression. Empty otherwise.
	Exception string `json:"exception,omitempty"`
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
		// The ranges of the first text that its template marks as a
		// slot a file fills in itself, for the ngrams to stay clear of.
		var dead []bool
		if ranges := firstVars(lic); len(ranges) > 0 {
			n0, _, _ := detect.MatchWords(lic.texts[0])
			dead = make([]bool, len(n0))
			for _, r := range ranges {
				for i := r[0]; i < r[1] && i < len(dead); i++ {
					dead[i] = true
				}
			}
		}
		// perText counts, for each ngram, in how many of the record's
		// texts it appears. A ngram kept for the record must appear in
		// every text: one from a single sample would carry that sample's
		// names and wording, and no ordinary file of the licence would
		// ever hold it.
		perText := map[string]int{}
		for ti, text := range lic.texts {
			// Clean exactly as detection does.
			words, _, _ := detect.MatchWords(text)
			r.words = append(r.words, words)
			n := len(words)
			inText := map[string]bool{}
			for size := startNgrams; size < endNgrams; size++ {
				for i := 0; i+size <= n; i++ {
					if ti == 0 && windowDead(dead, i, size) {
						continue
					}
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
			if detect.MatchNgramHasPlaceholder(g.text) || ngramHasURL(g.text) {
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
		// The licence's own title, with its words joined where the
		// SPDX name holds them apart ("Creative Commons
		// Attribution-NonCommercial ..."), is not baked in as another
		// name: a README that names such a licence is as often naming
		// another thing's licence (a logo's, a dependency's), and the
		// spelling a licence file writes is read by the glue in
		// nameStated, which a licence file alone gets.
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
			words, harm, head := detect.MatchWords(text)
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
			if ti == 0 {
				// A text whose template makes most of itself optional
				// is also baked without the optional block, so a file
				// holding only the part before it can be proposed.
				if head, ok := requiredHead(words, marks.String(), optFirst); ok {
					er.Texts = append(er.Texts, head)
				}
			}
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

// bigOptionalShare is the share of a text's words one optional block of
// its template must cover for the text to be baked a second time without
// it. A licence whose template makes most of its text optional is one
// text under two shapes: the whole of it, and the part every file that
// stops before the optional block holds. SPDX bakes such licences as one
// text with the block marked optional inside, and a file holding only
// the part before the block matches almost none of it, so the record
// would never be proposed for the files that hold just that part.
const bigOptionalShare = 0.75

// requiredHead bakes the head of a text that lies before one optional
// block of its template covering at least bigOptionalShare of the text:
// the words and marks up to the block, as a second text of the record,
// with no optional ranges of its own. It returns false when no block is
// that large, or when too little of the text lies before it to be a text
// a file could hold on its own. No licence is named here: the shape
// comes from the template alone.
func requiredHead(words []string, marks string, opt [][2]int) (embeddedText, bool) {
	n := len(words)
	cut := -1
	for _, r := range opt {
		a, b := max(0, r[0]), min(n, r[1])
		if b > a && float64(b-a) >= bigOptionalShare*float64(n) {
			cut = a
			break
		}
	}
	if cut < minHeadWords || cut >= n {
		return embeddedText{}, false
	}
	return embeddedText{Words: words[:cut], Harm: marks[:cut]}, true
}

// minHeadWords is the fewest words a required head may hold to be baked
// as a text of its own: fewer than this and no file holds it alone.
const minHeadWords = 50

// firstVars returns the var ranges of the record's first text, from the
// template of whichever of its ids has one.
func firstVars(lic licenceRecord) [][2]int {
	for _, id := range lic.licenseIds {
		if v, ok := lic.vars[id]; ok {
			return v
		}
	}
	return nil
}

// windowDead reports whether the cleaned words from i, size of them, hold
// one of the words a <<var>> slot of the template gives.
func windowDead(dead []bool, i, size int) bool {
	if dead == nil {
		return false
	}
	for k := i; k < i+size && k < len(dead); k++ {
		if dead[k] {
			return true
		}
	}
	return false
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

	// The extra notices the data carries beside SPDX's headers: the
	// human-readable waiver of CC0, a sentence SPDX's CC0-1.0 text does
	// not hold and that READMEs stating it would otherwise say nothing
	// to. Baked like a standard header, under the id it is data for.
	for j := range licenses {
		lic := &licenses[j]
		for _, id := range lic.licenseIds {
			if id == cc0WaiverID {
				if er := bakeHeader(id, cc0WaiverHeader, cc0WaiverTemplate, false); er != nil {
					lic.headerOut = append(lic.headerOut, *er)
				}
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
			words, _, _ := detect.MatchWords(text)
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
		ws, harm, head := detect.MatchWords(text)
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
		if ranges := detect.MatchOptionalRangesWithVars(text, tmpl); len(ranges) > 0 {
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
		if head := strings.Fields(detect.LcCleanText(t)); len(head) > 0 {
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
	words, harm, _ := detect.MatchWords(strings.Join(kept, "\n"))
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
		if detect.MatchNgramHasPlaceholder(strings.Join(w[n-1:end], " ")) {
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
// alternatives, tried one by one. A pattern SPDX writes over several
// lines spreads its spaces out, so the runs of spaces of the two are put
// to one before they are compared, exact or as a pattern of SPDX's own.
// A pattern with no alternative of its own is no choice between texts:
// ".+" takes anything and lists nothing.
func slotTakesOriginal(original, match string) bool {
	if !strings.Contains(match, "|") {
		return false
	}
	want := oneSpace(original)
	for _, alt := range strings.Split(match, "|") {
		alt = strings.TrimSpace(alt)
		if alt == "" {
			continue
		}
		alt = oneSpace(alt)
		if alt == want {
			return true
		}
		if !hasLetters(alt) {
			continue
		}
		if re := tryRegexp(alt); re != nil && re.MatchString(want) {
			return true
		}
	}
	return false
}

// oneSpace puts every run of spaces and tabs of s to one space.
func oneSpace(s string) string { return spaceRun.ReplaceAllString(s, " ") }

// spaceRun is a run of spaces and tabs.
var spaceRun = regexp.MustCompile(`[ \t]+`)

// hasLetters reports whether s holds a letter: a pattern of nothing but
// wildcards and quantifiers takes any text and lists none of its own.
func hasLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			return true
		}
	}
	return false
}

// tryRegexp compiles a pattern, giving nil when it is not one.
func tryRegexp(pattern string) *regexp.Regexp {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}
	return re
}

// urlTokens are the words that begin a link. A ngram holding one is not a
// term of the licence: every copy of a licence spells its own links
// differently, and a file may write the address with spaces or without
// the "s", so a ngram taken through one is one no file need hold.
var urlTokens = []string{"http", "https", "www", "ftp"}

// ngramHasURL reports whether a cleaned ngram holds part of a link.
func ngramHasURL(ng string) bool {
	for _, w := range strings.Fields(ng) {
		for _, t := range urlTokens {
			if w == t {
				return true
			}
		}
	}
	return false
}
