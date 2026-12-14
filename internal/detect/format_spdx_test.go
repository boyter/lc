// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// spdxGoldenCreated is the fixed creation time of the golden tests.
var spdxGoldenCreated = time.Date(2026, 12, 11, 10, 30, 0, 0, time.UTC)

// spdxGoldenOptions is the fixed set of format options of the golden
// tests: a fixed package, document and namespace, and a fixed time.
func spdxGoldenOptions() FormatOptions {
	return FormatOptions{
		PackageName:       "sample",
		DocumentNamespace: "https://spdx.org/spdxdocs/sample-fixed",
		Created:           spdxGoldenCreated,
	}
}

// spdxGoldenCreator is the Creator line the golden tests expect.
func spdxGoldenCreator() string {
	return "Tool: licensechecker-" + strings.ReplaceAll(Version, " ", "-")
}

// spdxGoldenResults is the one set of results both golden formats are
// written from: a file with an SPDX expression and a match, a plain
// file, a file with a newline in its name, and a file that could not be
// read. The hashes are the MD5, SHA-1 and SHA-256, in lower-case hex,
// of the short strings "odd", "plain" and "a".
func spdxGoldenResults() []FileResult {
	return []FileResult{
		{
			Path:   "odd\nname.go",
			MD5:    "a2b6f2a6066ed8700d83335fc50a2b8e",
			SHA1:   "60f7a51208a50e4639fc53af2d60b808f4429a1e",
			SHA256: "990cb8ebd0afb7150da453a213036a92f2c05e091df0d803e62d257ea7796c27",
			Detection: Detection{Matches: []Match{
				{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
			}},
		},
		{
			Path:   "plain.txt",
			MD5:    "ac7938d40cfc2307e2bf325d28e7884e",
			SHA1:   "68c46e84d76d2e7e686e5158bf598909abd4e45b",
			SHA256: "a116c9ed46d6207734a43317d30fd88f52ac8634c37d904bbf4e41d865f90475",
		},
		{
			Path:   "src/a.go",
			MD5:    "0cc175b9c0f1b6a831c399e269772661",
			SHA1:   "86f7e437faa5a7fce15d1ddcb9eaeaea377667b8",
			SHA256: "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb",
			Detection: Detection{
				Expressions: []Expression{{
					Text: "MIT OR Apache-2.0",
					Licenses: []ExpressionID{
						{ID: "MIT", Known: true},
						{ID: "Apache-2.0", Known: true},
					},
				}},
				Matches: []Match{
					{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
				},
			},
		},
		{Path: "gone.go", Err: errors.New("permission denied")},
	}
}

// TestSPDXTagValueExactOutput checks the tag-value format, byte for
// byte, of the shared results. The package verification code here is
// the SHA-1 of the three file SHA-1s sorted and concatenated, worked
// out by hand.
func TestSPDXTagValueExactOutput(t *testing.T) {
	formatter, err := NewFormatter("spdx", spdxGoldenOptions())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := formatter.Format(&buf, NewReport(spdxGoldenResults())); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`SPDXVersion: SPDX-2.3
DataLicense: CC0-1.0
SPDXID: SPDXRef-DOCUMENT
DocumentName: sample
DocumentNamespace: https://spdx.org/spdxdocs/sample-fixed
LicenseListVersion: %s
Creator: %s
Created: 2026-12-11T10:30:00Z
DocumentComment: <text>lc could not read: ./gone.go</text>

PackageName: sample
SPDXID: SPDXRef-Package
PackageDownloadLocation: NOASSERTION
FilesAnalyzed: true
PackageVerificationCode: c73e710d640bcb596178249e48168029e03c6ec4
PackageLicenseConcluded: NOASSERTION
PackageLicenseDeclared: NOASSERTION
PackageLicenseInfoFromFiles: Apache-2.0
PackageLicenseInfoFromFiles: MIT
PackageCopyrightText: NOASSERTION
PackageComment: <text>1 file(s) could not be read and are not part of this package.</text>

FileName: ./odd%%0Aname.go
SPDXID: SPDXRef-File-bc043b8060b669377e6b14ea3a0bc9f696bd707f
FileChecksum: MD5: a2b6f2a6066ed8700d83335fc50a2b8e
FileChecksum: SHA1: 60f7a51208a50e4639fc53af2d60b808f4429a1e
FileChecksum: SHA256: 990cb8ebd0afb7150da453a213036a92f2c05e091df0d803e62d257ea7796c27
LicenseConcluded: NOASSERTION
LicenseInfoInFile: MIT
FileCopyrightText: NOASSERTION

FileName: ./plain.txt
SPDXID: SPDXRef-File-61adfc52225bff6a3fe4baa8cb567f418e02c5d2
FileChecksum: MD5: ac7938d40cfc2307e2bf325d28e7884e
FileChecksum: SHA1: 68c46e84d76d2e7e686e5158bf598909abd4e45b
FileChecksum: SHA256: a116c9ed46d6207734a43317d30fd88f52ac8634c37d904bbf4e41d865f90475
LicenseConcluded: NOASSERTION
LicenseInfoInFile: NONE
FileCopyrightText: NOASSERTION

FileName: ./src/a.go
SPDXID: SPDXRef-File-187e5239da33cd8cf9a96ffdd641266f768fe117
FileChecksum: MD5: 0cc175b9c0f1b6a831c399e269772661
FileChecksum: SHA1: 86f7e437faa5a7fce15d1ddcb9eaeaea377667b8
FileChecksum: SHA256: ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb
LicenseConcluded: MIT OR Apache-2.0
LicenseInfoInFile: Apache-2.0
LicenseInfoInFile: MIT
FileCopyrightText: NOASSERTION

Relationship: SPDXRef-DOCUMENT DESCRIBES SPDXRef-Package
Relationship: SPDXRef-Package CONTAINS SPDXRef-File-bc043b8060b669377e6b14ea3a0bc9f696bd707f
Relationship: SPDXRef-Package CONTAINS SPDXRef-File-61adfc52225bff6a3fe4baa8cb567f418e02c5d2
Relationship: SPDXRef-Package CONTAINS SPDXRef-File-187e5239da33cd8cf9a96ffdd641266f768fe117
`, spdxLicenseListVersion(), spdxGoldenCreator())
	if got := buf.String(); got != want {
		t.Errorf("tag-value output differs\nwant:\n%s\ngot:\n%s", want, got)
	}
}

// TestSPDXJSONExactOutput checks the JSON format, byte for byte, of the
// same shared results and options as the tag-value golden, so the two
// formats are pinned to the same document.
func TestSPDXJSONExactOutput(t *testing.T) {
	formatter, err := NewFormatter("spdx-json", spdxGoldenOptions())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := formatter.Format(&buf, NewReport(spdxGoldenResults())); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`{
  "spdxVersion": "SPDX-2.3",
  "dataLicense": "CC0-1.0",
  "SPDXID": "SPDXRef-DOCUMENT",
  "name": "sample",
  "documentNamespace": "https://spdx.org/spdxdocs/sample-fixed",
  "creationInfo": {
    "created": "2026-12-11T10:30:00Z",
    "creators": [
      "%s"
    ],
    "licenseListVersion": "%s"
  },
  "comment": "lc could not read: ./gone.go",
  "packages": [
    {
      "name": "sample",
      "SPDXID": "SPDXRef-Package",
      "downloadLocation": "NOASSERTION",
      "filesAnalyzed": true,
      "packageVerificationCode": {
        "packageVerificationCodeValue": "c73e710d640bcb596178249e48168029e03c6ec4"
      },
      "licenseConcluded": "NOASSERTION",
      "licenseInfoFromFiles": [
        "Apache-2.0",
        "MIT"
      ],
      "licenseDeclared": "NOASSERTION",
      "copyrightText": "NOASSERTION",
      "comment": "1 file(s) could not be read and are not part of this package."
    }
  ],
  "files": [
    {
      "fileName": "./odd%%0Aname.go",
      "SPDXID": "SPDXRef-File-bc043b8060b669377e6b14ea3a0bc9f696bd707f",
      "checksums": [
        {
          "algorithm": "MD5",
          "checksumValue": "a2b6f2a6066ed8700d83335fc50a2b8e"
        },
        {
          "algorithm": "SHA1",
          "checksumValue": "60f7a51208a50e4639fc53af2d60b808f4429a1e"
        },
        {
          "algorithm": "SHA256",
          "checksumValue": "990cb8ebd0afb7150da453a213036a92f2c05e091df0d803e62d257ea7796c27"
        }
      ],
      "licenseConcluded": "NOASSERTION",
      "licenseInfoInFiles": [
        "MIT"
      ],
      "copyrightText": "NOASSERTION"
    },
    {
      "fileName": "./plain.txt",
      "SPDXID": "SPDXRef-File-61adfc52225bff6a3fe4baa8cb567f418e02c5d2",
      "checksums": [
        {
          "algorithm": "MD5",
          "checksumValue": "ac7938d40cfc2307e2bf325d28e7884e"
        },
        {
          "algorithm": "SHA1",
          "checksumValue": "68c46e84d76d2e7e686e5158bf598909abd4e45b"
        },
        {
          "algorithm": "SHA256",
          "checksumValue": "a116c9ed46d6207734a43317d30fd88f52ac8634c37d904bbf4e41d865f90475"
        }
      ],
      "licenseConcluded": "NOASSERTION",
      "licenseInfoInFiles": [
        "NONE"
      ],
      "copyrightText": "NOASSERTION"
    },
    {
      "fileName": "./src/a.go",
      "SPDXID": "SPDXRef-File-187e5239da33cd8cf9a96ffdd641266f768fe117",
      "checksums": [
        {
          "algorithm": "MD5",
          "checksumValue": "0cc175b9c0f1b6a831c399e269772661"
        },
        {
          "algorithm": "SHA1",
          "checksumValue": "86f7e437faa5a7fce15d1ddcb9eaeaea377667b8"
        },
        {
          "algorithm": "SHA256",
          "checksumValue": "ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb"
        }
      ],
      "licenseConcluded": "MIT OR Apache-2.0",
      "licenseInfoInFiles": [
        "Apache-2.0",
        "MIT"
      ],
      "copyrightText": "NOASSERTION"
    }
  ],
  "relationships": [
    {
      "spdxElementId": "SPDXRef-DOCUMENT",
      "relationshipType": "DESCRIBES",
      "relatedSpdxElement": "SPDXRef-Package"
    },
    {
      "spdxElementId": "SPDXRef-Package",
      "relationshipType": "CONTAINS",
      "relatedSpdxElement": "SPDXRef-File-bc043b8060b669377e6b14ea3a0bc9f696bd707f"
    },
    {
      "spdxElementId": "SPDXRef-Package",
      "relationshipType": "CONTAINS",
      "relatedSpdxElement": "SPDXRef-File-61adfc52225bff6a3fe4baa8cb567f418e02c5d2"
    },
    {
      "spdxElementId": "SPDXRef-Package",
      "relationshipType": "CONTAINS",
      "relatedSpdxElement": "SPDXRef-File-187e5239da33cd8cf9a96ffdd641266f768fe117"
    }
  ]
}
`, spdxGoldenCreator(), spdxLicenseListVersion())
	if got := buf.String(); got != want {
		t.Errorf("JSON output differs\nwant:\n%s\ngot:\n%s", want, got)
	}
}

