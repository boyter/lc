// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// sharedMatcher loads the licence database at most once per test binary,
// so every test in the package guesses against the one prepared database.
var sharedMatcher = sync.OnceValue(func() *licenceMatcher {
	m, err := newLicenceMatcher()
	if err != nil {
		panic(err)
	}
	return m
})

// The checking helpers and fixed example inputs below are shared between
// the untagged property tests in properties_test.go and the fuzz targets
// in fuzz_test.go (built with -tags fuzz), so both run the same checks on
// the same inputs.

// fuzzMaxGuessInput keeps guesser inputs small, as each run over 4 KB
// is expensive and the plan limits fuzz input for guesser targets to about 4 KB.
const fuzzMaxGuessInput = 4096

// knownSpdxIds is the set of ids SpdxDetect may return.
var knownSpdxIds = sync.OnceValue(func() map[string]bool {
	ids := make(map[string]bool, len(spdxLicenseIds))
	for _, id := range spdxLicenseIds {
		ids[id] = true
	}
	return ids
})

// knownSpdxExceptions is the set of exception ids SpdxDetect may return.
var knownSpdxExceptions = sync.OnceValue(func() map[string]bool {
	ids := make(map[string]bool, len(spdxExceptionIds))
	for _, id := range spdxExceptionIds {
		ids[id] = true
	}
	return ids
})

// cleanedTextRe is the only thing LcCleanText output may contain: runs of
// a-z and 0-9 separated by single spaces, nothing at either end.
var cleanedTextRe = regexp.MustCompile(`^[a-z0-9]+( [a-z0-9]+)*$`)

// cleanTextInput is the fixed set of LcCleanText examples used by both the
// fuzz seeds and the property tests: empty, invalid UTF-8, null bytes,
// CRLF, symbols and a 3000-character line.
func cleanTextInput() []string {
	return []string{
		"",
		"SPDX-License-Identifier: MIT\r\n",
		"   \t\n ",
		"GNU GENERAL PUBLIC LICENSE\r\nVersion 2, June 1991",
		"\x80\x81\xff\xfe invalid utf8",
		string([]byte{0, 1, 2}) + "MIT",
		strings.Repeat("a", 3000),
		"MiX   CaSe\tWITH\tsymbols!@# $%^&*()_+",
	}
}

// checkCleanedText checks everything LcCleanText must satisfy: output is
// only a-z, 0-9 and single inner spaces with no leading or trailing
// whitespace, and cleaning is idempotent.
func checkCleanedText(t *testing.T, in string) {
	t.Helper()

	once := LcCleanText(in)

	if once != "" && !cleanedTextRe.MatchString(once) {
		t.Fatalf("LcCleanText(%q) = %q which is not only a-z, 0-9 and single inner spaces", in, once)
	}
	if once != strings.TrimSpace(once) {
		t.Fatalf("LcCleanText(%q) = %q has whitespace at the ends", in, once)
	}

	twice := LcCleanText(once)
	if twice != once {
		t.Fatalf("LcCleanText is not idempotent: once = %q, twice = %q", once, twice)
	}
}

// spdxTextInput is the fixed set of SpdxDetect examples used by both the
// fuzz seeds and the property tests.
func spdxTextInput() []string {
	return []string{
		"",
		"SPDX-License-Identifier: MIT\n",
		"SPDX-License-Identifier: Apache-2.0\r\n",
		"// SPDX-License-Identifier: GPL-3.0-or-later\n",
		"SPDX-License-Identifier: (MIT OR Apache-2.0)\n",
		"SPDX-License-Identifier: MIT\nSPDX-License-Identifier: MIT\n",
		"SPDX-License-Identifier: \xff\xfe\n",
		"SPDX-License-Identifier: " + strings.Repeat("a", 3000) + "\n",
		string([]byte{0}) + "SPDX-License-Identifier: Zlib\n",
	}
}

// spdxExpressionSeeds are fixed expression texts for the parser's
// property test and fuzz target.
func spdxExpressionSeeds() []string {
	return []string{
		"",
		"MIT",
		"MIT OR Apache-2.0",
		"MIT AND (Apache-2.0 OR GPL-2.0)",
		"(MIT OR Apache-2.0)",
		"GPL-2.0+",
		"GPL-2.0 WITH Classpath-exception-2.0",
		"mit with classpath-exception-2.0",
		"LicenseRef-x",
		"DocumentRef-foo:LicenseRef-bar",
		"FOO-Bar OR MIT",
		"(MIT OR Apache-2.0",
		"MIT AND )",
		"MIT unlicense gpl-2.0",
		"(((((MIT)))))",
		strings.Repeat("(", 60) + "MIT" + strings.Repeat(")", 60),
		"MIT OR " + strings.Repeat("A ", 600),
	}
}

// checkSpdxResults checks the expressions SpdxDetect returned: each has
// text, the text survives being parsed again unchanged, no id is
// repeated inside one expression, and every id claimed known really is
// known. Unknown ids are allowed: they are reported, marked unknown.
func checkSpdxResults(t *testing.T, in string, results []Expression) {
	t.Helper()

	knownLicenses := knownSpdxIds()
	knownExceptions := knownSpdxExceptions()
	for _, expr := range results {
		checkSpdxExpression(t, in, expr)

		again := parseSpdxExpression(expr.Text)
		if again.Text != expr.Text || again.Malformed != expr.Malformed {
			t.Fatalf("SpdxDetect(%q): parsing the text %q again gave %q (malformed %v, was %v)",
				in, expr.Text, again.Text, again.Malformed, expr.Malformed)
		}

		checkSpdxExpressionIDs(t, in, "license", expr.Licenses, knownLicenses)
		checkSpdxExpressionIDs(t, in, "exception", expr.Exceptions, knownExceptions)
	}
}

// checkSpdxExpression checks one parsed expression in isolation.
func checkSpdxExpression(t *testing.T, in string, expr Expression) {
	t.Helper()

	if expr.Text == "" {
		t.Fatalf("SpdxDetect(%q) returned an expression with no text", in)
	}
	if !expr.Malformed {
		// A well-formed expression is normalised: single spaces, ids in
		// SPDX's spelling, nothing at either end.
		if expr.Text != collapseSpdxWhitespace(expr.Text) {
			t.Fatalf("SpdxDetect(%q): text %q is not normalised", in, expr.Text)
		}
	}
}

// checkSpdxExpressionIDs checks one list of ids from an expression: no
// id is repeated, and every id marked known is in the given set or is a
// LicenseRef reference.
func checkSpdxExpressionIDs(t *testing.T, in string, kind string, ids []ExpressionID, known map[string]bool) {
	t.Helper()

	seen := map[string]bool{}
	for _, id := range ids {
		if id.ID == "" {
			t.Fatalf("SpdxDetect(%q) returned an empty %s id", in, kind)
		}
		if id.Known && !known[id.ID] && !isKnownSpdxLicenseRef(id.ID) {
			t.Fatalf("SpdxDetect(%q) claims unknown %s id %q is known", in, kind, id.ID)
		}
		if seen[id.ID] {
			t.Fatalf("SpdxDetect(%q) returned duplicate %s id %q", in, kind, id.ID)
		}
		seen[id.ID] = true
	}
}

