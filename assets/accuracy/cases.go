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
	// should be found at all. A bare GNU text is labelled with its -only
	// id and an identical-text twin that is not an only/or-later pair
	// with the base id: lc answers one id, and expected() picks the one
	// it should answer from the data.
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
	// Same maps an id to every id, itself included, whose licence text
	// cleans to the same words. Ids SPDX retired are in it too: the text
	// is what the two have in common.
	Same map[string][]string
	// Retired holds the ids SPDX has deprecated, from each licence's
	// isDeprecatedLicenseId.
	Retired map[string]bool
}

// retiredOnlyID returns the id, and whether it exists, of the current
// licence a retired id still spelled with the old "+" of "or later"
// stands for: GPL-3.0+ stands for GPL-3.0-only, which the data must hold
// and which must itself be current. No licence is named here: which ids
// the release carries comes from the data.
func (s spdxSource) retiredOnlyID(id string) (string, bool) {
	if !s.Retired[id] || !strings.HasSuffix(id, "+") {
		return "", false
	}
	cur := strings.TrimSuffix(id, "+") + "-only"
	if s.Texts[cur] == "" || s.Retired[cur] {
		return "", false
	}
	return cur, true
}

// expected returns the id a text of id is counted against, the one lc
// should answer for it. A bare GNU text says neither "only" nor "or
// later", so the text group carries both an -only and an -or-later id and
// the answer is the -only one of the base name, which claims fewer
// rights. A group can hold the pair of more than one name of one licence
// — the short notices of the variants differ by a phrase the ids carry
// and the text does not — and then the base is the shortest name and its
// -only id the answer, as the matcher answers by. Any other group of
// identical texts, a twin that is not such a pair, is labelled with the
// base id, the shortest: the same rule. An id alone in its group keeps
// its own name, unless SPDX retired it, it still carries the old "+" of
// "or later" and the data holds a current -only id of the same licence:
// then that id is the answer, the retired spelling standing for the
// licence it named. GPL-3.0+ and LGPL-3.0+ are the two the 3.29.0 data
// spells this way, their own older wording matching no current id.
func (s spdxSource) expected(id string) string {
	var only, base string
	for _, twin := range s.Same[id] {
		if strings.HasSuffix(twin, "-only") && only == "" {
			only = twin
		}
		if base == "" || len(twin) < len(base) || (len(twin) == len(base) && twin < base) {
			base = twin
		}
	}
	for _, twin := range s.Same[id] {
		if twin == base+"-only" {
			return twin
		}
	}
	if only != "" {
		return only
	}
	if cur, ok := s.retiredOnlyID(id); ok {
		return cur
	}
	return base
}

// readLicenceTexts reads the SPDX licence texts from dir. Each file is one
// licence with a "licenseId" and a "licenseText".
func readLicenceTexts(dir string) (spdxSource, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return spdxSource{}, fmt.Errorf("reading %s: %w", dir, err)
	}
	texts := make(map[string]string)
	retired := make(map[string]bool)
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
			LicenseID   string `json:"licenseId"`
			LicenseText string `json:"licenseText"`
			Retired     bool   `json:"isDeprecatedLicenseId"`
		}
		if err := json.Unmarshal(raw, &data); err != nil {
			return spdxSource{}, fmt.Errorf("parsing %s: %w", name, err)
		}
		if data.LicenseID == "" || data.LicenseText == "" {
			return spdxSource{}, fmt.Errorf("%s: no licenseId or licenseText", name)
		}
		texts[data.LicenseID] = data.LicenseText
		retired[data.LicenseID] = data.Retired
	}
	if len(texts) == 0 {
		return spdxSource{}, fmt.Errorf("no licences found in %s", dir)
	}
	return spdxSource{Texts: texts, Same: sameTextIDs(texts), Retired: retired}, nil
}

// sameTextIDs groups the ids by the cleaned words of their text, each
// list in name order and every id in it.
func sameTextIDs(texts map[string]string) map[string][]string {
	byText := map[string][]string{}
	for id, text := range texts {
		c := processor.LcCleanText(text)
		byText[c] = append(byText[c], id)
	}
	out := map[string][]string{}
	for _, group := range byText {
		sort.Strings(group)
		for _, id := range group {
			out[id] = group
		}
	}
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
