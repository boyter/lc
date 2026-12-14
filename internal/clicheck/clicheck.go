// SPDX-License-Identifier: AGPL-3.0-only

// Package clicheck holds the invariant checks the lc command line must
// hold over any folder: every table line at the table width, one row
// or more per checked file and nothing else, the counts adding up and
// matching the rows, the inherited licences shown showing what the
// report says it shows, column positions that never move between runs,
// and a clean exit with
// nothing on stderr but the unreadable files. The root cli invariant
// test and scripts/clicheck.sh both run these over a folder.
package clicheck

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/mattn/go-runewidth"
)

// The fixed column widths of the two tables, as the formatter writes
// them: 47 + 2 + 18 + 2 + 10 = 79 narrow, and
// 36 + 1 + 28 + 1 + 32 + 1 + 10 = 109 wide. The checker slices cells
// by these widths, so a layout change that moves a column is a
// violation here rather than a silent drift.
const (
	narrowWidth        = 79
	wideWidth          = 109
	narrowPathWidth    = 47
	narrowLicenceWidth = 18
	confWidth          = 10
	widePathWidth      = 36
	wideLicenceWidth   = 28
)

// Config is one of the six flag combinations the invariants are checked
// over: the default, --wide, --ci, --ci --wide, --no-inherit and
// --wide --no-inherit.
type Config struct {
	// Name labels the combination in a violation message.
	Name string
	// Flags are the command line flags of the run.
	Flags []string
	// Width is the table width invariants 1 and 5 hold: 79 or 109.
	Width int
	// CI says the rules are ASCII "-" rather than the Unicode one.
	CI bool
	// Inherit says inheritance is shown in this combination, which is
	// the case unless --no-inherit was passed, so invariant 4 applies.
	Inherit bool
}

// Configs is the six combinations, in the order they are run.
var Configs = []Config{
	{Name: "default", Inherit: true},
	{Name: "--wide", Flags: []string{"--wide"}, Width: wideWidth, Inherit: true},
	{Name: "--ci", Flags: []string{"--ci"}, CI: true, Inherit: true},
	{Name: "--ci --wide", Flags: []string{"--ci", "--wide"}, Width: wideWidth, CI: true, Inherit: true},
	{Name: "--no-inherit", Flags: []string{"--no-inherit"}},
	{Name: "--wide --no-inherit", Flags: []string{"--wide", "--no-inherit"}, Width: wideWidth},
}

// Violation is one broken invariant on one run: the folder, the flag
// combination, the invariant by number and name, and what was wrong.
type Violation struct {
	Dir, Config, Rule string
	Msg               string
}

// String renders the violation as one line.
func (v Violation) String() string {
	return fmt.Sprintf("%s [%s] %s: %s", v.Dir, v.Config, v.Rule, v.Msg)
}

// widths returns the path and licence column widths of the table of
// this configuration.
func (c Config) widths() (path, licence int) {
	if c.Width == wideWidth {
		return widePathWidth, wideLicenceWidth
	}
	return narrowPathWidth, narrowLicenceWidth
}

// CheckDir runs every Config, and -f csv as the reference of what was
// checked, over dir with the lc binary, and returns every invariant
// violation found. The binary is run with dir as its working directory
// and no arguments, so it scans dir.
func CheckDir(binary, dir string) []Violation {
	var v []Violation

	csvPath, _, _, csvErr := run(binary, dir, []string{"-f", "csv"})
	if csvErr != nil {
		return append(v, Violation{Dir: dir, Config: "csv", Rule: "run", Msg: csvErr.Error()})
	}
	files, parseErr := parseCSV(csvPath)
	if parseErr != nil {
		return append(v, Violation{Dir: dir, Config: "csv", Rule: "run", Msg: parseErr.Error()})
	}

	headers := map[int]string{}
	for _, cfg := range Configs {
		w := narrowWidth
		if cfg.Width == wideWidth {
			w = wideWidth
		}
		c := cfg
		c.Width = w
		v = append(v, checkConfig(binary, dir, c, files)...)

		// Invariant 5 also holds across the runs of one width: the
		// header is the same bytes in every run of the same width,
		// whatever the flags.
		stdout, _, _, err := run(binary, dir, c.Flags)
		if err == nil {
			if t, terr := parseTable(stdout, c); terr == nil && t.header != "" {
				if old, ok := headers[w]; ok && old != t.header {
					v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "5 header offsets",
						Msg: fmt.Sprintf("header differs between runs of width %d: %q vs %q", w, old, t.header)})
				} else {
					headers[w] = t.header
				}
			}
		}
	}
	return v
}

