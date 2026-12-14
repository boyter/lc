// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"regexp"
	"strings"
	"testing"
)

// TestTextRecordsSource checks the generated id-to-record table: the
// retired ids out of an answer, records with no texts left out, and
// records with identical texts collapsed into the one with the shortest
// id, as the run-time matcher collapses them.
func TestTextRecordsSource(t *testing.T) {
	records := []embeddedRecord{
		// One text under three names, the third one SPDX has retired.
		{
			LicenseIds: []string{"GPL-3.0-only", "GPL-3.0-or-later", "GPL-3.0"},
			Deprecated: []string{"GPL-3.0"},
			Texts:      []embeddedText{{Words: []string{"one", "text"}}},
		},
		// A text of its own.
		{LicenseIds: []string{"MIT"}, Texts: []embeddedText{{Words: []string{"a", "different", "text"}}}},
		// A record with no texts answers nothing.
		{LicenseIds: []string{"Collapsed-Away"}},
		// The same text under two ids: collapsed into the one with the
		// shortest id, AAA-Base, and ZZZ-Later answers nothing.
		{LicenseIds: []string{"ZZZ-Later"}, Texts: []embeddedText{{Words: []string{"same", "text"}}}},
		{LicenseIds: []string{"AAA-Base"}, Texts: []embeddedText{{Words: []string{"same", "text"}}}},
	}
	src := textRecordsSource(records)

	// gofmt aligns the values, so the entries are matched with room for
	// the padding between the key and the record.
	for _, want := range []string{
		`"GPL-3.0-only":\s*\{0\}`,
		`"GPL-3.0-or-later":\s*\{0\}`,
		`"MIT":\s*\{1\}`,
		`"AAA-Base":\s*\{4\}`,
	} {
		if !regexp.MustCompile(want).MatchString(src) {
			t.Errorf("the table lacks %s", want)
		}
	}
	if !strings.Contains(src, "DO NOT EDIT") {
		t.Error("the generated file lacks the do-not-edit marker")
	}
	for _, unwanted := range []string{`"GPL-3.0":`, `"Collapsed-Away"`, `"ZZZ-Later"`} {
		if strings.Contains(src, unwanted) {
			t.Errorf("the table holds %q, which no record should answer", unwanted)
		}
	}
	if !regexp.MustCompile(`^// SPDX-License-Identifier: AGPL-3\.0-only`).MatchString(src) {
		t.Error("the generated file lacks the SPDX header")
	}
}
