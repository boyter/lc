// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"fmt"
	"io"
	"text/tabwriter"
)

// tabularFormatter is the default output: one row per match in an
// aligned table, listing the files where something was found and the
// licence files that could not be identified, then a line of counts.
type tabularFormatter struct{}

func newTabularFormatter() Formatter {
	return &tabularFormatter{}
}

// Format writes the report as an aligned table of path, licence,
// confidence and note. Paths are never shortened; a path holding
// characters a terminal could act on is printed quoted. Files with
// nothing found are not listed. There is no header when there are no
// rows.
func (f *tabularFormatter) Format(w io.Writer, report Report) error {
	return writeAligned(w, func(tw *tabwriter.Writer) {
		rows := 0
		for _, r := range report.Results {
			if !checked(r) || (!found(r) && !r.LicenceFile) {
				continue
			}
			if rows == 0 {
				_, _ = fmt.Fprint(tw, "Path\tLicence\tConfidence\tNote\n")
			}
			// Every row writes all four cells, tab-terminated, so the
			// columns stay aligned whether or not there is a note;
			// writeAligned strips the padding spaces of the last cell.
			note := ""
			if r.Truncated {
				note = "cut short"
			}
			if !found(r) {
				_, _ = fmt.Fprintf(tw, "%s\tunidentified\t-\t%s\n", safePath(r.Path), note)
				rows++
				continue
			}
			for _, m := range r.Matches {
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", safePath(r.Path), firstLicenseID(m), confidence(m), note)
				rows++
			}
		}
		if rows > 0 {
			_, _ = fmt.Fprint(tw, "\n")
		}
		_, _ = fmt.Fprintf(tw, "%s\n", summaryLine(report.Results))
	})
}
