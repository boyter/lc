// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// licenseRefResults is the set of results the LicenseRef display tests
// scan: a licence lc carries itself (the Amazon Software License), a file
// named by the proprietary rule, an id from no ScanCode list, which is
// shown as it is, and a plain file stating nothing.
func licenseRefResults() []FileResult {
	return []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"LicenseRef-scancode-amazon-sl"}, Score: 100, Method: MatchTypeText},
		}}},
		{Path: "COPYING", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{proprietaryLicenseRefID}, Score: 100, Method: MatchTypeProprietary},
		}}},
		{Path: "NOTICE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"LicenseRef-Foo-1"}, Score: 100, Method: MatchTypeText},
		}}},
		{Path: "src/a.go"},
	}
}

// TestTabularLicenseRefShortKey checks the exact narrow and wide tables
// for a "LicenseRef-scancode-" id: the Licence column shows ScanCode's
// short key, "amazon-sl", the wide Note column gives the whole id, a
// proprietary match also says "proprietary", and an id from no ScanCode
// list is shown as it is, in both columns.
func TestTabularLicenseRefShortKey(t *testing.T) {
	results := licenseRefResults()

	t.Run("narrow", func(t *testing.T) {
		f, err := NewFormatter("tabular", FormatOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, NewReport(results)); err != nil {
			t.Fatal(err)
		}
		want := narrowRuleLine + `
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
COPYING                                          proprietary-licen~      100.0%
LICENSE                                          amazon-sl               100.0%
NOTICE                                           LicenseRef-Foo-1        100.0%
src/a.go                                                                       
───────────────────────────────────────────────────────────────────────────────
4 files checked: 3 with a licence, 1 with none
` + narrowRuleLine + "\n"
		if got := buf.String(); got != want {
			t.Errorf("narrow table =\n%q\nwant\n%q", got, want)
		}
	})

	t.Run("wide", func(t *testing.T) {
		f, err := NewFormatter("tabular", FormatOptions{Wide: true})
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, NewReport(results)); err != nil {
			t.Fatal(err)
		}
		got := buf.String()
		want := wideRuleLine + "\n" +
			"Path                                 Licence                      Note                             Confidence\n" +
			wideRuleLine + "\n" +
			"COPYING                              proprietary-license          proprietary, LicenseRef-scancod~     100.0%\n" +
			"LICENSE                              amazon-sl                    LicenseRef-scancode-amazon-sl        100.0%\n" +
			"NOTICE                               LicenseRef-Foo-1                                                  100.0%\n" +
			"src/a.go                                                                                                     \n" +
			wideRuleLine + "\n" +
			"4 files checked: 3 with a licence, 1 with none\n" +
			wideRuleLine + "\n"
		if got != want {
			t.Errorf("wide table =\n%q\nwant\n%q", got, want)
		}
		checkWideWidth(t, got)
	})
}

