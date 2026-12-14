// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"strings"
)

// fileLicenceIdentifier is the marker lc looks for.
var fileLicenceIdentifier = "SPDX-License-Identifier:"

// spdxProseMaxWords is the most words a marker line may hold before it
// counts as prose: a line with no known licence id and more words than
// this is text that mentions the marker, not one carrying an expression.
const spdxProseMaxWords = 6

type SpdxDetector struct{}

// SpdxDetect returns one Expression for every SPDX-License-Identifier
// line in content, in order. Lines that hold nothing readable (an empty
// marker, source code, prose) give no expression. The expression on a
// marker's line ends at that line: \n, \r\n and \r all end it, so does
// the next marker on the same line, and an empty marker never takes its
// id from a later line.
//
// A marker mentioned rather than stated is ignored: when the part of the
// line before it holds an odd number of double quotes, an odd number of
// single quotes or an odd number of backticks, the marker sits inside a
// string or a span of code and says what the marker looks like, not what
// a file is licensed under. Single quotes count like the others: the
// suffix strip removes them, so without the count a single-quoted string
// declared a licence (Codex review finding 3). A missed licence beats a
// wrong one.
//
// Each marker's line and each marker's prefix are found in one pass over
// content, so a long line holding many markers costs no more than a
// short one.
func (l *SpdxDetector) SpdxDetect(content string) []Expression {
	expressions, _ := l.spdxDetectWithLines(content, false)
	return expressions
}

// spdxDetectWithLines is SpdxDetect with one more result: per
// expression, the 1-based line of content its marker sits on, counted
// by \n. A file with \r line endings alone is one line, as the
// expressions of it end at the \r.
//
// cutLastLine says the content ends mid-line: the caller cut the file
// short (--max-size) and no line ending follows the last byte. A marker
// on that final, incomplete line is a fragment of a longer line, so its
// expression is not reported at all (Codex review finding 2).
func (l *SpdxDetector) spdxDetectWithLines(content string, cutLastLine bool) ([]Expression, []int) {
	// cheap check to see if there might be one in the source code
	if !strings.Contains(content, fileLicenceIdentifier) {
		return nil, nil
	}

	var expressions []Expression
	var lines []int

	// scanned is how far the quote and backtick counting has reached;
	// quotes and ticks are the counts for the part of the current line
	// before it. Both only ever move forward, so one long line holding
	// many markers costs no more than the same bytes in short lines.
	scanned, quotes, ticks, singles := 0, 0, 0, 0
	// lineEnd is the offset just past the end of the line the last
	// marker sat on. A marker on the same line reuses it instead of
	// scanning to the end of the line again, so a long line of markers
	// costs each byte once. It only holds while a marker sits before
	// it: lineEnd is -1 until the first marker, and a marker at or
	// after it starts a new line.
	lineEnd := -1
	// lineNo is the 1-based line of the marker the counting is on: the
	// scan below passes every byte of content up to each marker exactly
	// once, so counting the \n on the way counts the lines.
	lineNo := 1
	next := 0
	for next < len(content) {
		idx := strings.Index(content[next:], fileLicenceIdentifier)
		if idx < 0 {
			break
		}
		marker := next + idx

		// Count the double quotes, single quotes and backticks of the
		// line before this marker, from the start of the line to the
		// start of the marker.
		for j := scanned; j < marker; j++ {
			switch content[j] {
			case '"':
				quotes++
			case '\'':
				singles++
			case '`':
				ticks++
			case '\n':
				quotes, ticks, singles = 0, 0, 0
				lineNo++
			case '\r':
				quotes, ticks, singles = 0, 0, 0
			}
		}
		mentioned := quotes%2 == 1 || singles%2 == 1 || ticks%2 == 1
		scanned = marker

		// The expression ends at the end of the line or at the next
		// marker on the line, whichever comes first, and the search
		// resumes there. The end of the line is found once per line.
		if marker >= lineEnd {
			if cut := strings.IndexAny(content[marker:], "\n\r"); cut >= 0 {
				lineEnd = marker + cut
			} else {
				lineEnd = len(content)
			}
		}
		start := marker + len(fileLicenceIdentifier)
		rest := content[start:]
		end := lineEnd - start
		if end < 0 {
			end = 0
		}
		if cut := strings.Index(rest, fileLicenceIdentifier); cut >= 0 && start+cut < lineEnd {
			end = cut
		}
		// The marker's line reaches the end of the content with no
		// line ending after it and the caller cut the file there: the
		// line is a fragment, and a fragment states nothing.
		cut := cutLastLine && lineEnd == len(content) &&
			!strings.ContainsAny(content[marker:], "\n\r")
		if !mentioned && !cut {
			if expr, ok := parseSpdxMarkerLine(rest[:end]); ok {
				expressions = append(expressions, expr)
				lines = append(lines, lineNo)
			}
		}
		next = start + end
	}
	return expressions, lines
}

// parseSpdxMarkerLine reads the part of one line that follows the
// marker. It reports false when the line holds no expression: nothing
// left after the comment endings are stripped, prose, or source code,
// which leaves a malformed expression with no ids to read at all.
func parseSpdxMarkerLine(line string) (Expression, bool) {
	text := strings.TrimSpace(stripSpdxCommentEndings(line))
	if text == "" {
		return Expression{}, false
	}

	// A line with no known id and lots of words mentions the marker in
	// prose rather than carrying an expression.
	if len(strings.Fields(text)) > spdxProseMaxWords && !spdxLineHasKnownLicense(text) {
		return Expression{}, false
	}

	expr := parseSpdxExpression(text)
	if expr.Text == "" {
		return Expression{}, false
	}
	// Only tokens made of letters, digits, "-", ".", "+", ":" and
	// brackets are read at all, and a broken expression holding none of
	// them is source code or prose: give no expression rather than junk.
	if expr.Malformed && len(expr.Licenses) == 0 && len(expr.Exceptions) == 0 {
		return Expression{}, false
	}
	return expr, true
}

// stripSpdxCommentEndings removes comment and string endings from the
// end of a line, over and over: "*/", "-->", "#}", "*)", quotes,
// backticks and trailing commas and semicolons.
func stripSpdxCommentEndings(s string) string {
	for {
		s = strings.TrimRight(s, " \t")
		trimmed := false
		for _, end := range []string{"-->", "*/", "#}", "*)"} {
			if strings.HasSuffix(s, end) {
				s = s[:len(s)-len(end)]
				trimmed = true
				break
			}
		}
		if !trimmed && len(s) > 0 {
			switch s[len(s)-1] {
			case '"', '\'', '`', ',', ';':
				s = s[:len(s)-1]
				trimmed = true
			}
		}
		if !trimmed {
			return s
		}
	}
}

// spdxLineHasKnownLicense reports whether any word of the line is a
// known licence id, in any case.
func spdxLineHasKnownLicense(text string) bool {
	m := spdxLicenseIdMap()
	for _, word := range strings.Fields(text) {
		if _, ok := m[strings.ToLower(word)]; ok {
			return true
		}
	}
	return false
}
