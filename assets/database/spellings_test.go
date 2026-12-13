// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"strings"
	"testing"
)

// The tests of the TO-FIX name data: the CC0 human-readable waiver
// baked as notice data.

// TestCC0WaiverNotice checks the CC0 human-readable waiver is baked
// as notice data of CC0-1.0: the sentence with the name of the person
// waiving out, so a file filling the name in holds every word.
func TestCC0WaiverNotice(t *testing.T) {
	licenses := []licenceRecord{{
		licenseIds: []string{cc0WaiverID},
		texts:      []string{"Creative Commons Legal Code\n\nCC0 1.0 Universal\n"},
	}}
	buildNotices(licenses)
	lic := &licenses[0]
	var waiver *embeddedHeader
	for i := range lic.headerOut {
		h := &lic.headerOut[i]
		if strings.Contains(strings.Join(h.Words, " "), "waived all copyright") {
			waiver = h
		}
	}
	if waiver == nil {
		t.Fatalf("no CC0 waiver notice baked: %+v", lic.headerOut)
	}
	if waiver.Phrase {
		t.Errorf("the waiver is notice data, not a derived phrase")
	}
	joined := strings.Join(waiver.Words, " ")
	for _, want := range []string{"to the extent possible under law", "has waived all copyright", "to this work"} {
		if !strings.Contains(joined, want) {
			t.Errorf("waiver notice lacks %q: %q", want, joined)
		}
	}
	if strings.Contains(joined, "person") || strings.Contains(joined, "waiving") {
		t.Errorf("the name placeholder stayed in the notice: %q", joined)
	}
}
