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
// checks each one is found, in SPDX's spelling, on a well-formed SPDX
// line.
func TestSpdxDetectEveryKnownId(t *testing.T) {
	detector := &SpdxDetector{}
	for _, id := range spdxLicenseIds {
		results := detector.SpdxDetect("SPDX-License-Identifier: " + id + "\n")
		if len(results) != 1 || len(results[0].Licenses) != 1 || results[0].Licenses[0].ID != id {
			t.Fatalf("id %q on a well-formed SPDX line was not found, got %+v", id, results)
		}
	}
}

// TestSpdxExpressionProperties runs the parser properties over the fixed
// example inputs: parsing never panics (a failure would be here) and the
// normalised text is stable under parsing again.
func TestSpdxExpressionProperties(t *testing.T) {
	inputs := append(spdxTextInput(), spdxExpressionSeeds()...)
	for _, in := range inputs {
		checkSpdxExpressionProperties(t, in)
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

func TestRelationProperties(t *testing.T) {
	for _, in := range similarityTextInput() {
		checkRelationProperties(t, in)
	}
}

// TestMatchProperties checks the matcher on the real licence texts the
// fuzz target uses as examples: scores between 0 and 100 exactly, known
// ids and the same answer twice. The database texts must be found; the
// repository licence seed is cut to 4 KB, less than the minPresent share
// of the licence, so it is not a candidate even with the cut-off ending
// forgiven (forgiveCutOffEnd): it is only checked for the properties, and
// the whole file is checked in TestRepositoryLicenceFound.
func TestMatchProperties(t *testing.T) {
	m := sharedMatcher()
	texts := guessSeedTexts()
	if len(texts) == 0 {
		t.Fatal("no matcher example texts found")
	}
	for i, text := range texts {
		checkMatch(t, m, text)
		if i == 0 {
			// The 4 KB cut of the repository licence.
			continue
		}
		if len(m.guess([]byte(text))) == 0 {
			t.Fatalf("guess returned no results for licence text starting %q", text[:40])
		}
	}
}