// checkSpdxExpressionProperties parses arbitrary text and checks the
// result is stable: parsing its own text again gives the same text and
// the same malformed flag. Used by the property tests and the fuzz
// target for the parser.
func checkSpdxExpressionProperties(t *testing.T, in string) {
	t.Helper()

	expr := parseSpdxExpression(in)
	if expr.Text == "" {
		return
	}
	checkSpdxExpression(t, in, expr)
	checkSpdxExpressionIDs(t, in, "license", expr.Licenses, knownSpdxIds())
	checkSpdxExpressionIDs(t, in, "exception", expr.Exceptions, knownSpdxExceptions())

	again := parseSpdxExpression(expr.Text)
	if again.Text != expr.Text || again.Malformed != expr.Malformed {
		t.Fatalf("parseSpdxExpression(%q) gave %q (malformed %v, was %v)",
			in, again.Text, again.Malformed, expr.Malformed)
	}
}

// licenceFileNames are ASCII licence-ish file names checked for case
// insensitivity in both the fuzz seeds and the property tests. Only ASCII:
// Go's Unicode case folding does not round-trip for some characters (the
// dotless i "ı" and the long s "ſ"), which the fuzz target skips.
func licenceFileNames() []string {
	return []string{
		"LICENSE",
		"license",
		"licence.md",
		"Licence-1.0.txt",
		"LicEnSe",
		"Licence",
		"COPYING",
		"copying.txt",
		"COPYRIGHT",
		"copyright",
		"NOTICE",
		"notice",
		"UNLICENSE",
		"Legal",
		"LEGAL",
		"gpl-3.0",
		"GPL-3.0",
		"bsd-2-clause.txt",
		"BSD-2-Clause.txt",
		"mit-L",
		"Apache",
		"com/example/Something.java",
		"com/example/LICENSE.java",
	}
}

// checkIsLicenceFileSameCase checks that IsLicenceFile gives the same
// answer for the lower and the upper case form of a name.
func checkIsLicenceFileSameCase(t *testing.T, in string) {
	t.Helper()
	lower := IsLicenceFile(strings.ToLower(in))
	upper := IsLicenceFile(strings.ToUpper(in))
	if lower != upper {
		t.Fatalf("IsLicenceFile differs by case: lower(%q) = %v, upper(%q) = %v", in, lower, in, upper)
	}
}

// binaryInput is the fixed set of isBinary inputs used by both the fuzz
// seeds and the property tests.
func binaryInput() [][]byte {
	return [][]byte{
		[]byte(""),
		[]byte("MIT License\n"),
		{0},
		{0x4d, 0x49, 0x54, 0, 0x0a},
		{0x80, 0x81, 0xff, 0xfe},
		[]byte(string([]byte{0xff, 0xfe, 0x00, 0x00}) + strings.Repeat("a", 1000)),
	}
}

// checkIsBinary checks isBinary against the only rule it has: true if and
// only if the input holds a null byte.
func checkIsBinary(t *testing.T, in []byte) {
	t.Helper()
	want := bytes.IndexByte(in, 0) != -1
	if got := isBinary(in); got != want {
		t.Fatalf("isBinary(%q) = %v, want %v", in, got, want)
	}
}

// similarityTextInput is the fixed set of Relation inputs used by both
// the fuzz seeds and the property tests. The last one was found by
// fuzzing: digits and repeated words that stress the concordances.
func similarityTextInput() []string {
	return []string{
		"",
		"the quick brown fox jumps over the lazy dog",
		"MIT License Permission is hereby granted",
		"Apache License Version 2.0 Apache License Version 2.0",
		"0 0 A A A 0 A A A 0",
		strings.Repeat("word ", 500),
		"\x80\x81\xff",
	}
}

// checkRelationProperties checks everything Relation must satisfy on one
// input split in half and turned into concordances: 0..1, never NaN,
// symmetric and self similarity 1.
func checkRelationProperties(t *testing.T, in string) {
	t.Helper()

	words := strings.Fields(LcCleanText(in))
	if len(words) > 1000 {
		words = words[:1000]
	}
	half := len(words) / 2
	con1 := BuildConcordance(words[:half])
	con2 := BuildConcordance(words[half:])

	// The plan allows tiny rounding for this check. Fuzzing found that
	// Relation can return 1.0000000000000002 (sqrt(x)*sqrt(x) rounding in
	// vectorspace.go), so the 0..1 bounds carry a 1e-9 epsilon.
	const eps = 1e-9
	r := Relation(con1, con2)
	if math.IsNaN(r) || r < -eps || r > 1+eps {
		t.Fatalf("Relation = %v which is not between 0 and 1", r)
	}
	reversed := Relation(con2, con1)
	if math.IsNaN(reversed) || reversed < -eps || reversed > 1+eps {
		t.Fatalf("Relation = %v which is not between 0 and 1", reversed)
	}
	if math.Abs(r-reversed) > 1e-9 {
		t.Fatalf("Relation not symmetric: %v vs %v", r, reversed)
	}

	// Self similarity of a non-empty concordance is exactly 1.
	if len(con1) > 0 && math.Abs(Relation(con1, con1)-1) > 1e-9 {
		t.Fatalf("Relation(con, con) != 1")
	}
}

// checkMatch checks everything the matcher's answer must satisfy: scores
// between 0 and 100 exactly, known ids, and the same answer twice. The
// score is a share of two lengths kept within 0 to 100 by clampScore, so
// it needs no epsilon: plan 2.5 tightened the old 60..100 window.
func checkMatch(t *testing.T, m *licenceMatcher, in string) {
	t.Helper()

	if len(in) > fuzzMaxGuessInput {
		in = in[:fuzzMaxGuessInput]
	}
	data := []byte(in)

	results := m.guess(data)
	again := m.guess(data)

	if len(results) != len(again) {
		t.Fatalf("guess is not deterministic: %d results then %d", len(results), len(again))
	}

	known := knownSpdxIds()
	for i, lic := range results {
		if math.IsNaN(lic.ScorePercentage) || lic.ScorePercentage < 0 || lic.ScorePercentage > 100 {
			t.Fatalf("guess score %v outside 0..100 (or NaN)", lic.ScorePercentage)
		}
		if lic.ScorePercentage != again[i].ScorePercentage {
			t.Fatalf("guess score not deterministic: %v then %v", lic.ScorePercentage, again[i].ScorePercentage)
		}
		if len(lic.LicenseIds) == 0 {
			t.Fatalf("guess returned a licence with no ids")
		}
		if len(lic.LicenseIds) != len(again[i].LicenseIds) {
			t.Fatalf("guess is not deterministic on ids")
		}
		for j, id := range lic.LicenseIds {
			if !known[id] {
				t.Fatalf("guess returned unknown id %q", id)
			}
			if again[i].LicenseIds[j] != id {
				t.Fatalf("guess is not deterministic on ids: %v then %v", lic.LicenseIds, again[i].LicenseIds)
			}
		}
	}
}

