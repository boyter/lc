// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"slices"
	"strings"
	"testing"
)

// TestPasted0BsdAndNunitReportBoth pins the fault from the 2.5 review:
// NUnit's licence pasted after 0BSD's used to be reported as Zlib, the
// licence whose wording NUnit's shares most. On the current data and
// matcher both licences are found and neither Zlib record is, in
// either order of the paste.
func TestPasted0BsdAndNunitReportBoth(t *testing.T) {
	zero := readSpdxLicence(t, "0BSD")
	nunit := readSpdxLicence(t, "Nunit")
	for _, tc := range []struct{ name, content string }{
		{"0bsd-then-nunit", zero.LicenseText + "\n\n" + nunit.LicenseText},
		{"nunit-then-0bsd", nunit.LicenseText + "\n\n" + zero.LicenseText},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := testDetector().Detect("LICENSE", []byte(tc.content))
			reported := []string{}
			for _, m := range got.Matches {
				reported = append(reported, m.LicenseIDs...)
			}
			for _, want := range []string{"0BSD", "Nunit"} {
				if !slices.Contains(reported, want) {
					t.Errorf("pasted file must report %s, got %v", want, reported)
				}
			}
			for _, bad := range []string{"Zlib", "zlib-acknowledgement"} {
				if slices.Contains(reported, bad) {
					t.Errorf("pasted file must not report %s, got %v", bad, reported)
				}
			}
		})
	}
}

// TestQuotedBoilerplateIsNotANotice is the guard of 2026-12-14: a doc
// that quotes a licence family's boilerplate conditions in prose holds
// the shared words of every licence of that family, and the notice pass
// used to answer whichever sample happened to align best (Saxpath, on
// one measured file). With the crowd not clearly ahead and the span
// naming no licence of its own, nothing is reported. The second case
// pins the other side: a file holding one licence's notice cut short
// leaves a crowd too, but its own record stands well ahead, so it is
// still answered.
func TestQuotedBoilerplateIsNotANotice(t *testing.T) {
	quoted := `Bundled library notes

This project bundles several libraries. The redistribution terms of one
of them require the following:

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice,
   this list of conditions and the following disclaimer.
2. Redistributions in binary form must reproduce the above copyright
   notice, this list of conditions and the following disclaimer in the
   documentation and/or other materials provided with the distribution.

See each library's own files for the full text.
`
	t.Run("quoted-conditions-name-nothing", func(t *testing.T) {
		got := testDetector().Detect("LICENSE", []byte(quoted))
		if len(got.Matches) != 0 {
			t.Errorf("a doc quoting the conditions names no licence, got %v", describeMatches(got.Matches))
		}
	})

	t.Run("own-notice-cut-short-still-answers", func(t *testing.T) {
		// The same shape of file the crowd rule must not touch: the
		// cut case the accuracy set holds, which the crowd of the
		// family's boilerplate leaves its own record well ahead on.
		lic := readSpdxLicence(t, "HPND-SMC")
		cut := lic.LicenseText[:len(lic.LicenseText)*3/4]
		got := testDetector().Detect("LICENSE", []byte(cut))
		if len(got.Matches) != 1 {
			t.Fatalf("HPND-SMC cut to three quarters: want one match, got %v", describeMatches(got.Matches))
		}
		if !slices.Contains(got.Matches[0].LicenseIDs, "HPND-SMC") {
			t.Errorf("HPND-SMC cut to three quarters: want HPND-SMC, got %v", describeMatches(got.Matches))
		}
		if strings.Contains(got.Matches[0].Method, "SPDX") {
			t.Errorf("the cut case must be answered the way it is answered today, got method %s", got.Matches[0].Method)
		}
	})
}
