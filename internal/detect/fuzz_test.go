//go:build fuzz

// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Fuzz targets for the code that reads other people's files.
//
// These only build with -tags fuzz, so an ordinary go test neither
// compiles nor runs them; run them by hand with fuzz.sh (or ./fuzz.sh 60)
// and let the property tests in properties_test.go cover the same ground
// on every normal test run. The checks and the fixed example inputs are
// shared with those tests from testhelpers_test.go.
//
// Memory note: Go starts one fuzzing process per CPU and the licence
// database takes about 100 MB. Always run fuzzing with -parallel=2 and use
// fuzz.sh, which does this. The matcher target truncates its input to
// 4 KB and shares one loaded database: sharedMatcher loads it once per
// process via sync.OnceValue.

func FuzzLcCleanText(f *testing.F) {
	for _, in := range cleanTextInput() {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in string) { checkCleanedText(t, in) })
}

func FuzzSpdxDetect(f *testing.F) {
	for _, in := range spdxTextInput() {
		f.Add(in)
	}

	detector := &SpdxDetector{}

	f.Fuzz(func(t *testing.T, in string) {
		checkSpdxResults(t, in, detector.SpdxDetect(in))
	})
}

func FuzzSpdxDetectBuiltLine(f *testing.F) {
	f.Add("")
	f.Add("Copyright 2026 Someone\n")
	f.Add("/* some code */\r\n")
	f.Add("\x80\x81\xff invalid utf8 before the marker\n")
	f.Add(string([]byte{0, 1}))
	f.Add(strings.Repeat("x", 3000))

	detector := &SpdxDetector{}

	f.Fuzz(func(t *testing.T, prefix string) {
		if len(prefix) > 3000 {
			prefix = prefix[:3000]
		}

		idIndex := 0
		if len(prefix) > 0 {
			idIndex = int(prefix[0]) % len(spdxLicenseIds)
		}
		id := spdxLicenseIds[idIndex]

		content := prefix + "x\nSPDX-License-Identifier: " + id + "\n"
		results := detector.SpdxDetect(content)

		for _, expr := range results {
			for _, got := range expr.Licenses {
				if got.ID == id {
					return
				}
			}
		}
		t.Fatalf("id %q on a well-formed SPDX line was not found (prefix %q), got %v", id, prefix, results)
	})
}

// FuzzSpdxExpression fuzzes the expression parser directly: it must
// never panic, and the normalised text must survive being parsed again
// (checkSpdxExpressionProperties in testhelpers_test.go).
func FuzzSpdxExpression(f *testing.F) {
	for _, in := range spdxExpressionSeeds() {
		f.Add(in)
	}

	f.Fuzz(func(t *testing.T, in string) { checkSpdxExpressionProperties(t, in) })
}

func FuzzIsLicenceFile(f *testing.F) {
	for _, in := range append(licenceFileNames(),
		"", "License-1.0.txt", "\x80\x81\xff") {
		f.Add(in)
	}

	f.Fuzz(func(t *testing.T, in string) {
		// Go's Unicode upper and lower case do not round-trip: for some
		// characters ToLower(ToUpper(x)) != x (the dotless i "ı" U+0131 and
		// the long s "ſ" U+017F are examples), which makes comparing the
		// lower and upper forms flaky. Skip any input holding a non-ASCII
		// byte.
		for i := 0; i < len(in); i++ {
			if in[i] >= utf8.RuneSelf {
				t.Skip("non-ASCII input: Go case folding does not round-trip")
			}
		}

		checkIsLicenceFileSameCase(t, in)
	})
}

func FuzzIsBinary(f *testing.F) {
	for _, in := range binaryInput() {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in []byte) { checkIsBinary(t, in) })
}

func FuzzRelation(f *testing.F) {
	for _, in := range similarityTextInput() {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in string) { checkRelationProperties(t, in) })
}