// TestTabularLicenseRefInherited checks the exact wide table when the
// licence lc carries itself is inherited: the inherited row shows the
// short key like a stated row does, and still carries the path of the
// licence file in the Note column, which the wide table gives there to
// say where the licence came from.
func TestTabularLicenseRefInherited(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{proprietaryLicenseRefID}, Score: 100, Method: MatchTypeProprietary},
		}}},
		{Path: "src/a.go"},
	}
	f, err := NewFormatter("tabular", FormatOptions{Inherit: true, Wide: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	want := wideRuleLine + "\n" +
		"Path                                 Licence                      Note                             Confidence\n" +
		wideRuleLine + "\n" +
		"LICENSE                              proprietary-license          proprietary, LicenseRef-scancod~     100.0%\n" +
		"src/a.go                             proprietary-license          LICENSE                                    \n" +
		wideRuleLine + "\n" +
		"2 files checked: 1 with a licence, 0 with none, 1 inherited\n" +
		wideRuleLine + "\n"
	if got != want {
		t.Errorf("wide table =\n%q\nwant\n%q", got, want)
	}
	checkWideWidth(t, got)
}

// TestSummaryLicenseRefShortKey checks the summary counts a ScanCode
// licence by its short key, the table showing it does.
func TestSummaryLicenseRefShortKey(t *testing.T) {
	f, err := NewFormatter("summary", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(licenseRefResults())); err != nil {
		t.Fatal(err)
	}
	want := "Licence              Files\n" +
		"LicenseRef-Foo-1     1\n" +
		"amazon-sl            1\n" +
		"proprietary-license  1\n" +
		"\n" +
		"4 files checked: 3 with a licence, 1 with none\n"
	if buf.String() != want {
		t.Errorf("summary =\n%s\nwant\n%s", buf.String(), want)
	}
}

// TestMatchDisplayAndNoteLicenseRef checks the two rules of the tables
// on their own, at the edges: ScanCode's short key of a
// "LicenseRef-scancode-" id and nothing else in the Licence cell, the
// whole id in the note, an id with nothing after the prefix left as it
// is, another reference left alone, and a bare GNU pair shown by its base
// with the exception kept after it.
func TestMatchDisplayAndNoteLicenseRef(t *testing.T) {
	cases := []struct {
		name       string
		m          Match
		wantDisp   string
		wantNote   string
		wantShort  string
		wantHasKey bool
	}{
		{
			name:       "scancode id",
			m:          Match{LicenseIDs: []string{"LicenseRef-scancode-amazon-sl"}, Score: 100},
			wantDisp:   "amazon-sl",
			wantNote:   "LicenseRef-scancode-amazon-sl",
			wantShort:  "amazon-sl",
			wantHasKey: true,
		},
		{
			name:       "proprietary",
			m:          Match{LicenseIDs: []string{proprietaryLicenseRefID}, Score: 100, Method: MatchTypeProprietary},
			wantDisp:   "proprietary-license",
			wantNote:   "proprietary, " + proprietaryLicenseRefID,
			wantShort:  "proprietary-license",
			wantHasKey: true,
		},
		{
			name:       "nothing after the prefix",
			m:          Match{LicenseIDs: []string{scancodeLicenseRefPrefix}, Score: 100},
			wantDisp:   scancodeLicenseRefPrefix,
			wantNote:   scancodeLicenseRefPrefix,
			wantShort:  "",
			wantHasKey: false,
		},
		{
			name:      "another reference",
			m:         Match{LicenseIDs: []string{"LicenseRef-Foo-1"}, Score: 100},
			wantDisp:  "LicenseRef-Foo-1",
			wantNote:  "",
			wantShort: "",
		},
		{
			name:      "a GNU pair with an exception",
			m:         Match{LicenseIDs: []string{"GPL-2.0-or-later", "GPL-2.0-only"}, Exceptions: []string{"Classpath-exception-2.0"}, Score: 100},
			wantDisp:  "GPL-2.0 WITH Classpath-exception-2.0",
			wantNote:  onlyOrLaterNote,
			wantShort: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := matchDisplay(c.m); got != c.wantDisp {
				t.Errorf("matchDisplay = %q, want %q", got, c.wantDisp)
			}
			if got := matchNote(c.m); got != c.wantNote {
				t.Errorf("matchNote = %q, want %q", got, c.wantNote)
			}
			key, ok := scancodeKey(c.m.LicenseIDs[0])
			if ok != c.wantHasKey || (ok && key != c.wantShort) {
				t.Errorf("scancodeKey = %q, %v, want %q, %v", key, ok, c.wantShort, c.wantHasKey)
			}
		})
	}
}

// TestJSONCSVKeepLicenseRefIDs checks the JSON and the CSV carry the
// whole id: only the tables shorten it.
func TestJSONCSVKeepLicenseRefIDs(t *testing.T) {
	results := licenseRefResults()
	report := NewReport(results)

	t.Run("json", func(t *testing.T) {
		f, err := NewFormatter("json", FormatOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, report); err != nil {
			t.Fatal(err)
		}
		var docs []struct {
			InheritedLicenses []string `json:"inherited_licenses"`
		}
		if err := json.Unmarshal(buf.Bytes(), &docs); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), proprietaryLicenseRefID) ||
			!strings.Contains(buf.String(), "LicenseRef-scancode-amazon-sl") {
			t.Errorf("JSON does not carry the whole ids:\n%s", buf.String())
		}
	})

	t.Run("csv", func(t *testing.T) {
		f, err := NewFormatter("csv", FormatOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, report); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{proprietaryLicenseRefID, "LicenseRef-scancode-amazon-sl"} {
			if !strings.Contains(buf.String(), want) {
				t.Errorf("CSV lacks %q:\n%s", want, buf.String())
			}
		}
	})
}

