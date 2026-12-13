// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTree lays out a small license-list-data tree under dir: two
// licences, one exception and the two list files, all at version.
func writeTree(t *testing.T, dir string, licences, exceptions []string) {
	t.Helper()
	for _, id := range licences {
		writeJSON(t, filepath.Join(dir, "json", "details", id+".json"), map[string]any{
			"licenseId":               id,
			"licenseText":             "The text of " + id + ".\n",
			"standardLicenseTemplate": "The text of " + id + ".\n",
		})
	}
	for _, id := range exceptions {
		writeJSON(t, filepath.Join(dir, "json", "exceptions", id+".json"), map[string]any{
			"licenseExceptionId":   id,
			"licenseExceptionText": "The text of " + id + ".\n",
		})
	}
	writeJSON(t, filepath.Join(dir, "json", "licenses.json"), map[string]any{
		"licenseListVersion": version,
		"releaseDate":        "2026-09-16T00:00:00Z",
		"licenses":           listEntries(licences, "licenseId"),
	})
	writeJSON(t, filepath.Join(dir, "json", "exceptions.json"), map[string]any{
		"licenseListVersion": version,
		"releaseDate":        "2026-09-16T00:00:00Z",
		"exceptions":         listEntries(exceptions, "licenseExceptionId"),
	})
}

// version and the minimum counts are the ones a real release passes; the
// test tree is far below minLicences, which the tests below allow for by
// checking the problem they are about rather than the count.
const version = "3.29.0"

func listEntries(ids []string, key string) []map[string]string {
	out := make([]map[string]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, map[string]string{key: id})
	}
	return out
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestCheckFindsWhatIsWrong runs check over trees with one thing wrong in
// each, and over a good one. The count floor is not part of what these
// trees are about, so the tests read the problems found.
func TestCheckFindsWhatIsWrong(t *testing.T) {
	good := func(t *testing.T) (string, *problems) {
		t.Helper()
		dir := t.TempDir()
		writeTree(t, dir, []string{"MIT", "Apache-2.0"}, []string{"LLVM-exception"})
		return dir, &problems{}
	}

	t.Run("good-apart-from-the-count", func(t *testing.T) {
		dir, p := good(t)
		found := checkTree(t, dir, version, p)
		// The tree holds two licences and one exception, far under the
		// minimums a real release passes, so those are the only two
		// complaints there can be.
		if len(found) != 2 || !anySays(found, "licences") || !anySays(found, "exceptions") {
			t.Errorf("want only the two count complaints, got %v", found)
		}
	})

	t.Run("wrong-version", func(t *testing.T) {
		dir, p := good(t)
		found := checkTree(t, dir, "3.28.0", p)
		if !anySays(found, `says version "3.29.0"`) {
			t.Errorf("want the version complaint, got %v", found)
		}
	})

	t.Run("licence-not-listed", func(t *testing.T) {
		dir, p := good(t)
		writeJSON(t, filepath.Join(dir, "json", "details", "Extra-1.0.json"), map[string]any{
			"licenseId": "Extra-1.0", "licenseText": "x",
		})
		found := checkTree(t, dir, version, p)
		if !anySays(found, "Extra-1.0 has a detail file but is not listed") {
			t.Errorf("want the unlisted licence complaint, got %v", found)
		}
	})

	t.Run("licence-listed-without-a-file", func(t *testing.T) {
		dir, p := good(t)
		data, err := os.ReadFile(filepath.Join(dir, "json", "licenses.json"))
		if err != nil {
			t.Fatal(err)
		}
		var f listFile
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		f.Licenses = append(f.Licenses, listEntry{LicenseId: "Ghost-1.0"})
		out, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "json", "licenses.json"), out, 0o644); err != nil {
			t.Fatal(err)
		}
		found := checkTree(t, dir, version, p)
		if !anySays(found, "Ghost-1.0 is listed but has no detail file") {
			t.Errorf("want the missing file complaint, got %v", found)
		}
	})

	t.Run("no-licence-text", func(t *testing.T) {
		dir, p := good(t)
		writeJSON(t, filepath.Join(dir, "json", "details", "MIT.json"), map[string]any{
			"licenseId": "MIT",
		})
		found := checkTree(t, dir, version, p)
		if !anySays(found, "MIT.json: no licenseText") {
			t.Errorf("want the missing text complaint, got %v", found)
		}
	})

	t.Run("broken-json", func(t *testing.T) {
		dir, p := good(t)
		path := filepath.Join(dir, "json", "exceptions", "LLVM-exception.json")
		if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := check(dir, version, p); err == nil || !strings.Contains(err.Error(), "LLVM-exception.json") {
			t.Errorf("want an error naming the broken file, got %v", err)
		}
	})

	t.Run("no-exceptions-directory", func(t *testing.T) {
		dir, p := good(t)
		if err := os.RemoveAll(filepath.Join(dir, "json", "exceptions")); err != nil {
			t.Fatal(err)
		}
		if _, err := check(dir, version, p); err == nil {
			t.Error("want an error when the exceptions are missing")
		}
	})
}

// run checks dir and returns what it found. A problem check returns as an
// error, so anything it reports arrives both ways; a hard error, such as a
// missing directory, is the test's failure.
func checkTree(t *testing.T, dir, version string, p *problems) []string {
	t.Helper()
	if _, err := check(dir, version, p); err != nil && len(p.found) == 0 {
		t.Fatalf("check failed outright: %v", err)
	}
	return p.found
}

// anySays reports whether any problem holds the text.
func anySays(problemsFound []string, text string) bool {
	for _, f := range problemsFound {
		if strings.Contains(f, text) {
			return true
		}
	}
	return false
}