// guessSeedTexts are the real licence texts used as examples by both the
// matcher fuzz seeds and the property tests: the repository licence and
// the first stored text of each of several database licences.
func guessSeedTexts() []string {
	texts := []string{}

	// The repository licence: one long real text.
	if data, err := readFirstBytes("../LICENSE", fuzzMaxGuessInput); err == nil {
		texts = append(texts, string(data))
	}

	// Licence texts straight from the matcher's database.
	for _, id := range []string{
		"MIT", "ISC", "BSD-2-Clause", "BSD-3-Clause",
		"Zlib", "0BSD", "Unlicense", "JSON",
	} {
		if text, ok := databaseText(id); ok {
			texts = append(texts, fuzzTruncate(text))
		}
	}

	return texts
}

// databaseText returns the first stored text of the licence carrying the
// given id, joined back into words, from the shared matcher's records.
func databaseText(id string) (string, bool) {
	for _, rec := range sharedMatcher().recs {
		for _, lid := range rec.ids {
			if lid == id && len(rec.texts) > 0 {
				return strings.Join(rec.texts[0].plain, " "), true
			}
		}
	}
	return "", false
}

func fuzzTruncate(s string) string {
	if len(s) > fuzzMaxGuessInput {
		return s[:fuzzMaxGuessInput]
	}
	return s
}

func readFirstBytes(path string, max int) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) > max {
		data = data[:max]
	}
	return data, nil
}

// The checks below cover the code the original targets never reached:
// Detector.Detect end to end, the notice matcher, the alignment in
// matcher_align.go, a file holding several licences, and every Formatter
// over odd results. They are shared, as above, between the fuzz targets
// and the property tests in properties_test.go.

// sharedDetector is the one Detector the Detect target uses, so the
// licence data is loaded once per process, as for the matcher.
var sharedDetector = sync.OnceValue(NewDetector)

// fuzzMaxDetectInput is the most content the end-to-end Detect target
// hands over: 64 KB, the size the plan asks the time bound to hold for.
const fuzzMaxDetectInput = 64 * 1024

// detectTimeBound is how long one Detect of fuzzMaxDetectInput may take.
// It is generous on purpose: the point is to catch a hang or a blow-up,
// not to measure. A 64 KB file takes a few hundred milliseconds.
const detectTimeBound = 30 * time.Second

// fuzzMaxAlignWords keeps the alignment targets small: align and lcsDiff
// are quadratic in the word lists.
const fuzzMaxAlignWords = 200

// noticeMethods are the methods a short notice or a name read from prose
// earns: the ones the plan caps, because a claim is not a text. A match
// made from a licence text scores as it likes.
var noticeMethods = map[string]bool{
	MatchTypeNotice:       true,
	MatchTypeReadmeNotice: true,
	MatchTypeReadmeName:   true,
}

// checkLicences checks one list of the matcher's answers, through
// checkMatches.
func checkLicences(t *testing.T, res []License, what string, cap float64) {
	t.Helper()
	checkMatches(t, licencesAsMatches(res), what, cap)
}

// licencesAsMatches views the matcher's answers as the matches the
// detector reports, so both go through one set of checks.
func licencesAsMatches(res []License) []Match {
	out := make([]Match, 0, len(res))
	for _, l := range res {
		out = append(out, Match{LicenseIDs: l.LicenseIds, Score: l.ScorePercentage, Method: l.MatchType})
	}
	return out
}

// checkMatches checks one list of matches: every score is a real number
// in 0..100, every match has ids, every id is known, no id repeats inside
// one match and none repeats anywhere in the list, and no method is
// empty. cap, when positive, is the most a match made from a short notice
// or a name read from prose may score: the cap is the plan's on a claim,
// not on a licence text a file really holds.
func checkMatches(t *testing.T, res []Match, what string, cap float64) {
	t.Helper()

	known := knownSpdxIds()
	seen := map[string]bool{}
	for i, lic := range res {
		if math.IsNaN(lic.Score) || lic.Score < 0 || lic.Score > 100 {
			t.Fatalf("%s: match %d has score %v outside 0..100 (or NaN)", what, i, lic.Score)
		}
		if cap > 0 && noticeMethods[lic.Method] && lic.Score > cap {
			t.Fatalf("%s: match %d scores %v over the cap %v", what, i, lic.Score, cap)
		}
		if len(lic.LicenseIDs) == 0 {
			t.Fatalf("%s: match %d has no ids", what, i)
		}
		if lic.Method == "" {
			t.Fatalf("%s: match %d has no method", what, i)
		}
		matchSeen := map[string]bool{}
		for _, id := range lic.LicenseIDs {
			if !known[id] {
				t.Fatalf("%s: match %d returned unknown id %q", what, i, id)
			}
			if matchSeen[id] {
				t.Fatalf("%s: match %d repeats id %q", what, i, id)
			}
			matchSeen[id] = true
		}
		for _, id := range lic.LicenseIDs {
			if seen[id] {
				t.Fatalf("%s: id %q appears in more than one match: %v", what, id, res)
			}
			seen[id] = true
		}
	}
}

// checkDetect checks everything Detector.Detect must hold for one file:
// it answers in time, the kind it reports matches KindOf and the
// content, the matches
// are sound, and the same call twice gives the same answer.
func checkDetect(t *testing.T, d *Detector, filename string, content []byte) {
	t.Helper()

	if len(content) > fuzzMaxDetectInput {
		content = content[:fuzzMaxDetectInput]
	}

	start := time.Now()
	got := d.Detect(filename, content)
	elapsed := time.Since(start)
	if elapsed > detectTimeBound {
		t.Fatalf("Detect(%q, %d bytes) took %v, over the %v bound",
			filename, len(content), elapsed, detectTimeBound)
	}

	// A licence-named file is a licence file only with licence content:
	// an empty, whitespace-only or word-less file is not one (see
	// Detector.Detect).
	if want := KindOf(filename) == KindLicence && LcCleanText(string(content)) != ""; got.LicenceFile != want {
		t.Fatalf("Detect(%q, %d bytes): LicenceFile = %v, kind %v with cleaned text %q says %v",
			filename, len(content), got.LicenceFile, KindOf(filename), LcCleanText(string(content)), want)
	}

	checkMatches(t, got.Matches, fmt.Sprintf("Detect(%q)", filename), 0)
	checkMatchLines(t, filename, string(content), got.Matches)
	checkSpdxResults(t, string(content), got.Expressions)

	// When a valid expression was read, those ids are the whole answer.
	ids, valid := spdxMatches(got.Expressions, nil)
	if valid {
		for _, m := range got.Matches {
			if m.Method != MatchTypeSpdx || m.Score != 100 {
				t.Fatalf("Detect(%q): a valid SPDX expression was found, yet a match scores %v by %q",
					filename, m.Score, m.Method)
			}
		}
		if len(got.Matches) != len(ids) {
			t.Fatalf("Detect(%q): %d matches for %d ids of a valid expression: %v vs %+v",
				filename, len(got.Matches), len(ids), got.Matches, ids)
		}
	}
	// SPDX lines are read in every file, whatever the kind.
	for _, e := range got.Expressions {
		if e.Text == "" {
			t.Fatalf("Detect(%q): an expression with no text", filename)
		}
	}

	again := d.Detect(filename, content)
	if !reflect.DeepEqual(got, again) {
		t.Fatalf("Detect(%q) is not deterministic:\n%+v\n%+v", filename, got, again)
	}
}

