// SPDX-License-Identifier: AGPL-3.0-only

package detect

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

// TestDetectProperties runs the whole detector over the fixed file names
// and contents the Detect fuzz target uses: the kind agrees with KindOf,
// the matches are sound and the answer is the same twice.
func TestDetectProperties(t *testing.T) {
	d := sharedDetector()
	names := detectFileNames()
	contents := detectContents()
	for i, name := range names {
		checkDetect(t, d, name, []byte(contents[i%len(contents)]))
	}
}

// TestNoticeProperties checks the notice matcher on the fixed inputs.
func TestNoticeProperties(t *testing.T) {
	m := sharedMatcher()
	for _, in := range noticeSeeds() {
		checkNotice(t, m, in)
	}
}

// TestAlignProperties checks the alignment and the longest common
// subsequence on the fixed word lists.
func TestAlignProperties(t *testing.T) {
	for _, in := range alignSeeds() {
		words := alignWords(in, 2*fuzzMaxAlignWords)
		half := len(words) / 2
		checkAlign(t, words[:half], words[half:])
		checkLcsDiff(t, words[:half], words[half:])
		checkLcsDiff(t, words[half:], words[:half])
	}
}

// TestMultipleLicenceProperties checks a file built from several licence
// texts, cut as the fuzz target cuts it.
func TestMultipleLicenceProperties(t *testing.T) {
	m := sharedMatcher()
	for _, in := range multipleSeeds() {
		checkMultipleLicences(t, m, []byte(in))
	}
}

// TestFormatterProperties writes every format over the fixed reports and
// reads the output back.
func TestFormatterProperties(t *testing.T) {
	checkFormattedReport(t, NewReport(sampleResults()))
	checkFormattedReport(t, NewReport(nil))
	// A file name holding bytes that are not valid UTF-8: the JSON
	// format cannot carry them and writes one replacement character
	// for each.
	checkFormattedReport(t, NewReport([]FileResult{{Path: "lic\x80\xffense"}}))
	// A file name holding a CRLF: encoding/csv reads it back as a line
	// feed.
	checkFormattedReport(t, NewReport([]FileResult{{Path: "a\r\nb.txt"}}))
	for _, in := range formatterSeeds() {
		checkFormatters(t, in)
	}
}

// TestTableLayoutSeeds runs the table layout checks over every fixed seed
// name and id, so an ordinary go test catches a ragged table the way the
// FuzzTableLayout target does.
func TestTableLayoutSeeds(t *testing.T) {
	for _, seed := range tableLayoutSeeds() {
		checkTableLayout(t, seed[0], seed[1])
	}
}
