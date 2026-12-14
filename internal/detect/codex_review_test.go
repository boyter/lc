// SPDX-License-Identifier: AGPL-3.0-only

package detect

// Tests for the findings of Codex's review of PR #55 (../codex-review.md).
// Each test first reproduced the finding as a failure, then the fix made
// it pass. Numbering follows the review.

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// Codex finding 1: the "empty licence-named file" check used LcCleanText,
// which keeps only ASCII letters and digits, so a licence file written in
// Chinese held "no words" and stopped being a licence file: files under it
// inherited the parent's licence instead of inheriting nothing.
func TestCodexReview1ChineseLicenceFileIsALicenceFile(t *testing.T) {
	d := NewDetector()
	got := d.Detect("LICENSE", []byte("禁止复制和分发\n"))
	if !got.LicenceFile {
		t.Errorf("Chinese licence file: LicenceFile = false, want true: it holds letters, in another script")
	}
	// End to end: a MIT root LICENSE, a Chinese LICENSE below it and a
	// file under that. The Chinese file states nothing, so it is
	// unidentified and must block the inheritance from the root.
	dir := t.TempDir()
	scanFile(t, dir, "LICENSE", []byte(mitLicenceText))
	scanFile(t, dir, "sub/LICENSE", []byte("禁止复制和分发\n"))
	scanFile(t, dir, "sub/x.go", []byte("package main\n"))

	scanner := newTestScanner(t, dir)
	var results []FileResult
	if err := scanner.Scan(context.Background(), func(r FileResult) {
		results = append(results, r)
	}); err != nil {
		t.Fatal(err)
	}
	NewReport(results)
	for _, r := range results {
		if filepath.Base(r.Path) == "x.go" {
			if len(r.Inherited) != 0 {
				t.Errorf("x.go inherited %v, want nothing: the Chinese LICENSE is unidentified and blocks", r.Inherited)
			}
		}
	}
}

// Codex finding 2: a file cut at --max-size hands detection exactly the
// first MaxSize bytes. An SPDX line running into the cut is a fragment of
// a longer line and must not be answered, while complete lines before the
// cut still count.
func TestCodexReview2TruncatedSpdxLineNotAnswered(t *testing.T) {
	dir := t.TempDir()
	// 29 bytes, cut at 28: detection sees "SPDX-License-Identifier: MIT".
	scanFile(t, dir, "a.go", []byte("SPDX-License-Identifier: MIT-0"))
	// The GPL line is complete; the MIT line runs into the cut.
	content := "x\nSPDX-License-Identifier: GPL-2.0-only\nSPDX-License-Identifier: MIT-0"
	scanFile(t, dir, "b.go", []byte(content))

	scanner := newTestScanner(t, dir)
	scanner.Options.MaxSize = 28
	// b.go's cut needs its own scanner: MaxSize is one for the scan.
	var results []FileResult
	if err := scanner.Scan(context.Background(), func(r FileResult) { results = append(results, r) }); err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if filepath.Base(r.Path) == "a.go" {
			if !r.Truncated {
				t.Errorf("a.go: Truncated = false, want true")
			}
			if len(r.Matches) != 0 {
				t.Errorf("a.go matches = %v, want none: the SPDX line runs into the cut", r.Matches)
			}
		}
	}

	scanner2 := newTestScanner(t, dir)
	scanner2.Options.MaxSize = int64(len("x\nSPDX-License-Identifier: GPL-2.0-only\nSPDX-License-Identifier: MIT"))
	results = nil
	if err := scanner2.Scan(context.Background(), func(r FileResult) { results = append(results, r) }); err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if filepath.Base(r.Path) == "b.go" {
			if !r.Truncated {
				t.Errorf("b.go: Truncated = false, want true")
			}
			var got []string
			for _, m := range r.Matches {
				got = append(got, m.LicenseIDs...)
			}
			if len(got) != 1 || got[0] != "GPL-2.0-only" {
				t.Errorf("b.go matches = %v, want only GPL-2.0-only: the complete line counts, the cut line does not", got)
			}
		}
	}
}

// Codex finding 3: the "quoted marker is not a declaration" check counted
// double quotes and backticks only, while the suffix strip removed single
// quotes too, so 'SPDX-License-Identifier: MIT' inside a Python string was
// answered as a declaration. Comment forms must keep working.
func TestCodexReview3SingleQuotedMarkerIsNotADeclaration(t *testing.T) {
	d := &SpdxDetector{}
	if exprs := d.SpdxDetect("example = 'SPDX-License-Identifier: MIT'\n"); len(exprs) != 0 {
		t.Errorf("single-quoted marker gave %v, want no expression", exprs)
	}
	// Real comment forms still declare.
	forms := []string{
		"# SPDX-License-Identifier: MIT",
		"// SPDX-License-Identifier: MIT",
		"/* SPDX-License-Identifier: MIT */",
		"<!-- SPDX-License-Identifier: MIT -->",
		"-- SPDX-License-Identifier: MIT",
		";; SPDX-License-Identifier: MIT",
		"% SPDX-License-Identifier: MIT",
		"REM SPDX-License-Identifier: MIT",
	}
	for _, form := range forms {
		exprs := d.SpdxDetect(form + "\n")
		if len(exprs) != 1 || len(exprs[0].Licenses) != 1 || exprs[0].Licenses[0].ID != "MIT" {
			t.Errorf("%q gave %v, want one MIT expression", form, exprs)
		}
	}
}