// checkMatchLines checks every match that names lines: both lines are
// given together, 1-based and in order, and inside the content. A match
// with no lines says so with 0, 0.
func checkMatchLines(t *testing.T, filename, content string, matches []Match) {
	t.Helper()
	nLines := 1 + strings.Count(content, "\n")
	for i, m := range matches {
		if m.StartLine == 0 && m.EndLine == 0 {
			continue
		}
		if m.StartLine < 1 || m.EndLine < m.StartLine || m.EndLine > nLines {
			t.Fatalf("Detect(%q): match %d has lines %d..%d, want inside 1..%d",
				filename, i, m.StartLine, m.EndLine, nLines)
		}
	}
}

// detectFileNames are the file names the Detect target seeds with: one
// of each kind, and the odd names a hostile tree could hold.
func detectFileNames() []string {
	return []string{
		"LICENSE", "licence.txt", "COPYING", "LICENSE.MIT", "GPL-3.0",
		"README", "README.md", "readme.rst",
		"main.go", "src/vendor/example/LICENSE.go", "notes.txt",
		"", "a/b/../LICENSE", "..\\LICENSE", "LICENSE\x00.txt",
		strings.Repeat("deep/", 20) + "COPYING",
	}
}

// detectContents are the contents the Detect target seeds with: SPDX
// lines, real licence texts, a comment block, a README claim, binary and
// invalid bytes.
func detectContents() []string {
	texts := []string{
		"",
		"SPDX-License-Identifier: MIT\n",
		"// SPDX-License-Identifier: (MIT OR Apache-2.0)\nmore text\n",
		"/*\n * Copyright 2026 Someone. Licensed under the Apache License, Version 2.0\n */\n",
		"# My project\n\nThis project is released under the MIT License.\n",
		"\x80\x81\xff\xfe binary",
		string([]byte{0, 1, 2, 3}),
		strings.Repeat("SPDX-License-Identifier: MIT\n", 100),
	}
	for _, id := range []string{"MIT", "GPL-3.0", "BSD-3-Clause"} {
		if text, ok := databaseText(id); ok {
			texts = append(texts, fuzzTruncate(text))
		}
	}
	return texts
}

// checkNotice checks the two notice answers of plan 2.6 on one input: a
// README and a source comment. A README notice scores at most 60 and a
// source comment notice at most 90.
func checkNotice(t *testing.T, m *licenceMatcher, in string) {
	t.Helper()

	if len(in) > fuzzMaxGuessInput {
		in = in[:fuzzMaxGuessInput]
	}
	data := []byte(in)

	readme := m.guessReadme(data)
	checkLicences(t, readme, "guessReadme", readmeNoticeScore)

	comment := m.guessSourceComment(data)
	checkLicences(t, comment, "guessSourceComment", 90)

	// Both are pure functions of their input.
	if !sameLicences(readme, m.guessReadme(data)) {
		t.Fatalf("guessReadme is not deterministic: %v then %v", readme, m.guessReadme(data))
	}
	if !sameLicences(comment, m.guessSourceComment(data)) {
		t.Fatalf("guessSourceComment is not deterministic: %v then %v", comment, m.guessSourceComment(data))
	}
}

// noticeSeeds are the inputs the notice target seeds with: short notices
// in a comment, a README that names licences by name, and a licence text
// pasted into a comment.
func noticeSeeds() []string {
	texts := []string{
		"// Copyright 2026 Someone\n// SPDX-License-Identifier: MIT\n",
		"/* Permission is hereby granted, free of charge, to any person obtaining a copy\n   of this software ... */\n",
		"# Project\n\nReleased under the Apache License, Version 2.0.\n\nSee LICENSE.\n",
		"# Project\n\nLicense: MIT\n",
		"/*\n" + strings.Repeat("THE SOFTWARE IS PROVIDED \"AS IS\", WITHOUT WARRANTY OF ANY KIND.\n", 40) + "*/\n",
		"", "\x80\x81\xff", string([]byte{0}),
	}
	if text, ok := databaseText("MIT"); ok {
		texts = append(texts, "/*\n"+fuzzTruncate(text)+"\n*/\n")
	}
	return texts
}

// checkAlign checks the alignment of matcher_align.go: a span it reports
// lies inside the file, the overlap counts words that are there, and the
// same call twice gives the same answer.
func checkAlign(t *testing.T, file, lic []string) {
	t.Helper()

	idx := trigramIndex(file)
	start, end, overlap, ok := align(idx, file, lic)
	if ok {
		if start < 0 || end > len(file) || end < start {
			t.Fatalf("align returned the span [%d,%d) of a file of %d words", start, end, len(file))
		}
		if overlap < 0 || overlap > len(lic) || overlap > end-start {
			t.Fatalf("align returned an overlap of %d for %d licence words in a span of %d",
				overlap, len(lic), end-start)
		}
	}
	start2, end2, overlap2, ok2 := align(trigramIndex(file), file, lic)
	if start != start2 || end != end2 || overlap != overlap2 || ok != ok2 {
		t.Fatalf("align is not deterministic: %d,%d,%d,%v then %d,%d,%d,%v",
			start, end, overlap, ok, start2, end2, overlap2, ok2)
	}
}

// checkLcsDiff checks the longest common subsequence of lcsDiff: the two
// index lists are the same length, strictly increasing and inside their
// lists, and the words they point at are equal.
func checkLcsDiff(t *testing.T, a, b []string) {
	t.Helper()

	am, bm := lcsDiff(a, b)
	if len(am) != len(bm) {
		t.Fatalf("lcsDiff returned %d indexes into a and %d into b", len(am), len(bm))
	}
	lastA, lastB := -1, -1
	for i := range am {
		if am[i] <= lastA {
			t.Fatalf("lcsDiff indexes into a are not strictly increasing: %v", am)
		}
		if bm[i] <= lastB {
			t.Fatalf("lcsDiff indexes into b are not strictly increasing: %v", bm)
		}
		if am[i] < 0 || am[i] >= len(a) || bm[i] < 0 || bm[i] >= len(b) {
			t.Fatalf("lcsDiff returned an index outside its list: %v, %v", am, bm)
		}
		if a[am[i]] != b[bm[i]] {
			t.Fatalf("lcsDiff matched %q with %q", a[am[i]], b[bm[i]])
		}
		lastA, lastB = am[i], bm[i]
	}
}

