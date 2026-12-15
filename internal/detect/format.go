// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Formatter writes a Report to an io.Writer in one output format.
// Implementations must return every write error they see, including
// errors a buffered writer only reports on flush.
type Formatter interface {
	// Format writes the whole report to w.
	Format(w io.Writer, report Report) error
}

// Report is the set of results of one run, which a Formatter writes.
type Report struct {
	// Results holds one entry per file scanned, sorted by Path in plain
	// byte order so two runs can be compared byte for byte.
	Results []FileResult
}

// NewReport returns a Report over results, copying the slice, sorting it
// by Path and working out, on the copy, which licences each file
// inherits from the licence files around it. The caller's slice is left
// untouched.
func NewReport(results []FileResult) Report {
	copied := slices.Clone(results)
	slices.SortFunc(copied, func(a, b FileResult) int {
		return strings.Compare(a.Path, b.Path)
	})
	computeInherited(copied)
	return Report{Results: copied}
}

// FormatOptions holds the options a Formatter is built with. The JSON
// and CSV formats always carry the inherited licences; only the tabular
// format changes.
type FormatOptions struct {
	// Inherit shows the licence each file inherits from its folder as
	// rows of its own in the table: the id in the Licence column, the
	// path of the licence file in the Note column of --wide.
	Inherit bool

	// Wide prints the fixed 109-column table, like scc's wide table:
	// the notes whole and a path shortened only if it is still too
	// long for its column, instead of the default table fitted to 79
	// columns.
	Wide bool

	// CI writes the table rules with ASCII "-" instead of the Unicode
	// box drawing character, both widths, for logs that are not UTF-8.
	CI bool

	// The next five options are used by the SPDX formats only.
	//
	// DocumentName is the name of the SPDX document; empty uses the
	// package name, and "lc" when that is empty too.
	DocumentName string
	// PackageName is the name of the SPDX package holding every scanned
	// file.
	PackageName string
	// PackageRoot is the directory the SPDX file names are relative to.
	// Empty means the working directory. The SPDX specification wants
	// every file name relative to the package root.
	PackageRoot string
	// DocumentNamespace is the namespace of the SPDX document; empty
	// builds a random one from the package name.
	DocumentNamespace string
	// Created is the creation time of the SPDX document, in UTC to the
	// second; the zero time means now.
	Created time.Time
}

// formatList is the one place that lists the output formats, in the order
// they are offered. Adding a format means a new file and one line here.
var formatList = []struct {
	name string
	open func(FormatOptions) Formatter
}{
	{"tabular", newTabularFormatter},
	{"json", newJSONFormatter},
	{"csv", newCSVFormatter},
	{"summary", newSummaryFormatter},
	{"spdx", newSPDXFormatter},
	{"spdx-json", newSPDXJSONFormatter},
}

// FormatNames returns the names of the known output formats, in the order
// they are offered on the command line. The result is a copy.
func FormatNames() []string {
	names := make([]string, 0, len(formatList))
	for _, f := range formatList {
		names = append(names, f.name)
	}
	return names
}

// NewFormatter returns a Formatter for the named format with the given
// options, ignoring letter case. It returns an error naming the valid
// formats when name is unknown.
func NewFormatter(name string, options FormatOptions) (Formatter, error) {
	for _, f := range formatList {
		if strings.EqualFold(f.name, name) {
			return f.open(options), nil
		}
	}
	return nil, fmt.Errorf("unknown format %q, valid formats: %s", name, strings.Join(FormatNames(), ", "))
}

// writeAligned writes an aligned table to w. build writes tab-separated
// cells to the tabwriter it is given; the tabwriter may write out before
// Flush as soon as a line ends a column, so the output is collected in a
// buffer and written to w in one Write whose error is returned. The
// trailing padding spaces the tabwriter adds to the last cell of a line
// are stripped, so a line is only as long as its content.
func writeAligned(w io.Writer, build func(tw *tabwriter.Writer)) error {
	var buf bytes.Buffer
	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	build(tw)
	// The tabwriter writes into a bytes.Buffer, which cannot fail, so
	// this Flush only completes the aligned text in buf.
	_ = tw.Flush()
	var out strings.Builder
	lines := strings.Split(buf.String(), "\n")
	for i, line := range lines {
		if i > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(strings.TrimRight(line, " "))
	}
	_, err := w.Write([]byte(out.String()))
	return err
}