// TestSPDXJSONParses checks the JSON of a rich report parses and holds
// what the document says it holds.
func TestSPDXJSONParses(t *testing.T) {
	formatter, err := NewFormatter("spdx-json", spdxGoldenOptions())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	results := append(spdxGoldenResults(), FileResult{Path: "bin.dat", Binary: true, SHA1: "x"})
	if err := formatter.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("the JSON does not parse: %v", err)
	}
	if doc["spdxVersion"] != "SPDX-2.3" || doc["dataLicense"] != "CC0-1.0" {
		t.Errorf("document header = %v %v", doc["spdxVersion"], doc["dataLicense"])
	}
	pkgs, ok := doc["packages"].([]any)
	if !ok || len(pkgs) != 1 {
		t.Fatalf("packages = %v, want one", doc["packages"])
	}
	pkg := pkgs[0].(map[string]any)
	if pkg["filesAnalyzed"] != true {
		t.Errorf("filesAnalyzed = %v, want true", pkg["filesAnalyzed"])
	}
	if _, ok := pkg["files"]; ok {
		t.Errorf("the package has a files key: %v", pkg["files"])
	}
	files := doc["files"].([]any)
	if len(files) != 4 {
		t.Fatalf("files = %d, want 4", len(files))
	}
}

// TestSPDXEmptyReport checks an empty scan: the one package says it
// analysed no files and, as the spec requires, leaves out the
// verification code and the licence info from files; the document
// describes the package only.
func TestSPDXEmptyReport(t *testing.T) {
	options := spdxGoldenOptions()

	tagFormatter, err := NewFormatter("spdx", options)
	if err != nil {
		t.Fatal(err)
	}
	var tag bytes.Buffer
	if err := tagFormatter.Format(&tag, emptyReport()); err != nil {
		t.Fatal(err)
	}
	wantTag := fmt.Sprintf(`SPDXVersion: SPDX-2.3
DataLicense: CC0-1.0
SPDXID: SPDXRef-DOCUMENT
DocumentName: sample
DocumentNamespace: https://spdx.org/spdxdocs/sample-fixed
LicenseListVersion: %s
Creator: %s
Created: 2026-12-11T10:30:00Z

PackageName: sample
SPDXID: SPDXRef-Package
PackageDownloadLocation: NOASSERTION
FilesAnalyzed: false
PackageLicenseConcluded: NOASSERTION
PackageLicenseDeclared: NOASSERTION
PackageCopyrightText: NOASSERTION

Relationship: SPDXRef-DOCUMENT DESCRIBES SPDXRef-Package
`, spdxLicenseListVersion(), spdxGoldenCreator())
	if got := tag.String(); got != wantTag {
		t.Errorf("empty tag-value output differs\nwant:\n%s\ngot:\n%s", wantTag, got)
	}

	jsonFormatter, err := NewFormatter("spdx-json", options)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := jsonFormatter.Format(&out, emptyReport()); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("the JSON does not parse: %v", err)
	}
	pkg := doc["packages"].([]any)[0].(map[string]any)
	if pkg["filesAnalyzed"] != false {
		t.Errorf("filesAnalyzed = %v, want false", pkg["filesAnalyzed"])
	}
	for _, key := range []string{"packageVerificationCode", "licenseInfoFromFiles", "comment"} {
		if _, ok := pkg[key]; ok {
			t.Errorf("the empty package has %q: %v", key, pkg[key])
		}
	}
	if _, ok := pkg["files"]; ok {
		t.Errorf("the empty package has a files key: %v", pkg["files"])
	}
	if _, ok := doc["files"]; ok {
		t.Errorf("the empty document has a files key: %v", doc["files"])
	}
	rels := doc["relationships"].([]any)
	if len(rels) != 1 {
		t.Errorf("relationships = %v, want only DESCRIBES", rels)
	}
}

