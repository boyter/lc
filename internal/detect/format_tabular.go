// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	// narrowWidth is the width in terminal columns of the default
	// table, 79 characters like scc, rules included.
	narrowWidth = 79
	// wideWidth is the width of the --wide table, 109 characters like
	// scc's wide table, rules included.
	wideWidth = 109
)

// The columns of both tables have fixed widths that never move, so
// the layout of a run is the same whatever the ids in it are. The
// licence and note columns are the widths scc's wide table has, and
// the sum is written out as scc does (see history_hotspots.go in
// scc):
//
//	36 + 1 + 28 + 1 + 32 + 1 + 10 = 109   (--wide)
//	47 + 2 + 18 + 2 + 10          = 79    (default)
//
// The confidence column is right-aligned and is always the rightmost
// one, and the path column takes all of the width that is left. A
// licence or note wider than its column is cut at the end and marked
// with "~" as its last character, so the start of the id, the
// informative part, is kept and the cell fits its column exactly:
// "GPL-2.0-only WITH ~". A path is still shortened from the front.
// With the Inherit option the rows of inherited licences carry the
// path of the licence file the id was found in in the Note column,
// shortened from the front with "~" as every path is.

// wideFormat is the row format of the --wide table, both with and
// without the Inherit option: the four columns and the one-column gaps
// between them, the confidence last and right-aligned. Every width is
// a fixed column of the table; none of them ever grows.
const wideFormat = "%-*s %-*s %-*s %*s"

// The fixed column widths of the tables. narrowLicenceWidth holds the
// ids up to 18 characters whole - GPL-2.0-or-later, LGPL-2.1-or-later,
// AGPL-3.0-or-later, BSD-3-Clause-Clear - and cuts anything longer at
// the end with "~". The confidence column is the width of its header,
// the longest a confidence can be. The path column takes all of the
// width that is left in each table and is fixed too, so the column
// positions never move from run to run. wideNoteWidth also cuts the
// path of the licence file in the inherited rows of the Inherit
// option.
const (
	narrowLicenceWidth = 18
	wideLicenceWidth   = 28
	wideNoteWidth      = 32
	confWidth          = len("Confidence")
	narrowPathWidth    = narrowWidth - narrowLicenceWidth - confWidth - 4             // 47
	widePathWidth      = wideWidth - wideLicenceWidth - wideNoteWidth - confWidth - 3 // 36
)

// tabularFormatter is the default output, in the style of scc: a ─
// rule above and below the header and a closing rule, numbers
// right-aligned, and long paths shortened from the front with "~",
// keeping the file name. The confidence is always the rightmost
// column, right-aligned, so every header and row ends exactly at the
// table width.
//
// The default table is fitted to narrowWidth columns and has no Note
// column: path, licence, confidence, every column a fixed width and
// the path taking the spare width, so the column positions never move
// from run to run. A licence longer than its column is cut at the end
// with "~". The Note column is shown only with FormatOptions.Wide, the
// 109-column layout like scc's wide table: path, licence, note and
// confidence, all fixed, the path shortened only if it is still too
// long for its column and the note cut at the end with "~" when it is
// too long. With FormatOptions.CI the rules are ASCII "-" instead of
// "─", both widths, as scc does with its --ci output. With FormatOptions.Inherit the inherited licences get a row
// of their own in both tables, the id in the Licence column with the
// confidence blank: the path of the licence file, shortened from the
// front with "~", as the note in the wide table, and files that only
// inherit are listed too.
//
// Every checked file gets a row: one stating nothing that is not a
// licence file gets its path with the Licence and Confidence cells
// left blank, never "-" or NOASSERTION, so a scan without licences
// still lists what it checked. When there are no rows there
// is no header, only the rule, the counts line and the rule. A file
// with SPDX expressions gets one row
// per distinct expression text, at 100.0%, in place of the rows of its
// SPDX matches; matches made by another method keep their rows. An
// unknown licence id or exception puts "unknown licence" in the note,
// and a malformed expression shows its known ids joined with ", " and
// "malformed" in the note.
type tabularFormatter struct {
	options FormatOptions
}

func newTabularFormatter(options FormatOptions) Formatter {
	return &tabularFormatter{options: options}
}

// tableRow is one row of the table: the cells shared by the narrow and
// wide layouts. note holds every note of the row already joined whole
// ("cut short, malformed"); the narrow table has no Note column and
// does not show it.
type tableRow struct {
	path, licence, conf, note string
}

// Format writes the report as a table, narrow (the default) or wide.
func (f *tabularFormatter) Format(w io.Writer, report Report) error {
	if f.options.Wide {
		return f.formatWide(w, report)
	}
	return f.formatNarrow(w, report)
}

