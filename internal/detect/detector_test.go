// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// testDetector is the one Detector shared by every test in the package. It
// is built from the database the other tests already load, so the licence
// database is loaded once per test binary, not once per test.
var testDetector = sync.OnceValue(func() *Detector {
	d := &Detector{matcher: sharedMatcher()}
	// The data is already here, so the lazy load must not run: the once
	// is marked done with nothing to do.
	d.once.Do(func() {})
	return d
})

// mitLicenceText is the MIT licence, used as content of a licence file.
const mitLicenceText = `MIT License

Copyright (c) <year> <copyright holders>

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and
associated documentation files (the "Software"), to deal in the Software without restriction, including
without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the
following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial
portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT
LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO
EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE
USE OR OTHER DEALINGS IN THE SOFTWARE.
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

// TestDetectEmptyLicenceFilesAreNoLicenceFiles checks the fix for the
// scc fixture: a file named after a licence that holds no licence
// content — empty, whitespace-only, or holding nothing the cleaner
// leaves as a word — is not a licence file: it states nothing, is not
// "unidentified", and does not stop inheritance. A licence file with
// real text that matches nothing stays one: see
// TestDetectLicenceFileNoMatch.
func TestDetectEmptyLicenceFilesAreNoLicenceFiles(t *testing.T) {
	for _, content := range []string{"", "  \t\n\r ", "!!! --- ???"} {
		got := testDetector().Detect("license", []byte(content))
		if got.LicenceFile {
			t.Errorf("Detect(%q, %q): a licence-named file with no words is not a licence file",
				"license", content)
		}
		if len(got.Matches) != 0 {
			t.Errorf("Detect(%q, %q): expected no matches, got %+v",
				"license", content, got.Matches)
		}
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

// TestDetectLicenceSourceSpdx covers the plan 2.4 fault: license.go with
// an SPDX line used to come back unidentified, because licence-named
// source files were text matched instead of read for SPDX lines.
func TestDetectLicenceSourceSpdx(t *testing.T) {
	content := []byte(mitLicenceText + "\n// SPDX-License-Identifier: MIT\n")
	got := testDetector().Detect("license.go", content)

	if got.LicenceFile {
		t.Errorf("license.go should not be seen as a licence file")
	}
	if len(got.Matches) != 1 {
		t.Fatalf("expected 1 match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "MIT" || m.Score != 100 || m.Method != MatchTypeSpdx {
		t.Errorf("match = %+v, want the SPDX MIT match", m)
	}
	if len(got.Expressions) != 1 {
		t.Errorf("Expressions = %+v, want 1 expression", got.Expressions)
	}
}

// TestDetectLicenceFileSpdxLineInsideMatchedText checks the rule the
// finding 4 fix added: an SPDX line inside a whole licence text the
// matcher confirms is an example the text quotes, not a declaration, so
// the text answers and the line answers nothing. The file still answers
// MIT, once, from the text, and the expression is kept. (Before the fix
// the line answered on its own at 100; a line outside every matched text
// — a header above the text, or a file that is only an SPDX line — still
// answers from the line: see
// TestCodexReview4QuotedSpdxLinesInLicenceText.)
func TestDetectLicenceFileSpdxLineInsideMatchedText(t *testing.T) {
	content := []byte(mitLicenceText + "\n// SPDX-License-Identifier: MIT\n")
	got := testDetector().Detect("LICENSE", content)

	if !got.LicenceFile {
		t.Errorf("LICENSE should be seen as a licence file")
	}
	if len(got.Matches) != 1 {
		t.Fatalf("expected only the text match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "MIT" || m.Method != MatchTypeText {
		t.Errorf("match = %+v, want the MIT text match only", m)
	}
	if len(got.Expressions) != 1 {
		t.Errorf("Expressions = %+v, want 1 expression kept", got.Expressions)
	}
}

// TestDetectLicenceFileBadSpdxKeepsTextMatching checks that a malformed
// or unknown SPDX line does not stop a licence file from being text
// matched, and that the expressions are still kept.
func TestDetectLicenceFileBadSpdxKeepsTextMatching(t *testing.T) {
	badLines := []string{
		"// SPDX-License-Identifier: NOT-A-LICENCE-9.9\n",
		"// SPDX-License-Identifier: (MIT OR\n", // unbalanced, malformed
	}
	for _, bad := range badLines {
		got := testDetector().Detect("LICENSE", []byte(mitLicenceText+"\n"+bad))
		if !got.LicenceFile {
			t.Errorf("LICENSE should be seen as a licence file")
		}
		if len(got.Matches) == 0 {
			t.Errorf("%q: expected the MIT text to still be found, got no matches", bad)
		}
		for _, m := range got.Matches {
			if m.Method == MatchTypeSpdx {
				t.Errorf("%q: a bad SPDX line produced an SPDX match: %+v", bad, m)
			}
		}
		if len(got.Expressions) != 1 {
			t.Errorf("%q: Expressions = %+v, want 1 expression kept", bad, got.Expressions)
		}
	}
}

// TestDetectBsdSocket covers the plan 2.4 fault: source files whose name
// happens to contain a licence word, like bsd_socket.c, are not licence
// files and find nothing without an SPDX line.
func TestDetectBsdSocket(t *testing.T) {
	got := testDetector().Detect("bsd_socket.c", []byte("int main(void) { return 0; }\n"))

	if got.LicenceFile {
		t.Errorf("bsd_socket.c should not be seen as a licence file")
	}
	if len(got.Matches) != 0 {
		t.Errorf("expected no matches, got %+v", got.Matches)
	}
	if len(got.Expressions) != 0 {
		t.Errorf("expected no expressions, got %+v", got.Expressions)
	}
}

// TestDetectMixedValidMalformedSpdx covers the owner rule that
// "MIT/Apache-2.0" must still work: the expression is malformed, but the
// known ids of the malformed expression are reported when nothing better
// exists, in a file that is not even named after a licence.
func TestDetectMixedValidMalformedSpdx(t *testing.T) {
	content := []byte("// SPDX-License-Identifier: MIT/Apache-2.0\n\npackage main\n")
	got := testDetector().Detect("main.go", content)

	if got.LicenceFile {
		t.Errorf("main.go should not be seen as a licence file")
	}
	seen := map[string]bool{}
	for _, m := range got.Matches {
		if m.Method != MatchTypeSpdx || m.Score != 100 {
			t.Errorf("match = %+v, want an SPDX match", m)
		}
		for _, id := range m.LicenseIDs {
			seen[id] = true
		}
	}
	for _, want := range []string{"MIT", "Apache-2.0"} {
		if !seen[want] {
			t.Errorf("matches %+v, want the id %q of the malformed expression", got.Matches, want)
		}
	}
}

// TestDetectLicenceFileMalformedSpdxTextBeatsIds checks the middle case:
// a licence file whose text matches, with one malformed SPDX line. The
// text match wins, and only the text matches are reported.
func TestDetectLicenceFileMalformedSpdxTextBeatsIds(t *testing.T) {
	content := []byte(mitLicenceText + "\n// SPDX-License-Identifier: GPL-3.0 AND (\n")
	got := testDetector().Detect("LICENSE", content)

	if !got.LicenceFile {
		t.Errorf("LICENSE should be seen as a licence file")
	}
	if len(got.Matches) == 0 {
		t.Fatalf("expected the MIT text to be found, got no matches")
	}
	if !ContainsString(got.Matches[0].LicenseIDs, []string{"MIT"}) {
		t.Errorf("first match = %v, want it to contain MIT", got.Matches[0].LicenseIDs)
	}
	for _, m := range got.Matches {
		if m.Method == MatchTypeSpdx {
			t.Errorf("the text match should win, got SPDX match %+v", m)
		}
	}
	if len(got.Expressions) != 1 || !got.Expressions[0].Malformed {
		t.Errorf("Expressions = %+v, want the 1 malformed expression kept", got.Expressions)
	}
}

// TestDetectLicenceFileMalformedSpdxIdsAreLast checks that when a
// licence file matches no licence text, the known ids of its malformed
// SPDX line are reported instead of nothing.
func TestDetectLicenceFileMalformedSpdxIdsAreLast(t *testing.T) {
	content := []byte("This file is about cheese and has nothing to do with software.\n\n// SPDX-License-Identifier: GPL-3.0 AND (\n")
	got := testDetector().Detect("LICENSE", content)

	if !got.LicenceFile {
		t.Errorf("LICENSE should be seen as a licence file")
	}
	if len(got.Matches) != 1 {
		t.Fatalf("expected 1 match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "GPL-3.0" || m.Score != 100 || m.Method != MatchTypeSpdx {
		t.Errorf("match = %+v, want the SPDX GPL-3.0 match of the malformed expression", m)
	}
}

// TestDetectLicenceFileValidSpdxAfterMalformedSameID checks that a
// malformed line naming MIT does not keep a later valid MIT line from
// setting valid: the seen map was checked before valid was set, so the
// valid line was skipped and the text match won instead.
//
// Since the Codex review finding 4 the valid line is the only answer:
// the malformed "MIT/Apache-2.0" line is noted in Expressions but its
// Apache-2.0 id is no longer matched alongside the valid line's MIT.
func TestDetectLicenceFileValidSpdxAfterMalformedSameID(t *testing.T) {
	content := []byte(`Copyright (c) 2024, Example Corp. All rights reserved.

Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.

