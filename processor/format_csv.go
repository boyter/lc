// SPDX-License-Identifier: AGPL-3.0-only

package processor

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

func newCSVFormatter() Formatter {
	return &csvFormatter{}
}

// csvHeader is the one header row, always written, even for an empty
// report.
var csvHeader = []string{
	"path", "licenses", "confidence", "license_file",
	"truncated", "binary", "not_regular", "error",
}

// Format writes the report as CSV: a header row and then one row per
// file, including files nothing was found in. Several matches in one
// file are joined with "; " in both the licenses and confidence columns;
// the ids of a match with several are joined with "|". Confidence has
// one decimal place and no percent sign.
func (f *csvFormatter) Format(w io.Writer, report Report) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return err
	}
	for _, r := range report.Results {
		licenses := make([]string, 0, len(r.Matches))
		confidences := make([]string, 0, len(r.Matches))
		for _, m := range r.Matches {
			if len(m.LicenseIDs) == 0 {
				licenses = append(licenses, firstLicenseID(m))
			} else {
				licenses = append(licenses, strings.Join(m.LicenseIDs, "|"))
			}
			confidences = append(confidences, fmt.Sprintf("%.1f", m.Score))
		}
		err := ""
		if r.Err != nil {
			err = r.Err.Error()
		}
		row := []string{
			r.Path,
			strings.Join(licenses, "; "),
			strings.Join(confidences, "; "),
			strconv.FormatBool(r.LicenceFile),
			strconv.FormatBool(r.Truncated),
			strconv.FormatBool(r.Binary),
			strconv.FormatBool(r.NotRegular),
			err,
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