// checked reports whether a file could be examined: it was readable, it is
// a regular file and it was not skipped as binary.
func checked(r FileResult) bool {
	return r.Err == nil && !r.Binary && !r.NotRegular
}

// states reports whether a file states a licence: it has a match from
// any method, or any SPDX expression holding a licence id, known or
// not. A file stating only an unknown id states something: the id is
// the file's own answer, even when lc cannot name the licence.
func states(r FileResult) bool {
	return States(r.Detection)
}

// firstLicenseID returns the first id of a match, "Unknown" when there is
// none, matching what has always been printed.
func firstLicenseID(x Match) string {
	if len(x.LicenseIDs) > 0 {
		return x.LicenseIDs[0]
	}
	return "Unknown"
}

// onlyOrLaterPair returns the -only and the -or-later id of a match whose
// ids are exactly that pair of one licence, -only first, and false for
// any other set of ids. Such a match is a licence text that says neither
// (plan 5.2 item 1): the table shows the base, "GPL-2.0", the Note column
// says the choice is not stated, and the SPDX writers carry both ids and
// say so in their comment. A match of one id, or of a pair with anything
// else beside it, is not one.
func onlyOrLaterPair(x Match) (only, later string, ok bool) {
	if len(x.LicenseIDs) != 2 {
		return "", "", false
	}
	v := variantOf(x.LicenseIDs)
	if !v.onlySet() {
		return "", "", false
	}
	if !slices.Contains(x.LicenseIDs, v.only) || !slices.Contains(x.LicenseIDs, v.later) {
		return "", "", false
	}
	return v.only, v.later, true
}

// onlyOrLaterBase returns the id with the suffix off when a match's ids
// are exactly the -only and -or-later pair of one licence, and "" for
// any other set of ids. The table shows the base, "GPL-2.0", of such a
// match; a match of one id, or of a pair with anything else beside it,
// shows its ids as they are.
func onlyOrLaterBase(x Match) string {
	only, _, ok := onlyOrLaterPair(x)
	if !ok {
		return ""
	}
	return strings.TrimSuffix(only, onlyIDSuffix)
}

// scancodeLicenseRefPrefix marks the ids lc takes from ScanCode's
// licence list: lc carries no text of its own for them and their full id
// names a service, not a licence, so the tables show ScanCode's short
// key for them ("amazon-sl") and the wide Note column gives the whole id
// (plan 5.2, "Display of LicenseRef ids"). JSON, CSV, SPDX and the
// library keep the full id.
const scancodeLicenseRefPrefix = "LicenseRef-scancode-"

// scancodeKey returns ScanCode's short key of an id lc took from its
// list — "amazon-sl" for "LicenseRef-scancode-amazon-sl" — and false for
// any other id, which is shown as it is.
func scancodeKey(id string) (string, bool) {
	if !strings.HasPrefix(id, scancodeLicenseRefPrefix) {
		return "", false
	}
	key := strings.TrimPrefix(id, scancodeLicenseRefPrefix)
	if key == "" {
		return "", false
	}
	return key, true
}

// onlyOrLaterNote is the note a match carrying both ids of a pair earns
// in the Note column of the wide table.
const onlyOrLaterNote = "only or later not stated"

