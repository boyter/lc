// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
)

// summaryFormatter counts the files each licence covers, asked for by
// v1 users. It keeps the format options so the counts line can carry
// the inherited clause when inheritance is shown, the way the tabular
// format does.
type summaryFormatter struct{ options FormatOptions }

func newSummaryFormatter(o FormatOptions) Formatter {
	return &summaryFormatter{options: o}
}

// licenceCount is one row of the summary: a licence and the number of
// files it covers.
type licenceCount struct {
	name  string
	count int
}

// Format writes one aligned row per licence, counting each file once per
// licence, sorted by count descending and then name, then a blank line
// and the same line of counts the tabular format ends with. Known ids
// are counted as they are; every unknown licence id of an SPDX
// expression is counted too, once per file, as "FooBar-9 (unknown)"
// with the id through safePath.
//
// A file whose SPDX expression carries an exception is counted by the
// expression text, so the exception shows: "Apache-2.0 WITH
// LLVM-exception", once per distinct text. The SPDX matches of such a
// file are left out, as they are only the known ids of the same
// expressions; expressions without an exception on the same file, and
// matches made by another method, are counted as usual.
func (f *summaryFormatter) Format(w io.Writer, report Report) error {
	counts := map[string]int{}
	for _, r := range report.Results {
		seen := map[string]bool{}
		count := func(name string) {
			if seen[name] {
				return
			}
			seen[name] = true
			counts[name]++
		}
		if expressionWithException(r) {
			// The exception belongs to the licence row, so the
			// expression is counted as a whole, and the SPDX
			// matches of the file are left out: they are only the
			// known ids of these same expressions.
			for _, e := range r.Expressions {
				if len(e.Exceptions) > 0 {
					count(safePath(e.Text))
				}
			}
			for _, e := range r.Expressions {
				if len(e.Exceptions) > 0 {
					continue
				}
				for _, id := range e.Licenses {
					if id.Known {
						count(id.ID)
					} else {
						count(safePath(id.ID) + " (unknown)")
					}
				}
			}
			for _, m := range r.Matches {
				if m.Method == MatchTypeSpdx {
					continue
				}
				count(matchDisplay(m))
			}
			continue
		}
		for _, m := range r.Matches {
			count(matchDisplay(m))
		}
		for _, e := range r.Expressions {
			for _, id := range e.Licenses {
				if id.Known {
					continue
				}
				count(safePath(id.ID) + " (unknown)")
			}
		}
	}

	rows := make([]licenceCount, 0, len(counts))
	for name, count := range counts {
		rows = append(rows, licenceCount{name: name, count: count})
	}
	slices.SortFunc(rows, func(a, b licenceCount) int {
		if a.count != b.count {
			return b.count - a.count
		}
		return strings.Compare(a.name, b.name)
	})

	return writeAligned(w, func(tw *tabwriter.Writer) {
		_, _ = fmt.Fprint(tw, "Licence\tFiles\n")
		for _, row := range rows {
			_, _ = fmt.Fprintf(tw, "%s\t%d\n", row.name, row.count)
		}
		if len(rows) > 0 {
			_, _ = fmt.Fprint(tw, "\n")
		}
		// The summary format is not a table: the counts line is
		// written whole, not wrapped. It carries the inherited
		// clause when inheritance is shown, the same counts as the
		// tabular table.
		_, _ = fmt.Fprintf(tw, "%s\n", summaryLine(report.Results, f.options.Inherit))
	})
}

// expressionWithException reports whether any SPDX expression of the
// result carries an exception.
func expressionWithException(r FileResult) bool {
	for _, e := range r.Expressions {
		if len(e.Exceptions) > 0 {
			return true
		}
	}
	return false
}
