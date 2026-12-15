// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// proprietaryText is the statement searchcode's files held: a copyright
// line reserving all rights, then the words saying the software is
// proprietary and may not be copied.
const proprietaryText = `Copyright (c) 2020 Acme Corp. All rights reserved. This software is proprietary and confidential. Unauthorized copying is prohibited.
`

// TestProprietaryStatementIsTheAnswer checks a licence file holding a
// proprietary statement and nothing else answers ScanCode's reference id
// for it, at score 100, on the lines of the statement (plan 5.2, item 4).
func TestProprietaryStatementIsTheAnswer(t *testing.T) {
	got := testDetector().Detect("license.md", []byte(proprietaryText))
	if !got.LicenceFile {
		t.Error("license.md should be seen as a licence file")
	}
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	if len(got.Expressions) != 0 {
		t.Errorf("expressions = %+v, want none", got.Expressions)
	}
	m := got.Matches[0]
	if !slices.Equal(m.LicenseIDs, []string{proprietaryLicenseRefID}) {
		t.Errorf("LicenseIDs = %v, want [%s]", m.LicenseIDs, proprietaryLicenseRefID)
	}
	if m.Method != MatchTypeProprietary {
		t.Errorf("Method = %q, want %q", m.Method, MatchTypeProprietary)
	}
	if m.Score != 100 {
		t.Errorf("Score = %v, want 100", m.Score)
	}
	if m.StartLine != 1 || m.EndLine != 1 {
		t.Errorf("lines = %d-%d, want 1-1: the statement is that one line", m.StartLine, m.EndLine)
	}
}

// TestProprietaryStatementLines checks the match carries the first and
// the last line of the paragraph the statement is: the reservation and
// the proprietary wording are one statement when they sit in one run of
// lines, and the line above it is not part of it.
func TestProprietaryStatementLines(t *testing.T) {
	content := "Acme Corp\n\nCopyright (c) 2020 Acme Corp.\nAll rights reserved.\nThis software is proprietary.\n\nEnd.\n"
	got := testDetector().Detect("LICENSE", []byte(content))
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if m.StartLine != 3 || m.EndLine != 5 {
		t.Errorf("lines = %d-%d, want 3-5: the paragraph of the statement", m.StartLine, m.EndLine)
	}
}

// TestProprietaryStatementIsOneParagraph checks both halves have to be in
// the one paragraph: the reservation in one paragraph and the wording in
// another is not one statement. That is what keeps a licence text lc could
// not identify — Net-SNMP's, which holds the CMU "All Rights Reserved"
// copyright line and the Apache-2.0 "may not be used to endorse" clause in
// different paragraphs — from being called proprietary (assets/accuracy,
// the changed/cut cases). It is also why nothing in ./dataset is named by
// the rule: dataset/nuclide/LICENSE keeps its two halves apart too.
func TestProprietaryStatementIsOneParagraph(t *testing.T) {
	content := "Copyright (c) 2015 Acme Inc. All rights reserved.\n\n" +
		"Acme owns all intellectual property and other proprietary rights in this work.\n"
	got := testDetector().Detect("LICENSE", []byte(content))
	if len(got.Matches) != 0 {
		t.Errorf("got %+v, want nothing: the halves are in different paragraphs", got.Matches)
	}
}

// TestProprietaryStatementOnlyInALicenceFile checks the same words in a
// source file or a README find nothing: "all rights reserved" is the
// ordinary copyright line of a BSD and MIT notice, and only licence-named
// files are looked at.
func TestProprietaryStatementOnlyInALicenceFile(t *testing.T) {
	for _, name := range []string{"main.go", "README.md", "src/license.h", "docs/licensing.md"} {
		if KindOf(name) == KindLicence {
			t.Fatalf("%s is a licence file, so it is not a case of this test", name)
		}
		got := testDetector().Detect(name, []byte(proprietaryText))
		if len(got.Matches) != 0 || len(got.Expressions) != 0 {
			t.Errorf("%s: got %+v, want nothing", name, got)
		}
	}
}

// TestProprietaryStatementNeedsBothHalves checks a statement has to
// reserve all rights and say something proprietary: a reservation alone
// is what every BSD and MIT copyright line says too.
func TestProprietaryStatementNeedsBothHalves(t *testing.T) {
	for _, content := range []string{
		"All rights reserved.\n",
		"Copyright (c) 2020 Acme Corp.\n",
		"This software is proprietary and confidential.\n",
		"May not be copied without the prior written permission of Acme Corp.\n",
	} {
		got := testDetector().Detect("LICENSE", []byte(content))
		if len(got.Matches) != 0 {
			t.Errorf("%q: got %+v, want nothing", content, got.Matches)
		}
	}
}

// TestEveryProprietaryPhrase fires on each of the wordings the rule
// knows, on its own beside the reservation.
func TestEveryProprietaryPhrase(t *testing.T) {
	for _, phrase := range proprietaryPhrases {
		content := "Copyright (c) 2020 Acme Corp. All rights reserved. You " + phrase + " without the written permission of Acme Corp.\n"
		got := testDetector().Detect("LICENSE", []byte(content))
		if len(got.Matches) != 1 || got.Matches[0].LicenseIDs[0] != proprietaryLicenseRefID {
			t.Errorf("%q: got %+v, want the proprietary match", phrase, got.Matches)
		}
	}
}