// alignWords turns fuzz text into word lists of a size align can take.
func alignWords(in string, limit int) []string {
	words := strings.Fields(in)
	if len(words) > limit {
		words = words[:limit]
	}
	return words
}

// alignSeeds are the word lists the alignment target seeds with.
func alignSeeds() []string {
	texts := append([]string{
		"",
		"the quick brown fox jumps over the lazy dog",
		strings.Repeat("a ", 300),
		"a b a b a b a b a b a b",
	}, similarityTextInput()...)
	if text, ok := databaseText("MIT"); ok {
		texts = append(texts, fuzzTruncate(text))
	}
	if text, ok := databaseText("Apache-2.0"); ok {
		texts = append(texts, fuzzTruncate(text))
	}
	return texts
}

// checkMultipleLicences checks a file built to hold several licences, the
// repeat loop of plan 2.7: the input picks which texts, in which order,
// with which separators and how much prose between them, and every
// licence found must be sound with no id reported twice.
func checkMultipleLicences(t *testing.T, m *licenceMatcher, in []byte) {
	t.Helper()

	if len(in) > fuzzMaxGuessInput {
		in = in[:fuzzMaxGuessInput]
	}

	texts := multipleLicenceTexts()
	if len(texts) == 0 {
		t.Skip("no licence texts in the database")
	}

	// Build the file the input describes: a licence, a separator and a
	// little prose, repeated until the input runs out.
	var b strings.Builder
	seps := []string{"\n", "\n\n", " ", "/* a comment */", "\r\n", ""}
	round := 0
	for b.Len() < fuzzMaxGuessInput && (len(in) == 0 || in[round%len(in)] != 0) {
		b.WriteString(texts[(round+round/7)%len(texts)])
		if b.Len() >= fuzzMaxGuessInput {
			break
		}
		sep := seps[round%len(seps)]
		if len(in) > 0 {
			sep = seps[int(in[round%len(in)])%len(seps)]
		}
		b.WriteString(sep)
		if len(in) > 0 {
			// Some prose of the input, so the licences are not back to
			// back and the repeat loop has leftovers to work on.
			b.Write(in[round%len(in) : min(len(in), round%len(in)+32)])
			b.WriteString(" ")
		}
		round++
		if round > 4*len(texts)*len(seps) {
			break
		}
	}

	res := m.guess([]byte(b.String()))
	checkLicences(t, res, "a file holding several licences", 0)
	if again := m.guess([]byte(b.String())); !sameLicences(res, again) {
		t.Fatalf("guess is not deterministic on a file holding several licences: %v then %v", res, again)
	}
}

// multipleLicenceTexts returns the database texts the several-licences
// target builds its files from, cut so a file holds several of them.
func multipleLicenceTexts() []string {
	var texts []string
	for _, id := range []string{"MIT", "ISC", "BSD-3-Clause", "Apache-2.0", "Zlib", "GPL-3.0"} {
		if text, ok := databaseText(id); ok {
			texts = append(texts, fuzzTruncate(text))
		}
	}
	return texts
}

// The Formatter target: results built from fuzz bytes, then every format
// written and its output read back.

// fuzzFormatterPathParts are the odd file names the target builds its
// results from: a licence, a README, a deep path, and the hostile names
// no terminal or parser survives unquoted.
var fuzzFormatterPathParts = []string{
	"LICENSE",
	"readme.md",
	"src/vendor/example/main.go",
	"weird\nname.go",
	`quote"x,comma.txt`,
	"nul\x00byte.txt",
	"\x80\x81\xff not utf8",
	`back\slash.go`,
	"../escape.go",
	strings.Repeat("deep/", 10) + "COPYING",
	"",
	"\t tabbed.txt",
}

// fuzzFormatterIDSets are the id lists a match may carry: none, one,
// several of one record, and an id lc does not know.
var fuzzFormatterIDSets = [][]string{
	nil,
	{},
	{"MIT"},
	{"GPL-3.0", "GPL-3.0-or-later"},
	{"FooBar-9"},
	{"MIT", "MIT"},
}

// fuzzFormatterMethods are the match methods, one of every constant.
var fuzzFormatterMethods = []string{
	MatchTypeSpdx, MatchTypeText, MatchTypeVector, MatchTypeAmbiguous,
	MatchTypeNotice, MatchTypeReadmeNotice, MatchTypeReadmeName, "",
}

// fuzzFormatterResults builds the report a fuzz run formats: the bytes
// pick the file names, the matches, the expressions and the flags, so the
// same input always gives the same report.
func fuzzFormatterResults(in []byte) []FileResult {
	n := 1
	if len(in) > 0 {
		n = len(in) % 4
	}
	results := make([]FileResult, 0, n)
	for i := range n {
		r := FileResult{}
		// The name: one part, then some of the raw bytes as a suffix.
		r.Path = fuzzFormatterPathParts[(i*5)%len(fuzzFormatterPathParts)]
		if len(in) > 0 {
			start := (i * 3) % len(in)
			r.Path += string(in[start:min(len(in), start+8)])
		}

		flags := byte(0)
		if len(in) > 0 {
			flags = in[(i*7)%len(in)]
		}
		r.LicenceFile = KindOf(r.Path) == KindLicence
		r.Binary = flags&1 != 0
		r.NotRegular = flags&2 != 0
		r.Truncated = flags&4 != 0
		if flags&8 != 0 {
			r.Err = errors.New("permission denied")
		}
		if flags&16 != 0 {
			r.MD5 = fmt.Sprintf("%032x", flags)
			r.SHA1 = fmt.Sprintf("%040x", flags)
			r.SHA256 = fmt.Sprintf("%064x", flags)
		}

		// Up to two matches, from the id sets and the methods above.
		count := int(flags>>4) % 3
		for j := range count {
			ids := fuzzFormatterIDSets[(i+j)%len(fuzzFormatterIDSets)]
			method := fuzzFormatterMethods[(i*2+j)%len(fuzzFormatterMethods)]
			score := float64((int(flags)+j*37)%201) / 2
			r.Matches = append(r.Matches, Match{
				LicenseIDs: slices.Clone(ids),
				Score:      score,
				Method:     method,
			})
		}

		// An expression when the bytes say so, parsed from raw text.
		if flags&32 != 0 {
			text := "SPDX-License-Identifier: "
			if len(in) > 0 {
				start := (i * 11) % len(in)
				text += string(in[start:min(len(in), start+40)])
			}
			r.Expressions = append(r.Expressions, parseSpdxExpression(strings.TrimSpace(text)))
		}
		results = append(results, r)
	}
	return results
}

// checkFormatters checks every Formatter over one report: it writes
// without an error and its output can be read back, and the report it was
// given holds what the formatters promise: results sorted by path and no
// id reported twice for one file.
func checkFormatters(t *testing.T, in []byte) {
	t.Helper()

	checkFormattedReport(t, NewReport(fuzzFormatterResults(in)))
}