// checkConfig runs one flag combination over dir twice and checks
// invariants 1 to 6 against the -f csv reference.
func checkConfig(binary, dir string, c Config, files []csvFile) []Violation {
	var v []Violation

	stdout, stderr, code, err := run(binary, dir, c.Flags)
	if err != nil {
		return append(v, Violation{Dir: dir, Config: c.Name, Rule: "run", Msg: err.Error()})
	}

	// Invariant 6, first half: the exit code and stderr. The only
	// failures a run may report are the unreadable files, which exit 1
	// for, one stderr line each; anything else must be silent and 0.
	unreadable := unreadableFiles(files)
	wantCode := 0
	if len(unreadable) > 0 {
		wantCode = 1
	}
	if code != wantCode {
		v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "6 exit code",
			Msg: fmt.Sprintf("exit code = %d, want %d (unreadable files: %d)", code, wantCode, len(unreadable))})
	}
	for _, line := range strings.Split(strings.TrimSuffix(stderr, "\n"), "\n") {
		if line == "" {
			continue
		}
		known := false
		for _, p := range unreadable {
			if strings.HasPrefix(line, p+": ") {
				known = true
				break
			}
		}
		if !known {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "6 stderr",
				Msg: fmt.Sprintf("stderr line %q is not about an unreadable file", line)})
		}
	}

	// The table itself.
	t, terr := parseTable(stdout, c)
	if terr != nil {
		return append(v, Violation{Dir: dir, Config: c.Name, Rule: "1 table shape", Msg: terr.Error()})
	}
	v = append(v, checkWidths(dir, c, t)...)

	// Invariant 2: every checked file has one row or more, and every
	// row is a checked file.
	rows := t.rowCells(c)
	byFile := map[string][]tableCell{}
	unmatched := map[int]bool{}
	for _, p := range files {
		if !p.checked() {
			continue
		}
		var mine []tableCell
		for i, r := range rows {
			if pathMatches(r.path, p.path) {
				mine = append(mine, r)
				unmatched[i] = true
			}
		}
		if len(mine) == 0 {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "2 rows per file",
				Msg: fmt.Sprintf("checked file %q has no row", p.path)})
		}
		byFile[p.path] = mine
	}
	for i, r := range rows {
		if !unmatched[i] {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "2 rows per file",
				Msg: fmt.Sprintf("row %q is not a checked file", r.path)})
		}
	}

	// Invariant 3: the counts add up and match the rows.
	summary := t.summaryText()
	counts, serr := parseSummary(summary)
	if serr != nil {
		v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "3 counts", Msg: serr.Error()})
	} else {
		if counts.with+counts.none+counts.notIdentified+counts.inherit != counts.checked {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "3 counts",
				Msg: fmt.Sprintf("%d with + %d none + %d not identified + %d inherit = %d, checked = %d",
					counts.with, counts.none, counts.notIdentified, counts.inherit,
					counts.with+counts.none+counts.notIdentified+counts.inherit, counts.checked)})
		}
		// The counts against the csv reference.
		wantChecked := 0
		for _, p := range files {
			if p.checked() {
				wantChecked++
			}
		}
		if counts.checked != wantChecked {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "3 counts",
				Msg: fmt.Sprintf("counts say %d checked, csv says %d", counts.checked, wantChecked)})
		}
		if counts.binary != len(checkedNot(files, func(p csvFile) bool { return p.binary })) {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "3 counts",
				Msg: fmt.Sprintf("counts say %d binary, csv says %d", counts.binary, len(checkedNot(files, func(p csvFile) bool { return p.binary })))})
		}
		if counts.unreadable != len(unreadable) {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "3 counts",
				Msg: fmt.Sprintf("counts say %d unreadable, csv says %d", counts.unreadable, len(unreadable))})
		}
		if counts.notRegular != len(checkedNot(files, func(p csvFile) bool { return p.notRegular })) {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "3 counts",
				Msg: fmt.Sprintf("counts say %d not regular, csv says %d", counts.notRegular, len(checkedNot(files, func(p csvFile) bool { return p.notRegular })))})
		}
		// The counts against the rows: a file whose rows are all
		// blank is "with none", a file with an "unidentified" row is
		// not identified, and a file with an id row is either "with a
		// licence" or, when inheritance is shown, an inheritor.
		noneRows, idRows, unidentifiedRows := 0, 0, 0
		for _, r := range files {
			if !r.checked() {
				continue
			}
			mine := byFile[r.path]
			if len(mine) == 0 {
				continue
			}
			allBlank, anyID, anyUnidentified := true, false, false
			for _, cell := range mine {
				switch cell.licence {
				case "":
				case "unidentified":
					anyUnidentified = true
					allBlank = false
				default:
					anyID = true
					allBlank = false
				}
			}
			switch {
			case allBlank:
				noneRows++
			case anyUnidentified:
				unidentifiedRows++
			case anyID:
				idRows++
			}
		}
		if counts.none != noneRows {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "3 counts",
				Msg: fmt.Sprintf("counts say %d with none, the table has %d blank-row files", counts.none, noneRows)})
		}
		if counts.notIdentified != unidentifiedRows {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "3 counts",
				Msg: fmt.Sprintf("counts say %d not identified, the table has %d unidentified-row files", counts.notIdentified, unidentifiedRows)})
		}
		wantID := counts.with
		if c.Inherit {
			wantID += counts.inherit
		}
		if idRows != wantID {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "3 counts",
				Msg: fmt.Sprintf("counts say %d with a licence (plus %d inheriting), the table has %d id-row files", counts.with, counts.inherit, idRows)})
		}
	}

	// Invariant 4, when inheritance is shown: a file with no licence
	// of its own shows the licence it inherits, and one that inherits
	// nothing shows none.
	if c.Inherit {
		v = append(v, checkInherit(dir, c.Name, files, byFile)...)
	}

	// Invariant 5, first half: a second run of the same flags gives
	// the same bytes, so the column positions never move.
	stdout2, _, _, err2 := run(binary, dir, c.Flags)
	if err2 == nil && stdout2 != stdout {
		v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "5 header offsets",
			Msg: "a second run of the same flags gives different bytes"})
	}
	return v
}

