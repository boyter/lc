// SPDX-License-Identifier: AGPL-3.0-only

package detect

// The licence matcher (plans 2.5 and 2.7): the licence data built by
// assets/database, loaded once, and the search that answers for one file.
//
// It proposes and then confirms. The vector comparison, the unique ngrams
// and word coverage only propose records; a proposal is confirmed only
// when the licence text is really found in the file: its words aligned in
// order on one diagonal of the file's words, giving a span. A whole run of
// words the span does not explain, or of licence words missing from it,
// over the limit rules the licence out, so a rival that does explain the
// text still gets in. Parts the standardLicenseTemplate marks optional do
// not count, a run made only of numbers or years does not count, and a
// missing run left off at the end of a licence under a heading is an
// appendix, not a term. The accepted span is removed and the search
// repeats on what is left, so a file holding several licences reports
// every one that is confirmed on different text. Least missing and least
// unexplained wins; a rival too close to rule out reports nothing. Scores
// run 0 to 100.
//
// Safe for many goroutines once built: everything precomputed is read
// only and per-file state is local.

import (
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Tuning, measured on files no matcher was tuned on (plan 2.5, E3).
const (
	// sumAllow: the most missing plus unexplained a span may have to be
	// accepted, share of the two lengths.
	sumAllow = 0.3
	// rivalMargin: how much better the winner must be than a rival on
	// the same span, share.
	rivalMargin = 0.015
	// rankW: how much the share of what is left a span explains weighs
	// into the candidate ranking, against the span's share. Measured
	// on the v1 cross-check corpus and the held sets (2026-12-13):
	// 0.02 is the least that lets a whole licence outrank a small
	// false fit on its shared words, and the most that adds no new
	// wrong answer on any set.
	rankW = 0.02
	// rivalCover: a rival must explain at least this share of the
	// winner's span to be able to veto it. A small span inside a
	// larger licence is a false fit on the words the two share, not
	// a rival; spans of comparable size still rule each other out.
	rivalCover = 0.9
	// nearCopyFloor: the share of the winner's words that must sit in a
	// rival's text, and the winner's text no longer than the rival's,
	// for the winner to be a near copy of the rival: a shorter licence
	// of nearly the same words, like a prefix or a subset of it.
	nearCopyFloor = 0.9
	// distinctRunWords: the least number of unshared words a run may
	// hold to be one of a text's distinguishing words: a shorter run is
	// a changed word or chance, not a phrase the text has that the
	// rival lacks.
	distinctRunWords = 4
	// distinctGap: the most explained words one distinguishing word may
	// lie from the next for both to belong to the same run. A clause a
	// rival lacks, like a network-use term, is not one unbroken phrase
	// of unshared words: it is its own words among words the two texts
	// share, and the run is the clause, not the leftovers.
	distinctGap = 40
	// tailFloor: the least share of a text's words missing from its
	// span for the text's ending to count as left off the file.
	tailFloor = 0.01
	// minLeft: words under which the repeat on the rest stops.
	minLeft = 50
	// runLimit and missLimit: the longest run of consecutive unexplained
	// words inside the span, and of consecutive licence words missing
	// from it, that a licence may have, words. A run over the limit
	// rules the licence out.
	runLimit  = 14
	missLimit = 14
	// forgiveSum: the most missing plus unexplained a placement may
	// have, shares of the two lengths, for a single run over runLimit
	// or missLimit to be forgiven: the rest of the text has to match at
	// very high coverage. See midRunForgives.
	forgiveSum = 0.2
	// dupSim: a text of one record that shares this much of its 3-word
	// sequences with another record's first text is that licence's
	// sample left inside this record's texts, and is not compared.
	dupSim = 0.92
	// minPresent: the hard floor on the share of a licence's words that
	// must be present in the span for the licence to be a candidate at
	// all. A miss is better than a wrong answer. 0.6 from the sweep of
	// 2026-12-13 (50, 60 and 70% gave identical benchmark results, 80%
	// missed every cut-off case): the lowest value above half, as Ben
	// asked, that adds no wrong or extra answer.
	minPresent = 0.6
	// strongCover: a span at least this share of the licence's own word
	// count, starting near the head, is strong evidence.
	strongCover = 0.75
	// headWords: a span starting within this many words of the head of
	// what is left counts as at the head.
	headWords = 25
	// fill: a span below this share of the file is small beside it.
	fill = 0.5
	// strongMul and weakMul scale the acceptance share for strong and
	// weak evidence. strongMul was 1.5 until the data refresh to SPDX
	// 3.29.0: measured on the v1 cross-check corpus, the dataset and
	// the benchmark sets, 1.5 let a whole file of another licence in
	// (a 37% share, a design licence the OFL text is only shaped
	// like), while no set keeps one answer the bonus gives between
	// 1.0 and 1.5, so the bonus is gone.
	strongMul = 1.0
	weakMul   = 0.6
	// tentativeMul: a round-zero span past the acceptance share may
	// still be taken, but only up to this multiple, and only if another
	// licence is then confirmed on what is left.
	tentativeMul = 2.0
	// bigLeftover: a leftover at least this share of the file that
	// nothing explains.
	bigLeftover = 0.4
	// tailHold: how much of the accepted span another candidate's text
	// may hold back from the removal, share of the accepted span. A
	// rival that covers most of the accepted span is another reading of
	// the same text; one that lies beyond its end holds only its own
	// words back, so a licence the accepted span ran over is still
	// found on what is left. Measured on the v1 cross-check corpus: the
	// licences a file holds side by side leave 1 to 4% of the larger
	// span to the smaller, and a rival reading of one text leaves 66 to
	// 99%, so any cut between them does the same. 0.25 is the middle.
	tailHold = 0.25
	// maxRounds caps the repeat.
	maxRounds = 8
	// covN is how many records the word coverage proposes on top.
	covN = 10
	// shortN is how many records the vector comparison proposes. Larger
	// than ten: a licence embedded in another is a small part of the
	// file and ranks low, and it only proposes, never answers, so a
	// wide net costs a cheap word count per record.
	shortN = 40
	// minSearch is the fewest words worth aligning against.
	minSearch = 8
	// diagMax caps how many file positions one licence trigram may
	// contribute to the diagonal histogram, to keep repeated texts fast.
	diagMax = 64
	// diagCut is the least trigram support a diagonal needs to take part
	// in a placement.
	diagCut = 6
	// maxNgramCands is how many ngram records the ngram pass adds to the
	// shortlist.
	maxNgramCands = 5
	// ngMin: a record with at least this many unique ngrams and none of
	// them in the file is not proposed. The count floor spares records
	// whose few unique ngrams straddle a line boundary real files break.
	ngMin = 8
	// lcsMax caps the size of the two middles that are aligned word by
	// word. Beyond it the placement has drifted too far to measure and
	// the runs are left unknown, so nothing is ruled out on them.
	lcsMax = 400
	// runUnknown says the runs could not be measured.
	runUnknown = -1
)

// forgiveCutOffEnd, when true, forgives a missing run at the very end of
// a licence: every licence word after the last one the file matched may be
// left off without ruling the licence out. Ben, 2026-12-13: "cut off is
// still fine so long as most of it is there": true, with minPresent as the
// floor on how much of the licence must be there. Appendix endings (a
// missing run that begins at a heading after the last matched word) are
// forgiven either way.
const forgiveCutOffEnd = true

// The ngram sizes the builder writes and the lookups use.
const (
	ngMinSize = 3
	ngMaxSize = 6
)

// embeddedText is one text of one licence as assets/database bakes it:
// the cleaned words, one harm mark per word and one heading mark per word
// packed into a string ('.', 'h', 'd' or 'b'), and the ranges of cleaned
// word indexes the standardLicenseTemplate marks optional.
type embeddedText struct {
	Words []string `json:"words"`
	Harm  string   `json:"harm,omitempty"`
	Opt   [][2]int `json:"opt,omitempty"`
}

// embeddedHeader is one short notice of one licence as assets/database
// bakes it: the cleaned words with a harm mark per word and the ranges
// the header's template marks optional. LicenseId is the id the header
// came from, so a header of GPL-2.0-only never answers for
// GPL-2.0-or-later; Phrase marks a notice derived from the licence text
// itself, for a licence SPDX gives no standard header.
type embeddedHeader struct {
	LicenseId string   `json:"licenseId"`
	Words     []string `json:"words"`
	Harm      string   `json:"harm,omitempty"`
	Opt       [][2]int `json:"opt,omitempty"`
	Phrase    bool     `json:"phrase,omitempty"`
}

// embeddedRecord is one record of the licence database: the ids whose
// texts are considered identical, the ngrams unique to this record,
// every sample text of the licence, the short notices, the SPDX names,
// and which of the ids SPDX has deprecated.
type embeddedRecord struct {
	LicenseIds []string         `json:"licenseIds"`
	Ngrams     []string         `json:"ngrams,omitempty"`
	Texts      []embeddedText   `json:"texts"`
	Headers    []embeddedHeader `json:"headers,omitempty"`
	// Names are the SPDX names of the record's ids, for the notices a
	// README states by name.
	Names []string `json:"names,omitempty"`
	// Deprecated are ids of this record that SPDX has replaced, the bare
	// ids of licences that now say only or or-later. Same text, so they
	// stay listed as alternatives but are not the answer while a current
	// id of the record is available.
	Deprecated []string `json:"deprecated,omitempty"`
	// Exception is the SPDX exception id the record's text carries, set
	// only for a deprecated combined record whose exception the build
	// recognised by text. See matcher_exception.go.
	Exception string `json:"exception,omitempty"`
}

// embeddedException is one SPDX exception as assets/database bakes it:
// the cleaned words of its text, and the ids of the deprecated combined
// records whose text carries it, cut at "-with-": SPDX's own saying of
// which licence an exception joins. Empty Bases leaves the exception to
// any licence whose text matched in the same file. See
// matcher_exception.go.
type embeddedException struct {
	LicenseExceptionId string   `json:"licenseExceptionId"`
	Words              []string `json:"words"`
	Bases              []string `json:"bases,omitempty"`
}

// embeddedDatabase is the whole licence_database.json: the licence
// records, and the SPDX exception texts.
type embeddedDatabase struct {
	Records    []embeddedRecord    `json:"records"`
	Exceptions []embeddedException `json:"exceptions,omitempty"`
}

// headerSample is one short notice of one licence, prepared for matching
// like a text: the words with the placeholders out and their marks
// aligned, and the word counts of those words in text.con, which the
// cheap bound scores against.
type headerSample struct {
	licenseId  string
	deprecated bool
	phrase     bool
	text       licenceText
}

// nameEntry is one SPDX name of one record, cleaned into words.
type nameEntry struct {
	rec  int
	toks []string
}

// nameMinWords is the fewest words a name may have to be looked for in
// a README: "curl" is one word lc cannot place among prose.
const nameMinWords = 3

// licenceText is one text of one licence, prepared for matching: the
// words with the placeholders out and their marks aligned, the cleaned
// words before the placeholders went out, the word counts the vector
// comparison scores against, and the count of every word the text holds.
type licenceText struct {
	words []string
	harm  []bool
	head  []bool
	opt   []bool
	plain []string
	con   Concordance
	// count is how many times each word appears in words, held so a
	// file is not counted against every text again and again. Built in
	// newLicenceMatcher, read only after; nil in a text a test made by
	// hand, which wordCount then counts on the spot.
	count map[string]int
	// mag is the magnitude of con, counted once here rather than once
	// per file. Built with con in newLicenceMatcher; 0 for a hand-made
	// text, whose con is nil and whose relation is 0 either way.
	mag float64
}

// wordCount is the count of every word of the text. A text built without
// count, which only a test does, is counted here instead: the result is
// the same map either way.
func (t licenceText) wordCount() map[string]int {
	if t.count != nil {
		return t.count
	}
	return countWords(t.words)
}

// countWords counts how many times each word appears.
func countWords(words []string) map[string]int {
	counts := make(map[string]int, len(words))
	for _, w := range words {
		counts[w]++
	}
	return counts
}

// licenceRecord is one database record. texts is empty for a record
// collapsed into another: identical texts and template under a longer id,
// so the base licence is reported and this one never matches.
type licenceRecord struct {
	ids []string
	// answer is the ids this record is reported as: ids, with the
	// deprecated ones out when a current id of the same record holds the
	// same text. It is ids unchanged when every id is deprecated, because
	// then there is no current name for the text.
	answer []string
	// deprecated are this record's ids SPDX has replaced, kept so a test
	// and the JSON output can still name them.
	deprecated []string
	// variant is the pair of ids of this record that differ only in
	// whether a later version is allowed, empty when the record has no
	// such pair. One licence is one licence, so a record with the pair
	// answers with one of the two, chosen by what the file says.
	variant licenceVariant
	// twins is how this record, answering several ids that are not an
	// only/or-later pair for one identical text, picks the one id to
	// report: the base unless the file carries an alt's distinguishing
	// words. Empty when the record needs no such choice.
	twins licenceTwins
	texts []licenceText
	// headers are the short notices of the licence, the second, shorter
	// kind of sample (plan 2.6): a notice a file may hold without the
	// whole text. Built in newLicenceMatcher, read only after.
	headers []headerSample
	// exception is the SPDX exception id the record's text carries, set
	// only on a deprecated combined record: the record's text is the
	// licence's text with this exception pasted after it. Empty on every
	// other record. See matcher_exception.go.
	exception string
	// names are the SPDX names of the record's ids.
	names  []string
	ngrams []string
}

// licenceMatcher holds the whole database, prepared. Built once by
// NewDetector; read only afterwards.
type licenceMatcher struct {
	recs    []licenceRecord
	owners  map[string][]int
	ngCount []int
	// titleOnly marks, per record, the records whose every unique ngram
	// lies inside a range their sample template marks optional — the
	// title lines, an appendix head, the boilerplate notice a file may
	// leave off — in every text. Those lines are no file's to hold: a
	// file without them gives the record no hit, and the zero-hit drop
	// in shortlist must not take such a record out. Alignment then
	// decides on the words alone. Built once by newLicenceMatcher, read
	// only after.
	titleOnly []bool
	// nameEntries are the cleaned SPDX names of the records, for the
	// notices a README states by name ("Licensed under the Apache
	// License, Version 2.0"). Only names of at least nameMinWords words
	// are kept: a shorter one is a word or two lc cannot place.
	nameEntries []nameEntry
	// idRecs map a licence id to the records that answer with it, for
	// the merge to tell a notice of a licence the texts already
	// confirmed from one beside them.
	idRecs map[string][]int
	// nameTokFreq counts, per word, how many names hold it, for the
	// windows of nameConflict and the endorsement of a merged notice.
	nameTokFreq map[string]int
	// nameWins are the four-word runs of every kept name, each mapped
	// to the records whose name holds it, and ownWins says, per record,
	// the runs its own names hold. They tell a notice that names another
	// licence from the notice of the licence it was taken for: a span
	// holding "gnu lesser general public" is an LGPL notice, never a
	// GPL one (nameConflict).
	nameWins map[string][]int
	ownWins  []map[string]bool
	// twinMu guards twinCache: Detect runs on many goroutines and the
	// cache fills as they go.
	twinMu    sync.Mutex
	twinCache map[twinKey]bool
	// idEntries map a cleaned licence id to its record, for the bare
	// names a README gives ("License: MIT"); idList holds the same ids
	// as cleaned word lists, longest first, so a scan for a bare name
	// reads "Apache-2.0" as one id and not as a shorter one.
	idEntries map[string]int
	idList    []nameEntry
	// idSpellings holds, per record, the spellings of its ids with
	// the version glued on ("AGPL-3.0" as the words "agpl v 3"), for
	// the README pass: files write "GNU AGPLv3", "GPLv3", "LGPLv2.1".
	idSpellings [][][]string
	// excByLic maps the id of a deprecated combined record, a licence
	// and an exception pasted into one, to the SPDX exception id its
	// text carries, built in newLicenceMatcher and read only after.
	// Empty for data the build tagged no record with. See
	// matcher_exception.go.
	excByLic map[string]string
	// exceptions holds the text of every SPDX exception the build
	// baked, with the bases SPDX's data ties it to, looked for in the
	// part of a file a licence's span does not cover. See
	// matcher_exception.go.
	exceptions []exceptionSample
	// net holds the record the named safety-net rules fall back on,
	// prepared by licence_rules.go, which names the licences those
	// rules look for.
	net      netFallback
	hasNgram bool
	// noticeSamples are the header samples the notice pass tries, in
	// the order the pass has always tried them, and noticeWordIndex is
	// the same samples' word counts turned round: per word, the samples
	// that hold it and how many times. Together they are the notice
	// pass's pre-check (guessNotice): the pass adds up what a file's
	// words cover of each sample's counts walking the file's words once
	// over the index, instead of walking every sample's counts once per
	// file, and a sample the file covers nothing of is left unaligned.
	// The two walks total the same integers, so the answers are the
	// answers the sample-first walk always gave. Built once by
	// newLicenceMatcher, read only after.
	noticeSamples   []noticeSample
	noticeWordIndex map[string][]noticeWordRef
}

// noticeSample is one header sample of the notice pass: where it sits
// in recs.
type noticeSample struct {
	rec, hi int32
}

// noticeWordRef is one sample's holding of one word: which sample, and
// the count the sample's concordance carries for the word.
type noticeWordRef struct {
	sample int32
	count  int32
}

// titleOnlyRecord reports whether every unique ngram of one embedded
// record lies inside a range its sample template marks optional — the
// title lines, an appendix head, the boilerplate notice a file may
// leave off — in every text of the record, and whether the record
// defines any ngram at all. Such a record's ngrams come from lines no
// file holds, so a file without them gives no hit; the record must
// then survive on its words and let alignment decide. A record with no
// text, no ngram, or a ngram missing from a text, appearing once
// inside an optional range and once outside, is not marked: only the
// records the drop would otherwise reach, and only where every sample
// agrees, are taken out of its reach.
func titleOnlyRecord(er embeddedRecord) bool {
	var ngs [][]string
	for _, ng := range er.Ngrams {
		f := strings.Fields(ng)
		if hasPlaceholder(f) {
			continue
		}
		ngs = append(ngs, f)
	}
	if len(ngs) == 0 || len(er.Texts) == 0 {
		return false
	}
	for _, et := range er.Texts {
		opt := make([]bool, len(et.Words))
		for _, r := range et.Opt {
			for k := max(0, r[0]); k < min(len(opt), r[1]); k++ {
				opt[k] = true
			}
		}
		// The positions of every word, so a ngram is found by
		// its first word rather than by a scan of every window.
		pos := make(map[string][]int, len(et.Words))
		for i, w := range et.Words {
			pos[w] = append(pos[w], i)
		}
		for _, ng := range ngs {
			titles := 0
			total := 0
			for _, i := range pos[ng[0]] {
				if i+len(ng) > len(et.Words) || !equalSlice(et.Words[i:i+len(ng)], ng) {
					continue
				}
				total++
				inOpt := true
				for k := range ng {
					if !opt[i+k] {
						inOpt = false
						break
					}
				}
				if inOpt {
					titles++
				}
			}
			if total == 0 || titles != total {
				return false
			}
		}
	}
	return true
}

// newLicenceMatcher decodes the embedded licence data and prepares it:
// the placeholder words out of every text with their marks, the records
// whose texts and templates are identical collapsed into the one with the
// shortest id, and the texts that are another licence's sample left out.
//
// The data is read only and never held on: everything prepared is a copy
// the matcher owns, so one build may serve several matchers at once.
func newLicenceMatcher() (*licenceMatcher, error) {
	var db embeddedDatabase
	if err := json.Unmarshal(licenceDatabase, &db); err != nil {
		return nil, err
	}
	embedded := db.Records
	m := &licenceMatcher{
		recs:      make([]licenceRecord, len(embedded)),
		owners:    make(map[string][]int),
		idEntries: make(map[string]int),
		excByLic:  make(map[string]string),
	}
	m.ngCount = make([]int, len(embedded))
	m.titleOnly = make([]bool, len(embedded))
	for i, er := range embedded {
		rec := licenceRecord{ids: er.LicenseIds, ngrams: er.Ngrams}
		rec.deprecated = er.Deprecated
		rec.exception = er.Exception
		rec.answer = answerIDs(er.LicenseIds, er.Deprecated)
		rec.variant = variantOf(rec.answer)
		if !rec.variant.onlySet() {
			rec.twins = twinOf(rec.answer)
		}
		for _, et := range er.Texts {
			harm := make([]bool, len(et.Words))
			head := make([]bool, len(et.Words))
			for k, c := range et.Harm {
				harm[k] = c == 'h' || c == 'b'
				head[k] = c == 'd' || c == 'b'
			}
			opt := make([]bool, len(et.Words))
			for _, r := range et.Opt {
				for k := max(0, r[0]); k < min(len(opt), r[1]); k++ {
					opt[k] = true
				}
			}
			words, h, hd, o, _ := filterPlaceholders(et.Words, harm, head, opt, nil)
			con := BuildConcordance(words)
			rec.texts = append(rec.texts, licenceText{
				words: words, harm: h, head: hd, opt: o,
				plain: et.Words,
				con:   con,
				count: countWords(words),
				mag:   con.magnitude(),
			})
		}
		for _, ng := range rec.ngrams {
			if hasPlaceholder(strings.Fields(ng)) {
				continue
			}
			m.owners[ng] = append(m.owners[ng], i)
			m.ngCount[i]++
		}
		m.titleOnly[i] = titleOnlyRecord(er)
		// The short notices, prepared like texts. The current ids come
		// first, so when a header of a deprecated id and a header of a
		// current id are the same words the current one is the answer.
		dep := make(map[string]bool, len(er.Deprecated))
		for _, id := range er.Deprecated {
			dep[id] = true
		}
		var cur, old []headerSample
		for _, eh := range er.Headers {
			harm := make([]bool, len(eh.Words))
			head := make([]bool, len(eh.Words))
			for k, c := range eh.Harm {
				harm[k] = c == 'h' || c == 'b'
				head[k] = c == 'd' || c == 'b'
			}
			opt := make([]bool, len(eh.Words))
			for _, r := range eh.Opt {
				for k := max(0, r[0]); k < min(len(opt), r[1]); k++ {
					opt[k] = true
				}
			}
			words, h, hd, o, _ := filterPlaceholders(eh.Words, harm, head, opt, nil)
			if len(words) < minSearch {
				continue
			}
			sample := headerSample{
				licenseId:  eh.LicenseId,
				deprecated: dep[eh.LicenseId],
				phrase:     eh.Phrase,
				text: licenceText{
					words: words, harm: h, head: hd, opt: o,
					plain: eh.Words,
					con:   BuildConcordance(words),
				},
			}
			if sample.deprecated {
				old = append(old, sample)
			} else {
				cur = append(cur, sample)
			}
		}
		sort.Slice(cur, func(a, b int) bool { return cur[a].licenseId < cur[b].licenseId })
		sort.Slice(old, func(a, b int) bool { return old[a].licenseId < old[b].licenseId })
		rec.headers = append(cur, old...)
		rec.names = er.Names
		m.recs[i] = rec
	}

	// Records whose texts AND templates are identical are one licence
	// under two ids: collapse them into the one with the shortest id, the
	// base licence, and drop the others.
	dead := make([]bool, len(m.recs))
	groups := map[string][]int{}
	for i := range m.recs {
		groups[m.signature(i)] = append(groups[m.signature(i)], i)
	}
	for _, g := range groups {
		if len(g) < 2 {
			continue
		}
		sort.Slice(g, func(a, b int) bool { return idLess(m.recs[g[a]].ids, m.recs[g[b]].ids) })
		for _, drop := range g[1:] {
			dead[drop] = true
			m.recs[drop].texts = nil
		}
	}

	// The names and ids of the live records, cleaned, for the README
	// passes: a collapsed record never answers, so it is not named.
	// The id list is walked longest first, so a bare name reads the
	// fullest id: "Apache-2.0", not a shorter id inside it.
	for i := range m.recs {
		if dead[i] {
			continue
		}
		for _, id := range m.recs[i].ids {
			m.idEntries[LcCleanText(id)] = i
			if toks := strings.Fields(LcCleanText(id)); len(toks) > 0 {
				m.idList = append(m.idList, nameEntry{rec: i, toks: toks})
			}
			// The id's spelling with its version glued on, for the
			// files that write "GPLv3" for GPL-3.0.
			for _, f := range idVersionForms(id) {
				m.idList = append(m.idList, nameEntry{rec: i, toks: f})
			}
		}
		for _, name := range m.recs[i].names {
			toks := strings.Fields(LcCleanText(name))
			if len(toks) < nameMinWords {
				continue
			}
			m.nameEntries = append(m.nameEntries, nameEntry{rec: i, toks: toks})
		}
	}
	sort.Slice(m.idList, func(a, b int) bool { return len(m.idList[a].toks) > len(m.idList[b].toks) })

	// The glued version spellings of each live record's ids, deduped:
	// the ids of one licence agree but for only and or-later, and the
	// spellings of them are the same.
	m.idSpellings = make([][][]string, len(m.recs))
	for i := range m.recs {
		if dead[i] {
			continue
		}
		seen := map[string]bool{}
		for _, id := range m.recs[i].ids {
			for _, f := range idVersionForms(id) {
				k := strings.Join(f, " ")
				if seen[k] {
					continue
				}
				seen[k] = true
				m.idSpellings[i] = append(m.idSpellings[i], f)
			}
		}
	}

	// The name runs that tell one licence's name from another's, for
	// nameConflict: first how often each word sits in a name, then the
	// runs that carry a word few names carry.
	m.nameTokFreq = map[string]int{}
	for _, ne := range m.nameEntries {
		seen := map[string]bool{}
		for _, w := range ne.toks {
			if !seen[w] {
				seen[w] = true
				m.nameTokFreq[w]++
			}
		}
	}
	m.nameWins = map[string][]int{}
	m.ownWins = make([]map[string]bool, len(m.recs))
	for _, ne := range m.nameEntries {
		if m.ownWins[ne.rec] == nil {
			m.ownWins[ne.rec] = map[string]bool{}
		}
		for k := 0; k+nameWinLen <= len(ne.toks); k++ {
			if !winDistinct(ne.toks[k:k+nameWinLen], m.nameTokFreq) {
				continue
			}
			w := strings.Join(ne.toks[k:k+nameWinLen], " ")
			if m.ownWins[ne.rec][w] {
				continue
			}
			m.ownWins[ne.rec][w] = true
			m.nameWins[w] = append(m.nameWins[w], ne.rec)
		}
	}
	m.twinCache = map[twinKey]bool{}

	// The exception of every deprecated combined record, by each of its
	// ids, for foldCombinedWith.
	for i := range m.recs {
		if m.recs[i].exception == "" {
			continue
		}
		for _, id := range m.recs[i].ids {
			m.excByLic[id] = m.recs[i].exception
		}
	}

	// Every baked SPDX exception text, for foldTextExceptions: the words
	// with their counts for the cheap bound, and the lowercased bases
	// SPDX's data names, so the comparison needs no case folding later.
	m.exceptions = make([]exceptionSample, 0, len(db.Exceptions))
	for _, ee := range db.Exceptions {
		if len(ee.Words) == 0 {
			continue
		}
		es := exceptionSample{
			id:    ee.LicenseExceptionId,
			words: ee.Words,
			count: countWords(ee.Words),
		}
		for _, b := range ee.Bases {
			es.bases = append(es.bases, strings.ToLower(b))
		}
		m.exceptions = append(m.exceptions, es)
	}

	// The records that answer with each id. Collapsed records, texts
	// nil, never answer and are left out.
	m.idRecs = map[string][]int{}
	for i := range m.recs {
		if len(m.recs[i].texts) == 0 {
			continue
		}
		for _, id := range m.recs[i].answer {
			m.idRecs[id] = append(m.idRecs[id], i)
		}
	}

	// A text that is nearly the first text of a record of its own is
	// that licence's sample left inside another record's texts: it is
	// left out of the comparison. The shipped data carries one licence's
	// sample text inside another record's texts and the two cannot be
	// told apart word for word.
	for i := range m.recs {
		if dead[i] {
			continue
		}
		kept := m.recs[i].texts[:0:0]
		for j, t := range m.recs[i].texts {
			if j > 0 && m.isOtherLicenceText(i, t.plain, dead) {
				continue
			}
			kept = append(kept, t)
		}
		m.recs[i].texts = kept
	}

	// The notice pass's pre-check: the header samples' word counts
	// turned round, so a file is scored against every sample by walking
	// its own words once (matcher_notice.go).
	m.buildNoticeIndex()

	// The named safety-net rules prepare the records they fall back
	// on; what they look for is named in licence_rules.go, not here.
	m.initNetFallback()
	for i := range m.recs {
		if len(m.recs[i].ngrams) > 0 {
			m.hasNgram = true
		}
	}
	return m, nil
}

// answerIDs is the ids a record is reported as: the deprecated ones out
// when a current id of the same record holds the same text, which a merged
// record does by the time the data is built. A record whose every id is
// deprecated reports its ids as they are: no current name exists for the
// text, and a wrong or missing answer is worse than an old name. Which ids
// are deprecated comes from the data, the SPDX flag baked in by
// assets/database, so no licence is named here.
func answerIDs(ids, deprecated []string) []string {
	if len(deprecated) == 0 {
		return ids
	}
	dep := make(map[string]bool, len(deprecated))
	for _, id := range deprecated {
		dep[id] = true
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !dep[id] {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return ids
	}
	return out
}

// The two suffixes SPDX puts on the ids of a licence whose text is the
// same for every version of the numbering: one says only that version,
// the other that version or any later one. Which licences carry them is
// the data's business; no licence is named here.
const (
	onlyIDSuffix    = "-only"
	orLaterIDSuffix = "-or-later"
)

// licenceVariant is the pair of ids of one record that differ only in
// whether a version later than the one matched is allowed. A licence
// text says neither, so the record holds both ids for one text and lc
// cannot take the choice from the record alone.
type licenceVariant struct {
	// only and later are the two ids, on one base id, or both empty when
	// the record holds no such pair.
	only, later string
}

// variantOf returns the -only and -or-later ids of a record's answer when
// it holds both on one base id: the ids the data carries, nothing else.
// A record holding only one of the two, or ids on different base ids, has
// no variant and reports its answer as it is.
func variantOf(answer []string) licenceVariant {
	// The ids of every base: which -only and -or-later id, if any, sits
	// on each. A record may hold several bases when SPDX gives one text
	// under more than one name ("x-a-only" and "x-b-only" and "x-only"
	// are all one text in the release), so the pair is not simply the
	// first of each suffix in the list.
	type pair struct{ only, later string }
	pairs := map[string]*pair{}
	var bases []string
	for _, id := range answer {
		base, suffix := "", ""
		switch {
		case strings.HasSuffix(id, onlyIDSuffix):
			base, suffix = strings.TrimSuffix(id, onlyIDSuffix), "only"
		case strings.HasSuffix(id, orLaterIDSuffix):
			base, suffix = strings.TrimSuffix(id, orLaterIDSuffix), "later"
		default:
			continue
		}
		if _, ok := pairs[base]; !ok {
			bases = append(bases, base)
		}
		p := pairs[base]
		if p == nil {
			p = &pair{}
			pairs[base] = p
		}
		if suffix == "only" {
			p.only = id
		} else {
			p.later = id
		}
	}
	// The base the record answers as: the shortest, as twinOf takes it.
	// The pair on it is the two forms of the licence the record is.
	sort.Slice(bases, func(i, j int) bool {
		if len(bases[i]) != len(bases[j]) {
			return len(bases[i]) < len(bases[j])
		}
		return bases[i] < bases[j]
	})
	for _, base := range bases {
		p := pairs[base]
		if p.only != "" && p.later != "" {
			return licenceVariant{only: p.only, later: p.later}
		}
	}
	return licenceVariant{}
}

// idOf returns the id to answer with for a variant record and a file: the
// later one when the file itself grants a later version, and the -only
// one otherwise. A licence text cannot say which of the two it is, and
// the -only id claims fewer rights, so it is the answer until the file
// says otherwise.
func (v licenceVariant) idOf(grantsLater bool) string {
	if !v.onlySet() {
		return ""
	}
	if grantsLater {
		return v.later
	}
	return v.only
}

// onlySet reports whether this is a pair of ids at all.
func (v licenceVariant) onlySet() bool { return v.only != "" && v.later != "" }

// headerID returns the id to answer with for a header of one id of a
// variant record. The record holds one text under the pair's names and
// the header's: SPDX gives the same licence text under several ids whose
// short notices differ only inside slots a file may fill with either
// spelling, so the header cannot say which of the record's ids a file
// means beyond saying only or or-later, and the pair's id of that
// character is the answer. A header whose id is not of the pair — a
// record with no pair, or an id without the character — answers as it
// is. No licence is named here: which ids a pair holds comes from the
// data.
func (v licenceVariant) headerID(id string) string {
	if !v.onlySet() {
		return id
	}
	switch id {
	case v.only, v.later:
		return id
	}
	if strings.HasSuffix(id, orLaterIDSuffix) {
		return v.later
	}
	if strings.HasSuffix(id, onlyIDSuffix) {
		return v.only
	}
	return id
}

// licenceTwins is the choice a record answers several ids for when its
// texts and templates are one text under more than one name and the names
// are not the -only and -or-later pair: the base id, the shortest, is the
// answer, unless the file itself carries the words that tell another of
// the record's ids from the base. Which ids there are comes from the
// data; no licence is named here.
type licenceTwins struct {
	// base is the id reported when no alt's words are in the file.
	base string
	// alts are the record's other ids, each with its distinguishing
	// words: the words of the id that the base id does not carry.
	alts []licenceTwin
}

// licenceTwin is one alternative id of a record and the words that
// distinguish it from the base.
type licenceTwin struct {
	id    string
	words []string
}

// twinOf returns the choice for a record's answer when it holds several
// ids and the answer is not an only/or-later pair. The words of an id are
// its own cleaned words without the base's, so "x-no-y" over "x" carries
// "no" and "y". A record with nothing to choose between answers with no
// twins and reports its answer as it is.
func twinOf(answer []string) licenceTwins {
	if len(answer) < 2 {
		return licenceTwins{}
	}
	base := shortestID(answer)
	out := licenceTwins{base: base}
	baseWords := idWords(base)
	for _, id := range answer {
		if id == base {
			continue
		}
		var words []string
		for _, w := range idWords(id) {
			if !slices.Contains(baseWords, w) {
				words = append(words, w)
			}
		}
		if len(words) > 0 {
			out.alts = append(out.alts, licenceTwin{id: id, words: words})
		}
	}
	return out
}

// idWords returns the cleaned words of a licence id, lowercased, the way
// file words are cleaned.
func idWords(id string) []string { return strings.Fields(LcCleanText(id)) }

// chooseTwin gives every accepted licence of a record that answers several
// ids for one identical text the one id it is reported as: the base, the
// shortest, unless the file carries another id's distinguishing words as
// one run of its own, in order and at a place no licence was aligned onto.
// covered holds every span a licence was aligned onto, so a twin's words
// that are the licence's own text never count: every file holding the
// whole text would carry them, and the scattered use of one of the words
// in the file's prose is not the id's phrase either.
// buildNoticeIndex turns the header samples' word counts round: per
// word, the samples that hold it and their counts, and the flat list of
// the samples the notice pass tries, in the order guessNotice has always
// tried them (a record with no text of its own is skipped, and so is a
// deprecated header while its record holds a current one). Built once
// when the matcher is built; the counts come from the same concordances
// guessNotice scores against, so the two walks total the same integers.
func (m *licenceMatcher) buildNoticeIndex() {
	m.noticeWordIndex = map[string][]noticeWordRef{}
	for i := range m.recs {
		if len(m.recs[i].texts) == 0 {
			// Collapsed into another record: it never answers.
			continue
		}
		hasCurrent := false
		for _, h := range m.recs[i].headers {
			if !h.deprecated {
				hasCurrent = true
				break
			}
		}
		for hi := range m.recs[i].headers {
			h := &m.recs[i].headers[hi]
			if h.deprecated && hasCurrent {
				continue
			}
			si := int32(len(m.noticeSamples))
			m.noticeSamples = append(m.noticeSamples, noticeSample{rec: int32(i), hi: int32(hi)})
			for w, c := range h.text.con {
				m.noticeWordIndex[w] = append(m.noticeWordIndex[w],
					noticeWordRef{sample: si, count: int32(c)})
			}
		}
	}
}

func (m *licenceMatcher) chooseTwin(accs []match, words []string, covered []bool) {
	for i := range accs {
		if accs[i].hi >= 0 {
			continue
		}
		tw := m.recs[accs[i].rec].twins
		if tw.base == "" {
			continue
		}
		id := tw.base
		for _, alt := range tw.alts {
			if runUncovered(words, covered, alt.words) {
				id = alt.id
				break
			}
		}
		accs[i].ids = []string{id}
	}
}

// runUncovered reports whether want appears in the file one word after
// another, at positions the covered mask does not mark.
func runUncovered(words []string, covered []bool, want []string) bool {
	if len(want) == 0 || len(want) > len(words) {
		return false
	}
	for i := 0; i+len(want) <= len(words); i++ {
		hit := true
		for j, w := range want {
			if words[i+j] != w || (i+j < len(covered) && covered[i+j]) {
				hit = false
				break
			}
		}
		if hit {
			return true
		}
	}
	return false
}

// signature is what a record says it is: the cleaned words of all of its
// texts and the optional ranges of all of its templates. Two records with
// the same signature are one licence under two ids.
func (m *licenceMatcher) signature(rec int) string {
	var b strings.Builder
	for _, t := range m.recs[rec].texts {
		b.WriteString(strings.Join(t.plain, " "))
		b.WriteString("|opt:")
		for _, r := range optRanges(t.opt) {
			b.WriteString(strconv.Itoa(r[0]))
			b.WriteByte(',')
			b.WriteString(strconv.Itoa(r[1]))
			b.WriteByte(';')
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// idLess reports whether ids a lead with a shorter id than ids b: the
// shortest id of the list first by length, then alphabetically, the base
// licence ahead of its variants.
func idLess(a, b []string) bool {
	ia, ib := shortestID(a), shortestID(b)
	if len(ia) != len(ib) {
		return len(ia) < len(ib)
	}
	return ia < ib
}

// shortestID returns the shortest id of a list, ties by alphabet.
func shortestID(ids []string) string {
	best := ""
	for _, id := range ids {
		if best == "" || len(id) < len(best) || (len(id) == len(best) && id < best) {
			best = id
		}
	}
	return best
}

// isOtherLicenceText reports whether the cleaned words of a text are
// nearly the first text of a record of its own. A sample of one licence
// left inside another's texts is that licence's, not this one's. This is
// deliberately looser than the twin rule: the shipped database carries one
// licence's sample text inside another record's texts and the two cannot
// be told apart word for word.
func (m *licenceMatcher) isOtherLicenceText(rec int, plain []string, dead []bool) bool {
	tri := trigrams(plain)
	if len(tri) == 0 {
		return false
	}
	for i := range m.recs {
		if i == rec || dead[i] || len(m.recs[i].texts) == 0 {
			continue
		}
		if trigramShare(tri, trigrams(m.recs[i].texts[0].plain)) >= dupSim {
			return true
		}
	}
	return false
}

// trigramShare is the share of the 3-word sequences two texts have in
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

// trigrams counts the 3-word sequences of words.
func trigrams(words []string) map[string]int {
	out := map[string]int{}
	for i := 0; i+2 < len(words); i++ {
		out[words[i]+" "+words[i+1]+" "+words[i+2]]++
	}
	return out
}

// ngramHits looks up every word window of the ngram sizes in the shared
// map and returns, per record, how many distinct unique ngrams the file
// holds. Windows that overlap a window already counted for the same
// record do not count again: one signal, not eight.
func (m *licenceMatcher) ngramHits(words []string) []int {
	counts := make([]int, len(m.recs))
	if len(m.owners) == 0 || len(words) < ngMinSize {
		return counts
	}
	seen := make(map[string]struct{}, 256)
	// used holds, per record, the word positions a counted ngram covers.
	used := make(map[int]map[int]bool)
	buf := make([]string, 0, ngMaxSize)
	for size := ngMinSize; size <= ngMaxSize; size++ {
		if len(words) < size {
			break
		}
		for i := 0; i+size <= len(words); i++ {
			buf = append(buf[:0], words[i:i+size]...)
			key := strings.Join(buf, " ")
			recs, ok := m.owners[key]
			if !ok {
				continue
			}
			if _, done := seen[key]; done {
				continue
			}
			seen[key] = struct{}{}
			for _, r := range recs {
				positions := used[r]
				overlap := false
				for p := i; p < i+size; p++ {
					if positions[p] {
						overlap = true
						break
					}
				}
				if overlap {
					continue
				}
				if positions == nil {
					positions = map[int]bool{}
					used[r] = positions
				}
				for p := i; p < i+size; p++ {
					positions[p] = true
				}
				counts[r]++
			}
		}
	}
	return counts
}

// match is one confirmed placement of one record on one span.
type match struct {
	rec int
	// ti is which text of the record it aligned to, or -1 when it is a
	// header sample; then hi says which (plan 2.6).
	ti, hi     int
	start, end int
	origStart  int // start in the words of the whole file, before spans were removed
	origEnd    int // last word of the span in the words of the whole file

	// ids are the ids to report, set for a record holding the -only and
	// -or-later pair of one licence: one licence is one id, and which of
	// the two depends on what the file says. Empty reports the record's
	// answer.
	ids []string

	licLen      int
	missing     float64
	unexplained float64
	share       float64 // missing + unexplained
	tentative   bool    // taken past the share, waiting for support
}

// fileWords cleans a file the same way the licence data was cleaned and
// marks, per word left, whether a harmless difference may explain it.
// Placeholders are taken out in the one pass, so the marks stay aligned.
func (m *licenceMatcher) fileWords(content []byte) ([]string, []bool) {
	fw, fh, _ := m.fileWordsOffsets(content)
	return fw, fh
}

// fileWordsOffsets is fileWords with the byte offset of every surviving
// word's line beside it, for mapping a span of words back to lines.
func (m *licenceMatcher) fileWordsOffsets(content []byte) ([]string, []bool, []int) {
	words, harm, _, offs := matchWordsOffsets(string(content))
	fw, fh, _, _, foffs := filterPlaceholders(words, harm, nil, nil, offs)
	return fw, fh, foffs
}

// noticePolicy is how the short notices of plan 2.6 are reported: the
// most a match made from a header sample scores, and the MatchType it
// carries. A licence file reports its notices at most 90; a README, at
// most 60, because a notice there is a claim, not a text.
type noticePolicy struct {
	cap    float64
	method string
}

// guess is the matcher's answer for one file: every licence confirmed on
// its own text, in the order found, with no operator between them.
func (m *licenceMatcher) guess(content []byte) []License {
	return m.guessWithPolicy(content, noticePolicy{cap: 90, method: MatchTypeNotice})
}

// guessWithPolicy is guess with the reporting policy of the short
// notices given instead of the licence-file one. The texts run first: a
// file that confirms a licence text answers with it. The notices run
// beside the texts when the texts left a big part of the file
// unexplained: such a file bundles the licence it declares, stated as a
// notice without its text, with the texts and prose of the code it
// covers, as a NOTICE file does, so the notice stands beside the text
// and both are reported, as in plan 2.7. A file the texts explain is
// not a bundle: its notices are guesses at the text and stay refused,
// as the leftovers rule has them. A notice of a licence the texts
// already confirmed is not added again.
func (m *licenceMatcher) guessWithPolicy(content []byte, pol noticePolicy) []License {
	texts, restWords := m.guessTextsRest(content)
	words, _, offs := m.fileWordsOffsets(content)
	// A file the texts explain answers with the texts alone: a notice
	// aligned into a licence text is a guess at the text, not a second
	// licence. Only a bundle, a file the texts left a big part
	// unexplained, takes a notice beside the texts, as plan 2.7 reports
	// every licence a file holds.
	bundle := len(texts) > 0 && restWords >= minLeft &&
		float64(restWords) >= bigLeftover*float64(len(words))
	res, head, nStart, nEnd := m.guessNotice(words, pol, bundle)
	// The notice sits on a span of the file's words: map it to the
	// lines of the file before anything else reads it.
	setLines(res, string(content), offs, 0)
	if !bundle {
		if len(texts) > 0 {
			return texts
		}
		if len(res) == 0 {
			return nil
		}
		res = dropMITOrJSON(content, res)
		res = dropMIT0WithConditions(content, res)
		return m.drop0BSDButKeepISC(content, res)
	}
	if len(texts) == 0 {
		if len(res) == 0 {
			return nil
		}
		res = dropMITOrJSON(content, res)
		res = dropMIT0WithConditions(content, res)
		return m.drop0BSDButKeepISC(content, res)
	}
	// A notice of a licence the texts already confirmed is that licence
	// again, not a second one: the texts answer for it. So is a notice
	// lying on the words a confirmed text was aligned onto: it is that
	// text's own notice, a sibling of the licence the file holds, and
	// the texts answer for it too.
	if len(res) == 0 {
		return texts
	}
	textRecs := m.recsOfIDs(licenceIDs(texts))
	if !m.overlapsRecs(res[0].LicenseIds, textRecs) &&
		!m.onTextSpans(textRecs, words, nStart, nEnd) {
		res = res[:1]
	} else {
		res = nil
	}
	if len(res) == 0 {
		return texts
	}
	// The notice at the head of a file is the licence the file declares;
	// the texts are what it covers, so the declared one leads. A notice
	// found later in the file follows the texts.
	var merged []License
	if head {
		merged = append(res, texts...)
	} else {
		merged = append(texts, res...)
	}
	merged = dropMITOrJSON(content, merged)
	merged = dropMIT0WithConditions(content, merged)
	return m.drop0BSDButKeepISC(content, merged)
}

// onTextSpans reports whether the span [start,end) of the file's words
// lies on words a text of one of the records was confirmed on: half of
// the smaller span inside the other, the rival rule's own measure.
func (m *licenceMatcher) onTextSpans(recs map[int]bool, words []string, start, end int) bool {
	if len(recs) == 0 || end <= start {
		return false
	}
	idx := trigramIndex(words)
	for r := range recs {
		for ti := range m.recs[r].texts {
			lw := m.recs[r].texts[ti].words
			s, e, ov, ok := align(idx, words, lw)
			if !ok || !presentEnough(ov, len(lw)) {
				continue
			}
			lo, hi := max(s, start), min(e, end)
			if hi <= lo {
				continue
			}
			smaller := min(e-s, end-start)
			if float64(hi-lo) >= 0.5*float64(smaller) {
				return true
			}
		}
	}
	return false
}

// oneRecord reports whether every id of the set is answered by one and
// the same record of the database: the one licence text under more than
// one name. Ids no record answers, or ids of different records, are not
// one name.
func (m *licenceMatcher) oneRecord(ids map[string]bool) bool {
	var first string
	for id := range ids {
		if first == "" {
			first = id
			continue
		}
		a, b := m.idRecs[first], m.idRecs[id]
		if len(a) == 0 || len(b) == 0 {
			return false
		}
		found := false
		for _, r := range a {
			if slices.Contains(b, r) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// recsOfIDs returns the records whose answer holds any of the ids.
func (m *licenceMatcher) recsOfIDs(ids map[string]bool) map[int]bool {
	out := map[int]bool{}
	if len(ids) == 0 {
		return out
	}
	for id := range ids {
		for _, r := range m.idRecs[id] {
			out[r] = true
		}
	}
	return out
}

// overlapsRecs reports whether any record answering with one of the ids
// is in recs.
func (m *licenceMatcher) overlapsRecs(ids []string, recs map[int]bool) bool {
	if len(recs) == 0 {
		return false
	}
	for _, id := range ids {
		for _, r := range m.idRecs[id] {
			if recs[r] {
				return true
			}
		}
	}
	return false
}

// licenceIDs collects the ids of a set of answers, for the leftovers
// rule to tell the licences a file already confirmed from others.
func licenceIDs(res []License) map[string]bool {
	if len(res) == 0 {
		return nil
	}
	out := map[string]bool{}
	for _, l := range res {
		for _, id := range l.LicenseIds {
			out[id] = true
		}
	}
	return out
}

// guessTexts is the matcher's answer from the licence texts alone: what
// guess always was, before the short notices of plan 2.6.
func (m *licenceMatcher) guessTexts(content []byte) []License {
	res, _ := m.guessTextsRest(content)
	return res
}

// guessTextsRest is guessTexts with the number of words no confirmed
// span explains, so a caller can tell a file the texts explain from one
// that bundles a licence with much else.
func (m *licenceMatcher) guessTextsRest(content []byte) ([]License, int) {
	words, meta, offs := m.fileWordsOffsets(content)
	if len(words) < minSearch {
		return nil, 0
	}
	hits := m.ngramHits(words)
	short := m.shortlist(words, hits)

	// Confirm spans, remove them, repeat on what is left.
	var accs []match
	reported := map[int]bool{}
	rest := words
	restMeta := meta
	// restIdx holds, beside every word of the rest, its position in
	// the words of the whole file, so a span found in the rest can be
	// reported at its place in the file.
	restIdx := make([]int, len(words))
	for i := range restIdx {
		restIdx[i] = i
	}
	// covered marks, over the words of the whole file, every word a
	// licence was aligned onto, whether or not that placement was
	// reported: a file may hold the same licence twice, and the second
	// copy is licence text like the first.
	covered := make([]bool, len(words))
	for round := 0; round < maxRounds && len(rest) >= minSearch; round++ {
		fidx := trigramIndex(rest)
		restCount := make(map[string]int, len(rest))
		for _, w := range rest {
			restCount[w]++
		}
		best := map[int]match{}
		for _, i := range short {
			for ti, lw := range m.recs[i].texts {
				if len(lw.words) == 0 {
					continue
				}
				// Cheap upper bound first: the words of the licence
				// that are not in what is left at all can never be
				// found, so a text already missing too much cannot be
				// accepted and is not aligned.
				licCount := lw.wordCount()
				matched := 0
				for w, c := range licCount {
					if r := restCount[w]; r > 0 {
						if r < c {
							matched += r
						} else {
							matched += c
						}
					}
				}
				if 1-float64(matched)/float64(len(lw.words)) > sumAllow*tentativeMul {
					continue
				}
				start, end, ov, ok := align(fidx, rest, lw.words)
				if !ok {
					continue
				}
				// The hard floor: a licence whose words are barely
				// present in the span is not a candidate.
				if !presentEnough(ov, len(lw.words)) {
					continue
				}
				var sm []bool
				if restMeta != nil {
					sm = restMeta[start:end]
				}
				missing := 1 - float64(ov)/float64(len(lw.words))
				unexplained := 1 - float64(ov)/float64(end-start)
				// A single mid-text run over the limit is forgiven when
				// the rest matches at very high coverage and no near
				// copy of the licence tells the two apart there.
				if m.veto(i, ti, lw.words, rest[start:end], sm) &&
					!m.midRunForgives(i, ti, lw.words, rest[start:end], sm, missing, unexplained) {
					continue
				}
				if forgiveCutOffEnd {
					// The end-of-licence forgiveness the veto gives, in
					// the score too: a copy cut off at the end leaves its
					// tail words out, and a share that counts them rules
					// the truncated licence out in favour of a shorter one
					// that fits what is left.
					missing -= float64(tailMissing(lw.words, rest[start:end])) / float64(len(lw.words))
					if missing < 0 {
						missing = 0
					}
				}
				c := match{rec: i, ti: ti, hi: -1, start: start, end: end, licLen: len(lw.words),
					missing: missing, unexplained: unexplained, share: missing + unexplained}
				if prev, ok := best[i]; !ok || c.share < prev.share {
					best[i] = c
				}
			}
		}
		if len(best) == 0 {
			break
		}
		list := make([]match, 0, len(best))
		for _, c := range best {
			list = append(list, c)
		}
		// Ranked by share with the span's size weighed in: a span that
		// explains most of what is left is not outranked by a small
		// span that happens to fit it a shade tighter, so a whole
		// licence in a file is not beaten by a false MIT-shaped fit
		// on the warranty words it shares with every licence.
		key := func(c match) float64 {
			return c.share - rankW*float64(c.end-c.start)/float64(len(rest))
		}
		sort.Slice(list, func(a, b int) bool {
			ka, kb := key(list[a]), key(list[b])
			if ka != kb {
				return ka < kb
			}
			if list[a].share != list[b].share {
				return list[a].share < list[b].share
			}
			if list[a].missing != list[b].missing {
				return list[a].missing < list[b].missing
			}
			return list[a].rec < list[b].rec
		})
		top := list[0]

		// Rivals on the same span: nothing is reported unless the
		// winner is clearly the best of them. Two spans are rivals when
		// half of the smaller one lies inside the other, so licences
		// side by side in one file are not rivals and twins over the
		// same words are. A rival that explains far less of the file
		// than the winner cannot veto it: it is a false fit inside the
		// winner's text, not a second reading of it.
		ambiguous := false
		for _, c := range list[1:] {
			// A record the title-only keep held in — every one of
			// its unique ngrams on lines no file holds, so a winner
			// that holds its own lines gives it no hit — is no
			// second reading of the file when the winner does hold
			// its own lines: nothing in the file is the rival's.
			// Such a rival may still win as the top, as a file of
			// Apache-2.0 under a new title needs, but it does not
			// veto. A top with no hit of its own keeps every veto:
			// then the file holds no line that is its own either,
			// and the rivals' readings still stand against it.
			if hits[top.rec] > 0 && m.titleOnly[c.rec] && hits[c.rec] == 0 {
				continue
			}
			// And the mirror: a title-only top with no hit of its
			// own gives way to a rival whose unique lines the file
			// does hold, when the two would otherwise be told
			// apart not at all — the file is the rival's reading,
			// cut or not, and the hits say so. Where the file does
			// tell them apart, as Apache-2.0 under a new title is
			// told from SHL-0.5, the rule stands off.
			if m.titleOnly[top.rec] && hits[top.rec] == 0 && hits[c.rec] > 0 &&
				m.cannotTellApart(top, c, rest, words) {
				top = c
				continue
			}
			// The mirror of cannotTellApart, asked of the texts and
			// not of the spans: a winner whose text is a near copy
			// of a rival's may only answer when the file holds the
			// winner's distinguishing words. When it does not, the
			// rival answers if the file holds one of the rival's
			// own, and nothing answers if it holds none. The spans
			// are not read: a file holding the shared text twice
			// gives the two readings spans that do not meet, and
			// the two texts are still the two readings of it.
			if v := m.nearCopyRival(top, c, rest, words); v != nearCopySilent {
				if v == nearCopyDrop {
					ambiguous = true
					break
				}
				top = c
				continue
			}
			lo, hi := max(c.start, top.start), min(c.end, top.end)
			if hi > lo {
				smaller := min(c.end-c.start, top.end-top.start)
				if float64(hi-lo) < 0.5*float64(smaller) ||
					float64(c.end-c.start) < rivalCover*float64(top.end-top.start) {
					continue
				}
				if m.twinAt(top.rec, top.ti, top.hi, c.rec, c.ti, c.hi) {
					// Records of nearly the same text are one
					// licence under two ids: the best is as good
					// as any and there is nothing to rule out.
					continue
				}
				// A winner that is a near copy of a rival the file
				// cannot confirm the rest of names neither.
				if m.cannotTellApart(top, c, rest, words) {
					ambiguous = true
					break
				}
				// A winner that explains every word of the licence and of the span
				// (share nil) cannot be ruled out: a rival cannot explain it
				// better, and a rival too close to tell apart is a tie lc does
				// not need to break when one reading is perfect.
				if c.share-top.share < rivalMargin && !(top.share <= 0 && c.share > 0) {
					ambiguous = true
					break
				}
			}
		}
		// Where the winning span sits in the words of the whole file,
		// recorded before the rival rule: an answer given there carries
		// the span too.
		top.origStart = restIdx[top.start]
		top.origEnd = restIdx[min(top.end, len(rest))-1]

		if ambiguous {
			// No candidate is clear. The MIT/JSON and ISC rules are
			// kept as the safety net they are: when one of them
			// settles the pair, its answer stands; when nothing
			// settles it, nothing is reported for this span.
			only := m.emit([]match{top}, false, noticePolicy{})
			setLines(only, string(content), offs, 0)
			netted := m.drop0BSDButKeepISC(content, dropMIT0WithConditions(content, dropMITOrJSON(content, only)))
			if len(netted) > 0 && !sameLicences(netted, only) {
				return netted, len(rest)
			}
			if round == 0 {
				return nil, len(rest)
			}
			break
		}

		// The acceptance share, moved by the evidence: a span about the
		// licence's size at the head of the file may pass on less.
		allow := sumAllow
		head := top.start <= headWords
		strong := float64(top.end-top.start) >= strongCover*float64(top.licLen)
		small := float64(top.end-top.start) < fill*float64(len(rest))
		switch {
		case strong && head:
			allow *= strongMul
		case small && !head:
			allow *= weakMul
		}
		if top.share > allow {
			if round > 0 || top.share > sumAllow*tentativeMul {
				break
			}
			// Tentative: taken only if another licence is then
			// confirmed on what is left, or dropped below.
			top.tentative = true
		}
		if !reported[top.rec] {
			reported[top.rec] = true
			accs = append(accs, top)
		}
		markCovered(covered, restIdx, top)
		// The accepted span is removed, but not the tail another
		// candidate's text was confirmed on when that candidate lies
		// mostly beyond the end of the span: the span ran over that
		// text, and the words are still there to be found on. A
		// candidate covering most of the span is another reading of
		// the same text and holds nothing back, and neither does a
		// title-only one with no hit of its own where another
		// candidate does hold the file's lines (heldBackTail).
		remEnd := top.end
		if from, ok := m.heldBackTail(list, top, hits); ok {
			remEnd = from
		}
		rest = append(rest[:top.start:top.start], rest[remEnd:]...)
		restIdx = append(restIdx[:top.start:top.start], restIdx[remEnd:]...)
		if restMeta != nil {
			restMeta = append(restMeta[:top.start:top.start], restMeta[remEnd:]...)
		}
	}

	// A tentative licence stands only when another licence was confirmed
	// beside it: the leftover explaining it is the evidence both are
	// right. A big leftover that nothing explains lowers the certainty
	// of everything found.
	supported := false
	for _, a := range accs {
		if !a.tentative {
			supported = true
		}
	}
	if len(accs) > 0 && !supported {
		accs = nil
	}
	bigLeft := len(rest) >= minLeft && float64(len(rest)) >= bigLeftover*float64(len(words))

	m.chooseVersion(accs, words, covered)
	m.chooseTwin(accs, words, covered)

	out := m.emit(accs, bigLeft, noticePolicy{})
	// An SPDX exception pasted beside the licence's text is looked for
	// in what the spans do not cover, and answers WITH when the base
	// licence's text is here too (matcher_exception.go). It runs before
	// setLines, which clears the word positions the exception's span is
	// measured against.
	out = m.foldTextExceptions(words, covered, out)
	setLines(out, string(content), offs, 0)
	out = dropMITOrJSON(content, out)
	out = dropMIT0WithConditions(content, out)
	return m.drop0BSDButKeepISC(content, out), len(rest)
}

// cannotTellApart reports whether the file cannot tell the winning
// licence from a rival of it. The winner's text is a near copy of the
// rival's — at least nearCopyFloor of its words sit in the rival's text
// and it is no longer than the rival's, so it is a prefix or a subset of
// the rival — and the file ends before the rival's extra part can be
// confirmed, in one of two ways:
//
//   - the winner itself is cut off: its span ends at the end of the
//     file, enough of its words are missing for the ending to count as
//     left off and not as a few words changed on the way, and its own
//     last words are nowhere in the file, words of the whole file, not
//     only of what is left, since another licence's span may cover
//     them. Its last words are the ones its template leaves unmarked
//     optional: an optional appendix or boilerplate no file holds, and
//     its absence is no cut-off ending (coreTailWords). The rival's
//     alignment must start no later than the winner's, so the head of
//     the file fits
//     the rival too, and it must explain the file about as well as the
//     winner does, so nothing in the file rules the rival out; or
//   - the file runs on past the winner's span and the rival's span
//     covers the rest to the end of the file, yet words of the rival
//     are missing from it, so the file may be the head of the rival cut
//     off before its ending. The rival must explain the file about as
//     well as the winner does here too.
//
// Both readings fit the file, so it names neither. Nothing here names a
// licence: near copy and cut-off ending are measured on the two texts
// and the file's own words.
func (m *licenceMatcher) cannotTellApart(top, c match, rest, words []string) bool {
	if top.ti < 0 || c.ti < 0 {
		return false
	}
	a := m.recs[top.rec].texts[top.ti].words
	b := m.recs[c.rec].texts[c.ti].words
	if len(a) > len(b) {
		return false
	}
	counts := make(map[string]int, len(b))
	for _, w := range b {
		counts[w]++
	}
	shared := 0
	for _, w := range a {
		if counts[w] > 0 {
			counts[w]--
			shared++
		}
	}
	if float64(shared)/float64(len(a)) < nearCopyFloor {
		return false
	}
	// The rival explains the file about as well as the winner does, so
	// nothing in the file rules it out.
	if c.unexplained > top.unexplained+rivalMargin {
		return false
	}
	restLen := len(rest)
	// The winner is cut off at the end of the file, and the head of the
	// file fits the rival too: its alignment starts no later than the
	// winner's.
	if top.end >= restLen && top.missing > tailFloor && c.start <= top.start &&
		!holdsRun(words, coreTailWords(a, m.recs[top.rec].texts[top.ti].opt)) {
		return true
	}
	// The file runs past the winner and the rival explains what is left
	// to the end of the file, with the rival's own ending missing.
	return top.end < restLen && c.end >= restLen && c.missing > tailFloor
}

// nearCopyVerdict says what a near-copy pair of candidate and rival
// leaves the file able to answer.
type nearCopyVerdict int

const (
	// nearCopySilent: the rule has nothing to say about this pair.
	nearCopySilent nearCopyVerdict = iota
	// nearCopyDrop: the candidate cannot answer and neither can the
	// rival, so nothing is answered for the span.
	nearCopyDrop
	// nearCopyAnswer: the candidate cannot answer but the rival can.
	nearCopyAnswer
)

// nearCopyRival applies the mirror of cannotTellApart: a candidate whose
// text is a near copy of a rival's — at least nearCopyFloor of its words
// sit in the rival's text — may only answer when the file holds the
// candidate's distinguishing words: the runs of its text the rival's
// text lacks, distinctRunWords or more unshared words in each. The runs
// are looked for in the file where the candidate's span lies, and the
// runs of the candidate's own cut-off tail — its words the span never
// reached — are left out, because a file cut off at the end is still a
// copy of what it holds. When the file does not hold the candidate's
// distinguishing words, the rival answers when the file holds one of the
// rival's, and nothing answers when it holds none. The spans are not
// read for the rivalry itself: a file holding the shared text twice
// gives the two readings spans that do not meet, and the two texts are
// still the two readings of it. Nothing here names a licence: near copy,
// distinguishing runs and the file's own words are all measured.
func (m *licenceMatcher) nearCopyRival(top, c match, rest []string, words []string) nearCopyVerdict {
	if top.ti < 0 || c.ti < 0 {
		return nearCopySilent
	}
	a := m.recs[top.rec].texts[top.ti].words
	b := m.recs[c.rec].texts[c.ti].words
	if !nearCopyShare(a, b) {
		return nearCopySilent
	}
	if distinctWordsAbsent(a, b, rest, top, words) {
		if distinctWordsPresent(b, a, rest[c.start:c.end]) {
			return nearCopyAnswer
		}
		return nearCopyDrop
	}
	return nearCopySilent
}

// nearCopyShare reports whether at least nearCopyFloor of a's words sit
// in the words of b, counted once each.
func nearCopyShare(a, b []string) bool {
	counts := make(map[string]int, len(b))
	for _, w := range b {
		counts[w]++
	}
	shared := 0
	for _, w := range a {
		if counts[w] > 0 {
			counts[w]--
			shared++
		}
	}
	return float64(shared)/float64(len(a)) >= nearCopyFloor
}

// distinctWordsAbsent reports whether the file fails to hold one of the
// candidate's distinguishing runs: a run of a's words that b's text
// lacks, the unshared words grouped while no more than distinctGap
// shared words lie between two of them, so a clause the rival lacks is
// one run and not its scattered leftovers. A run of distinctRunWords or
// more unshared words is absent when more than half of them are not in
// the file: a file cut off at the end loses the run's last words and a
// changed file keeps them all, so a few words gone is not a run gone; a
// file that is not this text at all loses most of the words that make
// it so. Only the runs the span claims are asked for, and asked for in
// the words the span lies on: a run past what the span covers is not
// the span's claim. Of those, the runs of a's cut-off tail are not
// asked for at all. The tail is cut off in two ways: a run whose words
// the span never reached at all, and a run past the covered words of a
// file that ends where the span ends, the way a truncated paste does.
func distinctWordsAbsent(a, b, rest []string, top match, words []string) bool {
	span := rest[top.start:top.end]
	tail := len(a) - tailMissing(a, span) // a's last held word; past it, missing
	covered := len(span)
	endsHere := top.end >= len(rest)
	for _, run := range distinctRuns(a, b) {
		if len(run.words) < distinctRunWords {
			continue
		}
		if run.last >= tail {
			continue
		}
		check := span
		if run.last >= covered {
			if endsHere {
				continue
			}
			check = words
		}
		if runMissing(check, run) {
			return true
		}
	}
	return false
}

// distinctWordsPresent reports whether the file holds one of a's
// distinguishing runs: the rival answers when at least one phrase of
// its own that the candidate's text lacks is in the file.
func distinctWordsPresent(a, b, span []string) bool {
	for _, run := range distinctRuns(a, b) {
		if len(run.words) < distinctRunWords {
			continue
		}
		if !runMissing(span, run) {
			return true
		}
	}
	return false
}

// distinctRun is one run of a text's unshared words: the words of a
// that b's text lacks, in order, and the positions of the first and the
// last of them in a.
type distinctRun struct {
	words []string
	first int
	last  int
}

// distinctRuns groups the words of a that b's text lacks into runs, the
// words of b taken out of a one word at a time in order, so a run holds
// the words a has that b does not, and no two of them lie more than
// distinctGap shared words apart.
func distinctRuns(a, b []string) []distinctRun {
	counts := make(map[string]int, len(b))
	for _, w := range b {
		counts[w]++
	}
	var runs []distinctRun
	var run distinctRun
	open := false
	for i, w := range a {
		if counts[w] > 0 {
			counts[w]--
			continue
		}
		if open && i-run.last > distinctGap {
			// A new run: the one before this word is done.
			runs = append(runs, run)
			run = distinctRun{}
		}
		if len(run.words) == 0 {
			run.first = i
		}
		run.words = append(run.words, w)
		run.last = i
		open = true
	}
	if open {
		runs = append(runs, run)
	}
	return runs
}

// runMissing reports whether the file fails to hold the run: more than
// half of its words, counting each occurrence of a word once, are not
// in the file.
func runMissing(file []string, run distinctRun) bool {
	counts := make(map[string]int, len(file))
	for _, w := range file {
		counts[w]++
	}
	miss := 0
	for _, w := range run.words {
		if counts[w] > 0 {
			counts[w]--
			continue
		}
		miss++
	}
	return 2*miss > len(run.words)
}

// coreTailWords returns the last few words of a text's ending that its
// template does not mark optional: an optional tail — an appendix, a
// boilerplate notice a file may leave off — is no file's to hold, so
// its absence is not evidence the file was cut off before the text's
// ending. The words that remain are checked with tailWords. A text with
// no non-optional word gets tailWords of the whole text, as ever.
func coreTailWords(words []string, opt []bool) []string {
	end := len(words)
	for end > 0 && (end > len(opt) || opt[end-1]) {
		end--
	}
	if end == 0 {
		return tailWords(words)
	}
	return tailWords(words[:end])
}

// tailWords returns the last few words of a text: enough to be a phrase
// unlikely to sit anywhere else by chance, few enough that one changed
// word does not break the check.
func tailWords(words []string) []string {
	k := min(8, len(words))
	if k < 1 {
		return nil
	}
	return words[len(words)-k:]
}

// holdsRun reports whether run, one word after another, appears in
// words anywhere.
func holdsRun(words, run []string) bool {
	if len(run) == 0 || len(run) > len(words) {
		return false
	}
	for i := 0; i+len(run) <= len(words); i++ {
		hit := true
		for j, w := range run {
			if words[i+j] != w {
				hit = false
				break
			}
		}
		if hit {
			return true
		}
	}
	return false
}

// vectorRanks scores every record against a file by the vector
// comparison, the best of its texts, in record order. The file's
// concordance and its magnitude are counted once here rather than once
// per record and text, and each text's magnitude is the one its record
// was built with: relation divides by the same numbers Relation would,
// so the scores are the scores Relation gives.
func (m *licenceMatcher) vectorRanks(words []string) []float64 {
	fileCon := BuildConcordance(words)
	fileMag := fileCon.magnitude()
	rels := make([]float64, len(m.recs))
	for i := range m.recs {
		best := 0.0
		for ti := range m.recs[i].texts {
			t := &m.recs[i].texts[ti]
			if v := relation(fileCon, fileMag, t.con, t.mag); v > best {
				best = v
			}
		}
		rels[i] = best
	}
	return rels
}

// shortlist builds the records worth aligning against: the vector
// comparison's widest slice, then the records with ngram hits, most hits
// first, then the records whose words the file holds most of. A record
// that defines many unique ngrams and holds none of them lacks its own
// distinctive words and is left out, unless it defines too few to tell,
// its ngrams all come from lines its template marks optional (titleOnly,
// which no file holds and alignment judges on the words alone), or the
// rescue below keeps it in.
func (m *licenceMatcher) shortlist(words []string, hits []int) []int {
	rels := m.vectorRanks(words)
	idx := make([]int, len(m.recs))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool {
		if rels[idx[a]] != rels[idx[b]] {
			return rels[idx[a]] > rels[idx[b]]
		}
		return idx[a] < idx[b]
	})
	if len(idx) > shortN {
		idx = idx[:shortN]
	}
	seen := map[int]bool{}
	short := idx[:0:0]
	for _, i := range idx {
		if !seen[i] {
			seen[i] = true
			short = append(short, i)
		}
	}
	type nhit struct{ rec, n int }
	var cands []nhit
	for i, n := range hits {
		if n > 0 {
			cands = append(cands, nhit{i, n})
		}
	}
	sort.Slice(cands, func(a, b int) bool {
		if cands[a].n != cands[b].n {
			return cands[a].n > cands[b].n
		}
		return cands[a].rec < cands[b].rec
	})
	added := 0
	for _, c := range cands {
		if added >= maxNgramCands {
			break
		}
		if seen[c.rec] {
			continue
		}
		seen[c.rec] = true
		short = append(short, c.rec)
		added++
	}

	// Coverage proposals: the records whose words the file holds most
	// of. The vector comparison ranks a licence embedded in another low,
	// because common licence words swamp it, and a licence with no unique
	// ngrams, like MIT, has no ngram pass either. Coverage is a word
	// count over the whole database and proposes, never answers.
	fileCount := make(map[string]int, len(words))
	for _, w := range words {
		fileCount[w]++
	}
	type cov struct {
		rec, matched, total int
	}
	var covs []cov
	for i := range m.recs {
		best := cov{rec: i}
		have := false
		for _, t := range m.recs[i].texts {
			if len(t.words) == 0 {
				continue
			}
			matched := 0
			licCount := t.wordCount()
			for w, c := range licCount {
				if r := fileCount[w]; r > 0 {
					if r < c {
						matched += r
					} else {
						matched += c
					}
				}
			}
			if !have || matched > best.matched {
				best = cov{rec: i, matched: matched, total: len(t.words)}
				have = true
			}
		}
		if have {
			covs = append(covs, best)
		}
	}
	sort.Slice(covs, func(a, b int) bool {
		fa, fb := float64(covs[a].matched)/float64(covs[a].total), float64(covs[b].matched)/float64(covs[b].total)
		if fa != fb {
			return fa > fb
		}
		if covs[a].matched != covs[b].matched {
			return covs[a].matched > covs[b].matched
		}
		return covs[a].rec < covs[b].rec
	})
	added = 0
	for _, c := range covs {
		if added >= covN {
			break
		}
		if seen[c.rec] {
			continue
		}
		seen[c.rec] = true
		short = append(short, c.rec)
		added++
	}

	// The rescue: a real file often lacks the lines a record's unique
	// ngrams come from — a licence text opens with wording a font file
	// or a rewrap drops — so the true record can hold no hit and be
	// dropped while its words are the file's best explanation. One
	// dropped record is kept back when all of these hold: it answers
	// several ids for one text, so it reports the base id, the safe
	// one; its words are matched at least as many as every record the
	// drop kept; no other record in coverage's near-top ties its word
	// count, for a tie means the file could be the other reading and
	// a miss is better than a wrong answer.
	matched := make(map[int]int, len(short))
	for _, c := range covs {
		matched[c.rec] = c.matched
	}
	kept := short[:0:0]
	other := 0
	for _, i := range short {
		if m.ngCount[i] >= ngMin && hits[i] == 0 && !m.titleOnly[i] {
			continue
		}
		if matched[i] > other {
			other = matched[i]
		}
		kept = append(kept, i)
	}
	if other > 0 && len(covs) > 0 {
		for j, c := range covs {
			if matched[c.rec] < matched[covs[0].rec]-2 {
				break
			}
			if m.ngCount[c.rec] < ngMin || hits[c.rec] != 0 || matched[c.rec] < other {
				continue
			}
			if len(m.recs[c.rec].answer) < 2 || slices.Contains(kept, c.rec) {
				continue
			}
			tied := false
			for _, e := range covs[:j] {
				if matched[e.rec] == matched[c.rec] {
					tied = true
					break
				}
			}
			if tied {
				continue
			}
			kept = append(kept, c.rec)
			break
		}
	}

	return kept
}

// twinAt is twin over any two samples of any two records: a text or a
// header sample, given by their indexes.
func (m *licenceMatcher) twinAt(a, ta, ha, b, tb, hb int) bool {
	at, bt := m.sampleAt(a, ta, ha), m.sampleAt(b, tb, hb)
	if at == nil || bt == nil {
		return false
	}
	return sameWords(at.words, at.opt, bt.words, bt.opt)
}

// sampleAt returns the aligned sample of one record: its text ti, or its
// header sample hi when hi is not -1. It returns nil when the record or
// the sample does not exist.
func (m *licenceMatcher) sampleAt(rec, ti, hi int) *licenceText {
	if rec < 0 || rec >= len(m.recs) {
		return nil
	}
	if hi >= 0 {
		if hi >= len(m.recs[rec].headers) {
			return nil
		}
		return &m.recs[rec].headers[hi].text
	}
	if ti < 0 || ti >= len(m.recs[rec].texts) {
		return nil
	}
	return &m.recs[rec].texts[ti]
}

// sameWords is the twin rule on aligned word lists: identical, or every
// word one holds and the other does not sits in a part its own text marks
// optional. The shared head and tail are trimmed and the middles are
// aligned as the runs align them, so a long licence costs only what lies
// between its two differences.
func sameWords(aw []string, oa []bool, bw []string, ob []bool) bool {
	if equalSlice(aw, bw) {
		return true
	}
	if len(aw) == 0 || len(bw) == 0 {
		return false
	}
	// The words the two share in order stay put; only what is between
	// the changes has to be aligned.
	p := 0
	for p < len(aw) && p < len(bw) && aw[p] == bw[p] {
		p++
	}
	s := len(bw)
	q := len(aw)
	for s > p && q > p && aw[q-1] == bw[s-1] {
		s--
		q--
	}
	a := aw[p:q]
	b := bw[p:s]
	if len(a) > lcsMax || len(b) > lcsMax {
		return false
	}
	var ua, ub map[int]bool
	if len(a) == 0 || len(b) == 0 {
		ua = allBut(nil, len(a))
		ub = allBut(nil, len(b))
	} else {
		am, bm := lcsDiff(a, b)
		ua = allBut(am, len(a))
		ub = allBut(bm, len(b))
	}
	for i := range a {
		if ua[i] && (p+i >= len(oa) || !oa[p+i]) {
			return false
		}
	}
	for i := range b {
		if ub[i] && (p+i >= len(ob) || !ob[p+i]) {
			return false
		}
	}
	return true
}

// veto measures the runs of one candidate placement and reports whether
// they are too long for the licence to be the file's.
func (m *licenceMatcher) veto(rec, ti int, lw []string, span []string, meta []bool) bool {
	t := &m.recs[rec].texts[ti]
	return m.vetoFor(lw, t.harm, t.opt, t.head, span, meta)
}

// vetoFor is veto over any sample's marks: a text or a header sample
// (plan 2.6), so the whole-sentence veto applies to the short notices
// too.
func (m *licenceMatcher) vetoFor(lw []string, harm, opt, head []bool, span []string, meta []bool) bool {
	unexp, miss := m.runsFor(lw, harm, opt, head, span, meta)
	if runLimit > 0 && unexp > runLimit {
		return true
	}
	if missLimit > 0 && miss > missLimit {
		return true
	}
	return false
}

// midRunForgives reports whether a placement the veto rules out may be
// kept anyway. A single mid-text run over runLimit or missLimit is
// forgiven when the rest of the text matches at very high coverage
// (forgiveSum over missing plus unexplained), the difference is the one
// run, and that run is not where the licence differs from a near copy of
// it. The last is the near-copy rule of nearCopyRival asked before the
// candidate answers rather than after: a run holding the words that tell
// the licence from a rival of nearly the same text - the conditions
// clause that tells MIT from MIT-0, the consortium clause that tells it
// from X11 - leaves the file unreadable as this licence, so the veto
// stands and a miss is better than a wrong answer. A missing run on the
// licence's distinguishing words means the file lacks what tells the two
// apart; an inserted run holding the rival's own distinguishing words,
// more than half of one of its runs, means the file may be a mangled
// copy of the rival. Only the side the run is on is asked. Nothing here
// names a licence: near copy, distinguishing runs and the file's own
// words are all measured.
func (m *licenceMatcher) midRunForgives(rec, ti int, lw, span []string, meta []bool, missing, unexplained float64) bool {
	if missing+unexplained > forgiveSum {
		return false
	}
	t := &m.recs[rec].texts[ti]
	rm := m.runMeasureFor(lw, t.harm, t.opt, t.head, span, meta, forgiveCutOffEnd)
	if rm.run == runUnknown || rm.overRun+rm.overMiss != 1 {
		return false
	}
	for r2 := range m.recs {
		if r2 == rec {
			continue
		}
		for j := range m.recs[r2].texts {
			b := m.recs[r2].texts[j].words
			if !nearCopyShare(lw, b) && !nearCopyShare(b, lw) {
				continue
			}
			if rm.overMiss == 1 && missingOnDistinguishing(rm, lw, b) {
				return false
			}
			if rm.overRun == 1 && extraIsRivalText(rm, span, b, lw) {
				return false
			}
		}
	}
	return true
}

// missingOnDistinguishing reports whether the placement's missing words
// of the licence fall on a run of the licence's text a near copy's text
// lacks, the words that tell the two apart: a file missing them cannot
// be told from the rival, so the run may not be forgiven.
func missingOnDistinguishing(rm runMeasure, a, b []string) bool {
	for _, run := range distinctRuns(a, b) {
		if len(run.words) < distinctRunWords {
			continue
		}
		inRun := countWords(run.words)
		for i := run.first; i <= run.last; i++ {
			if rm.unmatchedLic[i] && inRun[a[i]] > 0 {
				return true
			}
		}
	}
	return false
}

// extraIsRivalText reports whether the placement's unexplained words of
// the file hold more than half of one of the pair's distinguishing runs,
// a run of words one of the two texts has and the other lacks, in either
// direction: the file's extra words then lie in the place where the
// licence differs from its near copy - the clause that tells the two
// apart - and read as that difference, mangled, not as an insertion into
// this licence.
func extraIsRivalText(rm runMeasure, span, b, a []string) bool {
	extra := make(map[string]int, len(span))
	for i, w := range span {
		if rm.unmatchedFile[i] {
			extra[w]++
		}
	}
	for _, pair := range [][2][]string{{b, a}, {a, b}} {
		for _, run := range distinctRuns(pair[0], pair[1]) {
			if len(run.words) < distinctRunWords {
				continue
			}
			held := 0
			for _, w := range run.words {
				if extra[w] > 0 {
					extra[w]--
					held++
				}
			}
			if 2*held > len(run.words) {
				return true
			}
		}
	}
	return false
}

// runs measures the longest run of consecutive words of the span the
// licence does not explain and of consecutive words of the licence missing
// from the span. Harmless words do not count and do not break a run, and
// neither does a word that is only a number: a list of years or numbers
// is not a term either side failed to explain. A missing run at the end of
// the licence, after the last word the file matched, that begins at a
// heading is an appendix left off and does not count; with
// forgiveCutOffEnd, any missing run at the end does not count. Other
// cut-off endings are measured as they are.
func (m *licenceMatcher) runs(rec, ti int, lw, span []string, meta []bool) (int, int) {
	t := &m.recs[rec].texts[ti]
	return m.runsWithFor(lw, t.harm, t.opt, t.head, span, meta, forgiveCutOffEnd)
}

// runsFor is runs with the sample's marks given instead of looked up,
// for the header samples that have texts of their own.
func (m *licenceMatcher) runsFor(lw []string, harm, opt, head []bool, span []string, meta []bool) (int, int) {
	return m.runsWithFor(lw, harm, opt, head, span, meta, forgiveCutOffEnd)
}

// runsWith measures the runs with the end-of-licence forgiveness given
// instead of the forgiveCutOffEnd constant, so both settings can be
// tested.
func (m *licenceMatcher) runsWith(rec, ti int, lw, span []string, meta []bool, forgiveTail bool) (int, int) {
	t := &m.recs[rec].texts[ti]
	return m.runsWithFor(lw, t.harm, t.opt, t.head, span, meta, forgiveTail)
}

// runsWithFor is runsWith with the sample's marks given instead of
// looked up.
func (m *licenceMatcher) runsWithFor(lw []string, harm, opt, head []bool, span []string, meta []bool, forgiveTail bool) (int, int) {
	rm := m.runMeasureFor(lw, harm, opt, head, span, meta, forgiveTail)
	return rm.run, rm.miss
}

// runMeasure is the full measurement runs takes from one placement: the
// longest run of each side, how many runs of each side are over their
// limit, and which words of the licence and of the span are unmatched.
type runMeasure struct {
	run, miss                   int
	overRun, overMiss           int
	unmatchedLic, unmatchedFile map[int]bool
}

// runMeasureFor is runsWithFor with the counts midRunForgives needs:
// the number of maximal runs over runLimit and over missLimit on each
// side, and the unmatched words by position. A run over the limit that
// the end-of-licence forgiveness would drop from miss still counts as a
// run over the limit here: forgiveness of one run may not hide another.
func (m *licenceMatcher) runMeasureFor(lw []string, harm, opt, head []bool, span []string, meta []bool, forgiveTail bool) runMeasure {
	run := 0
	miss := 0
	// The words the two share in order stay put; only what is between
	// the changes has to be aligned.
	p := 0
	for p < len(lw) && p < len(span) && lw[p] == span[p] {
		p++
	}
	s := len(span)
	q := len(lw)
	for s > p && q > p && lw[q-1] == span[s-1] {
		s--
		q--
	}
	a := lw[p:q]
	b := span[p:s]
	// lcsDiff returns the words the two share, in order; what it does
	// not return is unmatched.
	var unmatchedFile, unmatchedLic map[int]bool
	if len(a) == 0 || len(b) == 0 {
		unmatchedFile = allBut(nil, len(b))
		unmatchedLic = allBut(nil, len(a))
	} else if len(a) <= lcsMax && len(b) <= lcsMax {
		am, bm := lcsDiff(a, b)
		unmatchedLic = allBut(am, len(a))
		unmatchedFile = allBut(bm, len(b))
	} else {
		return runMeasure{run: runUnknown, miss: runUnknown}
	}
	unmatchedFile = shift(unmatchedFile, p)
	unmatchedLic = shift(unmatchedLic, p)
	rm := runMeasure{unmatchedLic: unmatchedLic, unmatchedFile: unmatchedFile}

	// The longest run of span words the licence does not explain, and
	// how many of its runs are over the limit.
	cur := 0
	for i := 0; i < len(span); i++ {
		if !unmatchedFile[i] {
			if cur > runLimit {
				rm.overRun++
			}
			cur = 0
			continue
		}
		if (i < len(meta) && meta[i]) || numericWord(span[i]) {
			continue
		}
		cur++
		if cur > run {
			run = cur
		}
	}
	if cur > runLimit {
		rm.overRun++
	}

	// The last word of the licence the file matched: a missing run that
	// starts after it is at the end of the licence.
	lastMatch := -1
	for i := 0; i < len(lw); i++ {
		if !unmatchedLic[i] {
			lastMatch = i
		}
	}
	headAt := func(i int) bool { return i >= 0 && i < len(head) && head[i] }
	skipped := func(i int) bool {
		return (i < len(harm) && harm[i]) || (i < len(opt) && opt[i])
	}
	cur, runStart := 0, -1
	endRun := func() {
		if cur > missLimit {
			rm.overMiss++
		}
		if cur > 0 && runStart > lastMatch && lastMatch >= 0 {
			// The run is at the end of the licence.
			// forgiveCutOffEnd forgives any of them; otherwise only an
			// appendix, a run that begins at a heading, is forgiven.
			app := headAt(lastMatch) || headAt(runStart)
			for i := lastMatch + 1; i < runStart && !app; i++ {
				if headAt(i) {
					app = true
				}
			}
			if !app && !forgiveTail && cur > miss {
				miss = cur
			}
		} else if cur > miss {
			miss = cur
		}
		cur, runStart = 0, -1
	}
	for i := 0; i < len(lw); i++ {
		if !unmatchedLic[i] {
			endRun()
			continue
		}
		if skipped(i) {
			continue
		}
		if cur == 0 {
			runStart = i
		}
		cur++
	}
	endRun()
	rm.run, rm.miss = run, miss
	return rm
}

// presentEnough is the hard floor on how much of a licence must be
// present: the share of its words the span holds. A miss is better than a
// wrong answer, so a placement barely holding the licence is not a
// candidate at all.
func presentEnough(overlap, licLen int) bool {
	return float64(overlap)/float64(licLen) >= minPresent
}

// heldBackTail returns the word of the rest where the accepted span
// stops being removed, when another candidate holds that tail back: the
// earliest start of the candidates confirmed on a span that runs into the
// accepted one and on beyond its end, and only when that leaves the
// accepted span no more than tailHold of itself. A candidate lying
// wholly inside or wholly beyond the accepted span holds nothing back.
// A title-only candidate with no ngram hit of its own holds nothing back
// either while another candidate does hold the file's lines: a record
// whose unique lines the file lacks may still align, but where another
// candidate holds the file's own lines, that one speaks for the tail.
// With no such candidate the hitless one holds the tail back as ever,
// its text being the only reading of the words beyond the span. It
// returns false when nothing is held back and the whole span goes.
func (m *licenceMatcher) heldBackTail(list []match, top match, hits []int) (int, bool) {
	from := -1
	hitless := -1
	for _, c := range list {
		if c.rec == top.rec || c.end <= top.end || c.start <= top.start || c.start >= top.end {
			continue
		}
		if m.titleOnly[c.rec] && hits[c.rec] == 0 {
			if hitless < 0 || c.start < hitless {
				hitless = c.start
			}
			continue
		}
		if from < 0 || c.start < from {
			from = c.start
		}
	}
	if from < 0 {
		from = hitless
	}
	if from < 0 {
		return 0, false
	}
	if float64(top.end-from) > tailHold*float64(top.end-top.start) {
		return 0, false
	}
	return from, true
}

// tailMissing counts the words at the very end of a licence that the
// span does not hold at all: from the last licence word the span holds,
// every word after it is left off, the way a truncated copy drops its
// tail. Walking back over the span's word counts, it stops at the first
// word the span still has, so words missing in the middle of the
// licence do not count: only a cut-off ending is forgiven.
func tailMissing(lw, span []string) int {
	cnt := make(map[string]int, len(span))
	for _, w := range span {
		cnt[w]++
	}
	tail := 0
	for i := len(lw) - 1; i >= 0; i-- {
		if cnt[lw[i]] > 0 {
			break
		}
		tail++
	}
	return tail
}

// markCovered marks the words of the whole file that a span found in the
// rest lies on.
func markCovered(covered []bool, restIdx []int, a match) {
	lo, hi := 0, 0
	if len(restIdx) > 0 {
		lo = restIdx[min(a.start, len(restIdx)-1)]
		if a.end > a.start && a.end-1 < len(restIdx) {
			hi = restIdx[a.end-1] + 1
		} else {
			hi = lo
		}
	}
	for k := lo; k < hi && k < len(covered); k++ {
		covered[k] = true
	}
}

// grantLook is how far back from "any later version" a grant is looked
// for: the "either version 2 of the License, or" that introduces it, and
// the "(at your option)" in the middle of it. Words.
const grantLook = 25

// chooseVersion gives every accepted licence that holds the -only and
// -or-later pair of one licence the one id it is reported as. The licence
// text says neither, so the file's own words decide: a grant of a later
// version anywhere that is not licence text. covered holds every span a
// licence was aligned onto, which is the licence text and, at its end,
// the "how to apply" appendix whose sample notice offers any later
// version in every file of that licence and says nothing about this one.
func (m *licenceMatcher) chooseVersion(accs []match, words []string, covered []bool) {
	needed := false
	for i := range accs {
		if accs[i].hi < 0 && m.recs[accs[i].rec].variant.onlySet() {
			needed = true
			break
		}
	}
	if !needed {
		return
	}
	for i := range accs {
		if accs[i].hi >= 0 {
			continue
		}
		v := m.recs[accs[i].rec].variant
		if !v.onlySet() {
			continue
		}
		texts := m.recs[accs[i].rec].texts
		accs[i].ids = []string{v.idOf(grantsLater(texts, words, covered, v.only))}
	}
}

// grantsLater reports whether the file grants a version of the licence
// later than the one matched, in the file's own prose: "either version 2
// of the License, or (at your option) any later version", or the same
// without "at your option". The words are the cleaned ones, so the
// brackets of "(at your option)" are gone. Three things rule an occurrence
// out. covered says the words are licence text lc aligned a licence onto.
// And when the words around the notice are the licence's own wording in
// order, the notice is the licence's and not the file's: the appendix
// sample notice says it in every file of that licence, and a file may
// hold the licence twice. And the grant must be for the licence found:
// the same family, named by the words "Lesser", "Affero" or "Free
// Documentation" or by none of them, and the same version number, so a
// grant of one version or family cannot turn another licence into
// -or-later. id is the -only id of the licence from the data, which
// carries the family and the version; a grant or an id lc cannot read
// leaves the -only answer standing, which claims fewer rights.
func grantsLater(texts []licenceText, words []string, covered []bool, id string) bool {
	licenceFamily, licenceVersion := idForm(id)
	if licenceFamily == "" || licenceVersion == "" {
		return false
	}
	for i := 2; i+1 < len(words); i++ {
		// The tail of the grant: "any later version".
		if words[i] != "later" || words[i+1] != "version" || words[i-1] != "any" {
			continue
		}
		if inMask(covered, i-1, i+2) {
			continue
		}
		var or, option, either bool
		versionAt := -1
		lo := max(0, i-grantLook)
		for j := i - 2; j >= lo; j-- {
			switch words[j] {
			case "or":
				if !inMask(covered, j, i+2) {
					or = true
				}
			case "option":
				option = true
			case "either":
				either = true
			case "version":
				// The version nearest the grant, the one the grant
				// offers the choice about.
				if versionAt < 0 {
					versionAt = j
				}
			}
		}
		if !or {
			continue
		}
		if !option && (versionAt < 0 || !either) {
			continue
		}
		if textHasRun(texts, words[lo:i+2]) {
			continue
		}
		if grantFamily(words[lo:i+2]) != licenceFamily {
			continue
		}
		if grantVersion(words, versionAt, i) != licenceVersion {
			continue
		}
		return true
	}
	return false
}

// familyOfWord maps the words a licence name carries to the family its id
// holds, so the family of a grant is read by its words and no licence is
// named. A grant naming none of them is for the plain General Public
// License family.
var familyOfWord = []struct{ word, family string }{
	{"lesser", "LGPL"},
	{"affero", "AGPL"},
	{"free documentation", "GFDL"},
}

// grantFamily returns the family a grant names by its words: LGPL when it
// says "Lesser", AGPL when it says "Affero", GFDL when it says "Free
// Documentation", and the plain family when it says none. A grant naming
// more than one family names no one grant, so it comes back empty and
// rules the grant out.
func grantFamily(words []string) string {
	found := ""
	for _, fw := range familyOfWord {
		hits := strings.Count(strings.Join(words, " "), fw.word)
		if hits == 0 {
			continue
		}
		if found != "" && found != fw.family {
			return ""
		}
		found = fw.family
	}
	if found == "" {
		return "GPL"
	}
	return found
}

// idForm reads the family and the version an id carries, from the id the
// data holds and not from a list of licences: the family is the first
// part of letters ("LGPL" of "LGPL-2.1-only") and the version the first
// part of digits, with a trailing ".0" off so "2.0" and the "version 2"
// of a grant are one number. Empty when the id holds neither, which
// rules a grant out.
func idForm(id string) (family, version string) {
	for _, part := range strings.Split(id, "-") {
		if part == "" {
			continue
		}
		switch c := part[0]; {
		case c >= '0' && c <= '9':
			if version == "" {
				version = strings.TrimSuffix(part, ".0")
			}
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			if family == "" {
				family = part
			}
		}
	}
	return family, version
}

// grantVersion returns the version number a grant names: the run of
// numbers after the "version" it was read at, joined with dots, so the
// "version 2" of a cleaned "version 2.1" comes back as "2.1" and a
// trailing ".0" is off as in idForm. Empty when no number follows, which
// rules the grant out.
func grantVersion(words []string, versionAt, tail int) string {
	if versionAt < 0 {
		return ""
	}
	var nums []string
	for k := versionAt + 1; k < tail && numericWord(words[k]); k++ {
		nums = append(nums, words[k])
	}
	return strings.TrimSuffix(strings.Join(nums, "."), ".0")
}

// textHasRun reports whether run, one word after another, appears in one
// of the texts of a licence.
func textHasRun(texts []licenceText, run []string) bool {
	needle := strings.Join(run, " ")
	if needle == "" {
		return false
	}
	for _, t := range texts {
		if len(t.words) < len(run) {
			continue
		}
		if strings.Contains(strings.Join(t.words, " "), needle) {
			return true
		}
	}
	return false
}

// inMask reports whether any word of words[from:to] is in the mask.
func inMask(mask []bool, from, to int) bool {
	for k := max(0, from); k < min(len(mask), to); k++ {
		if mask[k] {
			return true
		}
	}
	return false
}

// emit turns accepted spans into matches in file order. A span that chose
// one id of a record reporting several (chooseVersion, chooseTwin) reports
// that one; the rest report their record's answer, ids sorted ascending. The score is the share
// of the two lengths explained, 0 to 100. A match made from a header
// sample (plan 2.6) reports the one id its header came from, when that
// id is a current one: a header says only or or-later where the text
// cannot tell them, and it scores at most the policy's cap, carrying
// the policy's method. A header of a deprecated id falls back to the
// record's answer, as the text does.
func (m *licenceMatcher) emit(accs []match, bigLeft bool, pol noticePolicy) []License {
	slices.SortStableFunc(accs, func(a, b match) int { return a.origStart - b.origStart })
	var matches []License
	for _, a := range accs {
		ids := slices.Clone(m.recs[a.rec].answer)
		if len(a.ids) > 0 {
			ids = a.ids
		}
		sort.Strings(ids)
		score := clampScore(100 * (1 - (a.missing+a.unexplained)/2))
		method := MatchTypeText
		if a.hi >= 0 {
			h := &m.recs[a.rec].headers[a.hi]
			if !h.deprecated {
				ids = []string{h.licenseId}
			}
			method = pol.method
			if score > pol.cap {
				score = pol.cap
			}
		}
		if a.tentative || bigLeft {
			method = MatchTypeAmbiguous
		}
		// The span in the words of the whole file, for setLines to map
		// to lines; unknown when the span is empty.
		wordFrom, wordTo := 0, 0
		if a.origEnd >= a.origStart {
			wordFrom, wordTo = a.origStart+1, a.origEnd+1
		}
		matches = append(matches, License{
			LicenseIds:      ids,
			ScorePercentage: score,
			MatchType:       method,
			wordFrom:        wordFrom,
			wordTo:          wordTo,
		})
	}
	return matches
}

// clampScore keeps a score within 0 to 100 exactly: a share of two
// lengths cannot go past either end, but the arithmetic is floats.
func clampScore(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// sameLicences reports whether two match lists hold the same ids in the
// same order.
func sameLicences(a, b []License) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !slices.Equal(a[i].LicenseIds, b[i].LicenseIds) {
			return false
		}
	}
	return true
}
