// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// testDetector is the one Detector shared by every test in the package. It
// is built from the guesser the fuzz tests already load, so the ~1.5 GB
// licence database is loaded once per test binary, not once per test.
var testDetector = sync.OnceValue(func() *Detector {
	common := *fuzzBaseGuesser()
	full := common
	full.UseFullDatabase = true
	return &Detector{common: common, full: full}
})

// mitLicenceText is the MIT licence, used as content of a licence file.
const mitLicenceText = `MIT License Copyright (c) <year> <copyright holders>

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice (including the next paragraph) shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
`

func TestDetectSpdxFile(t *testing.T) {
	content := []byte("// SPDX-License-Identifier: MIT\n\npackage main\n")
	got := testDetector().Detect("a.go", content)

	if got.LicenceFile {
		t.Errorf("a.go should not be seen as a licence file")
	}
	if len(got.Matches) != 1 {
		t.Fatalf("expected 1 match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "MIT" {
		t.Errorf("LicenseIDs = %v, want [MIT]", m.LicenseIDs)
	}
	if m.Score != 100 {
		t.Errorf("Score = %v, want 100", m.Score)
	}
	if m.Method != MatchTypeSpdx {
		t.Errorf("Method = %q, want %q", m.Method, MatchTypeSpdx)
	}
}

func TestDetectLicenceFile(t *testing.T) {
	got := testDetector().Detect("LICENSE", []byte(mitLicenceText))

	if !got.LicenceFile {
		t.Errorf("LICENSE should be seen as a licence file")
	}
	if len(got.Matches) == 0 {
		t.Fatalf("expected the MIT licence to be found")
	}
	// The first match should be an id containing MIT, printed as the first
	// of its LicenseIDs.
	if !ContainsString(got.Matches[0].LicenseIDs, []string{"MIT"}) {
		t.Errorf("first match = %v, want it to contain MIT", got.Matches[0].LicenseIDs)
	}
	if got.Matches[0].Score <= 0 || got.Matches[0].Score > 100 {
		t.Errorf("first match score = %v, want 0 < score <= 100", got.Matches[0].Score)
	}
}

func TestDetectLicenceFileNoMatch(t *testing.T) {
	got := testDetector().Detect("COPYING", []byte("This file is about cheese and has nothing to do with software.\n"))

	if !got.LicenceFile {
		t.Errorf("COPYING should be seen as a licence file")
	}
	if len(got.Matches) != 0 {
		t.Errorf("expected no matches, got %+v", got.Matches)
	}
}

func TestDetectPlainFile(t *testing.T) {
	got := testDetector().Detect("plain.txt", []byte("just some words here, no licence at all\n"))

	if got.LicenceFile {
		t.Errorf("plain.txt should not be seen as a licence file")
	}
	if len(got.Matches) != 0 {
		t.Errorf("expected no matches, got %+v", got.Matches)
	}
}

// TestDetectConcurrent runs Detect from eight goroutines at once and checks
// they all get the same answer, which is what makes Detector safe to share.
// Run this test under -race to catch data races on the shared database.
func TestDetectConcurrent(t *testing.T) {
	detector := testDetector()
	content := []byte(mitLicenceText)

	// The reference answer, computed once with no concurrency.
	want := detector.Detect("LICENSE", content)

	const goroutines = 8
	results := make(chan Detection, goroutines)
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- detector.Detect("LICENSE", content)
		}()
	}
	wg.Wait()
	close(results)

	for got := range results {
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("concurrent Detect gave %+v, want %+v", got, want)
		}
	}
}

// TestSpdxNotCutShort documents that Detect itself does not truncate: the
// SPDX marker is found wherever it is in the content. Truncation is the
// Scanner's job.
func TestDetectNotCutShort(t *testing.T) {
	content := strings.Repeat("x", 100_000) + "// SPDX-License-Identifier: MIT\n"
	got := testDetector().Detect("big.txt", []byte(content))
	if len(got.Matches) != 1 || got.Matches[0].LicenseIDs[0] != "MIT" {
		t.Errorf("Detect truncated its content, got %+v", got.Matches)
	}
}

// TestDetectLicenseIDsNotShared checks that editing the LicenseIDs of a
// result does not corrupt the shared licence database, so a later Detect
// still returns the original answer.
func TestDetectLicenseIDsNotShared(t *testing.T) {
	detector := testDetector()
	content := []byte(mitLicenceText)

	first := detector.Detect("LICENSE", content)
	if len(first.Matches) == 0 {
		t.Fatal("expected the MIT licence to be found")
	}
	for i := range first.Matches {
		for j := range first.Matches[i].LicenseIDs {
			first.Matches[i].LicenseIDs[j] = "corrupted"
		}
	}

	second := detector.Detect("LICENSE", content)
	if len(second.Matches) != len(first.Matches) {
		t.Fatalf("second Detect gave %d matches, want %d", len(second.Matches), len(first.Matches))
	}
	for i := range second.Matches {
		for _, id := range second.Matches[i].LicenseIDs {
			if id == "corrupted" {
				t.Errorf("second Detect returned a corrupted id: %+v", second.Matches[i])
			}
		}
	}
}