// checkWidths is invariant 1: every rule, the header and every row is
// exactly the table width in display columns, and the wrapped counts
// lines are at most that.
func checkWidths(dir string, c Config, t *table) []Violation {
	var v []Violation
	check := func(kind string, n int, line string, exact bool) {
		w := displayWidth(line)
		if exact && w != c.Width {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "1 widths",
				Msg: fmt.Sprintf("%s line %d is %d display columns, want %d: %q", kind, n, w, c.Width, line)})
		}
		if !exact && w > c.Width {
			v = append(v, Violation{Dir: dir, Config: c.Name, Rule: "1 widths",
				Msg: fmt.Sprintf("%s line %d is %d display columns, over %d: %q", kind, n, w, c.Width, line)})
		}
	}
	for _, n := range t.ruleLines {
		check("rule", n, t.lines[n], true)
	}
	if t.headerLine >= 0 {
		check("header", t.headerLine, t.lines[t.headerLine], true)
	}
	for _, n := range t.rowLines {
		check("row", n, t.lines[n], true)
	}
	for _, n := range t.summaryLines {
		check("counts", n, t.lines[n], false)
	}
	return v
}

// checkInherit is invariant 4. name labels the flag combination the
// violation was found in.
func checkInherit(dir, name string, files []csvFile, byFile map[string][]tableCell) []Violation {
	var v []Violation
	for _, p := range files {
		if !p.checked() || p.states() || p.licenceFile {
			continue
		}
		mine := byFile[p.path]
		if len(mine) == 0 {
			continue // reported by invariant 2
		}
		if p.inherited == "" {
			for _, r := range mine {
				if r.licence != "" {
					v = append(v, Violation{Dir: dir, Config: name, Rule: "4 inherit",
						Msg: fmt.Sprintf("%s inherits nothing but its row shows %q", p.path, r.licence)})
				}
			}
			continue
		}
		id := firstInheritedID(p.inherited)
		found := false
		for _, r := range mine {
			if r.licence == "" || strings.TrimSpace(r.conf) != "" {
				continue
			}
			if idMatches(r.licence, id) {
				found = true
				break
			}
		}
		if !found {
			v = append(v, Violation{Dir: dir, Config: name, Rule: "4 inherit",
				Msg: fmt.Sprintf("%s inherits %q but no row shows that id with a blank confidence", p.path, p.inherited)})
		}
	}
	return v
}

