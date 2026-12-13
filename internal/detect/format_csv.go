// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// csvFormatter writes the report as a CSV file: a header, then one row
// per file. encoding/csv does the quoting of commas, quotes and newlines
// in file names.
type csvFormatter struct{}

func newCSVFormatter(options FormatOptions) Formatter {
	return &csvFormatter{}
}

// csvHeader is the one header row, always written, even for an empty
// report.
var csvHeader = []string{
	"path", "licenses", "confidence", "start_line", "end_line",
	"expressions", "license_file", "truncated", "binary", "not_regular",
	"inherited_licenses", "inherited_from", "error",
}

// Format writes the report as CSV: a header row and then one row per
// file, including files nothing was found in. Several matches in one
// file are joined with "; " in both the licenses and confidence columns;
// the ids of a match with several are joined with "|". Confidence has
// one decimal place and no percent sign. The start_line and end_line
// columns give the 1-based, inclusive lines of the file each match was
// found in, joined with "; " in the order of the matches; an entry is
// empty where lc cannot say where the match sits. The expressions column lists
// the SPDX expression texts, in order, joined with "; ". The
// inherited_licenses column
// lists every match of every inherited licence file, ids joined with
// "|" and entries joined with "; ", and inherited_from lists the path
// of each, repeated for a licence file with several matches, so both
// columns hold the same number of entries.
func (f *csvFormatter) Format(w io.Writer, report Report) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return err
	}
	for _, r := range report.Results {
		licenses := make([]string, 0, len(r.Matches))
		confidences := make([]string, 0, len(r.Matches))
		startLines := make([]string, 0, len(r.Matches))
		endLines := make([]string, 0, len(r.Matches))
		line := func(n int) string {
			if n <= 0 {
				return ""
			}
			return strconv.Itoa(n)
		}
		for _, m := range r.Matches {
			if len(m.LicenseIDs) == 0 {
				licenses = append(licenses, firstLicenseID(m))
			} else {
				ids := strings.Join(m.LicenseIDs, "|")
				for _, e := range m.Exceptions {
					ids += " WITH " + e
				}
				licenses = append(licenses, ids)
			}
			confidences = append(confidences, fmt.Sprintf("%.1f", m.Score))
			startLines = append(startLines, line(m.StartLine))
			endLines = append(endLines, line(m.EndLine))
		}
		// One entry per match of the inherited licence files, with the
		// path repeated for a file with several matches, so the two
		// columns always hold the same number of entries.
		inheritedLicenses := make([]string, 0, len(r.Inherited))
		inheritedFrom := make([]string, 0, len(r.Inherited))
		for _, in := range r.Inherited {
			for _, m := range in.Matches {
				ids := m.LicenseIDs
				if len(ids) == 0 {
					ids = []string{firstLicenseID(m)}
				}
				inheritedLicenses = append(inheritedLicenses, strings.Join(ids, "|"))
				inheritedFrom = append(inheritedFrom, in.Path)
			}
		}
		expressions := make([]string, 0, len(r.Expressions))
		for _, e := range r.Expressions {
			expressions = append(expressions, e.Text)
		}
		err := ""
		if r.Err != nil {
			err = r.Err.Error()
		}
		row := []string{
			r.Path,
			strings.Join(licenses, "; "),
			strings.Join(confidences, "; "),
			strings.Join(startLines, "; "),
			strings.Join(endLines, "; "),
			strings.Join(expressions, "; "),
			strconv.FormatBool(r.LicenceFile),
			strconv.FormatBool(r.Truncated),
			strconv.FormatBool(r.Binary),
			strconv.FormatBool(r.NotRegular),
			strings.Join(inheritedLicenses, "; "),
			strings.Join(inheritedFrom, "; "),
			err,
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
