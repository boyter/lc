// SPDX-License-Identifier: AGPL-3.0-only

// The licences lc carries that are not in the SPDX licence list.
//
// assets/database/licenseref holds one JSON file per such licence, in
// the shape an SPDX licence file has (licenseId, name, licenseText,
// isDeprecatedLicenseId) plus a sourceUrl naming where the text came
// from. They are kept apart from assets/database/licenses, which is a
// release of spdx/license-list-data and is replaced whole by
// scripts/fetch_spdx.sh, so a refresh of the SPDX data never touches
// them.
//
// A licence of lc's own is an SPDX reference id: "LicenseRef-" and the
// rest, as SPDX 2.3 requires for anything that is not in the licence
// list. lc's own ids are read like any other id, and because an SPDX
// document must declare every LicenseRef it uses, the builder writes
// their names and whole texts out for the SPDX writers to declare
// (licenceRefSource below).

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// licenceRefPrefix is the prefix every licence lc carries from outside
// the SPDX licence list must have: an SPDX reference id.
const licenceRefPrefix = "LicenseRef-"

// ruleOnlyLicenseRefIDs are the LicenseRef- ids lc reports without
// carrying any text for, and so has no file under assets/database/
// licenseref: an id of a rule of lc's own rather than of a licence it
// holds. Each one is a known id, so an SPDX line naming it is read as
// known, and the SPDX writers declare it with the name and text the rule
// gives it (licence_proprietary.go and spdx_document.go in the detect
// package), not with a licence text.
//
// A licence with a text of its own goes in assets/database/licenseref,
// never here.
var ruleOnlyLicenseRefIDs = []string{
	// Plan 5.2, item 4: a licence-named file that reserves all rights
	// and grants nothing.
	"LicenseRef-scancode-proprietary-license",
}

// checkRuleOnlyLicenseRefs reports the first rule-only id that is not an
// SPDX reference id, or is held twice.
func checkRuleOnlyLicenseRefs(ids []string) error {
	seen := map[string]bool{}
	for _, id := range ids {
		if !strings.HasPrefix(id, licenceRefPrefix) {
			return fmt.Errorf("%s is not a %s id: an id lc reports without a text is still an SPDX reference",
				id, licenceRefPrefix)
		}
		if seen[id] {
			return fmt.Errorf("%s is listed twice", id)
		}
		seen[id] = true
	}
	return nil
}

// srcLicenceRef is one JSON file under assets/database/licenseref: an
// SPDX licence file as far as lc reads it, and the sourceUrl naming
// where the text came from, which SPDX's own shape has no room for.
type srcLicenceRef struct {
	LicenseId             string `json:"licenseId"`
	Name                  string `json:"name"`
	LicenseText           string `json:"licenseText"`
	IsDeprecatedLicenseId bool   `json:"isDeprecatedLicenseId"`
	SourceUrl             string `json:"sourceUrl"`
}

// loadLicenseRefs reads the non-SPDX licences in dir, one JSON file each,
// in file name order, as licence records like the SPDX ones are. An empty
// folder is no licences and no error; anything lc cannot use is the first
// error it meets, and stops the build: a licence carried half read is
// worse than none.
func loadLicenseRefs(dir string) ([]licenceRecord, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading the non-SPDX licences in %s: %w", dir, err)
	}
	var out []licenceRecord
	var seen = map[string]bool{}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, f.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
		var src srcLicenceRef
		if err := json.Unmarshal(data, &src); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", path, err)
		}
		if err := checkLicenceRef(src, path); err != nil {
			return nil, err
		}
		if seen[src.LicenseId] {
			return nil, fmt.Errorf("%s: %s is held by another file too", path, src.LicenseId)
		}
		seen[src.LicenseId] = true

		out = append(out, licenceRecord{
			licenseIds: []string{src.LicenseId},
			texts:      []string{src.LicenseText},
			templates:  map[string][][2]int{},
			vars:       map[string][][2]int{},
			headers:    map[string][2]string{},
			names:      map[string]string{src.LicenseId: src.Name},
		})
	}
	// A fixed order, so two builds of the same data are the same build.
	sort.Slice(out, func(a, b int) bool { return out[a].licenseIds[0] < out[b].licenseIds[0] })
	return out, nil
}

// checkLicenceRef reports the first thing about one non-SPDX licence that
// lc cannot carry, naming the file it came from.
func checkLicenceRef(src srcLicenceRef, path string) error {
	if src.LicenseId == "" {
		return fmt.Errorf("%s: no licenseId", path)
	}
	if !strings.HasPrefix(src.LicenseId, licenceRefPrefix) {
		return fmt.Errorf("%s: %s is not a %s id: a licence lc carries itself is an SPDX reference",
			path, src.LicenseId, licenceRefPrefix)
	}
	if src.Name == "" {
		return fmt.Errorf("%s: no name, which the SPDX document declares with the id", path)
	}
	if src.LicenseText == "" {
		return fmt.Errorf("%s: no licenseText, the database is built from it", path)
	}
	if src.IsDeprecatedLicenseId {
		return fmt.Errorf("%s: isDeprecatedLicenseId is true: SPDX does not retire a reference id", path)
	}
	if !strings.HasPrefix(src.SourceUrl, "http://") && !strings.HasPrefix(src.SourceUrl, "https://") {
		return fmt.Errorf("%s: sourceUrl %q names no page, and a licence lc carries itself says where its text came from",
			path, src.SourceUrl)
	}
	return nil
}

// licenceRefSource returns internal/detect/licenseref_data.go: the name
// and the whole text of every licence lc carries from outside the SPDX
// licence list, so the SPDX writers can declare each one they use with
// the name and text SPDX 2.3 asks of a hasExtractedLicensingInfos entry.
// It is written for no licences at all when there are none, so the
// package always holds the same thing.
func licenceRefSource(refs []licenceRecord) string {
	var b strings.Builder
	b.WriteString(`// SPDX-License-Identifier: AGPL-3.0-only

// Code generated by go run ./assets/database. DO NOT EDIT.
//
// The licences lc carries that are not in the SPDX licence list, from
// assets/database/licenseref, one JSON file each. They are the name and
// the whole text an SPDX document declares for every LicenseRef- id it
// uses, as SPDX 2.3 requires (plan 5.2 item 5). Never edit this file by
// hand: change the JSON under assets/database/licenseref and rebuild
// with ./generate_database.sh.

package detect

`)
	b.WriteString("// licenceRefInfos holds the name and the whole text of each licence\n")
	b.WriteString("// lc carries itself, by its LicenseRef- id. Read by\n")
	b.WriteString("// spdxLicenseRefMapper.extractedLicences, and empty when lc carries\n")
	b.WriteString("// no licence of its own.\n")
	b.WriteString("var licenceRefInfos = map[string]licenceRefInfo{\n")
	for _, rec := range sortedRecords(refs) {
		id := rec.licenseIds[0]
		fmt.Fprintf(&b, "\t%q: {Name: %q, Text: %q},\n", id, rec.names[id], rec.texts[0])
	}
	b.WriteString("}\n")
	return b.String()
}

// sortedRecords returns the records in id order.
func sortedRecords(refs []licenceRecord) []licenceRecord {
	out := make([]licenceRecord, len(refs))
	copy(out, refs)
	sort.Slice(out, func(a, b int) bool { return out[a].licenseIds[0] < out[b].licenseIds[0] })
	return out
}
