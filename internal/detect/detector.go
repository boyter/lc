// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"slices"
	"sync"
)

// Match is a single licence match found in a file.
type Match struct {
	// LicenseIDs holds the SPDX ids of the licence. There are several when
	// their texts are considered identical, for example "GPL-3.0" and
	// "GPL-3.0-or-later".
	LicenseIDs []string `json:"licenseIDs"`
	// Exceptions holds the SPDX exception ids of a WITH expression found
	// in the licence's own text: the file holds the licence and the
	// exception, and the answer is the expression LicenceIDs WITH
	// Exceptions, the shape the SPDX-line path reports in Expressions.
	// Empty on every match but a text match whose licence the file also
	// carries the exception's text for, be it found through a deprecated
	// combined record or through the exception's own text (matcher_exception.go).
	//
	// The json tag mirrors the stable JSON shape (format_json.go): left
	// out when the match carries none, as there it is omitted.
	Exceptions []string `json:"exceptions,omitempty"`
	// Score is the confidence of the match in percent, 0 to 100.
	Score float64 `json:"score"`
	// Method is how the match was made, one of the MatchType constants.
	Method string `json:"method"`
	// StartLine and EndLine are the 1-based, inclusive lines of the
	// file the match was found in: an SPDX line is its own line; a
	// licence text or a notice, the first and last line of the span it
	// was aligned onto; a licence named in prose, the words that name it.
	// They are 0 for inherited matches, which come from another file. The lines are of the content Detect was given,
	// which for a file cut by the size limit is the cut part.
	//
	// The json tags mirror the stable JSON shape (format_json.go): left
	// out when the lines are unknown, as there they are omitted.
	StartLine int `json:"startLine,omitempty"`
	EndLine   int `json:"endLine,omitempty"`
}

// Detection is everything detected in a single file.
type Detection struct {
	// LicenceFile is true when KindOf says the file is a licence file
	// (KindLicence) and it holds licence content: an empty or
	// whitespace-only file is not a licence file, see Detect.
	LicenceFile bool `json:"licenceFile"`
	// Matches holds what was found, empty when nothing matched.
	Matches []Match `json:"matches"`
	// Expressions holds the parsed SPDX-License-Identifier expressions
	// found in the file, one per line, in order. SPDX lines are read in
	// every file, so this is filled whatever the kind. A WITH expression
	// lc found in the licence texts is not an Expression: it is a Match
	// carrying its exceptions in Match.Exceptions.
	Expressions []Expression `json:"expressions"`
}

// Detector runs licence detection on file contents. It is safe to use from
// many goroutines at once.
//
// The licence database is not loaded until a file asks for it (plan 3.1):
// the first file without a valid SPDX-License-Identifier line, or the
// first whose valid lines name ids that are all names of one and the same
// licence text, which spdx_text_records.go tells but only the file's text
// can decide. A scan of SPDX lines whose ids name different texts, or of
// files that state nothing, never pays for the load. The load costs about
// 300 ms and about 100 MB once per Detector. once guards that, so several
// workers loading together prepare the data exactly once.
type Detector struct {
	once    sync.Once
	matcher *licenceMatcher
	// loadErrMu guards loadErr, which is written by prepare and may be
	// read by Err from another goroutine while the load runs: without
	// it, that read races with the write (REVIEW finding 1). loadErr is
	// why the data did not load, nil when it did or when no file has
	// asked for it yet.
	loadErrMu sync.Mutex
	loadErr   error
}

// NewDetector returns a Detector ready for use. It loads nothing: see
// Err for the load's outcome, which is only known once a file has needed
// the licence texts.
func NewDetector() *Detector {
	return &Detector{}
}

// prepare loads the licence data on the first call and does nothing after.
func (d *Detector) prepare() {
	d.once.Do(func() {
		m, err := newLicenceMatcher()
		// loadErr is written under its mutex: Err reads it from
		// another goroutine while this load is still running.
		d.loadErrMu.Lock()
		d.matcher, d.loadErr = m, err
		d.loadErrMu.Unlock()
	})
}

// Err reports the error from loading the licence data, nil when it loaded
// or when nothing has asked for it yet, including while the load is still
// running: it does not wait. A Detector whose data failed to load answers
// only SPDX lines, so a caller that prints results should report this
// too. It is safe to call from many goroutines at once, while Detect is
// running.
func (d *Detector) Err() error {
	d.loadErrMu.Lock()
	defer d.loadErrMu.Unlock()
	return d.loadErr
}

// Detect runs all detection for one file and never touches the disk. It is
// safe to call from many goroutines at once. It does not truncate content:
// callers such as Scanner decide how much to hand in.
func (d *Detector) Detect(filename string, content []byte) Detection {
	return d.DetectCut(filename, content, false)
}