// rule returns the horizontal rule of the given width: the Unicode box
// drawing character, or an ASCII "-" with the CI option, so the table
// is safe in a log that is not UTF-8, as scc's CI output is.
func (f *tabularFormatter) rule(width int) string {
	if f.options.CI {
		return strings.Repeat("-", width)
	}
	return strings.Repeat("─", width)
}

// collect gathers the rows of the table, one per match or distinct
// expression text, and one blank row for every other checked file, so
// every file that was checked is listed. Unreadable, binary and not-
// regular files were not checked and get no row; the footer counts
// them.
func (f *tabularFormatter) collect(report Report) []tableRow {
	var rows []tableRow
	for _, r := range report.Results {
		if !checked(r) {
			continue
		}
		inheritOnly := f.options.Inherit && !states(r) && !r.LicenceFile && len(r.Inherited) > 0
		// The note of the row, shown by the wide table only, built
		// in step and joined per row below.
		var notes []string
		if r.Truncated {
			notes = append(notes, "cut short")
		}
		if !states(r) {
			// A file that only inherits gets, in both tables, one
			// row per inherited id with the id in the Licence
			// column and a blank confidence; the wide table
			// notes the path of the licence file the id was
			// found in, shortened from the front with "~", and
			// the narrow one has no Note column. A licence file
			// nothing was identified in prints "unidentified"
			// with a blank confidence, as it does without the
			// option. Any other file stating nothing gets one
			// blank row, its path with the Licence and
			// Confidence cells left blank, so every checked
			// file is listed.
			if inheritOnly {
				for _, inh := range inheritedRows(r.Inherited) {
					rows = append(rows, tableRow{safePath(r.Path), inh.id, "", shortenPath(inh.path, wideNoteWidth)})
				}
				continue
			}
			licence := ""
			if r.LicenceFile {
				licence = "unidentified"
			}
			rows = append(rows, tableRow{safePath(r.Path), licence, "", joinUnique(notes)})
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
			if exprNote != "" {
				notes = append(notes, exprNote)
			}
			rows = append(rows, tableRow{safePath(r.Path), licence, "100.0%", joinUnique(notes)})
		}
		// Matches by another method keep their own rows. Only a
		// licence file can have one, and those carry no
		// expressions, but the rule is kept general.
		for _, m := range r.Matches {
			if len(r.Expressions) > 0 && m.Method == MatchTypeSpdx {
				continue
			}
			if mn := matchNote(m); mn != "" {
				notes = append(notes, mn)
			}
			rows = append(rows, tableRow{safePath(r.Path), matchDisplay(m), confidence(m), joinUnique(notes)})
		}
	}
	return rows
}

// formatWide writes the 109-column table: the rules and header of the
// narrow table at wideWidth, then the rows through the printf formats
// at fixed column widths, a licence or note too long for its column
// cut at the end with "~", the path shortened from the front as it has
// to be, the confidence last and right-aligned so every line ends at
// column 109, and the closing rule, the counts lines inside the rules
// and the final rule.
func (f *tabularFormatter) formatWide(w io.Writer, report Report) error {
	rows := f.collect(report)
	if len(rows) == 0 {
		return writeEmpty(w, f.rule(wideWidth), summaryLine(report.Results, f.options.Inherit), wideWidth)
	}
	rule := f.rule(wideWidth)
	header := fmt.Sprintf(wideFormat, widePathWidth, "Path", wideLicenceWidth, "Licence", wideNoteWidth, "Note", confWidth, "Confidence")
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf(wideFormat, widePathWidth, shortenPath(r.path, widePathWidth), wideLicenceWidth, truncateEnd(r.licence, wideLicenceWidth), wideNoteWidth, truncateEnd(r.note, wideNoteWidth), confWidth, r.conf))
	}
	return writeFramed(w, rule, header, lines, summaryLine(report.Results, f.options.Inherit), wideWidth)
}

// formatNarrow writes the 79-column table: ─ rules above and below the
// header and at the end, the path, licence and confidence columns with
// a two-column gap, no Note column, and the confidence right-aligned
// and always the rightmost column, so every header and row ends at
// column 79. The path takes the spare width and is fixed too, so the
// column positions are the same in every run. Paths too long for their
// column are shortened from the front with "~", keeping the file name;
// a licence id too long for its column is cut at the end with "~".
func (f *tabularFormatter) formatNarrow(w io.Writer, report Report) error {
	rows := f.collect(report)
	if len(rows) == 0 {
		return writeEmpty(w, f.rule(narrowWidth), summaryLine(report.Results, f.options.Inherit), narrowWidth)
	}
	rule := f.rule(narrowWidth)
	header := padRight("Path", narrowPathWidth) + "  " + padRight("Licence", narrowLicenceWidth) + "  " + padLeft("Confidence", confWidth)
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, padRight(shortenPath(r.path, narrowPathWidth), narrowPathWidth)+"  "+padRight(truncateEnd(r.licence, narrowLicenceWidth), narrowLicenceWidth)+"  "+padLeft(r.conf, confWidth))
	}
	return writeFramed(w, rule, header, lines, summaryLine(report.Results, f.options.Inherit), narrowWidth)
}