// checkFormattedReport checks one report through every Formatter: the
// report holds what the formatters promise and every format writes and
// reads back.
func checkFormattedReport(t *testing.T, report Report) {
	t.Helper()

	sorted := slices.Clone(report.Results)
	slices.SortFunc(sorted, func(a, b FileResult) int { return strings.Compare(a.Path, b.Path) })
	if !reflect.DeepEqual(report.Results, sorted) {
		t.Fatalf("NewReport did not sort the results by path: %v", report.Results)
	}

	for _, name := range FormatNames() {
		for _, options := range []FormatOptions{{}, {Inherit: true}, {PackageName: "pkg", PackageRoot: "."}} {
			formatter, err := NewFormatter(name, options)
			if err != nil {
				t.Fatalf("NewFormatter(%q): %v", name, err)
			}
			var buf bytes.Buffer
			if err := formatter.Format(&buf, report); err != nil {
				t.Fatalf("%s: Format returned %v", name, err)
			}
			checkFormatted(t, name, buf.String(), report)
		}
	}
}

// checkFormatted reads one format's output back: the JSON formats are
// parsed into their own shapes, the CSV into rows, and the two plain
// formats are only checked for the characters that must not reach a
// terminal unquoted.
func checkFormatted(t *testing.T, name, out string, report Report) {
	t.Helper()

	switch name {
	case "json":
		var parsed []jsonFile
		if err := json.Unmarshal([]byte(out), &parsed); err != nil {
			t.Fatalf("json: the output does not parse: %v\n%s", err, firstLines(out, 5))
		}
		if len(parsed) != len(report.Results) {
			t.Fatalf("json: %d entries for %d results", len(parsed), len(report.Results))
		}
		for i, got := range parsed {
			want := report.Results[i]
			// encoding/json cannot carry invalid UTF-8: it writes
			// every invalid byte as one replacement character.
			if gotPath := jsonPath(want.Path); got.Path != gotPath {
				t.Fatalf("json: entry %d is %q, want %q", i, got.Path, gotPath)
			}
			if got.Matches == nil || got.Expressions == nil || got.Inherited == nil {
				t.Fatalf("json: entry %d holds null instead of []", i)
			}
			if len(got.Matches) != len(want.Matches) {
				t.Fatalf("json: entry %d holds %d matches, want %d", i, len(got.Matches), len(want.Matches))
			}
			for j, m := range got.Matches {
				if m.LicenseIDs == nil {
					t.Fatalf("json: entry %d match %d holds null ids", i, j)
				}
				// Scores are rounded to four decimal places.
				wantScore := math.Round(want.Matches[j].Score*10000) / 10000
				if math.IsNaN(m.Score) || m.Score != wantScore {
					t.Fatalf("json: entry %d match %d scores %v, want %v", i, j, m.Score, want.Matches[j].Score)
				}
			}
		}

	case "csv":
		rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
		if err != nil {
			t.Fatalf("csv: the output does not parse: %v\n%s", err, firstLines(out, 5))
		}
		if len(rows) != len(report.Results)+1 {
			t.Fatalf("csv: %d rows for %d results and a header", len(rows), len(report.Results))
		}
		if !slices.Equal(rows[0], csvHeader) {
			t.Fatalf("csv: header is %v, want %v", rows[0], csvHeader)
		}
		for i, row := range rows[1:] {
			if len(row) != len(csvHeader) {
				t.Fatalf("csv: row %d holds %d fields, want %d", i, len(row), len(csvHeader))
			}
			want := report.Results[i]
			// encoding/csv writes a CRLF inside a field as it is and
			// reads it back as a line feed, the usual CSV
			// normalisation.
			if gotPath := strings.ReplaceAll(want.Path, "\r\n", "\n"); row[0] != gotPath {
				t.Fatalf("csv: row %d is %q, want %q", i, row[0], gotPath)
			}
			// The two licence columns hold one entry per match, and the
			// confidence column the same number again.
			for col, want := range map[int]int{1: len(want.Matches), 2: len(want.Matches)} {
				got := 0
				if row[col] != "" {
					got = len(strings.Split(row[col], "; "))
				}
				if got != want {
					t.Fatalf("csv: row %d column %d holds %d entries, want %d (%q)", i, col, got, want, row[col])
				}
			}
		}

	case "spdx-json":
		var doc spdxDocument
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("spdx-json: the output does not parse: %v\n%s", err, firstLines(out, 5))
		}
		if doc.SPDXID == "" || doc.Namespace == "" || len(doc.Packages) != 1 {
			t.Fatalf("spdx-json: the document is missing its head: %+v", doc)
		}
		seen := map[string]bool{}
		for _, f := range doc.Files {
			if f.SPDXID == "" || f.FileName == "" {
				t.Fatalf("spdx-json: a file has no name or no SPDXID: %+v", f)
			}
			if seen[f.SPDXID] {
				t.Fatalf("spdx-json: SPDXID %q is used twice", f.SPDXID)
			}
			seen[f.SPDXID] = true
			if len(f.LicenseInfoInFiles) == 0 {
				t.Fatalf("spdx-json: file %q states no licence at all, not even NONE", f.FileName)
			}
		}

	case "spdx":
		// Every line is a field or a blank one, the keys the
		// specification demands are there and filled, and no free text
		// can have started a new line to forge a field.
		fields := map[string]int{}
		for i, line := range strings.Split(out, "\n") {
			if line == "" {
				continue
			}
			key, _, ok := strings.Cut(line, ": ")
			if !ok || key == "" {
				t.Fatalf("spdx: line %d is not a field: %q", i, line)
			}
			for _, r := range key {
				if r < 0x20 || r == 0x7f {
					t.Fatalf("spdx: line %d has a control character in its key: %q", i, key)
				}
			}
			fields[key]++
		}
		// The head of the document is lc's own, never taken from a
		// file, so it is always there and always filled.
		for _, key := range []string{"SPDXVersion", "DataLicense", "SPDXID", "DocumentNamespace", "Creator", "Created"} {
			if fields[key] == 0 {
				t.Fatalf("spdx: no %s field in the document:\n%s", key, firstLines(out, 8))
			}
		}

	default:
		// tabular and summary: no control character may reach the
		// screen from a file name or an expression, and no line may run
		// on to the next.
		for i := 0; i < len(out); i++ {
			c := out[i]
			if c == '\n' {
				continue
			}
			if c < 0x20 || c == 0x7f {
				t.Fatalf("%s: output holds the control byte %#x at %d:\n%q", name, c, i, firstLines(out, 5))
			}
		}
	}
}

// jsonPath returns the path as encoding/json writes it back: the string
// itself when it is valid UTF-8, and with every invalid byte replaced by
// one U+FFFD when it is not, which is what the encoder does.
func jsonPath(p string) string {
	if utf8.ValidString(p) {
		return p
	}
	var b strings.Builder
	for i := 0; i < len(p); {
		r, size := utf8.DecodeRuneInString(p[i:])
		if r == utf8.RuneError && size <= 1 {
			b.WriteRune(utf8.RuneError)
			i++
			continue
		}
		b.WriteString(p[i : i+size])
		i += size
	}
	return b.String()
}