// addFuzzGuessSeeds seeds the matcher target with real licence text.
// Random text almost never gets past the first filter, so most seeds come
// from the matcher's own database (cut to 4 KB) to give the fuzzer inputs
// that reach the rest of the matcher, plus the repository licence and the
// usual awkward inputs.
func addFuzzGuessSeeds(f *testing.F) {
	f.Add("")
	f.Add("SPDX-License-Identifier: MIT\n")
	f.Add(strings.Repeat("a", 3000))
	f.Add(string([]byte{0, 1, 2, 3}))
	f.Add("\x80\x81\xff\xfe")

	for _, text := range guessSeedTexts() {
		f.Add(text)
	}
}

func FuzzMatch(f *testing.F) {
	m := sharedMatcher()
	addFuzzGuessSeeds(f)
	f.Fuzz(func(t *testing.T, in string) { checkMatch(t, m, in) })
}

// The targets below cover the code the ones above never reached: the end
// to end Detector.Detect, the notice matcher, the alignment, a file
// holding several licences and every Formatter. The checks live in
// testhelpers_test.go, shared with the property tests.

// FuzzDetect runs the whole detection of one file: a file name that
// decides the kind and any bytes as the content. It checks the answer in
// time, that the kind agrees with KindOf, that the matches are sound and
// that the same call twice gives the same answer.
func FuzzDetect(f *testing.F) {
	d := sharedDetector()

	names := detectFileNames()
	contents := detectContents()
	for i, name := range names {
		f.Add(name, []byte(contents[i%len(contents)]))
	}
	f.Add("README", []byte("# Project\n\nReleased under the MIT License.\n"))
	f.Add("LICENSE", []byte(contents[0]))
	f.Add("main.go", []byte(contents[3]))
	f.Add(strings.Repeat("deep/", 40)+"LICENSE", []byte(strings.Repeat("a", 8192)))
	// The largest input the check allows, so the time bound is run over
	// a file of the size the plan asks about.
	if text, ok := databaseText("Apache-2.0"); ok {
		f.Add("LICENSE", []byte(strings.Repeat(text, fuzzMaxDetectInput/len(text)+1)[:fuzzMaxDetectInput]))
	}

	f.Fuzz(func(t *testing.T, name string, content []byte) {
		checkDetect(t, d, name, content)
	})
}

// FuzzNotice runs the notice matcher of plan 2.6 on both of its callers:
// a README and a source file.
func FuzzNotice(f *testing.F) {
	m := sharedMatcher()
	for _, in := range noticeSeeds() {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in string) { checkNotice(t, m, in) })
}

// FuzzAlign runs the alignment of matcher_align.go directly, on two word
// lists taken from one input split in half.
func FuzzAlign(f *testing.F) {
	for _, in := range alignSeeds() {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in string) {
		words := alignWords(in, 2*fuzzMaxAlignWords)
		half := len(words) / 2
		file := words[:half]
		lic := words[half:]
		checkAlign(t, file, lic)
		// The longest common subsequence runs on the same lists and is
		// quadratic, so it gets the same limit.
		checkLcsDiff(t, file, lic)
		checkLcsDiff(t, lic, file)
	})
}

// FuzzMultipleLicences feeds the matcher files built to hold several
// licences at once, the repeat loop of plan 2.7.
func FuzzMultipleLicences(f *testing.F) {
	m := sharedMatcher()
	for _, in := range multipleSeeds() {
		f.Add([]byte(in))
	}
	f.Add([]byte(strings.Join(multipleLicenceTexts(), "\n\n")))
	f.Fuzz(func(t *testing.T, in []byte) { checkMultipleLicences(t, m, in) })
}

// FuzzFormatters writes every output format over a report built from the
// input and reads the output back.
func FuzzFormatters(f *testing.F) {
	for _, in := range formatterSeeds() {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in []byte) { checkFormatters(t, in) })
}

// FuzzTableLayout writes the table over a report holding one odd file
// name and one odd licence id and measures it (checkTableLayout in
// testhelpers_test.go): the table must stay exactly 79 and 109 display
// columns wide, with the licence cell of every row under the same column
// as the header, and no control character may reach the screen. It loads
// no licence data, so it is not a GUESS_TARGET in fuzz.sh.
func FuzzTableLayout(f *testing.F) {
	for _, seed := range tableLayoutSeeds() {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(t *testing.T, path, id string) { checkTableLayout(t, path, id) })
}