// firstInheritedID returns the first licence id of the first entry of
// a csv inherited_licenses cell: entries joined with "; ", ids of one
// entry with "|", and " WITH " and the exceptions after them.
func firstInheritedID(cell string) string {
	entry, _, _ := strings.Cut(cell, "; ")
	ids, _, _ := strings.Cut(entry, " WITH ")
	id, _, _ := strings.Cut(ids, "|")
	return id
}

// idMatches reports whether a table licence cell shows the inherited
// id: whole, or cut at the end of its column with "~" as the table
// cuts anything wider than the column.
func idMatches(cell, id string) bool {
	if strings.HasPrefix(cell, id) {
		return true
	}
	if strings.HasSuffix(cell, "~") {
		return strings.HasPrefix(id, strings.TrimSuffix(cell, "~"))
	}
	return false
}

// run runs the binary in dir with the given flags and returns its
// stdout, stderr and exit code.
func run(binary, dir string, flags []string) (string, string, int, error) {
	cmd := exec.Command(binary, flags...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return "", "", 0, err
		}
		code = exitErr.ExitCode()
	}
	return stdout.String(), stderr.String(), code, nil
}

// csvFile is one row of the -f csv output, the fields the checks need.
type csvFile struct {
	path        string
	licenses    string
	expressions string
	licenceFile bool
	binary      bool
	notRegular  bool
	inherited   string
	err         string
}

// checked reports whether the file was examined: readable, regular and
// not skipped as binary, as the formatter counts it.
func (f csvFile) checked() bool {
	return f.err == "" && !f.binary && !f.notRegular
}

// states reports whether the file states a licence of its own: a match
// or an SPDX expression.
func (f csvFile) states() bool {
	return f.licenses != "" || f.expressions != ""
}

// parseCSV reads the -f csv output into the rows the checks use.
func parseCSV(out string) ([]csvFile, error) {
	r := csv.NewReader(strings.NewReader(out))
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("csv header: %w", err)
	}
	index := map[string]int{}
	for i, name := range header {
		index[name] = i
	}
	for _, need := range []string{"path", "licenses", "expressions", "license_file", "binary", "not_regular", "inherited_licenses", "error"} {
		if _, ok := index[need]; !ok {
			return nil, fmt.Errorf("csv header has no %q column", need)
		}
	}
	var files []csvFile
	for {
		record, err := r.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return files, nil
			}
			return nil, err
		}
		get := func(name string) string { return record[index[name]] }
		files = append(files, csvFile{
			path:        get("path"),
			licenses:    get("licenses"),
			expressions: get("expressions"),
			licenceFile: get("license_file") == "true",
			binary:      get("binary") == "true",
			notRegular:  get("not_regular") == "true",
			inherited:   get("inherited_licenses"),
			err:         get("error"),
		})
	}
}

// table is the parsed shape of one run's stdout: the lines by kind and
// their positions, for the width and row checks.
type table struct {
	lines        []string
	ruleLines    []int
	headerLine   int
	header       string
	rowLines     []int
	summaryLines []int
}

// rowCells slices the cells of every row: the path, the licence and
// the confidence cells at the fixed column widths of the table.
func (t *table) rowCells(c Config) []tableCell {
	pathW, licenceW := c.widths()
	// The gap after the path cell, and after the licence and note
	// cells: two columns in the narrow table, one in the wide one.
	gap := "  "
	if c.Width == wideWidth {
		gap = " "
	}
	var cells []tableCell
	for _, n := range t.rowLines {
		line := t.lines[n]
		path, rest := takeClusters(line, pathW)
		rest = strings.TrimPrefix(rest, gap)
		licence, rest := takeClusters(rest, licenceW)
		rest = strings.TrimPrefix(rest, gap)
		if c.Width == wideWidth {
			_, rest = takeClusters(rest, wideNoteWidth)
			rest = strings.TrimPrefix(rest, gap)
		}
		cells = append(cells, tableCell{path: strings.TrimRight(path, " "), licence: strings.TrimSpace(licence), conf: rest})
	}
	return cells
}