// matchDisplay returns a match as it is shown: the licence id, the base
// of an only/or-later pair, ScanCode's short key of a
// "LicenseRef-scancode-" id and nothing else, and after it, for a match
// carrying exceptions, " WITH " and each exception in turn — the shape
// the SPDX-line path gives its WITH expressions. A match with no
// exceptions and none of those shows exactly what it always showed. The
// result is quoted as safePath quotes a path, so a hostile licence id
// cannot send control characters to the screen.
func matchDisplay(x Match) string {
	id := firstLicenseID(x)
	if base := onlyOrLaterBase(x); base != "" {
		id = base
	} else if key, ok := scancodeKey(id); ok {
		id = key
	}
	if len(x.Exceptions) == 0 {
		return safePath(id)
	}
	var b strings.Builder
	b.WriteString(id)
	for _, e := range x.Exceptions {
		b.WriteString(" WITH ")
		b.WriteString(e)
	}
	return safePath(b.String())
}

// matchCell returns how a match goes into the CSV licenses column: the
// ids of the match joined with "|", and after them " WITH " and each
// exception in turn — the same shape stated and inherited matches share,
// so an inherited match never drops the exception its licence file was
// found with.
func matchCell(m Match) string {
	if len(m.LicenseIDs) == 0 {
		return firstLicenseID(m)
	}
	var b strings.Builder
	b.WriteString(strings.Join(m.LicenseIDs, "|"))
	for _, e := range m.Exceptions {
		b.WriteString(" WITH ")
		b.WriteString(e)
	}
	return b.String()
}

// matchNote is the Note cell a match method earns on its own: the short
// notices of plan 2.6 say how the licence was found, and the table
// prints them in words. A match carrying both ids of an only/or-later
// pair says so, a match whose id lc took from ScanCode's list gives that
// whole id — the Licence column shows only its short key — and joinUnique
// drops a repeat when the row earns two of them.
func matchNote(m Match) string {
	var notes []string
	switch m.Method {
	case MatchTypeNotice:
		notes = append(notes, "notice")
	case MatchTypeReadmeNotice:
		notes = append(notes, "notice in README")
	case MatchTypeReadmeName:
		notes = append(notes, "named in README")
	case MatchTypeNamed:
		notes = append(notes, "named")
	case MatchTypeProprietary:
		notes = append(notes, "proprietary")
	}
	if onlyOrLaterBase(m) != "" {
		notes = append(notes, onlyOrLaterNote)
	}
	// The whole id, which the Licence column shows by its short key.
	if id := firstLicenseID(m); strings.HasPrefix(id, scancodeLicenseRefPrefix) {
		notes = append(notes, id)
	}
	return joinUnique(notes)
}

// confidence formats the score of a match for the screen: one decimal
// place, in every table, so SPDX matches print "100.0%" like every
// other score.
func confidence(m Match) string {
	return fmt.Sprintf("%.1f%%", m.Score)
}

// safePath returns p for printing, quoted with strconv.Quote when it
// holds a rune that fails strconv.IsPrint and is not an allowed format
// character, is not valid UTF-8, or would join the cell before it, so
// a hostile file name cannot send escape codes to the screen or run
// its text into the padding of the previous cell. Allowed format
// characters are any rune in unicode.Cf that is not in
// unicode.Bidi_Control, so ZWJ, ZWNJ, U+FEFF and emoji tag characters
// leave the name alone while bidi overrides still force quoting.
func safePath(p string) string {
	if !utf8.ValidString(p) {
		return strconv.Quote(p)
	}
	for _, r := range p {
		if !strconv.IsPrint(r) && !allowedFormatRune(r) {
			return strconv.Quote(p)
		}
	}
	if joinsPrevious(p) {
		return strconv.Quote(p)
	}
	return p
}

// joinsPrevious reports whether the text of s would join the cell
// before it: true when s is not empty and the first grapheme cluster
// of "a"+s is longer than "a", as it is for a leading combining mark,
// joiner, emoji modifier or tag character. Such text would join the
// cell before it and leave the row a column short, so it is quoted and
// the opening quote carries it.
func joinsPrevious(s string) bool {
	g := graphemes.FromString("a" + s)
	return g.Next() && len(g.Value()) > 1
}

// allowedFormatRune reports whether r is a format character that is
// safe to print: one in unicode.Cf that is not a bidi control.
func allowedFormatRune(r rune) bool {
	return unicode.In(r, unicode.Cf) && !unicode.In(r, unicode.Bidi_Control)
}

