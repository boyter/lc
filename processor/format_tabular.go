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
// characters a terminal could act on is printed quoted. Files stating
// nothing are not listed. There is no header when there are no rows.
//
// A file with SPDX expressions gets one row per distinct expression
// text, at 100%, in place of the rows of its SPDX matches; matches made
// by another method keep their rows. An unknown licence id or exception
// puts "unknown licence" in the note, and a malformed expression shows
// its known ids joined with ", " and "malformed" in the note.
//
// With the Inherit option an Inherited column is added and a file that
// only inherits from its folder gets one row with "-" in the Licence
// and Confidence cells.
func (f *tabularFormatter) Format(w io.Writer, report Report) error {
	return writeAligned(w, func(tw *tabwriter.Writer) {
		header := "Path\tLicence\tConfidence\t"
		if f.options.Inherit {
			header += "Inherited\t"
		}
		header += "Note\n"

		rows := 0
		// row writes one row for a file, with or without the Inherited
		// column, so both layouts stay in step.
		row := func(path, licence, conf, inh, note string) {
			if f.options.Inherit {
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", path, licence, conf, inh, note)
			} else {
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", path, licence, conf, note)
			}
			rows++
		}

		for _, r := range report.Results {
			if !checked(r) {
				continue
			}
			inheritOnly := f.options.Inherit && !states(r) && !r.LicenceFile && len(r.Inherited) > 0
			if !states(r) && !r.LicenceFile && !inheritOnly {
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
			if !states(r) {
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
			// One row per distinct expression text, in order, in
			// place of the rows of the SPDX matches, which only ever
			// carried the known ids of those same expressions.
			seen := map[string]bool{}
			for _, e := range r.Expressions {
				if seen[e.Text] {
					continue
				}
				seen[e.Text] = true
				licence, exprNote := expressionCells(e)
				exprNote = joinNotes(note, exprNote)
				row(safePath(r.Path), licence, "100%", inherited, exprNote)
			}
			// Matches by another method keep their own rows. Only a
			// licence file can have one, and those carry no
			// expressions, but the rule is kept general.
			for _, m := range r.Matches {
				if len(r.Expressions) > 0 && m.Method == MatchTypeSpdx {
					continue
				}
				row(safePath(r.Path), firstLicenseID(m), confidence(m), inherited, joinNotes(note, matchNote(m)))
			}
		}
		if rows > 0 {
			_, _ = fmt.Fprint(tw, "\n")
		}
		_, _ = fmt.Fprintf(tw, "%s\n", summaryLine(report.Results))
	})
}

// expressionCells returns the Licence and note cells for one SPDX
// expression. The licence is the expression text, through safePath, as
// it comes from the file. A malformed expression cannot show its text
// as a licence: its ids are only the known ones of a line lc could not
// parse, so the licence is those ids joined with ", " and the note says
// "malformed". An expression holding an unknown licence id or exception
// gets "unknown licence" in its note. The caller joins the note with
// any the file already has, such as "cut short".
func expressionCells(e Expression) (licence, note string) {
	var notes []string
	licence = safePath(e.Text)
	if e.Malformed {
		ids := make([]string, 0, len(e.Licenses))
		for _, id := range e.Licenses {
			ids = append(ids, id.ID)
		}
		licence = safePath(strings.Join(ids, ", "))
		notes = append(notes, "malformed")
	}
	unknown := false
	for _, id := range e.Licenses {
		if !id.Known {
			unknown = true
			break
		}
	}
	if !unknown {
		for _, id := range e.Exceptions {
			if !id.Known {
				unknown = true
				break
			}
		}
	}
	if unknown {
		notes = append(notes, "unknown licence")
	}
	return licence, strings.Join(notes, ", ")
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

// joinNotes joins two notes with ", ", skipping the empty ones.
func joinNotes(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + ", " + b
}
