// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/boyter/lc/v2/processor"
)

// Case is one file to run detection on.
type Case struct {
	// Set is the name of the set, "spdx", "changed" or "negative".
	Set string
	// Group is a sub-count within the set, the change name for the
	// "changed" set and "" otherwise.
	Group string
	// Name identifies the case in output.
	Name string
	// Content is what is handed to Detect.
	Content []byte
	// Expected is the SPDX id that should be found, "" when no licence
	// should be found at all.
	Expected string
}

// licenceFileName is the name given to Detect for every case. Text
// matching is what is measured, not file names.
const licenceFileName = "LICENSE"

// capContent limits content to processor's default maximum size, the way
// the Scanner does before calling Detect.
func capContent(b []byte) []byte {
	if int64(len(b)) > processor.DefaultMaxSize {
		return b[:processor.DefaultMaxSize]
	}
	return b
}

// readLicenceTexts reads the SPDX licence texts from dir. Each file is one
// licence with a "licenseId" and a "licenseText".
func readLicenceTexts(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", dir, err)
	}
	texts := make(map[string]string)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", name, err)
		}
		var data struct {
			LicenseID   string `json:"licenseId"`
			LicenseText string `json:"licenseText"`
		}
		if err := json.Unmarshal(raw, &data); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", name, err)
		}
		if data.LicenseID == "" || data.LicenseText == "" {
			return nil, fmt.Errorf("%s: no licenseId or licenseText", name)
		}
		texts[data.LicenseID] = data.LicenseText
	}
	if len(texts) == 0 {
		return nil, fmt.Errorf("no licences found in %s", dir)
	}
	return texts, nil
}

// buildSpdxCases returns one case per SPDX text in dir.
func buildSpdxCases(dir string) ([]Case, error) {
	texts, err := readLicenceTexts(dir)
	if err != nil {
		return nil, err
	}
	cases := make([]Case, 0, len(texts))
	for id, text := range texts {
		cases = append(cases, Case{
			Set:      "spdx",
			Name:     id,
			Content:  capContent([]byte(text)),
			Expected: id,
		})
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].Name < cases[j].Name })
	return cases, nil
}

// buildChangedCases returns every SPDX text under every change, as its own
// case. The order is fixed: sorted by name within each change.
func buildChangedCases(texts map[string]string) []Case {
	ids := make([]string, 0, len(texts))
	for id := range texts {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var cases []Case
	for _, c := range changes {
		for _, id := range ids {
			cases = append(cases, Case{
				Set:      "changed",
				Group:    c.name,
				Name:     c.caseName(id),
				Content:  capContent([]byte(c.apply(texts[id]))),
				Expected: id,
			})
		}
	}
	return cases
}

// buildNegativeCases returns one case per file in dir, in name order. The
// expected licence of every case is "" because no licence should be found.
func buildNegativeCases(dir string) ([]Case, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", dir, err)
	}
	var cases []Case
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".txt") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", name, err)
		}
		cases = append(cases, Case{
			Set:     "negative",
			Name:    name,
			Content: capContent(content),
		})
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("no negative files found in %s", dir)
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].Name < cases[j].Name })
	return cases, nil
}