// summaryCounts counts one scan\'s results for the counts line of the
// tabular and summary formats. The checked files add up: a file with
// a licence, one with none, an unidentified licence file and one that
// only inherits are counted once each, so withLicence + withNone +
// unidentified + inherited is checked. The last three counts are the
// files left out of "checked": unreadable, skipped as binary and not
// regular.
type summaryCounts struct {
	checked, withLicence, withNone     int
	unidentified, inherited, truncated int
	binary, unreadable, notRegular     int
}

// countSummary counts results for the counts line. inherit says
// whether inheritance is shown (--no-inherit off): only then are
// files with no licence of their own that inherited one counted as
// instead of with none. A file with a match by any method, or stating
// an SPDX expression with a licence id, known or not, has a licence;
// a malformed line with no licence id does not.
func countSummary(results []FileResult, inherit bool) summaryCounts {
	var c summaryCounts
	for _, r := range results {
		switch {
		case r.Err != nil:
			c.unreadable++
		case r.NotRegular:
			c.notRegular++
		case r.Binary:
			c.binary++
		default:
			c.checked++
			switch {
			case states(r):
				c.withLicence++
			case r.LicenceFile:
				c.unidentified++
			case inherit && !r.LicenceFile && len(r.Inherited) > 0:
				c.inherited++
			default:
				c.withNone++
			}
			if r.Truncated {
				c.truncated++
			}
		}
	}
	return c
}

// summaryLine returns the counts line of the tabular and summary
// formats: "N files checked: A with a licence, B with none", then one
// clause per count that is not zero, in this order: the licence files
// nothing was identified in, the files that inherited one (only
// when inheritance is shown, --no-inherit not given), the files cut
// short, the binary files
// skipped, the unreadable files and the not regular files. The
// clauses are the counts taken out of "with none", so A + B + C + D
// is N.
func summaryLine(results []FileResult, inherit bool) string {
	c := countSummary(results, inherit)
	line := fmt.Sprintf("%s checked: %d with a licence, %d with none",
		plural(c.checked, "file", "files"), c.withLicence, c.withNone)
	if c.unidentified > 0 {
		line += fmt.Sprintf(", %s not identified", plural(c.unidentified, "licence file", "licence files"))
	}
	if c.inherited > 0 {
		line += fmt.Sprintf(", %d inherited", c.inherited)
	}
	if c.truncated > 0 {
		line += fmt.Sprintf(", %d cut short", c.truncated)
	}
	if c.binary > 0 {
		line += fmt.Sprintf(", %d skipped (binary)", c.binary)
	}
	if c.unreadable > 0 {
		line += fmt.Sprintf(", %d unreadable", c.unreadable)
	}
	if c.notRegular > 0 {
		if c.notRegular == 1 {
			line += ", 1 not regular file"
		} else {
			line += fmt.Sprintf(", %d not regular files", c.notRegular)
		}
	}
	return line
}

// wrapSummary splits a counts line at ", " boundaries into lines of at
// most width display columns, for a table narrower than the line: the
// closing rule, the wrapped lines and the final rule hold every line
// inside the table width. The measure is display width, not runes, so
// a line holding wide characters still ends inside the table, as the
// rows do. A clause longer than a whole line of its own, which a count
// that fits an int cannot make, falls back to spaces.
func wrapSummary(line string, width int) []string {
	var lines []string
	cur := ""
	flush := func() {
		if cur != "" {
			lines = append(lines, cur)
			cur = ""
		}
	}
	for _, seg := range strings.Split(line, ", ") {
		if displayWidth(seg) > width {
			flush()
			lines = append(lines, strings.Fields(seg)...)
			continue
		}
		if cur == "" {
			cur = seg
			continue
		}
		if displayWidth(cur)+2+displayWidth(seg) <= width {
			cur += ", " + seg
			continue
		}
		flush()
		cur = seg
	}
	flush()
	return lines
}

// plural returns "one" or "many" of a noun: plural(1, "file", "files") is
// "1 file", plural(2, "file", "files") is "2 files".
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
