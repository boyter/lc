// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"encoding/json"
	"io"
	"math"
	"slices"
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
	Path        string           `json:"path"`
	LicenceFile bool             `json:"license_file"`
	Matches     []jsonMatch      `json:"matches"`
	Expressions []jsonExpression `json:"expressions"`
	Inherited   []jsonInherited  `json:"inherited"`
	Truncated   bool             `json:"truncated"`
	Binary      bool             `json:"binary"`
	NotRegular  bool             `json:"not_regular"`
	Err         string           `json:"error"`
}

// jsonInherited is the stable JSON shape of one Inherited: the path of
// the licence file the licence comes from and its matches.
type jsonInherited struct {
	Path    string      `json:"path"`
	Matches []jsonMatch `json:"matches"`
}

// jsonExpression is the stable JSON shape of one SPDX expression: the
// text as it is shown, the licence and exception ids with whether lc
// knows them, and whether the line was malformed.
type jsonExpression struct {
	Text       string       `json:"text"`
	Licenses   []jsonSpdxID `json:"licenses"`
	Exceptions []jsonSpdxID `json:"exceptions"`
	Malformed  bool         `json:"malformed"`
}

// jsonSpdxID is one licence or exception id of an SPDX expression.
type jsonSpdxID struct {
	ID    string `json:"id"`
	Known bool   `json:"known"`
}

// jsonMatch is the stable JSON shape of one Match. StartLine and
// EndLine are the 1-based, inclusive lines of the file the match was
// found in, left out when lc cannot say where it sits, as with a named
// licence or an inherited match.
type jsonMatch struct {
	LicenseIDs []string `json:"license_ids"`
	// Exceptions holds the SPDX exception ids of a WITH expression found
	// in the licence's own text, left out when the match carries none, so
	// the shape of every match without one is exactly what it was.
	Exceptions []string `json:"exceptions,omitempty"`
	Score      float64  `json:"score"`
	Method     string   `json:"method"`
	StartLine  int      `json:"start_line,omitempty"`
	EndLine    int      `json:"end_line,omitempty"`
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
	expressions := newJSONExpressions(r.Expressions)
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
		Expressions: expressions,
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
			Exceptions: slices.Clone(m.Exceptions),
			Score:      math.Round(m.Score*10000) / 10000,
			Method:     m.Method,
			StartLine:  m.StartLine,
			EndLine:    m.EndLine,
		})
	}
	return out
}

// newJSONExpressions converts expressions to its JSON shape, returning
// an empty slice, never nil.
func newJSONExpressions(expressions []Expression) []jsonExpression {
	out := make([]jsonExpression, 0, len(expressions))
	for _, e := range expressions {
		out = append(out, jsonExpression{
			Text:       e.Text,
			Licenses:   newJSONSpdxIDs(e.Licenses),
			Exceptions: newJSONSpdxIDs(e.Exceptions),
			Malformed:  e.Malformed,
		})
	}
	return out
}

// newJSONSpdxIDs converts expression ids to its JSON shape, returning an
// empty slice, never nil.
func newJSONSpdxIDs(ids []ExpressionID) []jsonSpdxID {
	out := make([]jsonSpdxID, 0, len(ids))
	for _, id := range ids {
		out = append(out, jsonSpdxID(id))
	}
	return out
}