// Codex finding 4: a malformed expression contributed 100% matches beside
// a valid declaration. A valid line is the certain answer, so only its ids
// are reported (docs/how-it-works.md, "What runs on each file", step 1);
// the malformed line stays in Expressions. A file holding only a malformed
// line keeps the documented behaviour: its known ids are what lc can say,
// answered only when no text matched.
func TestCodexReview4MalformedNotAnsweredBesideValid(t *testing.T) {
	d := NewDetector()
	content := "SPDX-License-Identifier: Apache-2.0\nSPDX-License-Identifier: (MIT OR\n"
	got := d.Detect("x.go", []byte(content))
	var ids []string
	for _, m := range got.Matches {
		ids = append(ids, m.LicenseIDs...)
	}
	if len(ids) != 1 || ids[0] != "Apache-2.0" {
		t.Errorf("matches = %v, want only Apache-2.0 from the valid line", ids)
	}
	malformed := 0
	for _, e := range got.Expressions {
		if e.Malformed {
			malformed++
		}
	}
	if malformed != 1 {
		t.Errorf("malformed expressions = %d, want 1 (still noted in Expressions)", malformed)
	}

	// Only a malformed line: unchanged, documented behaviour — the ids
	// that could be read are answered when no text matched.
	got = d.Detect("x.go", []byte("SPDX-License-Identifier: (MIT OR\n"))
	ids = nil
	for _, m := range got.Matches {
		ids = append(ids, m.LicenseIDs...)
	}
	if len(ids) != 1 || ids[0] != "MIT" {
		t.Errorf("malformed-only matches = %v, want MIT kept as documented", ids)
	}
}

// Codex finding 5: an expression longer than the 1000-byte limit was cut
// and the prefix accepted as valid, dropping the licences at the end.
func TestCodexReview5LongExpressionIsMalformed(t *testing.T) {
	text := strings.Repeat("MIT OR ", 141) + "MIT AND MIT-0 OR Apache-2.0"
	if len(text) <= spdxMaxLineBytes {
		t.Fatalf("test expression is %d bytes, want over %d", len(text), spdxMaxLineBytes)
	}
	d := &SpdxDetector{}
	exprs := d.SpdxDetect("SPDX-License-Identifier: " + text + "\n")
	if len(exprs) != 1 {
		t.Fatalf("expressions = %d, want 1", len(exprs))
	}
	if !exprs[0].Malformed {
		t.Errorf("long expression accepted as valid, text = %q", exprs[0].Text)
	}
}

// Codex finding 6: normalisation dropped the "+" of "mit+" (the canonical
// id comparison was case-sensitive) and of an id in a WITH expression (the
// renderer used the base id).
func TestCodexReview6PlusSurvivesNormalisation(t *testing.T) {
	d := &SpdxDetector{}
	cases := []struct{ in, text, id string }{
		{"SPDX-License-Identifier: mit+", "MIT+", "MIT"},
		{"SPDX-License-Identifier: MIT+", "MIT+", "MIT"},
		{"SPDX-License-Identifier: MIT+ WITH Classpath-exception-2.0", "MIT+ WITH Classpath-exception-2.0", "MIT"},
		{"SPDX-License-Identifier: gpl-2.0+", "GPL-2.0+", "GPL-2.0+"},
	}
	for _, c := range cases {
		exprs := d.SpdxDetect(c.in + "\n")
		if len(exprs) != 1 {
			t.Errorf("%q gave %d expressions, want 1", c.in, len(exprs))
			continue
		}
		if exprs[0].Text != c.text {
			t.Errorf("%q: Text = %q, want %q", c.in, exprs[0].Text, c.text)
		}
		if len(exprs[0].Licenses) == 0 || exprs[0].Licenses[0].ID != c.id {
			t.Errorf("%q: first licence = %v, want %q", c.in, exprs[0].Licenses, c.id)
		}
		if exprs[0].Malformed {
			t.Errorf("%q: expression malformed, want valid", c.in)
		}
	}
}