3. Neither the name of the copyright holder nor the names of its contributors may be used to endorse or promote products derived from this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED.

// SPDX-License-Identifier: MIT/Apache-2.0
// SPDX-License-Identifier: MIT
`)
	got := testDetector().Detect("LICENSE", content)

	if !got.LicenceFile {
		t.Errorf("LICENSE should be seen as a licence file")
	}
	seen := map[string]bool{}
	for _, m := range got.Matches {
		if m.Method != MatchTypeSpdx || m.Score != 100 {
			t.Errorf("match = %+v, want an SPDX match: a valid expression beats text matching", m)
			continue
		}
		for _, id := range m.LicenseIDs {
			seen[id] = true
		}
	}
	if !seen["MIT"] {
		t.Errorf("matches %+v, want the id %q from the valid line", got.Matches, "MIT")
	}
	if seen["Apache-2.0"] {
		t.Errorf("matches %+v hold Apache-2.0: a malformed line beside a valid one answers nothing (Codex review finding 4)", got.Matches)
	}
	// The malformed line is still noted: its ids are readable in
	// Expressions even though they are not answered.
	var noted bool
	for _, e := range got.Expressions {
		if e.Malformed {
			for _, id := range e.Licenses {
				if id.ID == "Apache-2.0" {
					noted = true
				}
			}
		}
	}
	if !noted {
		t.Errorf("expressions %+v do not note the malformed Apache-2.0 id", got.Expressions)
	}
}
