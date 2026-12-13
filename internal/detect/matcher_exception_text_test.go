// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// The general path: an SPDX exception's own text pasted beside a
// licence's text is found in the part of the file the licence's span
// does not cover, and answers BASE WITH EXCEPTION. The test files are
// built from the real texts the embedded data holds: the licence's own
// text and the exception's, in the layout the real files use — the
// licence first, the exception after it under its own heading.

// embeddedExceptionWithID returns the baked SPDX exception with the id,
// decoded straight from the data.
func embeddedExceptionWithID(t *testing.T, id string) embeddedException {
	t.Helper()
	var db embeddedDatabase
	if err := json.Unmarshal(licenceDatabase, &db); err != nil {
		t.Fatal(err)
	}
	for _, e := range db.Exceptions {
		if e.LicenseExceptionId == id {
			return e
		}
	}
	t.Fatalf("the embedded data bakes no exception with the id %s", id)
	return embeddedException{}
}

// exceptionFile lays an exception's text out under a licence's text the
// way the real files do it, the LLVM LICENSE.TXT among them.
func exceptionFile(t *testing.T, licenceID, exceptionID string) []byte {
	t.Helper()
	lic := embeddedRecordWithID(t, licenceID)
	exc := embeddedExceptionWithID(t, exceptionID)
	return []byte(strings.Join(lic.Texts[0].Words, "\n") + "\n\n" +
		strings.Join(exc.Words, "\n") + "\n")
}

// withAnswer returns the match carrying the exceptions of the detection,
// or nil: exactly one match may carry an exception, and it is the answer.
func withAnswer(t *testing.T, res Detection) *Match {
	t.Helper()
	var got *Match
	count := 0
	for i := range res.Matches {
		if len(res.Matches[i].Exceptions) == 0 {
			continue
		}
		count++
		got = &res.Matches[i]
	}
	if count > 1 {
		t.Fatalf("want at most one match with an exception, got %d in %v", count, res.Matches)
	}
	return got
}

func TestDetectFoldsLLVMExceptionOntoApacheText(t *testing.T) {
	// The LLVM project's LICENSE.TXT layout: the Apache-2.0 text, then
	// "---- LLVM Exceptions to the Apache 2.0 License ----" and the
	// exception after it. LLVM-exception has no combined record, so its
	// base comes from the file: the licence whose text matched.
	content := exceptionFile(t, "Apache-2.0", "LLVM-exception")
	heading := strings.Join(embeddedExceptionWithID(t, "LLVM-exception").Words[:8], "\n")
	if !strings.Contains(string(content), heading) {
		t.Fatalf("the test file holds no LLVM exception heading (%q)", heading)
	}
	res := NewDetector().Detect("LICENSE", content)
	if err := NewDetector().Err(); err != nil {
		t.Fatal(err)
	}
	m := withAnswer(t, res)
	if m == nil {
		t.Fatalf("Apache-2.0 with the LLVM exception answered plain: %v", res.Matches)
	}
	if !slices.Equal(m.Exceptions, []string{"LLVM-exception"}) {
		t.Errorf("exceptions = %v, want [LLVM-exception]", m.Exceptions)
	}
	if !slices.Contains(m.LicenseIDs, "Apache-2.0") {
		t.Errorf("the folded match carries %v, want Apache-2.0-only among the ids", m.LicenseIDs)
	}
	if m.Method != MatchTypeText {
		t.Errorf("method = %q, want Text", m.Method)
	}
}

func TestDetectFoldsGCCException31OntoGPL3Text(t *testing.T) {
	// GPL-3.0 text with the GCC Runtime Library Exception 3.1 after it:
	// the base comes from the data, the GPL-3.0-with-GCC-exception
	// record tying GCC-exception-3.1 to GPL-3.0.
	content := exceptionFile(t, "GPL-3.0-only", "GCC-exception-3.1")
	res := NewDetector().Detect("LICENSE", content)
	m := withAnswer(t, res)
	if m == nil {
		t.Fatalf("GPL-3.0 with the GCC exception 3.1 answered plain: %v", res.Matches)
	}
	if !slices.Equal(m.Exceptions, []string{"GCC-exception-3.1"}) {
		t.Errorf("exceptions = %v, want [GCC-exception-3.1]", m.Exceptions)
	}
	if !slices.Contains(m.LicenseIDs, "GPL-3.0-only") {
		t.Errorf("the folded match carries %v, want GPL-3.0-only among the ids", m.LicenseIDs)
	}
}