// wideNoteWidth is the Note column of the wide table.
const wideNoteWidth = 32

// tableCell is one row sliced into its cells.
type tableCell struct {
	path, licence, conf string
}

// parseTable splits one run's stdout into its lines by kind: the rules,
// the header, the rows and the wrapped counts lines, in the shape
// writeFramed and writeEmpty write.
func parseTable(stdout string, c Config) (*table, error) {
	out := strings.TrimSuffix(stdout, "\n")
	if out == "" {
		return nil, fmt.Errorf("stdout is empty")
	}
	t := &table{lines: strings.Split(out, "\n"), headerLine: -1}
	isRule := func(s string) bool {
		ruleChar := "─"
		if c.CI {
			ruleChar = "-"
		}
		if displayWidth(s) != c.Width {
			return false
		}
		for _, r := range s {
			if string(r) != ruleChar {
				return false
			}
		}
		return true
	}
	n := len(t.lines)
	if n < 3 {
		return nil, fmt.Errorf("table has %d lines, want at least 3", n)
	}
	if !isRule(t.lines[0]) {
		return nil, fmt.Errorf("line 1 is not the %d-column rule: %q", c.Width, t.lines[0])
	}
	t.ruleLines = append(t.ruleLines, 0)
	if !strings.HasPrefix(t.lines[1], "Path") {
		// The empty table, writeEmpty: the rule, the counts lines
		// and the final rule, with no header and no rows.
		if n < 3 {
			return nil, fmt.Errorf("table has %d lines, want at least 3", n)
		}
		if !isRule(t.lines[n-1]) {
			return nil, fmt.Errorf("table does not end with the final rule")
		}
		t.ruleLines = append(t.ruleLines, n-1)
		for j := 1; j < n-1; j++ {
			t.summaryLines = append(t.summaryLines, j)
		}
		return t, nil
	}
	t.headerLine = 1
	t.header = t.lines[1]
	if !isRule(t.lines[2]) {
		return nil, fmt.Errorf("line 3 is not the rule under the header: %q", t.lines[2])
	}
	t.ruleLines = append(t.ruleLines, 2)
	i := 3
	for i < n && !isRule(t.lines[i]) {
		t.rowLines = append(t.rowLines, i)
		i++
	}
	if i >= n {
		return nil, fmt.Errorf("table has no closing rule")
	}
	t.ruleLines = append(t.ruleLines, i)
	i++
	for ; i < n-1; i++ {
		t.summaryLines = append(t.summaryLines, i)
	}
	if !isRule(t.lines[n-1]) {
		return nil, fmt.Errorf("table does not end with the final rule")
	}
	t.ruleLines = append(t.ruleLines, n-1)
	return t, nil
}

// summaryText joins the wrapped counts lines back into one text, for
// the count parsing.
func (t *table) summaryText() string {
	parts := make([]string, 0, len(t.summaryLines))
	for _, n := range t.summaryLines {
		parts = append(parts, t.lines[n])
	}
	return strings.Join(parts, " ")
}

// summaryCounts holds the numbers of the counts line.
type summaryCounts struct {
	checked, with, none, notIdentified, inherit int
	cutShort, binary, unreadable, notRegular    int
}

var (
	reChecked       = regexp.MustCompile(`(\d+) files? checked`)
	reWith          = regexp.MustCompile(`(\d+) with a licence`)
	reNone          = regexp.MustCompile(`(\d+) with none`)
	reNotIdentified = regexp.MustCompile(`(\d+) licence files? not identified`)
	reInherit       = regexp.MustCompile(`(\d+) inherited`)
	reCutShort      = regexp.MustCompile(`(\d+) cut short`)
	reBinary        = regexp.MustCompile(`(\d+) skipped \(binary\)`)
	reUnreadable    = regexp.MustCompile(`(\d+) unreadable`)
	reNotRegular    = regexp.MustCompile(`(\d+) not regular files?`)
)

