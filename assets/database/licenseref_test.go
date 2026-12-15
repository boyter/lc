// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLoadLicenseRefsReadsTheRepositoryFolder checks the licences lc
// carries itself are read from the repository's own folder: the Amazon
// Software License, under its LicenseRef id, with its name and its whole
// text.
func TestLoadLicenseRefsReadsTheRepositoryFolder(t *testing.T) {
	refs, err := loadLicenseRefs(filepath.Join(".", "licenseref"))
	if err != nil {
		t.Fatalf("the repository's licenseref folder does not load: %v", err)
	}
	var found *licenceRecord
	for i := range refs {
		if refs[i].licenseIds[0] == "LicenseRef-scancode-amazon-sl" {
			found = &refs[i]
		}
	}
	if found == nil {
		t.Fatalf("no LicenseRef-scancode-amazon-sl in %v", refs)
	}
	if got := found.names["LicenseRef-scancode-amazon-sl"]; got != "Amazon Software License" {
		t.Errorf("name = %q", got)
	}
	text := found.texts[0]
	if !strings.HasPrefix(text, "Amazon Software License") {
		t.Errorf("the text does not start with the licence's own title: %q", text[:min(40, len(text))])
	}
	if !strings.Contains(text, "web services") {
		t.Errorf("the text is not the whole licence")
	}
	if len(found.deprecated) != 0 {
		t.Errorf("a licence lc carries itself is not deprecated: %v", found.deprecated)
	}
}

// TestLicenceRefSourceDeclaresNameAndText checks the generated source for
// the SPDX writers: every licence lc carries itself is there, with the
// name and the whole text an SPDX document declares for it.
func TestLicenceRefSourceDeclaresNameAndText(t *testing.T) {
	dir := t.TempDir()
	src := srcLicenceRef{
		LicenseId:   "LicenseRef-example-one",
		Name:        "Example One",
		LicenseText: "The whole text of the example licence.",
		SourceUrl:   "https://example.com/licence.txt",
	}
	data, err := json.Marshal(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "example.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	refs, err := loadLicenseRefs(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := licenceRefSource(refs)
	for _, want := range []string{
		"package detect", "DO NOT EDIT",
		`"LicenseRef-example-one": {Name: "Example One", Text: "The whole text of the example licence."}`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the generated source holds no %q:\n%s", want, out)
		}
	}
	// No licences at all is still a file the package compiles.
	if empty := licenceRefSource(nil); !strings.Contains(empty, "map[string]licenceRefInfo{") ||
		strings.Count(empty, "\t\"") != 0 {
		t.Errorf("the source of no licences is not empty:\n%s", empty)
	}
}

// TestLoadLicenseRefsStopsOnTheFirstError checks the build stops on a
// licence lc cannot carry, naming the file: a licence with no reference
// id, no name, no text, no source, a deprecated id, or one id twice.
func TestLoadLicenseRefsStopsOnTheFirstError(t *testing.T) {
	good := srcLicenceRef{
		LicenseId:   "LicenseRef-good-one",
		Name:        "Good One",
		LicenseText: "The text of the good licence.",
		SourceUrl:   "https://example.com/good.txt",
	}
	cases := []struct {
		name string
		bad  srcLicenceRef
		want string
	}{
		{"plain-id", srcLicenceRef{LicenseId: "Good-One", Name: "n", LicenseText: "t", SourceUrl: "https://e.com/x"}, "not a LicenseRef- id"},
		{"no-id", srcLicenceRef{Name: "n", LicenseText: "t", SourceUrl: "https://e.com/x"}, "no licenseId"},
		{"no-name", srcLicenceRef{LicenseId: "LicenseRef-x", LicenseText: "t", SourceUrl: "https://e.com/x"}, "no name"},
		{"no-text", srcLicenceRef{LicenseId: "LicenseRef-x", Name: "n", SourceUrl: "https://e.com/x"}, "no licenseText"},
		{"no-source", srcLicenceRef{LicenseId: "LicenseRef-x", Name: "n", LicenseText: "t"}, `sourceUrl ""`},
		{"deprecated", srcLicenceRef{LicenseId: "LicenseRef-x", Name: "n", LicenseText: "t", SourceUrl: "https://e.com/x", IsDeprecatedLicenseId: true}, "isDeprecatedLicenseId is true"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeLicenceRef(t, dir, good)
			writeLicenceRef(t, dir, tc.bad)
			_, err := loadLicenseRefs(dir)
			if err == nil {
				t.Fatalf("want an error mentioning %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}

	// One id in two files.
	dir := t.TempDir()
	writeLicenceRef(t, dir, good)
	if err := os.WriteFile(filepath.Join(dir, "twin.json"), mustJSON(t, good), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadLicenseRefs(dir); err == nil || !strings.Contains(err.Error(), "another file too") {
		t.Errorf("want an error about the id held twice, got %v", err)
	}

	// A missing folder is an error too: the builder is run from the
	// repository root, where the folder is.
	if _, err := loadLicenseRefs(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("want an error when the folder is not there")
	}
}

// writeLicenceRef writes one licence of the folder under dir.
func writeLicenceRef(t *testing.T, dir string, src srcLicenceRef) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, src.LicenseId+".json"), mustJSON(t, src), 0o644); err != nil {
		t.Fatal(err)
	}
}

// mustJSON encodes one licence, failing the test when it cannot.
func mustJSON(t *testing.T, src srcLicenceRef) []byte {
	t.Helper()
	data, err := json.Marshal(src)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestRuleOnlyLicenseRefIDs checks the ids of the rules lc has and holds
// no text for: they are known ids like any other, sorted into the list of
// the ids lc knows beside those of the licences, and each has to be an
// SPDX reference id. The proprietary statement rule (plan 5.2, item 4) is
// one of them.
func TestRuleOnlyLicenseRefIDs(t *testing.T) {
	if !slices.Contains(ruleOnlyLicenseRefIDs, "LicenseRef-scancode-proprietary-license") {
		t.Errorf("the proprietary id is not listed: %v", ruleOnlyLicenseRefIDs)
	}
	if err := checkRuleOnlyLicenseRefs(ruleOnlyLicenseRefIDs); err != nil {
		t.Errorf("the listed ids are not usable: %v", err)
	}
	if err := checkRuleOnlyLicenseRefs([]string{"MIT"}); err == nil {
		t.Error("want an error for an id that is not an SPDX reference")
	}
	if err := checkRuleOnlyLicenseRefs([]string{"LicenseRef-a", "LicenseRef-a"}); err == nil {
		t.Error("want an error for an id listed twice")
	}

	licenses := []licenceRecord{{licenseIds: []string{"MIT"}, texts: []string{"x"}}}
	ids := licenceIDs(licenses, ruleOnlyLicenseRefIDs)
	if !slices.Contains(ids, "MIT") || !slices.Contains(ids, "LicenseRef-scancode-proprietary-license") {
		t.Errorf("ids = %v, want the licence and the rule's id", ids)
	}
	if !slices.IsSorted(ids) {
		t.Errorf("ids are not sorted: %v", ids)
	}
	// An id of both a record and a rule is listed once.
	if got := licenceIDs(licenses, []string{"MIT"}); !slices.Equal(got, []string{"MIT"}) {
		t.Errorf("ids = %v, want MIT once", got)
	}
	// And the generated file the repository carries holds it.
	generated, err := os.ReadFile(filepath.Join("..", "..", "internal", "detect", "spdx_ids.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(generated), `"LicenseRef-scancode-proprietary-license"`) {
		t.Error("internal/detect/spdx_ids.go does not hold the proprietary id: run ./generate_database.sh")
	}
}