// writeFramed writes the framed table both layouts share: the rule,
// the header, the rule, the row lines, the closing rule, the counts
// line, wrapped at ", " boundaries inside the rules when it is longer
// than width columns, and the final rule. There is no blank line.
func writeFramed(w io.Writer, rule, header string, lines []string, summary string, width int) error {
	var b strings.Builder
	b.WriteString(rule)
	b.WriteByte('\n')
	b.WriteString(header)
	b.WriteByte('\n')
	b.WriteString(rule)
	b.WriteByte('\n')
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	b.WriteString(rule)
	b.WriteByte('\n')
	for _, l := range wrapSummary(summary, width) {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	b.WriteString(rule)
	b.WriteByte('\n')
	_, err := w.Write([]byte(b.String()))
	return err
}

// writeEmpty writes the table of a scan with no rows: the rule, the
// counts line, wrapped as writeFramed wraps it, and the final rule,
// with no header and no rows.
func writeEmpty(w io.Writer, rule, summary string, width int) error {
	var b strings.Builder
	b.WriteString(rule)
	b.WriteByte('\n')
	for _, l := range wrapSummary(summary, width) {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	b.WriteString(rule)
	b.WriteByte('\n')
	_, err := w.Write([]byte(b.String()))
	return err
}

// shortenPath returns p for a column w columns wide: when p is no
// longer than that it is returned unchanged, otherwise its end is kept
// and the front is replaced by "~", as scc shortens long names. The cut
// falls after a "/" when the kept end holds one, so a whole path
// component is kept where possible.
func shortenPath(p string, w int) string {
	if utf8.RuneCountInString(p) <= w {
		return p
	}
	if w <= 1 {
		return "~"
	}
	runes := []rune(p)
	// Keep the last w-1 runes, then start the result at the start of a
	// path component when one of those runes is a "/".
	keep := runes[len(runes)-(w-1):]
	if i := indexByteRune(keep, '/'); i >= 0 && i < len(keep)-1 {
		keep = keep[i+1:]
	}
	return "~" + string(keep)
}

// indexByteRune returns the index of the first "/" in runes, or -1.
func indexByteRune(runes []rune, c rune) int {
	for i, r := range runes {
		if r == c {
			return i
		}
	}
	return -1
}

// truncateEnd returns s for a column w columns wide: when s is no
// longer than that it is returned unchanged, otherwise the first w-1
// runes are kept and "~" is appended as the last character. The start
// of a licence id is the informative part, so it is the end that is
// cut, as paths are cut from the front.
func truncateEnd(s string, w int) string {
	if utf8.RuneCountInString(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	if w == 1 {
		return "~"
	}
	runes := []rune(s)
	return string(runes[:w-1]) + "~"
}

// padRight pads s with spaces to w columns, rune counted.
func padRight(s string, w int) string {
	if n := w - utf8.RuneCountInString(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// padLeft pads s with spaces to w columns on the left, rune counted.
func padLeft(s string, w int) string {
	if n := w - utf8.RuneCountInString(s); n > 0 {
		return strings.Repeat(" ", n) + s
	}
	return s
}

// expressionCells returns the Licence and the note cells for one SPDX
// expression. The licence is the expression text, through safePath, as
// it comes from the file. A malformed expression cannot show its text
// as a licence: its ids are only the known ones of a line lc could not
// parse, so the licence is those ids joined with ", " and the note says
// "malformed". An expression holding an unknown licence id or exception
// gets "unknown licence" in its note, shown by the wide table only.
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

// joinUnique joins the notes of a row with ", ", in order, dropping
// repeats: a file with several malformed lines says "malformed" once,
// and the joined note stays inside the columns of both tables.
func joinUnique(notes []string) string {
	seen := map[string]bool{}
	out := make([]string, 0, len(notes))
	for _, n := range notes {
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return strings.Join(out, ", ")
}

// inheritedLicence is one inherited licence for a row of the table:
// the licence id and the path of the licence file it was found in.
type inheritedLicence struct {
	id, path string
}

// inheritedRows returns the distinct licence answers a file inherits
// with the path of the licence file each was first found in, in order:
// every match of every inherited licence file, each shown once, as
// matchDisplay gives it — the first id, and " WITH " and the exception
// after it when the match carries one, so an inherited row shows what
// the stated match shows and never drops the exception. Both tables
// give each of them a row of their own.
func inheritedRows(inherited []Inherited) []inheritedLicence {
	var out []inheritedLicence
	seen := map[string]bool{}
	for _, in := range inherited {
		for _, m := range in.Matches {
			id := matchDisplay(m)
			if seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, inheritedLicence{id, safePath(in.Path)})
		}
	}
	return out
}
