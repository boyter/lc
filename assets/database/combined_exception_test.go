// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"slices"
	"strings"
	"testing"
)

// fakeExceptionBody is a long exception text, well past
// minExceptionWords, used as the text a combined record is built around.
const fakeExceptionBody = "As a special exception the copyright holders give you permission to link " +
	"this library with independent modules to produce an executable under terms of your choice, " +
	"provided that you also meet the terms of the license of every module you link, and you may " +
	"extend this exception to your own version of the library if you modify it, but you are not " +
	"obligated to do so and may delete the exception statement from your version instead."

// fakeShortVariant is a run of words of fakeExceptionBody that lies in
// order in it: the shorter text a record could be mistaken for.
var fakeShortVariant = wordsOf(fakeExceptionBody[:200])

func wordsOf(s string) []string {
	var out []string
	word := ""
	for _, r := range s {
		if r == ' ' || r == '\n' || r == ',' {
			if word != "" {
				out = append(out, word)
				word = ""
			}
			continue
		}
		word += string(r)
	}
	if word != "" {
		out = append(out, word)
	}
	return out
}

func TestCombinedExceptionsRecognisesTheExceptionByItsText(t *testing.T) {
	licenceBody := "The licence text of the fake base licence runs on and on with words of its own " +
		"that no exception holds, past the point where the licence ends and the exception begins."
	combined := licenceRecord{
		licenseIds: []string{"Fake-2.0-with-fake-exception"},
		texts:      []string{"insert fake licence text here\n\nFake Exception\n\n" + fakeExceptionBody},
		deprecated: map[string]bool{"Fake-2.0-with-fake-exception": true},
	}
	plain := licenceRecord{
		licenseIds: []string{"Fake-2.0-only"},
		texts:      []string{licenceBody},
	}
	untagged := licenceRecord{
		licenseIds: []string{"Fake-3.0-with-unknown-exception"},
		texts:      []string{"insert fake licence text here\n\n" + "words that no exception text at all holds "},
		deprecated: map[string]bool{"Fake-3.0-with-unknown-exception": true},
	}
	exceptions := []srcException{
		{LicenseExceptionId: "Fake-exception", LicenseExceptionText: fakeExceptionBody},
		{LicenseExceptionId: "Fake-exception-short", LicenseExceptionText: string(joinWords(fakeShortVariant))},
		{LicenseExceptionId: "Other-exception", LicenseExceptionText: "An unrelated exception of its own about something else entirely: " + fakeExceptionBody[:400]},
	}

	got := combinedExceptions([]licenceRecord{combined, plain, untagged}, exceptions)
	if len(got) != 1 {
		t.Fatalf("want one combined record tagged, got %v", got)
	}
	if got["Fake-2.0-with-fake-exception"] != "Fake-exception" {
		t.Errorf("exception = %q, want Fake-exception: the whole text must win over its own run of words",
			got["Fake-2.0-with-fake-exception"])
	}
}

func joinWords(ws []string) []byte {
	out := ""
	for i, w := range ws {
		if i > 0 {
			out += " "
		}
		out += w
	}
	return []byte(out)
}

func TestTagCombinedExceptionsSetsTheRecord(t *testing.T) {
	combined := licenceRecord{
		licenseIds: []string{"Fake-2.0-with-fake-exception"},
		texts:      []string{"insert fake licence text here\n\n" + fakeExceptionBody},
		deprecated: map[string]bool{"Fake-2.0-with-fake-exception": true},
	}
	out := []embeddedRecord{{
		LicenseIds: []string{"Fake-2.0-with-fake-exception"},
		Deprecated: []string{"Fake-2.0-with-fake-exception"},
	}}
	exceptions := []srcException{{LicenseExceptionId: "Fake-exception", LicenseExceptionText: fakeExceptionBody}}

	tagCombinedExceptions([]licenceRecord{combined}, out, exceptions)
	if out[0].Exception != "Fake-exception" {
		t.Errorf("Exception = %q, want Fake-exception", out[0].Exception)
	}
}

func TestExceptionSamplesBakeTextsAndTheBasesFromTheData(t *testing.T) {
	// The general path's data: every exception long enough to be told
	// from prose is baked with its cleaned words, and an exception a
	// deprecated combined record carries is baked with that record's
	// base, cut at "-with-". An exception no combined record carries is
	// baked with no bases: the matcher then lets any licence the file
	// text-matches take it.
	licenceBody := "The licence text of the fake base licence runs on and on with words of its own " +
		"that no exception holds, past the point where the licence ends and the exception begins."
	combined := licenceRecord{
		licenseIds: []string{"Fake-2.0-with-fake-exception"},
		texts:      []string{"insert fake licence text here\n\nFake Exception\n\n" + fakeExceptionBody},
		deprecated: map[string]bool{"Fake-2.0-with-fake-exception": true},
	}
	plain := licenceRecord{
		licenseIds: []string{"Fake-2.0-only"},
		texts:      []string{licenceBody},
	}
	exceptions := []srcException{
		{LicenseExceptionId: "Fake-exception", LicenseExceptionText: fakeExceptionBody},
		{LicenseExceptionId: "Fake-unattached-exception", LicenseExceptionText: fakeExceptionBody},
		{LicenseExceptionId: "Fake-tiny-exception", LicenseExceptionText: "a few words"},
	}
	out := []embeddedRecord{{LicenseIds: []string{"Fake-2.0-only"}}}

	got := exceptionSamples([]licenceRecord{combined, plain}, out, exceptions)
	byID := map[string]embeddedException{}
	for _, e := range got {
		byID[e.LicenseExceptionId] = e
	}
	if len(got) != 2 {
		t.Fatalf("want the two long exceptions baked, got %d: %v", len(got), got)
	}
	attached, ok := byID["Fake-exception"]
	if !ok {
		t.Fatalf("Fake-exception is not baked: %v", got)
	}
	if len(attached.Words) == 0 || !strings.EqualFold(string(wordsOf(fakeExceptionBody)[0]), attached.Words[0]) {
		t.Errorf("Fake-exception words = %v, want the cleaned text", attached.Words[:min(4, len(attached.Words))])
	}
	if !slices.Equal(attached.Bases, []string{"Fake-2.0"}) {
		t.Errorf("Fake-exception bases = %v, want [Fake-2.0]: the combined record names the base", attached.Bases)
	}
	if _, ok := byID["Fake-unattached-exception"]; !ok {
		t.Errorf("Fake-unattached-exception is not baked: %v", got)
	}
	if len(byID["Fake-unattached-exception"].Bases) != 0 {
		t.Errorf("Fake-unattached-exception bases = %v, want none", byID["Fake-unattached-exception"].Bases)
	}
}