// parseSummary reads the numbers out of the counts line.
func parseSummary(text string) (summaryCounts, error) {
	get := func(re *regexp.Regexp) int {
		m := re.FindStringSubmatch(text)
		if m == nil {
			return 0
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return 0
		}
		return n
	}
	var c summaryCounts
	for _, m := range []struct {
		re   *regexp.Regexp
		dest *int
	}{
		{reChecked, &c.checked}, {reWith, &c.with}, {reNone, &c.none},
		{reNotIdentified, &c.notIdentified}, {reInherit, &c.inherit},
		{reCutShort, &c.cutShort}, {reBinary, &c.binary},
		{reUnreadable, &c.unreadable}, {reNotRegular, &c.notRegular},
	} {
		*m.dest = get(m.re)
	}
	if !reChecked.MatchString(text) {
		return c, fmt.Errorf("counts line %q has no checked count", text)
	}
	return c, nil
}

// unreadableFiles returns the paths of the csv rows with an error.
func unreadableFiles(files []csvFile) []string {
	var out []string
	for _, f := range files {
		if f.err != "" {
			out = append(out, f.path)
		}
	}
	return out
}

// checkedNot returns the csv rows keep says are of the kind being
// counted.
func checkedNot(files []csvFile, keep func(csvFile) bool) []csvFile {
	var out []csvFile
	for _, f := range files {
		if keep(f) {
			out = append(out, f)
		}
	}
	return out
}

// pathMatches reports whether a table path cell shows the csv path p:
// whole, or shortened from the front with "~" as the table shortens a
// path too wide for its column. A name holding anything a terminal
// could act on is quoted by the table first, so the match is against
// the quoted form as well.
func pathMatches(cell, p string) bool {
	if cell == p {
		return true
	}
	q := safePathLike(p)
	if cell == q {
		return true
	}
	if strings.HasPrefix(cell, "~") && len(cell) > 1 {
		return strings.HasSuffix(q, cell[1:])
	}
	return false
}

// safePathLike is the quoting the table puts on a path before printing
// it, as detect.safePath does: strconv.Quote when the name is not valid
// UTF-8, holds a rune that fails strconv.IsPrint and is not an allowed
// format character (any rune in unicode.Cf that is not in
// unicode.Bidi_Control), or would join the cell before it (its first
// grapheme cluster attaches to what precedes it, so it is quoted and
// the opening quote carries it), and the name itself otherwise.
func safePathLike(p string) string {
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

// joinsPrevious is the local copy of detect.joinsPrevious: true when s
// is not empty and the first grapheme cluster of "a"+s is longer than
// "a", so the text of s would join the cell before it.
func joinsPrevious(s string) bool {
	g := graphemes.FromString("a" + s)
	return g.Next() && len(g.Value()) > 1
}

// allowedFormatRune reports whether r is a format character that is
// safe to print: one in unicode.Cf that is not a bidi control.
func allowedFormatRune(r rune) bool {
	return unicode.In(r, unicode.Cf) && !unicode.In(r, unicode.Bidi_Control)
}

// clusterWidth is the width of one grapheme cluster in terminal
// columns, the rule the table measures by: a cluster holding a regional
// indicator (U+1F1E6..U+1F1FF) is a flag and is two columns wide,
// however runewidth sees the rune, and any other cluster is the width
// runewidth gives the first rune in it that has one.
func clusterWidth(cluster string) int {
	for _, r := range cluster {
		if r >= 0x1F1E6 && r <= 0x1F1FF {
			return 2
		}
		if w := runewidth.RuneWidth(r); w > 0 {
			return w
		}
	}
	return 0
}

// displayWidth returns s in terminal display columns, the width of
// each grapheme cluster being what clusterWidth gives it, as the table
// measures.
func displayWidth(s string) int {
	width := 0
	for g := graphemes.FromString(s); g.Next(); {
		width += clusterWidth(g.Value())
	}
	return width
}

// takeClusters returns the first n display columns of s and what is
// left of it, cut at a grapheme cluster boundary.
func takeClusters(s string, n int) (string, string) {
	used, offset := 0, 0
	for g := graphemes.FromString(s); g.Next(); {
		cluster := g.Value()
		cw := clusterWidth(cluster)
		if used+cw > n {
			break
		}
		used += cw
		offset += len(cluster)
	}
	return s[:offset], s[offset:]
}
