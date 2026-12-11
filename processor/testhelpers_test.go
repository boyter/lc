// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"bytes"
	"math"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// sharedGuesser loads the licence database (and both precomputations) at
// most once per test binary. Every other guesser in the package is a copy
// of this struct value, so the database is decoded and parsed once rather
// than once per test.
var sharedGuesser = sync.OnceValue(func() *LicenceGuesser {
	lg := NewLicenceGuesser(true, true)
	return &lg
})

// testGuesser returns a copy of sharedGuesser with the given flags. The
// keyword and vectorspace flags only affect the precomputation done at
// load time (Trie/WordSet and Concordance respectively), and sharedGuesser
// is loaded with both enabled, so the copy carries every precomputed field
// NewLicenceGuesser(keyword, vectorspace) would have. No guess method reads
// those flags after loading, and no test mutates the shared Database or
// CommonDatabase slices, so the copy behaves the same without loading the
// database again.
func testGuesser(keyword, vectorspace, full bool) *LicenceGuesser {
	lg := *sharedGuesser()
	lg.keyword = keyword
	lg.vectorspace = vectorspace
	lg.UseFullDatabase = full
	return &lg
}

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

// wordSetPairs splits an input into two word sets to compare.
func wordSetPairs(in string) (map[string]struct{}, map[string]struct{}) {
	words := strings.Fields(LcCleanText(in))
	if len(words) > 1000 {
		words = words[:1000]
	}
	half := len(words) / 2
	return wordSet(strings.Join(words[:half], " ")), wordSet(strings.Join(words[half:], " "))
}

// checkJaccard checks the value is between 0 and 1 and not NaN, and returns it.
func checkJaccard(t *testing.T, a, b map[string]struct{}) float64 {
	t.Helper()
	j := jaccardSimilarity(a, b)
	if math.IsNaN(j) || j < 0 || j > 1 {
		t.Fatalf("jaccardSimilarity = %v which is not between 0 and 1", j)
	}
	return j
}

// similarityTextInput is the fixed set of jaccard/Relation inputs used by
// both the fuzz seeds and the property tests. The last one was found by
// fuzzing: digits and repeated words that stress the set splitting.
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

// checkJaccardProperties checks everything jaccardSimilarity must satisfy
// on one input split into two word sets: 0..1, never NaN, symmetric, self
// similarity 1 and empty set 0.
func checkJaccardProperties(t *testing.T, in string) {
	t.Helper()

	a, b := wordSetPairs(in)

	j := checkJaccard(t, a, b)
	reversed := checkJaccard(t, b, a)
	if math.Abs(j-reversed) > 1e-9 {
		t.Fatalf("jaccardSimilarity not symmetric: %v vs %v", j, reversed)
	}

	// A set against itself is perfectly similar, and empty is zero.
	if len(a) > 0 && checkJaccard(t, a, a) != 1 {
		t.Fatalf("jaccardSimilarity(a, a) != 1")
	}
	if checkJaccard(t, map[string]struct{}{}, b) != 0 {
		t.Fatalf("jaccardSimilarity(empty, b) != 0")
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

// checkGuessLicense checks everything GuessLicense output must satisfy:
// scores between 60 and 100, known ids, and the same answer twice.
func checkGuessLicense(t *testing.T, lg *LicenceGuesser, in string) {
	t.Helper()

	if len(in) > fuzzMaxGuessInput {
		in = in[:fuzzMaxGuessInput]
	}
	data := []byte(in)

	results := lg.GuessLicense(data)
	again := lg.GuessLicense(data)

	if len(results) != len(again) {
		t.Fatalf("GuessLicense is not deterministic: %d results then %d", len(results), len(again))
	}

	known := knownSpdxIds()
	// Scores are ratios multiplied by 100, so a perfect match on real licence
	// text can come back as 100.00000000000001 from float rounding; fuzzing
	// found this on the BSD-3-Clause and JSON database texts. The bounds
	// carry the same 1e-9 epsilon the Relation check uses.
	const scoreEps = 1e-9
	for i, lic := range results {
		if math.IsNaN(lic.ScorePercentage) || lic.ScorePercentage < 60-scoreEps || lic.ScorePercentage > 100+scoreEps {
			t.Fatalf("GuessLicense score %v outside 60..100 (or NaN)", lic.ScorePercentage)
		}
		if math.Abs(lic.ScorePercentage-again[i].ScorePercentage) > 1e-6 {
			t.Fatalf("GuessLicense score not deterministic: %v then %v", lic.ScorePercentage, again[i].ScorePercentage)
		}
		if len(lic.LicenseIds) == 0 {
			t.Fatalf("GuessLicense returned a licence with no ids")
		}
		if len(lic.LicenseIds) != len(again[i].LicenseIds) {
			t.Fatalf("GuessLicense is not deterministic on ids")
		}
		for j, id := range lic.LicenseIds {
			if !known[id] {
				t.Fatalf("GuessLicense returned unknown id %q", id)
			}
			if again[i].LicenseIds[j] != id {
				t.Fatalf("GuessLicense is not deterministic on ids: %v then %v", lic.LicenseIds, again[i].LicenseIds)
			}
		}
	}
}

// guessSeedTexts are the real licence texts used as examples by both the
// guesser fuzz seeds and the property tests: the repository licence and
// the first stored text of each of several database licences.
func guessSeedTexts() []string {
	texts := []string{}

	// The repository licence: one long real text.
	if data, err := readFirstBytes("../LICENSE", fuzzMaxGuessInput); err == nil {
		texts = append(texts, string(data))
	}

	// Licence texts straight from the guesser's database.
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
// given id, found in the shared guesser's Database.
func databaseText(id string) (string, bool) {
	for _, lic := range sharedGuesser().Database {
		for _, lid := range lic.LicenseIds {
			if lid == id && len(lic.LicenseTexts) > 0 {
				return lic.LicenseTexts[0], true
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
