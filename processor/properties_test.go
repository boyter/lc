// SPDX-License-Identifier: AGPL-3.0-only

package processor

import "testing"

// Property tests catching, on every ordinary test run and without -race,
// what the fuzz targets in fuzz_test.go and the race detector check by
// hand: fixed example inputs run through the same shared checking helpers
// (testhelpers_test.go) the fuzz targets use.

func TestLcCleanTextProperties(t *testing.T) {
	for _, in := range cleanTextInput() {
		checkCleanedText(t, in)
	}
}

func TestSpdxDetectKnownIdsNoDuplicates(t *testing.T) {
	detector := &SpdxDetector{}
	for _, in := range spdxTextInput() {
		checkSpdxResults(t, in, detector.SpdxDetect(in))
	}
}

// TestSpdxDetectEveryKnownId loops over every id in spdxLicenseIds and
// checks each one is found on a well-formed SPDX line. It deliberately
// does not test the known bug where an empty SPDX line takes its id from
// the next line; that is fixed later.
func TestSpdxDetectEveryKnownId(t *testing.T) {
	detector := &SpdxDetector{}
	for _, id := range spdxLicenseIds {
		results := detector.SpdxDetect("SPDX-License-Identifier: " + id + "\n")
		found := false
		for _, got := range results {
			if got == id {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("id %q on a well-formed SPDX line was not found, got %v", id, results)
		}
	}
}

func TestIsBinaryProperties(t *testing.T) {
	for _, in := range binaryInput() {
		checkIsBinary(t, in)
	}
}

func TestIsLicenceFileCaseInsensitive(t *testing.T) {
	names := licenceFileNames()
	if len(names) < 15 {
		t.Fatalf("need at least 15 licence file names, have %d", len(names))
	}
	for _, in := range names {
		checkIsLicenceFileSameCase(t, in)
	}
}

func TestJaccardSimilarityProperties(t *testing.T) {
	for _, in := range similarityTextInput() {
		checkJaccardProperties(t, in)
	}
}

func TestRelationProperties(t *testing.T) {
	for _, in := range similarityTextInput() {
		checkRelationProperties(t, in)
	}
}

// guessLicenseProperties checks GuessLicense on the real licence texts
// the fuzz targets use as examples: at least one result, scores between
// 60 and 100, known ids and the same answer twice.
func guessLicenseProperties(t *testing.T, lg *LicenceGuesser) {
	t.Helper()
	texts := guessSeedTexts()
	if len(texts) == 0 {
		t.Fatal("no guesser example texts found")
	}
	for _, text := range texts {
		results := lg.GuessLicense([]byte(text))
		if len(results) == 0 {
			t.Fatalf("GuessLicense returned no results for licence text starting %q", text[:40])
		}
		checkGuessLicense(t, lg, text)
	}
}

func TestGuessLicenseCommonProperties(t *testing.T) {
	guessLicenseProperties(t, testGuesser(true, true, false))
}

func TestGuessLicenseFullProperties(t *testing.T) {
	guessLicenseProperties(t, testGuesser(true, true, true))
}