// spdxDocForOneFile builds a document over one result and returns its
// one file entry and package.
func spdxDocForOneFile(t *testing.T, r FileResult) (*spdxDocument, spdxPackage, spdxFile) {
	t.Helper()
	doc := newSpdxDocument(NewReport([]FileResult{r}), spdxGoldenOptions())
	if len(doc.Packages) != 1 || len(doc.Files) != 1 {
		t.Fatalf("document = %+v, want one package with one file", doc)
	}
	return doc, doc.Packages[0], doc.Files[0]
}

// TestSPDXFileLicenseInfoRules checks every rule of LicenseInfoInFile
// and LicenseConcluded.
func TestSPDXFileLicenseInfoRules(t *testing.T) {
	cases := []struct {
		name         string
		detection    Detection
		wantInfo     []string
		wantConcl    string
		wantComments string
	}{
		{
			name:      "nothing found",
			wantInfo:  []string{"NONE"},
			wantConcl: "NOASSERTION",
		},
		{
			name:      "binary file",
			detection: Detection{},
			wantInfo:  []string{"NOASSERTION"},
			wantConcl: "NOASSERTION",
		},
		{
			name:      "licence file nothing identified in",
			detection: Detection{LicenceFile: true},
			wantInfo:  []string{"NOASSERTION"},
			wantConcl: "NOASSERTION",
		},
		{
			name: "match, first id only",
			detection: Detection{Matches: []Match{
				{LicenseIDs: []string{"GPL-3.0", "GPL-3.0-or-later"}, Score: 100},
			}},
			wantInfo:  []string{"GPL-3.0"},
			wantConcl: "NOASSERTION",
		},
		{
			name: "two matches",
			detection: Detection{Matches: []Match{
				{LicenseIDs: []string{"MIT"}, Score: 96.7},
				{LicenseIDs: []string{"JSON"}, Score: 94.3},
			}},
			wantInfo:  []string{"JSON", "MIT"},
			wantConcl: "NOASSERTION",
		},
		{
			name: "match with no id",
			detection: Detection{Matches: []Match{
				{LicenseIDs: nil, Score: 93.4},
			}},
			wantInfo:  []string{"NONE"},
			wantConcl: "NOASSERTION",
		},
		{
			// lc never concludes from a text match: the WITH goes into
			// LicenseComments, not LicenseConcluded.
			name: "match with an SPDX exception is a comment, not a conclusion",
			detection: Detection{Matches: []Match{
				{LicenseIDs: []string{"GPL-2.0-only"}, Exceptions: []string{"Classpath-exception-2.0"}, Score: 96.7},
			}},
			wantInfo:     []string{"GPL-2.0-only"},
			wantConcl:    "NOASSERTION",
			wantComments: "lc found: GPL-2.0-only WITH Classpath-exception-2.0",
		},
		{
			// The match without an exception adds no comment.
			name: "two matches, one with an exception",
			detection: Detection{Matches: []Match{
				{LicenseIDs: []string{"GPL-2.0-only"}, Exceptions: []string{"Classpath-exception-2.0"}, Score: 96.7},
				{LicenseIDs: []string{"MIT"}, Score: 94.3},
			}},
			wantInfo:     []string{"GPL-2.0-only", "MIT"},
			wantConcl:    "NOASSERTION",
			wantComments: "lc found: GPL-2.0-only WITH Classpath-exception-2.0",
		},
		{
			// An exception SPDX does not list is still recorded as
			// what lc found, in its own spelling.
			name: "match with an exception SPDX does not list",
			detection: Detection{Matches: []Match{
				{LicenseIDs: []string{"GPL-2.0-only"}, Exceptions: []string{"Made-up-exception"}, Score: 96.7},
			}},
			wantInfo:     []string{"GPL-2.0-only"},
			wantConcl:    "NOASSERTION",
			wantComments: "lc found: GPL-2.0-only WITH Made-up-exception",
		},
		{
			name: "expression and its match",
			detection: Detection{
				Expressions: []Expression{{Text: "MIT", Licenses: []ExpressionID{{ID: "MIT", Known: true}}}},
				Matches: []Match{
					{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
				},
			},
			wantInfo:  []string{"MIT"},
			wantConcl: "MIT",
		},
		{
			name: "two identical expressions conclude",
			detection: Detection{Expressions: []Expression{
				{Text: "MIT OR Apache-2.0", Licenses: []ExpressionID{
					{ID: "MIT", Known: true}, {ID: "Apache-2.0", Known: true},
				}},
				{Text: "MIT OR Apache-2.0", Licenses: []ExpressionID{
					{ID: "MIT", Known: true}, {ID: "Apache-2.0", Known: true},
				}},
			}},
			wantInfo:  []string{"Apache-2.0", "MIT"},
			wantConcl: "MIT OR Apache-2.0",
		},
		{
			name: "two different expressions conclude nothing",
			detection: Detection{Expressions: []Expression{
				{Text: "MIT", Licenses: []ExpressionID{{ID: "MIT", Known: true}}},
				{Text: "ISC", Licenses: []ExpressionID{{ID: "ISC", Known: true}}},
			}},
			wantInfo:  []string{"ISC", "MIT"},
			wantConcl: "NOASSERTION",
		},
		{
			name: "malformed expression",
			detection: Detection{Expressions: []Expression{
				{Text: "MIT unlicense", Malformed: true, Licenses: []ExpressionID{
					{ID: "MIT", Known: true}, {ID: "Unlicense", Known: true},
				}},
			}},
			wantInfo:  []string{"MIT", "Unlicense"},
			wantConcl: "NOASSERTION",
		},
		{
			name: "known exception concludes",
			detection: Detection{Expressions: []Expression{{
				Text:       "Apache-2.0 WITH LLVM-exception",
				Licenses:   []ExpressionID{{ID: "Apache-2.0", Known: true}},
				Exceptions: []ExpressionID{{ID: "LLVM-exception", Known: true}},
			}}},
			wantInfo:  []string{"Apache-2.0"},
			wantConcl: "Apache-2.0 WITH LLVM-exception",
		},
		{
			name: "unknown exception concludes nothing",
			detection: Detection{Expressions: []Expression{{
				Text:       "Apache-2.0 WITH Weird-exception",
				Licenses:   []ExpressionID{{ID: "Apache-2.0", Known: true}},
				Exceptions: []ExpressionID{{ID: "Weird-exception"}},
			}}},
			wantInfo:  []string{"Apache-2.0"},
			wantConcl: "NOASSERTION",
		},
		{
			name: "unknown id becomes a LicenseRef, rebuilt token by token",
			detection: Detection{Expressions: []Expression{{
				Text: "FOO AND FOO-BAR",
				Licenses: []ExpressionID{
					{ID: "FOO"},
					{ID: "FOO-BAR"},
				},
			}}},
			wantInfo: []string{"LicenseRef-FOO", "LicenseRef-FOO-BAR"},
			// Plain text replacement of "FOO" would mangle
			// "FOO-BAR", so the exact references matter here.
			wantConcl: "LicenseRef-FOO AND LicenseRef-FOO-BAR",
		},
		{
			name: "DocumentRef id is left out",
			detection: Detection{Expressions: []Expression{{
				Text:     "DocumentRef-ext:LicenseRef-bar",
				Licenses: []ExpressionID{{ID: "DocumentRef-ext:LicenseRef-bar", Known: true}},
			}}},
			wantInfo:  []string{"NONE"},
			wantConcl: "NOASSERTION",
		},
		{
			name: "LicenseRef stated in the file is kept",
			detection: Detection{Expressions: []Expression{{
				Text:     "LicenseRef-mine",
				Licenses: []ExpressionID{{ID: "LicenseRef-mine", Known: true}},
			}}},
			wantInfo:  []string{"LicenseRef-mine"},
			wantConcl: "LicenseRef-mine",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := FileResult{Path: "f.txt", SHA1: strings.Repeat("a", 40), Detection: tc.detection}
			if strings.Contains(tc.name, "binary") {
				r.Binary = true
			}
			_, _, file := spdxDocForOneFile(t, r)
			if strings.Join(file.LicenseInfoInFiles, ",") != strings.Join(tc.wantInfo, ",") {
				t.Errorf("LicenseInfoInFiles = %v, want %v", file.LicenseInfoInFiles, tc.wantInfo)
			}
			if file.LicenseConcluded != tc.wantConcl {
				t.Errorf("LicenseConcluded = %q, want %q", file.LicenseConcluded, tc.wantConcl)
			}
			if file.LicenseComments != tc.wantComments {
				t.Errorf("LicenseComments = %q, want %q", file.LicenseComments, tc.wantComments)
			}
		})
	}
}