// firstLines returns the first n lines of s, for a failure message.
func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}

// formatterSeeds are the byte strings the Formatter target seeds with.
func formatterSeeds() [][]byte {
	return [][]byte{
		nil,
		{0},
		{1, 2, 3},
		[]byte("MIT"),
		[]byte("SPDX-License-Identifier: MIT AND FooBar-9"),
		[]byte("weird\r\nname\x00with\x80\xff bytes"),
		bytes.Repeat([]byte("\x20\x41"), 64),
	}
}

// multipleSeeds are the inputs the several-licences target seeds with.
func multipleSeeds() []string {
	return []string{
		"", "MIT", "\n", "MIT\n\nISC\n",
		"SPDX-License-Identifier: MIT AND ISC\n",
		strings.Repeat("MIT\n", 200),
	}
}

// The table layout checks: the tabular formatter must keep the table
// aligned and safe whatever a file name is, so a report holding one odd
// name is written in both layouts and measured. Shared by the fuzz target
// FuzzTableLayout and the property tests, as everything above is.

// tableLayout is the fixed column layout of one of the two tables, as
// format_tabular.go builds them: the total width in display columns, the
// widths of the path and licence columns, and the gap between the
// columns. The narrow table has no Note column and two-column gaps; the
// wide one has its Note column of wideNoteWidth and single spaces.
type tableLayout struct {
	what             string
	width, pathWidth int
	licenceWidth     int
	gap              string
}

// tableLayouts are the two layouts of the tabular formatter, keyed the
// way FormatOptions is: the default 79-column table and the 109-column
// --wide table with its Note column.
func tableLayouts() []tableLayout {
	return []tableLayout{
		{what: "narrow", width: narrowWidth, pathWidth: narrowPathWidth,
			licenceWidth: narrowLicenceWidth, gap: "  "},
		{what: "wide", width: wideWidth, pathWidth: widePathWidth,
			licenceWidth: wideLicenceWidth, gap: " "},
	}
}

// tableSeedPaths are the file names held in internal/detect/testdata/unicode,
// written out as literals so the seeds do not depend on the directory.
var tableSeedPaths = []string{
	"internal/detect/testdata/unicode/cafe\u0301 combining.md",
	"internal/detect/testdata/unicode/\u00E9 composed.md",
	"internal/detect/testdata/unicode/\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431\u0431.md",
	"internal/detect/testdata/unicode/\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C\u046C.md",
	"internal/detect/testdata/unicode/\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587\u4E2D\u6587.md",
	"internal/detect/testdata/unicode/\U0001F1EF\U0001F1F5flag.md",
	"internal/detect/testdata/unicode/\U0001F468\u200D\U0001F469\u200D\U0001F467\u200D\U0001F466family.md",
}

// tableSeedNames are the further file names the table seeds are built
// from: a lone regional indicator, a ZWJ family, a subdivision flag of
// emoji tag characters, a combining mark and a ZWJ on their own, a name
// that is not valid UTF-8, a tab, the empty name, and two names far too
// wide for either column.
var tableSeedNames = []string{
	"\U0001F1EF",
	"\U0001F468\u200D\U0001F469\u200D\U0001F467\u200D\U0001F466",
	"\U0001F3F4\U000E0067\U000E0062\U000E0073\U000E0063\U000E0074\U000E007F",
	"\u0301abc",
	"\u200D",
	"\u2764\uFE0F.md",
	"\u4E2D",
	strings.Repeat("\u4E2D\u6587", 60),
	strings.Repeat("\U0001F1EF\U0001F1F5", 40),
	"rlo\u202Eevil.txt",
	"esc\x1b[31m.txt",
	"\xff\xfe bad",
	"tab\tname",
	"",
	strings.Repeat("a", 300),
}

// tableSeedIDs are the licence cells the table seeds carry: a short id,
// no id at all, an id with an exception, one that is not ASCII, a flag,
// and one wider than the licence column of both tables.
var tableSeedIDs = []string{
	"MIT",
	"",
	"GPL-2.0-only WITH Classpath-exception-2.0",
	"\u4E2D\u6587-1.0",
	"\U0001F1EF\U0001F1F5",
	strings.Repeat("X", 80),
}

// tableLayoutSeeds returns every (path, id) pair the table target and the
// property test run over: every seed name with every seed id, plus the
// two ids the fuzzer found reaching the table raw, a NUL byte and an
// invalid UTF-8 byte, the pair the fuzzer found merging into the cell
// before it, and names and ids that start with a combining mark, a
// joiner or an emoji modifier.
func tableLayoutSeeds() [][2]string {
	out := [][2]string{
		{"0", "\x00"},
		{"0", "\xd6"},
		// The pair the fuzzer found before safePath quoted text that
		// joins the cell before it, and pairs of a name and an id that
		// each start with a combining mark, a joiner or an emoji
		// modifier.
		{"00000000000000000000000\x83000000000\U0001F1EF\U0001F1F500", "\u05A4"},
		{"0", "\u0301"},
		{"\u0301x", "MIT"},
		{"0", "\u200D"},
		{"0", "\U0001F3FB"},
	}
	for _, path := range append(append([]string{}, tableSeedPaths...), tableSeedNames...) {
		for _, id := range tableSeedIDs {
			out = append(out, [2]string{path, id})
		}
	}
	return out
}

// checkTableLayout writes a report holding the file name path over both
// table layouts and checks it: the output is valid UTF-8 with no control
// character loose in it, every rule, the header and every row is exactly
// the table width, the counts lines are no wider, and the licence cell
// starts at the same column in every row. It also measures the helpers
// the table builds its cells with on the name and on the id.
func checkTableLayout(t *testing.T, path, id string) {
	t.Helper()

	results := []FileResult{
		{Path: path, Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
		}}},
		{Path: "plain.md", Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
		}}},
	}
	if id != "" {
		results = append(results, FileResult{Path: "other/x.go", Detection: Detection{Matches: []Match{
			{LicenseIDs: []string{id}, Score: 100, Method: MatchTypeSpdx},
		}}})
	}

	// One report for both layouts. NewReport sorts the results by path,
	// which is the order the rows come out in.
	report := NewReport(results)
	for _, layout := range tableLayouts() {
		formatter, err := NewFormatter("tabular", FormatOptions{Wide: layout.what == "wide"})
		if err != nil {
			t.Fatalf("NewFormatter(%q, wide %v): %v", "tabular", layout.what == "wide", err)
		}
		var buf bytes.Buffer
		if err := formatter.Format(&buf, report); err != nil {
			t.Fatalf("%s table for %q: Format returned %v", layout.what, path, err)
		}
		checkTableOutput(t, layout, buf.String(), report.Results, path, id)
	}

	// The table shortens safePath(path) and shows the ids of the matches
	// as they are, so both go through the helpers on their own.
	checkFitHelpers(t, safePath(path))
	if id != "" {
		// The table only ever hands the width helpers text that went
		// through safePath (matchDisplay does it), so that is the input
		// to hold them to.
		checkFitHelpers(t, safePath(id))
	}
}

