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

// The --wide table has fixed column widths, like scc's wide table, and
// the sum is written out as scc does (see history_hotspots.go in scc):
//
//	36 + 1 + 28 + 1 + 10 + 1 + 32 = 109
//
// The confidence column is right-aligned. A path longer than its column
// is shortened from the front with "~", the notes are printed whole; a
// licence or note longer than its column is printed whole too and the
// row runs over, as it does in scc. With the Inherit option the rows
// of inherited licences carry the path of the licence file the id was
// found in in the Note column, shortened from the front with "~".

// wideFormat is the fixed row format of the --wide table, both with
// and without the Inherit option: 36 + 1 + 28 + 1 + 10 + 1 + 32 = 109.
const wideFormat = "%-36s %-28s %10s %-32s"

// The column widths of the --wide row format above.
const (
	widePathWidth = 36
	wideNoteWidth = 32
)

// tabularFormatter is the default output, in the style of scc: a ─
// rule above and below the header and a closing rule, numbers
// right-aligned, and long paths shortened from the front with "~",
// keeping the file name.
//
// The default table is fitted to narrowWidth columns: the note is a
// column of its own, cut to short words ("notice", "named", "README",
// "inh.", "short", "unknown", "malformed") so the whole table fits the
// 79 columns whatever the notes are. With
// FormatOptions.Wide the table is a fixed 109-column layout, like
// scc's wide table: the notes whole and a path shortened only if it is
// still too long for its column. With FormatOptions.CI the rules are
// ASCII "-" instead of "─", both widths, as scc does with its --ci
// output. With FormatOptions.Inherit the inherited licences get a row
// of their own in both tables, the id in the Licence column with "-"
// as the confidence: "inh." as the note in the narrow table, the path
// of the licence file, shortened from the front with "~", in the wide
// one, and files that only inherit are listed too.
//
// Files stating nothing are not listed. There is no header or rules
// when there are no rows. A file with SPDX expressions gets one row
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
// ("cut short, malformed"), short the same notes as the short words of
// the narrow Note column ("short, malformed").
type tableRow struct {
	path, licence, conf, note, short string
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
// expression text, skipping the files that get no row: unreadable,
// binary and not-regular files, and files stating nothing that are
// neither licence files nor, with the Inherit option, inherit-only.
func (f *tabularFormatter) collect(report Report) []tableRow {
	var rows []tableRow
	for _, r := range report.Results {
		if !checked(r) {
			continue
		}
		inheritOnly := f.options.Inherit && !states(r) && !r.LicenceFile && len(r.Inherited) > 0
		if !states(r) && !r.LicenceFile && !inheritOnly {
			continue
		}
		// The notes of the row, whole and short, built in step and
		// joined per row below.
		var notes, shorts []string
		if r.Truncated {
			notes = append(notes, "cut short")
			shorts = append(shorts, "short")
		}
		if !states(r) {
			// A file that only inherits gets, in both tables, one
			// row per inherited id with the id in the Licence
			// column and "-" as its confidence: the narrow table
			// notes "inh.", the wide one shows the path of the
			// licence file the id was found in, shortened from
			// the front with "~". A licence file nothing was
			// identified in prints "unidentified", as it does
			// without the option.
			if inheritOnly {
				for _, inh := range inheritedRows(r.Inherited) {
					note := "inh."
					if f.options.Wide {
						note = shortenPath(inh.path, wideNoteWidth)
					}
					rows = append(rows, tableRow{safePath(r.Path), inh.id, "-", note, "inh."})
				}
				continue
			}
			rows = append(rows, tableRow{safePath(r.Path), "unidentified", "-", joinUnique(notes), joinUnique(shorts)})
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
			licence, exprNote, exprShort := expressionCells(e)
			if exprNote != "" {
				notes = append(notes, exprNote)
				shorts = append(shorts, exprShort)
			}
			rows = append(rows, tableRow{safePath(r.Path), licence, "100.0%", joinUnique(notes), joinUnique(shorts)})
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
				shorts = append(shorts, shortNote(mn))
			}
			rows = append(rows, tableRow{safePath(r.Path), matchDisplay(m), confidence(m), joinUnique(notes), joinUnique(shorts)})
		}
	}
	return rows
}