// TestProprietaryStatementLosesToALicence checks a real licence text is
// the answer, and only the answer, whatever it says about rights: the MIT
// text, and the AFL-1.1 text which does hold "all rights reserved", are
// neither called proprietary nor given that match beside them.
func TestProprietaryStatementLosesToALicence(t *testing.T) {
	for _, id := range []string{"MIT", "AFL-1.1"} {
		lic := readSpdxLicence(t, id)
		// AFL-1.1's text reserves all rights, so it is the case that
		// would fire the rule if it ran on a file nothing else was found
		// in. MIT's text does not hold the phrase, and neither may be
		// answered as proprietary.
		if id == "AFL-1.1" && !strings.Contains(strings.ToLower(lic.LicenseText), allRightsReservedPhrase) {
			t.Fatalf("the %s text holds no %q, so the test proves nothing", id, allRightsReservedPhrase)
		}
		got := testDetector().Detect("LICENSE", []byte(lic.LicenseText))
		if len(got.Matches) == 0 {
			t.Fatalf("the %s text was not found at all", id)
		}
		if got.Matches[0].LicenseIDs[0] != id {
			t.Errorf("%s: LicenseIDs = %v, want %s first", id, got.Matches[0].LicenseIDs, id)
		}
		for _, m := range got.Matches {
			if m.Method == MatchTypeProprietary {
				t.Errorf("%s: also answered %q", id, m.Method)
			}
		}
	}
}

// TestProprietaryIsAKnownID checks the id is read as a known licence id
// wherever lc validates ids, so an SPDX line naming it is understood, and
// that it is a match and not a licence of the database: no text is baked
// for it.
func TestProprietaryIsAKnownID(t *testing.T) {
	found := false
	for _, id := range spdxLicenseIds {
		if id == proprietaryLicenseRefID {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s is not among the ids lc knows", proprietaryLicenseRefID)
	}
	if _, ok := licenceRefInfos[proprietaryLicenseRefID]; ok {
		t.Errorf("%s has no licence text, but the data lc carries holds one", proprietaryLicenseRefID)
	}
	got := testDetector().Detect("a.go", []byte("SPDX-License-Identifier: "+proprietaryLicenseRefID+"\n"))
	if len(got.Expressions) != 1 {
		t.Fatalf("no expression found")
	}
	lic := got.Expressions[0].Licenses
	if len(lic) != 1 || lic[0].ID != proprietaryLicenseRefID || !lic[0].Known {
		t.Errorf("got %+v, want one known %s", lic, proprietaryLicenseRefID)
	}
}

// TestSPDXDeclaresTheProprietaryReference checks both SPDX writers
// declare the reference the rule reports, with the name and the text the
// rule gives it, as SPDX 2.3 asks of a hasExtractedLicensingInfos entry,
// and declare it only when it is used.
func TestSPDXDeclaresTheProprietaryReference(t *testing.T) {
	results := []FileResult{{
		Path:      "license.md",
		SHA1:      strings.Repeat("a", 40),
		Detection: testDetector().Detect("license.md", []byte(proprietaryText)),
	}}
	if len(results[0].Matches) != 1 {
		t.Fatalf("the detection is not the proprietary match: %+v", results[0].Detection)
	}
	doc := newSpdxDocument(NewReport(results), spdxGoldenOptions())
	if len(doc.Extracted) != 1 {
		t.Fatalf("extracted licences = %+v, want the one %s", doc.Extracted, proprietaryLicenseRefID)
	}
	e := doc.Extracted[0]
	if e.LicenseID != proprietaryLicenseRefID {
		t.Errorf("LicenseID = %q", e.LicenseID)
	}
	if e.LicenseName != proprietaryLicenseRefName {
		t.Errorf("LicenseName = %q, want %q", e.LicenseName, proprietaryLicenseRefName)
	}
	if e.ExtractedText != proprietaryLicenseRefText {
		t.Errorf("ExtractedText = %q, want %q", e.ExtractedText, proprietaryLicenseRefText)
	}

	tv, err := NewFormatter("spdx", spdxGoldenOptions())
	if err != nil {
		t.Fatal(err)
	}
	var tvBuf bytes.Buffer
	if err := tv.Format(&tvBuf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	out := tvBuf.String()
	for _, want := range []string{
		"LicenseID: " + proprietaryLicenseRefID,
		"LicenseName: " + proprietaryLicenseRefName,
		"ExtractedText: <text>" + proprietaryLicenseRefText,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the tag-value document holds no %q:\n%s", want, out)
		}
	}

	js, err := NewFormatter("spdx-json", spdxGoldenOptions())
	if err != nil {
		t.Fatal(err)
	}
	var jsBuf bytes.Buffer
	if err := js.Format(&jsBuf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Extracted []spdxExtractedLicence `json:"hasExtractedLicensingInfos"`
	}
	if err := json.Unmarshal(jsBuf.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Extracted) != 1 || decoded.Extracted[0].LicenseID != proprietaryLicenseRefID ||
		decoded.Extracted[0].LicenseName != proprietaryLicenseRefName ||
		decoded.Extracted[0].ExtractedText != proprietaryLicenseRefText {
		t.Errorf("hasExtractedLicensingInfos = %+v", decoded.Extracted)
	}
}