// DetectCut is Detect for content a caller cut short: truncated reports
// that the file went on past what was handed in. Then a final line with
// no line ending after it is a fragment of the file, not the line, so an
// SPDX-License-Identifier expression on that line is ignored rather than
// answered (Codex review finding 2): the line may run past the cut into
// something else entirely, and a licence answered from a fragment can be
// wrong. Expressions on complete lines before the cut still count.
func (d *Detector) DetectCut(filename string, content []byte, truncated bool) Detection {
	kind := KindOf(filename)
	// A licence-named file with no licence content in it is not a
	// licence file: one that is empty, holds only whitespace, or holds
	// no letter and no digit. scc ships a 0-byte test fixture named
	// "license" that made every file in its folder inherit nothing:
	// such a file can state no licence and hide none, so it is not
	// "unidentified", is listed like any other file with nothing found,
	// and does not stop inheritance. A file with licence text that
	// matches nothing stays an unidentified licence file and still
	// blocks inheritance. The letters are counted in any script, not by
	// LcCleanText, which keeps only ASCII letters and digits and made a
	// licence file in Chinese look empty (Codex review finding 1). The
	// check needs the content, so it sits here, where the name and the
	// content meet, not in KindOf, which only sees the name.
	if kind == KindLicence && !holdsLetterOrDigit(string(content)) {
		kind = KindOther
	}
	expressions, exprLines := (&SpdxDetector{}).spdxDetectWithLines(string(content), truncated)

	// The ids lc can answer from the SPDX lines: the valid ones, or,
	// when no line is valid, the ids a malformed one holds too (the
	// documented last resort below). These are the last answer, so a
	// text match in a licence file beats them, but nothing else does.
	ids, valid := spdxMatches(expressions, exprLines)

	// SPDX lines are the one answer lc can be certain of, so a valid one
	// beats any text match: report those ids and stop. The ids of the
	// valid lines are no certain answer when they are several names of
	// one and the same licence text: a file may hold a licence whose
	// own text shows sample notices under more than one of its names,
	// and the names then say nothing about which. The generated
	// spdx_text_records.go says which ids name one text, so this needs
	// no licence data; when they do, the texts decide, and the lines
	// stand in Expressions either way. Ids of different records are a
	// file holding several licences, every line is reported, and the
	// data never loads.
	certain := valid && !spdxAmbiguousNames(expressions)
	if certain && kind != KindLicence {
		return Detection{
			LicenceFile: kind == KindLicence,
			Matches:     ids,
			Expressions: expressions,
		}
	}

	// Nothing certain was found, or a licence file states its SPDX
	// lines and only the texts can say whether they are declarations or
	// examples the licence quotes. Licence files are matched against the
	// licence texts and their short notices; READMEs and other files
	// get the short notices of plan 2.6: the first comment of a source
	// file and what a README says by name.
	// The data is loaded here, on the first file that needs it, and the
	// nil check covers a load that failed: then only SPDX lines are
	// answered, and Err says why.
	var license []License
	d.prepare()
	if matcher := d.matcher; matcher != nil {
		switch kind {
		case KindLicence:
			license = matcher.guessLicenceFile(content)
		case KindReadme:
			license = matcher.guessReadme(content)
		default:
			license = matcher.guessSourceComment(content)
		}
		license = matcher.foldCombinedWith(license)
	}

	if len(license) == 0 {
		detection := Detection{LicenceFile: kind == KindLicence, Matches: ids, Expressions: expressions}
		// Nothing else at all was found for this file: no licence text,
		// no notice, no name and no SPDX line, since ids and expressions
		// both come from a line. A licence file that holds a proprietary
		// statement then says what it is (plan 5.2, item 4), and that is
		// its whole answer: lc found no licence in it, and one was never
		// claimed. Nothing here runs on any other kind of file, where
		// "all rights reserved" is the ordinary copyright line of a BSD
		// or MIT notice.
		if kind == KindLicence && len(ids) == 0 && len(expressions) == 0 {
			if m, ok := proprietaryStatement(string(content)); ok {
				detection.Matches = []Match{m}
			}
		}
		return detection
	}

	matches := make([]Match, 0, len(license))
	for _, x := range license {
		matches = append(matches, Match{
			// Clone so a caller editing a result cannot corrupt the shared
			// licence database for everyone else.
			LicenseIDs: slices.Clone(x.LicenseIds),
			Exceptions: slices.Clone(x.Exceptions),
			Score:      x.ScorePercentage,
			Method:     x.MatchType,
			StartLine:  x.StartLine,
			EndLine:    x.EndLine,
		})
	}

	// A licence file whose certain SPDX lines all sit inside a whole
	// licence text: those lines are examples the licence text quotes,
	// not declarations, so the text answers and the lines answer
	// nothing (finding 4's fix). A line outside every whole text, such
	// as a header above the text or a file that is only an SPDX line,
	// still answers as before.
	if certain {
		rest := spdxOutsideText(ids, matches)
		if len(rest) == 0 {
			return Detection{LicenceFile: kind == KindLicence, Matches: matches, Expressions: expressions}
		}
		return Detection{LicenceFile: kind == KindLicence, Matches: rest, Expressions: expressions}
	}
	return Detection{LicenceFile: kind == KindLicence, Matches: matches, Expressions: expressions}
}