// formatWide writes the fixed 109-column table: the rules and header
// of the narrow table at wideWidth, then the rows through the fixed
// printf formats, the notes whole and only the paths shortened, and
// the closing rule.
func (f *tabularFormatter) formatWide(w io.Writer, report Report) error {
	rows := f.collect(report)
	if len(rows) == 0 {
		_, err := fmt.Fprintf(w, "%s\n", summaryLine(report.Results))
		return err
	}
	rule := f.rule(wideWidth)
	header := fmt.Sprintf(wideFormat, "Path", "Licence", "Confidence", "Note")
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, strings.TrimRight(fmt.Sprintf(wideFormat, shortenPath(r.path, widePathWidth), r.licence, r.conf, r.note), " "))
	}
	return writeFramed(w, rule, strings.TrimRight(header, " "), lines, summaryLine(report.Results))
}

// formatNarrow writes the 79-column table: ─ rules above and below the
// header and at the end, the path, licence and confidence columns with
// a two-column gap, the confidence right-aligned, and a Note column of
// short words wide enough for the longest of them, so every note is
// shown and no marker is needed. Paths too long for their column are
// shortened from the front with "~", keeping the file name; a licence
// id is never cut.
func (f *tabularFormatter) formatNarrow(w io.Writer, report Report) error {
	rows := f.collect(report)
	if len(rows) == 0 {
		_, err := fmt.Fprintf(w, "%s\n", summaryLine(report.Results))
		return err
	}
	licenceW, confW, pathW, noteW := len("Licence"), len("Confidence"), 0, 0
	for _, r := range rows {
		licenceW = max(licenceW, utf8.RuneCountInString(r.licence))
		confW = max(confW, utf8.RuneCountInString(r.conf))
		pathW = max(pathW, utf8.RuneCountInString(r.path))
		noteW = max(noteW, utf8.RuneCountInString(r.short))
	}
	if noteW > 0 {
		noteW = max(noteW, len("Note"))
	}
	// The path takes what is left of the width after the other three
	// columns, their gaps and the Note column and its gap; a licence
	// id is never cut, so with a licence alone nearly 80 columns wide
	// the row is allowed to run over.
	budget := narrowWidth - licenceW - confW - 4
	if noteW > 0 {
		budget -= 2 + noteW
	}
	if pathW > budget && budget > 1 {
		pathW = budget
	}
	rule := f.rule(narrowWidth)
	header := padRight("Path", pathW) + "  " + padRight("Licence", licenceW) + "  " + padRight("Confidence", confW)
	if noteW > 0 {
		header += "  " + padRight("Note", noteW)
	}
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		line := padRight(shortenPath(r.path, pathW), pathW) + "  " + padRight(r.licence, licenceW) + "  " + padLeft(r.conf, confW)
		if noteW > 0 {
			line += "  " + padRight(r.short, noteW)
		}
		lines = append(lines, strings.TrimRight(line, " "))
	}
	return writeFramed(w, rule, strings.TrimRight(header, " "), lines, summaryLine(report.Results))
}

// writeFramed writes the framed table both layouts share: the rule,
// the header, the rule, the row lines, the closing rule, a blank line
// and the counts line.
func writeFramed(w io.Writer, rule, header string, lines []string, summary string) error {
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
	b.WriteByte('\n')
	b.WriteString(summary)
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

// shortNote is the word n is cut to in the narrow Note column, so the
// table fits its columns whatever the notes are: the notes that say
// how the licence was found keep their one word ("notice", "named",
// "malformed"), the rest say the same in fewer.
func shortNote(n string) string {
	switch n {
	case "notice in README", "named in README":
		return "README"
	case "unknown licence":
		return "unknown"
	case "cut short":
		return "short"
	}
	return n
}

// expressionCells returns the Licence and the note cells, whole and
// short, for one SPDX expression. The licence is the expression text,
// through safePath, as it comes from the file. A malformed expression
// cannot show its text as a licence: its ids are only the known ones of
// a line lc could not parse, so the licence is those ids joined with
// ", " and the note says "malformed". An expression holding an unknown
// licence id or exception gets "unknown licence" in its note, "unknown"
// in the short one.
func expressionCells(e Expression) (licence, note, short string) {
	var notes, shorts []string
	licence = safePath(e.Text)
	if e.Malformed {
		ids := make([]string, 0, len(e.Licenses))
		for _, id := range e.Licenses {
			ids = append(ids, id.ID)
		}
		licence = safePath(strings.Join(ids, ", "))
		notes = append(notes, "malformed")
		shorts = append(shorts, "malformed")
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
		shorts = append(shorts, "unknown")
	}
	return licence, strings.Join(notes, ", "), strings.Join(shorts, ", ")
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