// Codex finding 9: reference ids must satisfy the SPDX 2.3 idstring
// grammar; ones that do not are unknown, never known and emitted verbatim.
func TestCodexReview9LicenseRefGrammar(t *testing.T) {
	d := &SpdxDetector{}
	valid := []string{
		"LicenseRef-foo",
		"LicenseRef-good.1-2",
		"DocumentRef-doc1:LicenseRef-x",
	}
	for _, id := range valid {
		exprs := d.SpdxDetect("SPDX-License-Identifier: " + id + "\n")
		if len(exprs) != 1 || len(exprs[0].Licenses) != 1 || !exprs[0].Licenses[0].Known {
			t.Errorf("%q: got %v, want one known id", id, exprs)
		}
	}
	invalid := []string{
		"LicenseRef-a:b",
		"LicenseRef-",
		"LicenseRef-ä", // ä is not an idstring character
		"licenseref-lower",
		"DocumentRef-only",
	}
	for _, id := range invalid {
		exprs := d.SpdxDetect("SPDX-License-Identifier: " + id + "\n")
		for _, e := range exprs {
			for _, lic := range e.Licenses {
				if lic.Known {
					t.Errorf("%q reported known, want unknown: it fails the SPDX idstring grammar", id)
				}
			}
		}
	}
}

// Codex finding 10: a generated LicenseRef could collide with an explicit
// LicenseRef id from another file, and both shared one extracted record.
func TestCodexReview10GeneratedRefDoesNotCollideWithExplicit(t *testing.T) {
	results := []FileResult{
		{Path: "a.txt", SHA1: strings.Repeat("a", 40), Detection: Detection{Expressions: []Expression{{
			Text:     "AcmeCustom",
			Licenses: []ExpressionID{{ID: "AcmeCustom"}},
		}}}},
		{Path: "b.txt", SHA1: strings.Repeat("b", 40), Detection: Detection{Expressions: []Expression{{
			Text:     "LicenseRef-AcmeCustom",
			Licenses: []ExpressionID{{ID: "LicenseRef-AcmeCustom", Known: true}},
		}}}},
	}
	doc := newSpdxDocument(NewReport(results), spdxGoldenOptions())
	seen := map[string]string{}
	for _, e := range doc.Extracted {
		if other, ok := seen[e.LicenseID]; ok {
			t.Errorf("two ids share the reference %q: %q and %q", e.LicenseID, other, e.LicenseName)
		}
		seen[e.LicenseID] = e.LicenseName
	}
	if len(doc.Extracted) != 2 {
		t.Fatalf("extracted licences = %v, want two distinct references", doc.Extracted)
	}
	if _, ok := seen["LicenseRef-AcmeCustom"]; !ok {
		t.Errorf("extracted licences = %v, want the explicit LicenseRef-AcmeCustom kept as it is", seen)
	}
}

// Codex finding 11: the panic counter was a field of the Scanner, so two
// Scans running at once on one Scanner shared it: one resetting it could
// swallow the other's panics, or mix both scans' panics into one count.
// The counter is per Scan now, so each Scan reports only its own.
func TestCodexReview11PanicCounterIsPerScan(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"p1.go", "p2.go", "p3.go"} {
		scanFile(t, dir, name, []byte("package main"))
	}

	old := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(old)
	runtime.GOMAXPROCS(1)

	// The one Scanner, whose detector is nil makes every file's
	// detection panic. Both scans run on it, as the review allows.
	scanner := newTestScanner(t, dir)
	scanner.detector = nil

	// Scan A is held before its third file, after its first two already
	// panicked; Scan B runs to completion in between. B's start used to
	// reset the shared counter, so A then counted B's panics as its own
	// and reported four where A had three.
	atThird := make(chan struct{})
	release := make(chan struct{})
	var hookMu sync.Mutex
	blocked := false
	scanner.detectHook = func(location string) {
		if filepath.Base(location) != "p3.go" {
			return
		}
		// Only the first scan to reach p3 blocks: A gets there first
		// (the test waits for atThird before starting B), so B walks
		// past and completes.
		hookMu.Lock()
		first := !blocked
		blocked = true
		hookMu.Unlock()
		if first {
			close(atThird)
			<-release
		}
	}

	errA := make(chan error, 1)
	go func() {
		errA <- scanner.Scan(context.Background(), func(FileResult) {})
	}()

	<-atThird
	errB := scanner.Scan(context.Background(), func(FileResult) {})
	close(release)

	for name, err := range map[string]error{"A": <-errA, "B": errB} {
		if !errors.Is(err, ErrInternal) {
			t.Fatalf("Scan %s error = %v, want it to match ErrInternal", name, err)
		}
		// Every panic in the message is that scan's own: three files
		// panicked in each.
		if !strings.Contains(err.Error(), "3 file(s)") {
			t.Errorf("Scan %s error = %v, want it to count its own 3 panics", name, err)
		}
	}
}

