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

// spdxSource is the SPDX list as the accuracy sets read it.
type spdxSource struct {
	// Texts holds every licence text by id.
	Texts map[string]string
	// Current maps an id SPDX has deprecated to the id, alphabetically
	// first, that holds the same cleaned text and is not deprecated: the
	// name such a file is given now. A bare GNU text says neither only
	// nor or-later, so it is labelled with a current id and not with the
	// bare id SPDX retired. An id with no current twin keeps its own id:
	// a miss is better than a wrong answer, and so is an old name.
	Current map[string]string
}

// expected returns the id a text of id is counted against.
func (s spdxSource) expected(id string) string {
	if cur, ok := s.Current[id]; ok {
		return cur
	}
	return id
}

// readLicenceTexts reads the SPDX licence texts from dir. Each file is one
// licence with a "licenseId" and a "licenseText", and says whether SPDX
// has deprecated the id.
func readLicenceTexts(dir string) (spdxSource, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return spdxSource{}, fmt.Errorf("reading %s: %w", dir, err)
	}
	texts := make(map[string]string)
	deprecated := make(map[string]string)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return spdxSource{}, fmt.Errorf("reading %s: %w", name, err)
		}
		var data struct {
			LicenseID             string `json:"licenseId"`
			LicenseText           string `json:"licenseText"`
			IsDeprecatedLicenseId bool   `json:"isDeprecatedLicenseId"`
		}
		if err := json.Unmarshal(raw, &data); err != nil {
			return spdxSource{}, fmt.Errorf("parsing %s: %w", name, err)
		}
		if data.LicenseID == "" || data.LicenseText == "" {
			return spdxSource{}, fmt.Errorf("%s: no licenseId or licenseText", name)
		}
		texts[data.LicenseID] = data.LicenseText
		if data.IsDeprecatedLicenseId {
			deprecated[data.LicenseID] = processor.LcCleanText(data.LicenseText)
		}
	}
	if len(texts) == 0 {
		return spdxSource{}, fmt.Errorf("no licences found in %s", dir)
	}
	return spdxSource{Texts: texts, Current: currentIDs(texts, deprecated)}, nil
}

// currentIDs maps each deprecated id to the id, alphabetically first, that
// holds the same cleaned text and is not itself deprecated. Both the flag
// and the sameness of the texts come from the data, so no licence is named
// here.
func currentIDs(texts, deprecated map[string]string) map[string]string {
	if len(deprecated) == 0 {
		return nil
	}
	byText := map[string][]string{}
	for _, id := range sortedKeys(texts) {
		if deprecated[id] != "" {
			continue
		}
		c := processor.LcCleanText(texts[id])
		byText[c] = append(byText[c], id)
	}
	out := map[string]string{}
	for _, id := range sortedKeys(deprecated) {
		if cands := byText[deprecated[id]]; len(cands) > 0 {
			out[id] = cands[0]
		}
	}
	return out
}

// sortedKeys returns the keys of a map in order, so a run never depends on
// Go's map order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// buildSpdxCases returns one case per SPDX text in dir.
func buildSpdxCases(src spdxSource) ([]Case, error) {
	cases := make([]Case, 0, len(src.Texts))
	for id, text := range src.Texts {
		cases = append(cases, Case{
			Set:      "spdx",
			Name:     id,
			Content:  capContent([]byte(text)),
			Expected: src.expected(id),
		})
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].Name < cases[j].Name })
	return cases, nil
}

// buildChangedCases returns every SPDX text under every change, as its own
// case. The order is fixed: sorted by name within each change.
func buildChangedCases(src spdxSource) []Case {
	texts := src.Texts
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
				Expected: src.expected(id),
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
