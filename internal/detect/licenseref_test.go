// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// amazonSLID is the id lc answers the Amazon Software License with: an
// SPDX reference id, the licence not being in the SPDX licence list
// (plan 5.2, item 5).
const amazonSLID = "LicenseRef-scancode-amazon-sl"

// amazonSLPath is the Amazon Software License as a test file: Amazon's
// own copy of the text, taken verbatim from the licence file Amazon
// ships (the UTF-8 byte order mark out).
const amazonSLPath = "testdata/licenseref/amazon-sl.txt"

// amazonSLText reads that file.
func amazonSLText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(amazonSLPath)
	if err != nil {
		t.Fatalf("reading the Amazon Software License text: %v", err)
	}
	text := string(raw)
	if len(text) < 1000 {
		t.Fatalf("the test file holds only %d bytes", len(text))
	}
	return text
}

// TestAmazonSoftwareLicenseText checks lc answers Amazon's own licence
// text with lc's own id for it, from the text alone, and at a high score:
// the text is what the database was built from, but the match has to
// come out of the matcher and not out of a rule naming the licence.
func TestAmazonSoftwareLicenseText(t *testing.T) {
	text := amazonSLText(t)
	got := testDetector().Detect("LICENSE.txt", []byte(text))
	if !got.LicenceFile {
		t.Errorf("LICENSE.txt should be seen as a licence file")
	}
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != amazonSLID {
		t.Fatalf("LicenseIDs = %v, want [%s]", m.LicenseIDs, amazonSLID)
	}
	if m.Method != MatchTypeText {
		t.Errorf("Method = %q, want %q", m.Method, MatchTypeText)
	}
	if m.Score < 99 {
		t.Errorf("Score = %v, want 99 or more", m.Score)
	}
}

// TestAmazonSoftwareLicenseIsAnSPDXID checks the id is read as a known
// licence id wherever lc validates ids: on an SPDX line, in any case.
func TestAmazonSoftwareLicenseIsAnSPDXID(t *testing.T) {
	found := false
	for _, id := range spdxLicenseIds {
		if id == amazonSLID {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s is not among the ids lc knows", amazonSLID)
	}
	for _, line := range []string{
		"SPDX-License-Identifier: " + amazonSLID,
		"# SPDX-License-Identifier: " + strings.ToLower(amazonSLID),
	} {
		got := testDetector().Detect("a.go", []byte(line+"\n"))
		if len(got.Expressions) != 1 {
			t.Fatalf("%q: no expression found", line)
		}
		lic := got.Expressions[0].Licenses
		if len(lic) != 1 || lic[0].ID != amazonSLID || !lic[0].Known {
			t.Errorf("%q: got %+v, want one known %s", line, lic, amazonSLID)
		}
	}
}

// TestAmazonSoftwareLicenseIsNotApache checks the id is not a licence
// lc hands out to another text: the Apache-2.0 text of the SPDX data
// answers Apache-2.0 and never lc's own reference id.
func TestAmazonSoftwareLicenseIsNotApache(t *testing.T) {
	lic := readSpdxLicence(t, "Apache-2.0")
	got := testDetector().Detect("LICENSE.txt", []byte(lic.LicenseText))
	if len(got.Matches) == 0 {
		t.Fatal("the Apache-2.0 text should be found")
	}
	for _, m := range got.Matches {
		for _, id := range m.LicenseIDs {
			if id == amazonSLID {
				t.Errorf("the Apache-2.0 text answers %s", amazonSLID)
			}
		}
	}
	if got.Matches[0].LicenseIDs[0] != "Apache-2.0" {
		t.Errorf("LicenseIDs = %v, want Apache-2.0 first", got.Matches[0].LicenseIDs)
	}
}

// TestSPDXDeclaresTheLicencesLcCarries checks both SPDX writers declare
// every LicenseRef- id the document uses with the licence's own name and
// whole text, as SPDX 2.3 asks of a hasExtractedLicensingInfos entry,
// and declare no id the document does not use.
func TestSPDXDeclaresTheLicencesLcCarries(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE.txt", SHA1: strings.Repeat("a", 40), Detection: Detection{
			LicenceFile: true,
			Matches:     []Match{{LicenseIDs: []string{amazonSLID}, Score: 100, Method: MatchTypeText}},
		}},
		// A file of another licence: its id is not a LicenseRef, so it
		// is declared for nothing.
		{Path: "a.go", SHA1: strings.Repeat("b", 40), Detection: Detection{
			Expressions: []Expression{{Text: "MIT", Licenses: []ExpressionID{{ID: "MIT", Known: true}}}},
		}},
	}
	doc := newSpdxDocument(NewReport(results), spdxGoldenOptions())
	if len(doc.Extracted) != 1 {
		t.Fatalf("extracted licences = %+v, want the one %s", doc.Extracted, amazonSLID)
	}
	e := doc.Extracted[0]
	if e.LicenseID != amazonSLID {
		t.Errorf("LicenseID = %q", e.LicenseID)
	}
	if e.LicenseName != "Amazon Software License" {
		t.Errorf("LicenseName = %q", e.LicenseName)
	}
	info, ok := licenceRefInfos[amazonSLID]
	if !ok {
		t.Fatalf("the data lc carries holds no %s", amazonSLID)
	}
	if e.ExtractedText != info.Text {
		t.Errorf("ExtractedText is not the licence's whole text: %q", e.ExtractedText[:min(60, len(e.ExtractedText))])
	}

	// The tag-value form: the three tags of the entry, with the text.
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
		"LicenseID: " + amazonSLID,
		"LicenseName: Amazon Software License",
		"ExtractedText: <text>" + info.Text,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the tag-value document holds no %q", want)
		}
	}
	// And no entry for a licence the document does not use.
	if strings.Contains(out, "LicenseID: LicenseRef-MIT") {
		t.Errorf("the tag-value document declares an id it does not use:\n%s", out)
	}

	// The JSON form: hasExtractedLicensingInfos holds the same entry.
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
	if len(decoded.Extracted) != 1 || decoded.Extracted[0].LicenseID != amazonSLID ||
		decoded.Extracted[0].LicenseName != "Amazon Software License" ||
		decoded.Extracted[0].ExtractedText != info.Text {
		t.Errorf("hasExtractedLicensingInfos = %+v", decoded.Extracted)
	}
}

// TestSPDXDeclaresNothingWhenNoReferenceIsUsed checks a document with no
// LicenseRef- id in it carries no extracted licensing info at all.
func TestSPDXDeclaresNothingWhenNoReferenceIsUsed(t *testing.T) {
	doc := newSpdxDocument(NewReport([]FileResult{
		{Path: "a.go", SHA1: strings.Repeat("b", 40), Detection: Detection{
			Expressions: []Expression{{Text: "MIT", Licenses: []ExpressionID{{ID: "MIT", Known: true}}}},
		}},
	}), spdxGoldenOptions())
	if len(doc.Extracted) != 0 {
		t.Errorf("extracted licences = %+v, want none", doc.Extracted)
	}
}