// rewrap60 reflows a text to 60 columns the way the accuracy benchmark's
// rewrap change does: paragraphs are joined and refilled, blank lines
// kept. It is here, not imported, because the benchmark is a separate
// command.
func rewrap60(s string) string {
	const width = 60
	var out strings.Builder
	for _, para := range strings.Split(s, "\n\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			continue
		}
		line := words[0]
		for _, w := range words[1:] {
			if len(line)+1+len(w) > width {
				out.WriteString(line)
				out.WriteByte('\n')
				line = w
			} else {
				line += " " + w
			}
		}
		out.WriteString(line)
		out.WriteString("\n\n")
	}
	return out.String()
}

// Codex finding 4's fix: a licence-named file whose text the matcher
// confirms as a whole licence quotes example SPDX lines of its own, and
// those lines are examples, not declarations. The text answers and the
// quoted lines answer nothing. SPDX lines outside any matched text still
// answer as before, and other kinds of file are unchanged.
func TestCodexReview4QuotedSpdxLinesInLicenceText(t *testing.T) {
	// CAL-1.0 quotes two example SPDX lines in its own text, one for
	// itself and one for the exception that shares its text. Plain, the
	// two names are one record and the texts already decide. Rewrapped,
	// the first line merges with the words after it and turns malformed
	// (finding 4), so only the exception's line was left and answered:
	// the wrong licence of the pair.
	cal := readSpdxLicence(t, "CAL-1.0").LicenseText
	for name, in := range map[string]string{"plain": cal, "rewrapped": rewrap60(cal)} {
		d := NewDetector()
		got := d.Detect("LICENSE", []byte(in))
		if ids := matchIDs(got.Matches); len(ids) != 1 || ids[0] != "CAL-1.0" {
			t.Errorf("CAL-1.0 text %s: matches = %v, want only CAL-1.0", name, ids)
		}
	}

	// A LICENSE whose first line is an SPDX header above the MIT text:
	// the header states the file, it is not an example quoted inside the
	// text, so it answers from the line as before, at 100 by SPDX.
	mit := readSpdxLicence(t, "MIT").LicenseText
	d := NewDetector()
	got := d.Detect("LICENSE", []byte("SPDX-License-Identifier: MIT\n\n"+mit))
	if len(got.Matches) != 1 || got.Matches[0].Method != MatchTypeSpdx ||
		got.Matches[0].Score != 100 || len(got.Matches[0].LicenseIDs) != 1 ||
		got.Matches[0].LicenseIDs[0] != "MIT" {
		t.Errorf("MIT text under an SPDX header: matches = %+v, want the SPDX MIT match at 100", got.Matches)
	}

	// A LICENSE that is only an SPDX line holds no text to quote it:
	// the line answers as before.
	d = NewDetector()
	got = d.Detect("LICENSE", []byte("SPDX-License-Identifier: Apache-2.0\n"))
	if len(got.Matches) != 1 || got.Matches[0].Method != MatchTypeSpdx ||
		got.Matches[0].Score != 100 || len(got.Matches[0].LicenseIDs) != 1 ||
		got.Matches[0].LicenseIDs[0] != "Apache-2.0" {
		t.Errorf("SPDX line only: matches = %+v, want the SPDX Apache-2.0 match at 100", got.Matches)
	}

	// A licence file quoting an example SPDX line for a different id
	// than its text: the text answers, the example answers nothing.
	apache := readSpdxLicence(t, "Apache-2.0").LicenseText
	lines := strings.Split(apache, "\n")
	var quoted []string
	quoted = append(quoted, lines[:3]...)
	quoted = append(quoted,
		"For example, a project may show the notice:",
		"SPDX-License-Identifier: MIT",
		"")
	quoted = append(quoted, lines[3:]...)
	d = NewDetector()
	got = d.Detect("LICENSE", []byte(strings.Join(quoted, "\n")))
	if ids := matchIDs(got.Matches); len(ids) != 1 || ids[0] != "Apache-2.0" {
		t.Errorf("Apache text quoting an MIT example: matches = %v, want Apache-2.0", ids)
	}

	// Files of other kinds are unchanged: a quoted-looking SPDX line in
	// a source file is still answered from the line.
	d = NewDetector()
	got = d.Detect("x.go", []byte("package main\n// SPDX-License-Identifier: MIT\n"))
	if ids := matchIDs(got.Matches); len(ids) != 1 || ids[0] != "MIT" {
		t.Errorf("source file: matches = %v, want MIT", ids)
	}
}

// matchIDs flattens the ids of the matches into one list.
func matchIDs(matches []Match) []string {
	var ids []string
	for _, m := range matches {
		ids = append(ids, m.LicenseIDs...)
	}
	return ids
}
