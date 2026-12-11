// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
)

// summaryFormatter counts the files each licence covers, asked for by
// v1 users.
type summaryFormatter struct{}

func newSummaryFormatter(_ FormatOptions) Formatter {
	return &summaryFormatter{}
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
func (f *summaryFormatter) Format(w io.Writer, report Report) error {
	counts := map[string]int{}
	for _, r := range report.Results {
		seen := map[string]bool{}
		for _, m := range r.Matches {
			name := firstLicenseID(m)
			if seen[name] {
				continue
			}
			seen[name] = true
			counts[name]++
		}
		for _, e := range r.Expressions {
			for _, id := range e.Licenses {
				if id.Known {
					continue
				}
				name := safePath(id.ID) + " (unknown)"
				if seen[name] {
					continue
				}
				seen[name] = true
				counts[name]++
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
		_, _ = fmt.Fprintf(tw, "%s\n", summaryLine(report.Results))
	})
}