// checkTableOutput checks one layout's table of the report, line by line
// as writeFramed writes it: the rule, the header, the rule, one line per
// row, the rule, the counts line wrapped inside the rules, and the final
// rule.
func checkTableOutput(t *testing.T, layout tableLayout, out string, results []FileResult, path, id string) {
	t.Helper()

	what := fmt.Sprintf("%s table for %q with id %q", layout.what, path, id)

	if !utf8.ValidString(out) {
		t.Fatalf("%s: the output is not valid UTF-8:\n%q", what, firstLines(out, 5))
	}
	// A hostile name must arrive quoted, never raw: no C0 or C1 control
	// may reach the screen. DEL (0x7f) is outside both ranges and the
	// bidi controls are what safePath forces quoting for, so neither is
	// counted here; a bidi control in the output would still be caught
	// by checkFitHelpers quoting the name.
	for pos, r := range out {
		if isTableForbiddenRune(r) {
			t.Fatalf("%s: the output holds the control %U at byte %d:\n%q",
				what, r, pos, firstLines(out, 5))
		}
	}

	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	nRows := len(results)
	// writeFramed: rule, header, rule, rows, rule, counts lines, rule.
	if len(lines) < 6+nRows {
		t.Fatalf("%s: %d lines for a table of %d rows:\n%s", what, len(lines), nRows, firstLines(out, 12))
	}

	rule := layoutRule(layout)
	for _, i := range []int{0, 2, 3 + nRows, len(lines) - 1} {
		if got := displayWidth(lines[i]); got != layout.width {
			t.Fatalf("%s: line %d is a rule of %d display columns, want %d:\n%q",
				what, i, got, layout.width, firstLines(lines[i], 2))
		}
		if lines[i] != rule {
			t.Fatalf("%s: line %d is %q, want the rule %q", what, i, firstLines(lines[i], 1), rule)
		}
	}

	header := lines[1]
	if got := displayWidth(header); got != layout.width {
		t.Fatalf("%s: the header is %d display columns, want %d:\n%q", what, got, layout.width, header)
	}
	// The column the licence cell has to start at: where "Licence" sits
	// in the header, measured in display columns.
	sep := layout.gap
	hIdx := strings.Index(header, "Licence")
	if hIdx < 0 {
		t.Fatalf("%s: the header holds no Licence column:\n%q", what, header)
	}
	licenceCol := displayWidth(header[:hIdx])

	for i, r := range results {
		row := lines[3+i]
		if got := displayWidth(row); got != layout.width {
			t.Fatalf("%s: row %d (%q) is %d display columns, want %d:\n%q",
				what, i, r.Path, got, layout.width, firstLines(row, 2))
		}
		// The row starts with the path cell, padded to its column, and
		// then the gap: the licence cell begins after both.
		cell := padRight(shortenPath(safePath(r.Path), layout.pathWidth), layout.pathWidth)
		if !strings.HasPrefix(row, cell+sep) {
			t.Fatalf("%s: row %d does not start with its path cell %q + %q:\n%q",
				what, i, firstLines(cell, 2), sep, firstLines(row, 2))
		}
		if got := displayWidth(cell + sep); got != licenceCol {
			t.Fatalf("%s: row %d (%q) puts its licence cell at column %d, the header at %d",
				what, i, r.Path, got, licenceCol)
		}
	}

	for i, line := range lines[4+nRows : len(lines)-1] {
		if got := displayWidth(line); got > layout.width {
			t.Fatalf("%s: counts line %d is %d display columns, over %d:\n%q",
				what, i, got, layout.width, firstLines(line, 2))
		}
	}
}

// isTableForbiddenRune reports whether r is a control that may not reach
// the terminal: a C0 or C1 control that is not the line feed. DEL is
// outside both ranges and the bidi controls are excluded as well.
func isTableForbiddenRune(r rune) bool {
	if r == '\n' || r == '\u007F' || unicode.In(r, unicode.Bidi_Control) {
		return false
	}
	return r < 0x20 || (r >= 0x80 && r <= 0x9F)
}

// layoutRule is the horizontal rule of the layout as the formatter writes
// it: the box drawing character when the terminal measures it one column
// wide, otherwise ASCII "-".
func layoutRule(layout tableLayout) string {
	if runewidth.RuneWidth('─') != 1 {
		return strings.Repeat("-", layout.width)
	}
	return strings.Repeat("─", layout.width)
}

// checkFitHelpers measures the cell helpers on one string s over the
// widths the tables use, and with w of 1, 2, 3, 10 and 47:
//
//   - shortenPath keeps a string inside w columns, gives s back unchanged
//     when it already fits, and otherwise marks the kept end with "~" in
//     front and keeps a suffix of s;
//   - truncateEnd does the same cutting off the end, with the "~" last
//     and a prefix of s kept;
//   - padRight and padLeft make s exactly max(w, displayWidth(s)) wide.
func checkFitHelpers(t *testing.T, s string) {
	t.Helper()

	for _, w := range []int{1, 2, 3, 10, 47} {
		fits := displayWidth(s) <= w

		got := shortenPath(s, w)
		if width := displayWidth(got); width > w {
			t.Fatalf("shortenPath(%q, %d) = %q at %d display columns, over %d", s, w, got, width, w)
		}
		if fits {
			if got != s {
				t.Fatalf("shortenPath(%q, %d) changed a string of %d columns to %q", s, w, displayWidth(s), got)
			}
		} else if !strings.HasPrefix(got, "~") || !strings.HasSuffix(s, got[1:]) {
			t.Fatalf("shortenPath(%q, %d) = %q, want ~ followed by a suffix of %q", s, w, got, s)
		}

		got = truncateEnd(s, w)
		if width := displayWidth(got); width > w {
			t.Fatalf("truncateEnd(%q, %d) = %q at %d display columns, over %d", s, w, got, width, w)
		}
		if fits {
			if got != s {
				t.Fatalf("truncateEnd(%q, %d) changed a string of %d columns to %q", s, w, displayWidth(s), got)
			}
		} else if !strings.HasSuffix(got, "~") || !strings.HasPrefix(s, strings.TrimSuffix(got, "~")) {
			t.Fatalf("truncateEnd(%q, %d) = %q, want a prefix of %q (spaces aside) and ~ last", s, w, got, s)
		}

		if width := displayWidth(padRight(s, w)); width != max(w, displayWidth(s)) {
			t.Fatalf("padRight(%q, %d) is %d display columns, want %d", s, w, width, max(w, displayWidth(s)))
		}
		if width := displayWidth(padLeft(s, w)); width != max(w, displayWidth(s)) {
			t.Fatalf("padLeft(%q, %d) is %d display columns, want %d", s, w, width, max(w, displayWidth(s)))
		}
	}
}