// spdxOutsideText returns the SPDX matches whose line sits outside every
// whole licence text in the answer. A whole text is a match the matcher
// made on a licence's own text (Method MatchTypeText, the full-text
// alignment of plan 2.5): a short notice (MatchTypeNotice) or a licence
// named in prose (MatchTypeNamed) does not quote example SPDX lines, so
// it covers nothing. A match with no lines covers nothing either: where
// the text sits is unknown, so no line is known to be inside it.
//
// A line on the very first line of a matched span counts as outside it:
// the SPDX header a licence file states at its top is a declaration, not
// an example the text quotes, and the alignment can start its span on
// the header's own words. Examples are quoted inside the text, on lines
// after the first.
func spdxOutsideText(ids []Match, matches []Match) []Match {
	var rest []Match
	for _, id := range ids {
		covered := false
		for _, m := range matches {
			if m.Method != MatchTypeText || m.StartLine <= 0 || m.EndLine <= 0 {
				continue
			}
			if m.StartLine < id.StartLine && id.EndLine <= m.EndLine {
				covered = true
				break
			}
		}
		if !covered {
			rest = append(rest, id)
		}
	}
	return rest
}

// spdxAmbiguousNames reports whether the valid expressions of a file
// name several ids that are all names of one record of the licence
// database, the one text under more than one id. The generated
// spdx_text_records.go answers: a licence is named nowhere here, and
// the licence data does not load for the question.
func spdxAmbiguousNames(expressions []Expression) bool {
	seen := map[string]bool{}
	for _, expr := range expressions {
		if expr.Malformed {
			continue
		}
		for _, id := range expr.Licenses {
			if id.Known {
				seen[id.ID] = true
			}
		}
	}
	if len(seen) < 2 {
		return false
	}
	return oneRecordText(seen)
}

// oneRecordText reports whether every id of the set is answered by one
// and the same record of the licence database, per spdx_text_records.go:
// the one licence text under more than one name. Ids no record answers,
// or ids of different records, are not one name.
func oneRecordText(ids map[string]bool) bool {
	var first string
	for id := range ids {
		if first == "" {
			first = id
			continue
		}
		a, b := spdxTextRecords[first], spdxTextRecords[id]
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

// spdxMatches turns SPDX expressions into matches, one match per known
// licence id, once each, in order. Unknown ids are shown in Expressions
// only. A valid expression is the certain answer (docs/how-it-works.md,
// step 1), so when one is present its ids are the only matches: a
// malformed expression beside it stays noted in Expressions and answers
// nothing (Codex review finding 4). Malformed expressions are included
// only when no line is valid at all: their ids may be prose, so a valid
// expression beats them and a text match in a licence file beats them,
// but they are all lc can say about the file otherwise.
// The second result is true when at least one expression is valid: not
// malformed and holding a known licence id.
func spdxMatches(expressions []Expression, lines []int) ([]Match, bool) {
	// valid first, over every expression, so a valid line later in the
	// file also rules the ids of an earlier malformed one out.
	valid := false
	for _, expr := range expressions {
		if expr.Malformed {
			continue
		}
		for _, id := range expr.Licenses {
			if id.Known {
				valid = true
			}
		}
	}

	var matches []Match
	seen := map[string]bool{}
	for i, expr := range expressions {
		if valid && expr.Malformed {
			continue
		}
		// The line of the expression the ids come from: the SPDX line
		// is its own, lines nil leaves them unknown.
		line := 0
		if i < len(lines) {
			line = lines[i]
		}
		for _, id := range expr.Licenses {
			if !id.Known {
				continue
			}
			if seen[id.ID] {
				continue
			}
			seen[id.ID] = true
			matches = append(matches, Match{
				LicenseIDs: []string{id.ID},
				Score:      100,
				Method:     MatchTypeSpdx,
				StartLine:  line,
				EndLine:    line,
			})
		}
	}
	return matches, valid
}