// TestSPDXHostileNames checks names from untrusted disks cannot forge a
// field: control characters and invalid UTF-8 are percent-encoded, and
// so is a percent sign in such a name, in both formats. A plain name,
// and a valid non-ASCII name, pass through unchanged.
func TestSPDXHostileNames(t *testing.T) {
	// outsideName is the name a path that lies outside the package root
	// gets: "./" in front of the absolute path without its leading
	// slash or volume name.
	outsideName := func(p string) string {
		t.Helper()
		abs, err := filepath.Abs(p)
		if err != nil {
			t.Fatal(err)
		}
		if v := filepath.VolumeName(abs); v != "" {
			abs = abs[len(v):]
		}
		return "./" + filepath.ToSlash(strings.TrimLeft(abs, `/\`))
	}
	cases := []struct{ path, wantName string }{
		{"plain.txt", "./plain.txt"},
		{"café.txt", "./café.txt"},
		{"100%.txt", "./100%.txt"},
		{"a\nb.txt", "./a%0Ab.txt"},
		{"tab\there.go", "./tab%09here.go"},
		{"a\n%b.txt", "./a%0A%25b.txt"},
		{"bad\xed\xff.txt", "./bad%ED%FF.txt"},
		{"../escape.txt", outsideName("../escape.txt")},
		{"/absolute/x.txt", outsideName("/absolute/x.txt")},
	}
	for _, tc := range cases {
		r := FileResult{Path: tc.path, SHA1: strings.Repeat("a", 40)}
		_, _, file := spdxDocForOneFile(t, r)
		if file.FileName != tc.wantName {
			t.Errorf("FileName of %q = %q, want %q", tc.path, file.FileName, tc.wantName)
		}
	}

	// In the tag-value output the hostile name holds no raw control
	// character, so it cannot end a line.
	options := spdxGoldenOptions()
	formatter, err := NewFormatter("spdx", options)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := formatter.Format(&buf, NewReport([]FileResult{
		{Path: "a\nb.txt", SHA1: strings.Repeat("a", 40)},
		{Path: "c\x00d.txt", SHA1: strings.Repeat("b", 40)},
	})); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "FileName: ./a%0Ab.txt\n") {
		t.Errorf("the newline in a file name did not become %%0A:\n%s", out)
	}
	if !strings.Contains(out, "FileName: ./c%00d.txt\n") {
		t.Errorf("the null byte in a file name did not become %%00:\n%s", out)
	}
	if strings.Contains(out, "\nb.txt") || strings.Contains(out, "\nd.txt") {
		t.Errorf("a forged field got through:\n%s", out)
	}
}

// TestSPDXLicenseRefCollision checks two ids that sanitise to the same
// reference never share one: each gets a short hash of its own, the
// result is the same on every run, and both get extracted licensing
// info entries.
func TestSPDXLicenseRefCollision(t *testing.T) {
	results := []FileResult{
		{Path: "one.txt", SHA1: strings.Repeat("a", 40), Detection: Detection{Expressions: []Expression{{
			Text:     "x+y",
			Licenses: []ExpressionID{{ID: "x+y"}},
		}}}},
		{Path: "two.txt", SHA1: strings.Repeat("b", 40), Detection: Detection{Expressions: []Expression{{
			Text:     "x-y",
			Licenses: []ExpressionID{{ID: "x-y"}},
		}}}},
	}

	first := newSpdxDocument(NewReport(results), spdxGoldenOptions())
	second := newSpdxDocument(NewReport(results), spdxGoldenOptions())
	if fmt.Sprint(first.Extracted) != fmt.Sprint(second.Extracted) {
		t.Fatalf("the references are not deterministic:\n%v\n%v", first.Extracted, second.Extracted)
	}

	seen := map[string]string{}
	for _, e := range first.Extracted {
		if !strings.HasPrefix(e.LicenseID, "LicenseRef-x-y-") {
			t.Errorf("LicenseID = %q, want the collided base with a hash suffix", e.LicenseID)
		}
		if other, ok := seen[e.LicenseID]; ok {
			t.Errorf("two ids share the reference %q: %q and %q", e.LicenseID, other, e.LicenseName)
		}
		seen[e.LicenseID] = e.LicenseName
	}
	if len(seen) != 2 {
		t.Fatalf("extracted licences = %v, want two distinct references", first.Extracted)
	}
	// The package lists them too, and never the unhashed base.
	pkg := first.Packages[0]
	for _, id := range pkg.LicenseInfoFromFiles {
		if id == "LicenseRef-x-y" || id == "x+y" || id == "x-y" {
			t.Errorf("LicenseInfoFromFiles holds the raw id %q", id)
		}
	}
}

// TestSPDXExtractedLicensingInfo checks every LicenseRef the document
// uses, whether lc invented it or the file stated it, carries an entry.
func TestSPDXExtractedLicensingInfo(t *testing.T) {
	results := []FileResult{
		{Path: "a.txt", SHA1: strings.Repeat("a", 40), Detection: Detection{Expressions: []Expression{{
			Text:     "Weird_ID",
			Licenses: []ExpressionID{{ID: "Weird_ID"}},
		}}}},
		{Path: "b.txt", SHA1: strings.Repeat("b", 40), Detection: Detection{Expressions: []Expression{{
			Text:     "LicenseRef-mine",
			Licenses: []ExpressionID{{ID: "LicenseRef-mine", Known: true}},
		}}}},
	}
	doc := newSpdxDocument(NewReport(results), spdxGoldenOptions())
	byID := map[string]spdxExtractedLicence{}
	for _, e := range doc.Extracted {
		byID[e.LicenseID] = e
	}
	if len(doc.Extracted) != 2 {
		t.Fatalf("extracted licences = %v, want two", doc.Extracted)
	}
	invented := byID["LicenseRef-Weird-ID"]
	if invented.ExtractedText != spdxExtractedText {
		t.Errorf("ExtractedText = %q, want %q", invented.ExtractedText, spdxExtractedText)
	}
	if invented.LicenseName != "Weird_ID" {
		t.Errorf("LicenseName = %q, want the original id", invented.LicenseName)
	}
	stated := byID["LicenseRef-mine"]
	if stated.LicenseName != "LicenseRef-mine" {
		t.Errorf("LicenseName of a stated reference = %q", stated.LicenseName)
	}
}

// TestSPDXVerificationCode checks the package verification code: the
// SHA-1 of the file SHA-1s sorted and concatenated, against values
// worked out by hand.
func TestSPDXVerificationCode(t *testing.T) {
	results := []FileResult{
		{Path: "zzz.txt", SHA1: strings.Repeat("b", 40)},
		{Path: "aaa.txt", SHA1: strings.Repeat("a", 40)},
	}
	doc := newSpdxDocument(NewReport(results), spdxGoldenOptions())
	// sha1("a"*40 + "b"*40), worked out by hand.
	if got := doc.Packages[0].VerificationCode.Value; got != "c361e706434ebcd03e8857c6c8dd2786adaeb3ef" {
		t.Errorf("verification code = %q, want the SHA-1 of the sorted hashes joined", got)
	}

	single := newSpdxDocument(NewReport([]FileResult{
		{Path: "only.txt", SHA1: strings.Repeat("c", 40)},
	}), spdxGoldenOptions())
	// sha1("c"*40), worked out by hand.
	if got := single.Packages[0].VerificationCode.Value; got != "0eb6d3705febe14500f2b58744f3accf00bb501c" {
		t.Errorf("verification code of one file = %q", got)
	}
}

// spdxUUIDRe is a version 4 UUID.
var spdxUUIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// TestSPDXDefaults checks the defaults of the document options: the
// document name falls back to the package name, an empty namespace
// becomes a random version 4 UUID namespace under the prefix, and a zero
// creation time becomes now.
func TestSPDXDefaults(t *testing.T) {
	options := FormatOptions{PackageName: "my pkg"}
	first := newSpdxDocument(emptyReport(), options)
	second := newSpdxDocument(emptyReport(), options)

	if first.Name != "my pkg" {
		t.Errorf("document name = %q, want the package name", first.Name)
	}
	wantPrefix := "https://spdx.org/spdxdocs/my%20pkg-"
	if !strings.HasPrefix(first.Namespace, wantPrefix) {
		t.Errorf("namespace = %q, want the prefix %q", first.Namespace, wantPrefix)
	}
	uuid := strings.TrimPrefix(first.Namespace, wantPrefix)
	if !spdxUUIDRe.MatchString(uuid) {
		t.Errorf("namespace suffix %q is not a version 4 UUID", uuid)
	}
	if first.Namespace == second.Namespace {
		t.Errorf("two namespaces are the same: %q", first.Namespace)
	}
	created, err := time.Parse(time.RFC3339, first.Creation.Created)
	if err != nil {
		t.Fatalf("Created = %q does not parse: %v", first.Creation.Created, err)
	}
	if d := time.Since(created); d < -time.Minute || d > time.Minute {
		t.Errorf("Created = %v, want now", first.Creation.Created)
	}
	if first.Creation.Creators[0] != spdxGoldenCreator() {
		t.Errorf("creator = %q, want %q", first.Creation.Creators[0], spdxGoldenCreator())
	}
}

// TestSPDXLicenseListVersion checks both formats name the SPDX licence
// list release the ids come from, as major.minor, which is the shape the
// SPDX 2.3 document format requires (clause 6.7) and the shape the
// tools accept: "3.29.0" is rejected by pyspdxtools. The JSON schema
// places licenseListVersion inside creationInfo, not at the top of the
// document, and tools-java rejects the top-level property.
func TestSPDXLicenseListVersion(t *testing.T) {
	data := SpdxDataVersion()
	if data == "" {
		t.Fatal("SpdxDataVersion() is empty: the data carries no version")
	}
	parts := strings.Split(data, ".")
	if len(parts) < 2 {
		t.Fatalf("SpdxDataVersion() = %q has no major.minor", data)
	}
	want := parts[0] + "." + parts[1]
	if got := spdxLicenseListVersion(); got != want {
		t.Errorf("spdxLicenseListVersion() = %q, want %q", got, want)
	}

	doc := newSpdxDocument(emptyReport(), spdxGoldenOptions())
	if doc.Creation.LicenseListVersion != want {
		t.Errorf("LicenseListVersion = %q, want %q", doc.Creation.LicenseListVersion, want)
	}

	var tag bytes.Buffer
	if err := newSPDXFormatter(spdxGoldenOptions()).Format(&tag, emptyReport()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tag.String(), "LicenseListVersion: "+want+"\n") {
		t.Errorf("tag-value output has no %q line:\n%s", "LicenseListVersion: "+want, tag.String())
	}

	var out bytes.Buffer
	if err := newSPDXJSONFormatter(spdxGoldenOptions()).Format(&out, emptyReport()); err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("the JSON does not parse: %v", err)
	}
	if _, ok := parsed["licenseListVersion"]; ok {
		t.Error("licenseListVersion is at the top of the document; the SPDX 2.3 schema puts it in creationInfo")
	}
	creation, ok := parsed["creationInfo"].(map[string]any)
	if !ok {
		t.Fatalf("creationInfo is missing or not an object:\n%s", out.String())
	}
	if got := creation["licenseListVersion"]; got != want {
		t.Errorf("creationInfo.licenseListVersion = %v, want %q", got, want)
	}
}

// TestSPDXLeavesOutUnreadable checks files that could not be read or
// are not regular files are left out of the document, and the package
// says how many failed to be read.
func TestSPDXLeavesOutUnreadable(t *testing.T) {
	results := []FileResult{
		{Path: "a.txt", SHA1: strings.Repeat("a", 40)},
		{Path: "bad.txt", Err: errors.New("nope")},
		{Path: "worse.txt", Err: errors.New("nope again")},
		{Path: "pipe", NotRegular: true},
	}
	doc := newSpdxDocument(NewReport(results), spdxGoldenOptions())
	pkg := doc.Packages[0]
	if len(doc.Files) != 1 {
		t.Errorf("files = %v, want only a.txt", doc.Files)
	}
	if !strings.Contains(pkg.Comment, "2 file(s)") {
		t.Errorf("package comment = %q, want it to count the 2 unreadable files", pkg.Comment)
	}
	// The document comment names the files lc could not read, with
	// the file name the entries would give, sorted; the not-regular
	// file is not one of them.
	if doc.Comment != "lc could not read: ./bad.txt, ./worse.txt" {
		t.Errorf("document comment = %q, want the two unreadable file names", doc.Comment)
	}

	// A file with no SHA-1 cannot be in the document either: it is
	// left out and counted with the unreadable ones.
	noSHA1 := newSpdxDocument(NewReport([]FileResult{
		{Path: "a.txt", SHA1: strings.Repeat("a", 40)},
		{Path: "partial.txt", SHA256: strings.Repeat("b", 64)},
		{Path: "bad.txt", Err: errors.New("nope")},
	}), spdxGoldenOptions())
	if len(noSHA1.Files) != 1 || noSHA1.Files[0].FileName != "./a.txt" {
		t.Errorf("files = %v, want only a.txt", noSHA1.Files)
	}
	if !strings.Contains(noSHA1.Packages[0].Comment, "2 file(s)") {
		t.Errorf("package comment = %q, want it to count the unreadable and hashless files", noSHA1.Packages[0].Comment)
	}
	if noSHA1.Comment != "lc could not read: ./bad.txt, ./partial.txt" {
		t.Errorf("document comment = %q, want it to name the hashless file too", noSHA1.Comment)
	}
}

// TestSPDXFileNamesRelativeToRoot checks the file names are relative to
// the package root, and that two results that give one file name still
// get distinct SPDXIDs.
func TestSPDXFileNamesRelativeToRoot(t *testing.T) {
	root := t.TempDir()
	options := spdxGoldenOptions()
	options.PackageRoot = root

	results := []FileResult{
		{Path: filepath.Join(root, "a.txt"), SHA1: strings.Repeat("a", 40)},
		// The same file a second time, under a spelling that names the
		// same absolute path: one name, two results.
		{Path: filepath.Join(root, "sub", "..", "a.txt"), SHA1: strings.Repeat("a", 40)},
	}
	doc := newSpdxDocument(NewReport(results), options)
	if len(doc.Files) != 2 {
		t.Fatalf("files = %+v, want two", doc.Files)
	}
	for _, f := range doc.Files {
		if f.FileName != "./a.txt" {
			t.Errorf("FileName = %q, want ./a.txt", f.FileName)
		}
	}
	if doc.Files[0].SPDXID == doc.Files[1].SPDXID {
		t.Errorf("both files share the SPDXID %q", doc.Files[0].SPDXID)
	}
	if !strings.HasPrefix(doc.Files[1].SPDXID, doc.Files[0].SPDXID+"-") {
		t.Errorf("the collided SPDXID %q does not carry the hash of the absolute path", doc.Files[1].SPDXID)
	}

	// A file outside the root never gets an absolute name or a ".."
	// one: it gets the absolute path without its leading slash.
	parent := filepath.Dir(root)
	outsidePath := filepath.Join(parent, "elsewhere.txt")
	outside := newSpdxDocument(NewReport([]FileResult{
		{Path: outsidePath, SHA1: strings.Repeat("b", 40)},
	}), options)
	name := outside.Files[0].FileName
	want := "./" + filepath.ToSlash(strings.TrimLeft(outsidePath, `/\`))
	if name != want {
		t.Errorf("FileName of a file outside the root = %q, want %q", name, want)
	}
}

// TestSPDXWithExceptionInBothFormats checks the TO-FIX case end to end
// in both SPDX formats: a file stating "Apache-2.0 WITH LLVM-exception"
// concludes that expression, exception and all, in the tag-value
// LicenseConcluded field and in the JSON licenseConcluded, while
// LicenseInfoInFile keeps the plain licence id, as plan 4.2 decided.
func TestSPDXWithExceptionInBothFormats(t *testing.T) {
	r := spdxLineResult("a.c", "// SPDX-License-Identifier: Apache-2.0 WITH LLVM-exception\n")
	r.SHA1 = strings.Repeat("a", 40)

	formatter, err := NewFormatter("spdx", spdxGoldenOptions())
	if err != nil {
		t.Fatal(err)
	}
	var tag bytes.Buffer
	if err := formatter.Format(&tag, NewReport([]FileResult{r})); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tag.String(), "LicenseConcluded: Apache-2.0 WITH LLVM-exception\n") {
		t.Errorf("tag-value output lacks the concluded expression:\n%s", tag.String())
	}
	if !strings.Contains(tag.String(), "LicenseInfoInFile: Apache-2.0\n") {
		t.Errorf("tag-value output lacks the licence id:\n%s", tag.String())
	}

	formatter, err = NewFormatter("spdx-json", spdxGoldenOptions())
	if err != nil {
		t.Fatal(err)
	}
	var js bytes.Buffer
	if err := formatter.Format(&js, NewReport([]FileResult{r})); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Files []struct {
			LicenseConcluded   string   `json:"licenseConcluded"`
			LicenseInfoInFiles []string `json:"licenseInfoInFiles"`
		} `json:"files"`
	}
	if err := json.Unmarshal(js.Bytes(), &doc); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if len(doc.Files) != 1 {
		t.Fatalf("got %d files, want 1", len(doc.Files))
	}
	if doc.Files[0].LicenseConcluded != "Apache-2.0 WITH LLVM-exception" {
		t.Errorf("licenseConcluded = %q, want the expression with its exception", doc.Files[0].LicenseConcluded)
	}
	if !slices.Equal(doc.Files[0].LicenseInfoInFiles, []string{"Apache-2.0"}) {
		t.Errorf("licenseInfoInFiles = %v, want [Apache-2.0]", doc.Files[0].LicenseInfoInFiles)
	}
}

// TestSPDXFormatsCarryTheMatchedExceptionAsAComment checks both SPDX
// formats record a text match's exception in LicenseComments — SPDX
// 2.3 file element 8.6, "LicenseComments: <text>...</text>" and JSON
// "licenseComments" — while LicenseConcluded stays NOASSERTION: lc
// never concludes from a text match, only a declared SPDX line
// concludes. Files without a match carrying an exception keep the
// empty field out of both formats entirely.
func TestSPDXFormatsCarryTheMatchedExceptionAsAComment(t *testing.T) {
	results := []FileResult{
		{
			Path:   "LICENSE",
			MD5:    "900150983cd24fb0d6963f7d28e17f72",
			SHA1:   "60f7a51208a50e4639fc53af2d60b808f4429a1e",
			SHA256: "990cb8ebd0afb7150da453a213036a92f2c05e091df0d803e62d257ea7796c27",
			Detection: Detection{LicenceFile: true, Matches: []Match{
				{LicenseIDs: []string{"GPL-2.0-only"}, Exceptions: []string{"Classpath-exception-2.0"},
					Score: 96.7, Method: MatchTypeText},
			}},
		},
	}
	const wantComment = "lc found: GPL-2.0-only WITH Classpath-exception-2.0"

	t.Run("tag-value", func(t *testing.T) {
		f, err := NewFormatter("spdx", spdxGoldenOptions())
		if err != nil {
			t.Fatal(err)
		}
		var buf strings.Builder
		if err := f.Format(&buf, NewReport(results)); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), "LicenseConcluded: NOASSERTION\n") {
			t.Errorf("tag-value output concludes from a text match:\n%s", buf.String())
		}
		if !strings.Contains(buf.String(), "LicenseComments: <text>"+wantComment+"</text>\n") {
			t.Errorf("tag-value output lacks the LicenseComments field:\n%s", buf.String())
		}
		for _, line := range strings.Split(buf.String(), "\n") {
			if strings.HasPrefix(line, "LicenseInfoInFile:") && strings.Contains(line, " WITH ") {
				t.Errorf("LicenseInfoInFile carries an expression, which SPDX does not allow there: %q", line)
			}
		}
		if !strings.Contains(buf.String(), "LicenseInfoInFile: GPL-2.0-only\n") {
			t.Errorf("tag-value output lacks the plain base id in LicenseInfoInFile:\n%s", buf.String())
		}
	})

	t.Run("json", func(t *testing.T) {
		f, err := NewFormatter("spdx-json", spdxGoldenOptions())
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, NewReport(results)); err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Files []struct {
				LicenseConcluded   string   `json:"licenseConcluded"`
				LicenseInfoInFiles []string `json:"licenseInfoInFiles"`
				LicenseComments    string   `json:"licenseComments"`
			} `json:"files"`
		}
		if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
			t.Fatalf("the JSON does not parse: %v", err)
		}
		if len(doc.Files) != 1 {
			t.Fatalf("files = %v, want one", doc.Files)
		}
		if doc.Files[0].LicenseConcluded != "NOASSERTION" {
			t.Errorf("licenseConcluded = %q, want NOASSERTION", doc.Files[0].LicenseConcluded)
		}
		if doc.Files[0].LicenseComments != wantComment {
			t.Errorf("licenseComments = %q, want %q", doc.Files[0].LicenseComments, wantComment)
		}
		if !slices.Equal(doc.Files[0].LicenseInfoInFiles, []string{"GPL-2.0-only"}) {
			t.Errorf("licenseInfoInFiles = %v, want only the plain base id", doc.Files[0].LicenseInfoInFiles)
		}
	})

	// A file whose match carries no exception keeps the field out of
	// the JSON entirely, so its output stays byte-identical.
	results = []FileResult{{
		Path:   "LICENSE",
		SHA256: "990cb8ebd0afb7150da453a213036a92f2c05e091df0d803e62d257ea7796c27",
		Detection: Detection{LicenceFile: true, Matches: []Match{
			{LicenseIDs: []string{"GPL-2.0-only"}, Score: 96.7, Method: MatchTypeText},
		}},
	}}
	f, err := NewFormatter("spdx-json", spdxGoldenOptions())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "licenseComments") {
		t.Errorf("a file with no exception match carries licenseComments:\n%s", buf.String())
	}
}
