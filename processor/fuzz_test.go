//go:build fuzz

// SPDX-License-Identifier: AGPL-3.0-only

package processor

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
// database takes about 1.5 GB. Always run fuzzing with -parallel=2 and use
// fuzz.sh, which does this. The guesser targets truncate their input to
// 4 KB and share one loaded database: sharedGuesser loads it once per
// process via sync.OnceValue and the testGuesser guesses are copies of
// that struct value, so all guesses share the loaded data.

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

func FuzzJaccardSimilarity(f *testing.F) {
	for _, in := range similarityTextInput() {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in string) { checkJaccardProperties(t, in) })
}

func FuzzRelation(f *testing.F) {
	for _, in := range similarityTextInput() {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in string) { checkRelationProperties(t, in) })
}

// addFuzzGuessSeeds seeds the guesser targets with real licence text. Random
// text almost never gets past the first filter, so most seeds come from the
// guesser's own database (cut to 4 KB) to give the fuzzer inputs that
// reach the rest of the guesser, plus the repository licence and the usual
// awkward inputs.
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

func FuzzGuessLicenseCommon(f *testing.F) {
	lg := testGuesser(true, true, false)
	addFuzzGuessSeeds(f)
	f.Fuzz(func(t *testing.T, in string) { checkGuessLicense(t, lg, in) })
}

func FuzzGuessLicenseFull(f *testing.F) {
	lg := testGuesser(true, true, true)
	addFuzzGuessSeeds(f)
	f.Fuzz(func(t *testing.T, in string) { checkGuessLicense(t, lg, in) })
}