func TestDetectFoldsClasspathExceptionOntoGPL2Text(t *testing.T) {
	// GPL-2.0 text with the Classpath exception after it, and no
	// combined record in the file: the general path, with the base from
	// the data, the GPL-2.0-with-classpath-exception record tying
	// Classpath-exception-2.0 to GPL-2.0.
	content := exceptionFile(t, "GPL-2.0-only", "Classpath-exception-2.0")
	res := NewDetector().Detect("LICENSE", content)
	m := withAnswer(t, res)
	if m == nil {
		t.Fatalf("GPL-2.0 with the Classpath exception answered plain: %v", res.Matches)
	}
	if !slices.Equal(m.Exceptions, []string{"Classpath-exception-2.0"}) {
		t.Errorf("exceptions = %v, want [Classpath-exception-2.0]", m.Exceptions)
	}
	if !slices.Contains(m.LicenseIDs, "GPL-2.0-only") {
		t.Errorf("the folded match carries %v, want GPL-2.0-only among the ids", m.LicenseIDs)
	}
}

func TestDetectKeepsPlainApachePlain(t *testing.T) {
	// The Apache-2.0 text alone stays a plain Apache-2.0: no exception
	// text is in the file, so none is answered.
	content := []byte(strings.Join(embeddedRecordWithID(t, "Apache-2.0").Texts[0].Words, "\n"))
	res := NewDetector().Detect("LICENSE", content)
	if m := withAnswer(t, res); m != nil {
		t.Errorf("a plain Apache-2.0 file carries the exception %v: %v", m.Exceptions, res.Matches)
	}
}

func TestDetectNeverFoldsTextFoundExceptionWithoutItsBase(t *testing.T) {
	// The LLVM exception text alone, with no licence text beside it: no
	// WITH is answered, however the file is matched.
	exc := embeddedExceptionWithID(t, "LLVM-exception")
	content := []byte(strings.Join(exc.Words, "\n") + "\n")
	res := NewDetector().Detect("LICENSE", content)
	if m := withAnswer(t, res); m != nil {
		t.Errorf("a WITH was answered with no base licence text: %v", res.Matches)
	}
}

func TestDetectNeverChainsTwoExceptionsOnOneBase(t *testing.T) {
	// The GPL-2.0 text with the texts of two of its combined records,
	// the GCC and the Bison exception records: SPDX allows one WITH per
	// licence, so the answer carries the single best exception and
	// never "GPL-2.0-only WITH GCC-exception-2.0 WITH
	// Bison-exception-2.2".
	var b strings.Builder
	write := func(id string) {
		for _, w := range embeddedRecordWithID(t, id).Texts[0].Words {
			b.WriteString(w)
			b.WriteString("\n")
		}
	}
	write("GPL-2.0-only")
	write("GPL-2.0-with-GCC-exception")
	write("GPL-2.0-with-bison-exception")
	res := NewDetector().Detect("LICENSE", []byte(b.String()))
	if err := NewDetector().Err(); err != nil {
		t.Fatal(err)
	}
	m := withAnswer(t, res)
	if m == nil {
		t.Fatalf("no exception was answered at all: %v", res.Matches)
	}
	if len(m.Exceptions) != 1 {
		t.Errorf("exceptions = %v, want the single best one", m.Exceptions)
	}
	for _, x := range res.Matches {
		if strings.Count(matchDisplay(x), " WITH ") > 1 {
			t.Errorf("a match chains two exceptions: %q", matchDisplay(x))
		}
		for _, id := range x.LicenseIDs {
			if strings.Contains(strings.ToLower(id), "-with-") {
				t.Errorf("a deprecated combined id is still answered: %q", id)
			}
		}
	}
}
