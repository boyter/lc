// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"encoding/json"
	"io"
	"math"
)

// jsonFormatter writes the report as one JSON array of every file, with
// lower-case keys that are promised to stay stable.
type jsonFormatter struct{}

func newJSONFormatter(options FormatOptions) Formatter {
	return &jsonFormatter{}
}

// jsonFile is the stable JSON shape of one FileResult. FileResult itself
// carries no json tags on purpose: this struct is the promise.
type jsonFile struct {
	Path        string          `json:"path"`
	LicenceFile bool            `json:"license_file"`
	Matches     []jsonMatch     `json:"matches"`
	Inherited   []jsonInherited `json:"inherited"`
	Truncated   bool            `json:"truncated"`
	Binary      bool            `json:"binary"`
	NotRegular  bool            `json:"not_regular"`
	Err         string          `json:"error"`
}

// jsonInherited is the stable JSON shape of one Inherited: the path of
// the licence file the licence comes from and its matches.
type jsonInherited struct {
	Path    string      `json:"path"`
	Matches []jsonMatch `json:"matches"`
}

// jsonMatch is the stable JSON shape of one Match.
type jsonMatch struct {
	LicenseIDs []string `json:"license_ids"`
	Score      float64  `json:"score"`
	Method     string   `json:"method"`
}

// Format writes the report as a JSON array holding one entry per file,
// including the files nothing was found in. The array is `[]`, never
// null, when the report is empty.
func (f *jsonFormatter) Format(w io.Writer, report Report) error {
	files := make([]jsonFile, 0, len(report.Results))
	for _, r := range report.Results {
		files = append(files, newJSONFile(r))
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(files)
}

// newJSONFile converts one FileResult to its JSON shape. Empty lists are
// empty slices, never nil, so they encode as [] and not null, and scores
// are rounded to four decimal places.
func newJSONFile(r FileResult) jsonFile {
	matches := newJSONMatches(r.Matches)
	inherited := make([]jsonInherited, 0, len(r.Inherited))
	for _, in := range r.Inherited {
		inherited = append(inherited, jsonInherited{
			Path:    in.Path,
			Matches: newJSONMatches(in.Matches),
		})
	}
	err := ""
	if r.Err != nil {
		err = r.Err.Error()
	}
	return jsonFile{
		Path:        r.Path,
		LicenceFile: r.LicenceFile,
		Matches:     matches,
		Inherited:   inherited,
		Truncated:   r.Truncated,
		Binary:      r.Binary,
		NotRegular:  r.NotRegular,
		Err:         err,
	}
}

// newJSONMatches converts matches to its JSON shape, rounding scores to
// four decimal places and returning an empty slice, never nil.
func newJSONMatches(matches []Match) []jsonMatch {
	out := make([]jsonMatch, 0, len(matches))
	for _, m := range matches {
		ids := make([]string, 0, len(m.LicenseIDs))
		ids = append(ids, m.LicenseIDs...)
		out = append(out, jsonMatch{
			LicenseIDs: ids,
			Score:      math.Round(m.Score*10000) / 10000,
			Method:     m.Method,
		})
	}
	return out
}