// TestSPDXBareGNUPairBothIDs checks a bare GNU pair: the SPDX writers
// carry both ids in the file's LicenseInfoInFile and in the package's
// PackageLicenseInfoFromFiles, and the comment says the choice is not
// stated. A match of one id, or of two ids that are not the pair, keeps
// its first id only.
func TestSPDXBareGNUPairBothIDs(t *testing.T) {
	bare := FileResult{
		Path:   "COPYING",
		MD5:    "900150983cd24fb0d6963f7d28e17f72",
		SHA1:   "60f7a51208a50e4639fc53af2d60b808f4429a1e",
		SHA256: "356a192b7913b04c54574d18c28d46e6395428ab14b241a1e8aba0a8b3e0f0e1",
		Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"GPL-2.0-only", "GPL-2.0-or-later"}, Score: 100, Method: MatchTypeText},
		}},
	}
	// The same licence stated by an SPDX line, and a match of two ids
	// that are not a bare pair: both keep their first id only.
	stated := FileResult{
		Path:   "LICENSE",
		MD5:    "900150983cd24fb0d6963f7d28e17f72",
		SHA1:   "60f7a51208a50e4639fc53af2d60b808f4429a1f",
		SHA256: "356a192b7913b04c54574d18c28d46e6395428ab14b241a1e8aba0a8b3e0f0e2",
		Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"GPL-3.0", "GPL-3.0-or-later"}, Score: 100, Method: MatchTypeText},
		}},
	}

	t.Run("tag-value", func(t *testing.T) {
		f, err := NewFormatter("spdx", spdxGoldenOptions())
		if err != nil {
			t.Fatal(err)
		}
		var buf strings.Builder
		if err := f.Format(&buf, NewReport([]FileResult{bare, stated})); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		file := spdxSection(t, out, "FileName: ./COPYING")
		for _, want := range []string{
			"LicenseInfoInFile: GPL-2.0-only",
			"LicenseInfoInFile: GPL-2.0-or-later",
			"LicenseComments: <text>lc found: GPL-2.0-only or GPL-2.0-or-later (" + onlyOrLaterNote + ")</text>",
			"LicenseConcluded: NOASSERTION",
		} {
			if !strings.Contains(file, want+"\n") {
				t.Errorf("the file entry lacks %q:\n%s", want, file)
			}
		}
		other := spdxSection(t, out, "FileName: ./LICENSE")
		if !strings.Contains(other, "LicenseInfoInFile: GPL-3.0\n") ||
			strings.Contains(other, "LicenseInfoInFile: GPL-3.0-or-later\n") {
			t.Errorf("a match that is not a bare pair states more than its first id:\n%s", other)
		}
		if strings.Contains(other, "LicenseComments") {
			t.Errorf("a match that is not a bare pair earns a comment:\n%s", other)
		}
		pkg := spdxSection(t, out, "PackageName:")
		for _, want := range []string{
			"PackageLicenseInfoFromFiles: GPL-2.0-only",
			"PackageLicenseInfoFromFiles: GPL-2.0-or-later",
			"PackageLicenseInfoFromFiles: GPL-3.0",
		} {
			if !strings.Contains(pkg, want+"\n") {
				t.Errorf("the package lacks %q:\n%s", want, pkg)
			}
		}
	})

	t.Run("json", func(t *testing.T) {
		f, err := NewFormatter("spdx-json", spdxGoldenOptions())
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, NewReport([]FileResult{bare, stated})); err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Packages []struct {
				LicenseInfoFromFiles []string `json:"licenseInfoFromFiles"`
			} `json:"packages"`
			Files []struct {
				FileName           string   `json:"fileName"`
				LicenseConcluded   string   `json:"licenseConcluded"`
				LicenseInfoInFiles []string `json:"licenseInfoInFiles"`
				LicenseComments    string   `json:"licenseComments"`
			} `json:"files"`
		}
		if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		want := "lc found: GPL-2.0-only or GPL-2.0-or-later (" + onlyOrLaterNote + ")"
		for _, f := range doc.Files {
			switch f.FileName {
			case "./COPYING":
				if !slices.Equal(f.LicenseInfoInFiles, []string{"GPL-2.0-only", "GPL-2.0-or-later"}) {
					t.Errorf("./COPYING licenseInfoInFiles = %v, want both ids of the pair", f.LicenseInfoInFiles)
				}
				if f.LicenseComments != want {
					t.Errorf("./COPYING licenseComments = %q, want %q", f.LicenseComments, want)
				}
				if f.LicenseConcluded != "NOASSERTION" {
					t.Errorf("./COPYING licenseConcluded = %q, want NOASSERTION", f.LicenseConcluded)
				}
			case "./LICENSE":
				if !slices.Equal(f.LicenseInfoInFiles, []string{"GPL-3.0"}) {
					t.Errorf("./LICENSE licenseInfoInFiles = %v, want only GPL-3.0", f.LicenseInfoInFiles)
				}
				if f.LicenseComments != "" {
					t.Errorf("./LICENSE licenseComments = %q, want none", f.LicenseComments)
				}
			}
		}
		if len(doc.Packages) != 1 {
			t.Fatalf("packages = %v, want one", doc.Packages)
		}
		got := doc.Packages[0].LicenseInfoFromFiles
		for _, want := range []string{"GPL-2.0-only", "GPL-2.0-or-later", "GPL-3.0"} {
			if !slices.Contains(got, want) {
				t.Errorf("licenseInfoFromFiles = %v, want %q in it", got, want)
			}
		}
	})
}

// spdxSection returns the lines of a tag-value document from the line
// holding start, up to the next empty line: one package or one file
// entry, as the writers separate them.
func spdxSection(t *testing.T, out, start string) string {
	t.Helper()
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, start) {
			j := i
			for j < len(lines) && lines[j] != "" {
				j++
			}
			return strings.Join(lines[i:j], "\n") + "\n"
		}
	}
	t.Fatalf("no line holding %q in:\n%s", start, out)
	return ""
}
