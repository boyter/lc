// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

// tabularFormatter is the default output: one row per match in an
// aligned table, listing the files where something was found and the
// licence files that could not be identified, then a line of counts.
// With FormatOptions.Inherit an Inherited column is added between
// Confidence and Note and files that only inherit are listed too.
type tabularFormatter struct {
	options FormatOptions
}

func newTabularFormatter(options FormatOptions) Formatter {
	return &tabularFormatter{options: options}
}

// Format writes the report as an aligned table of path, licence,
// confidence and note. Paths are never shortened; a path holding
// characters a terminal could act on is printed quoted. Files with
// nothing found are not listed. There is no header when there are no
// rows. With the Inherit option an Inherited column is added and a file
// that only inherits from its folder gets one row with "-" in the
// Licence and Confidence cells.
func (f *tabularFormatter) Format(w io.Writer, report Report) error {
	return writeAligned(w, func(tw *tabwriter.Writer) {
		header := "Path\tLicence\tConfidence\t"
		if f.options.Inherit {
			header += "Inherited\t"
		}
		header += "Note\n"

		rows := 0
		for _, r := range report.Results {
			inheritOnly := f.options.Inherit && !found(r) && !r.LicenceFile && len(r.Inherited) > 0
			if !checked(r) || (!found(r) && !r.LicenceFile && !inheritOnly) {
				continue
			}
			if rows == 0 {
				_, _ = fmt.Fprint(tw, header)
			}
			// Every row writes all cells, tab-terminated, so the
			// columns stay aligned whether or not there is a note;
			// writeAligned strips the padding spaces of the last cell.
			note := ""
			if r.Truncated {
				note = "cut short"
			}
			inherited := "-"
			if f.options.Inherit {
				inherited = inheritedText(r.Inherited)
			}
			if !found(r) {
				// Only a file that just inherits prints "-" as its
				// licence; a licence file nothing was identified in
				// prints "unidentified", as it does without the option.
				licence := "unidentified"
				if inheritOnly {
					licence = "-"
				}
				if f.options.Inherit {
					_, _ = fmt.Fprintf(tw, "%s\t%s\t-\t%s\t%s\n", safePath(r.Path), licence, inherited, note)
				} else {
					_, _ = fmt.Fprintf(tw, "%s\t%s\t-\t%s\n", safePath(r.Path), licence, note)
				}
				rows++
				continue
			}
			if f.options.Inherit {
				for _, m := range r.Matches {
					_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
						safePath(r.Path), firstLicenseID(m), confidence(m), inherited, note)
					rows++
				}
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

// inheritedText formats the inherited licences of one file for the
// Inherited column: every match of every inherited licence file as
// "MIT (LICENSE)", joined with ", ", so a file with several matches
// shows them all.
func inheritedText(inherited []Inherited) string {
	if len(inherited) == 0 {
		return "-"
	}
	var b strings.Builder
	for _, in := range inherited {
		for _, m := range in.Matches {
			if b.Len() > 0 {
				b.WriteString(", ")
			}
			b.WriteString(firstLicenseID(m))
			b.WriteString(" (")
			b.WriteString(safePath(in.Path))
			b.WriteString(")")
		}
	}
	return b.String()
}
