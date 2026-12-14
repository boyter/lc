// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Counts is the outcome tally for one set or sub-count.
type Counts struct {
	Cases  int `json:"cases"`
	Right  int `json:"right"`
	Extra  int `json:"extra"`
	Wrong  int `json:"wrong"`
	Missed int `json:"missed"`
	Top    int `json:"top"`
}

// record adds one outcome to the tally.
func (c *Counts) record(o Outcome, top bool) {
	c.Cases++
	switch o {
	case OutcomeRight:
		c.Right++
	case OutcomeExtra:
		c.Extra++
	case OutcomeWrong:
		c.Wrong++
	case OutcomeMissed:
		c.Missed++
	}
	if top {
		c.Top++
	}
}

// SetResult is the tally of one set, plus any sub-counts it has.
type SetResult struct {
	Counts Counts `json:"counts"`
	// Subs holds sub-counts, the change name to its tally for the
	// "changed" set. Empty for the other sets.
	Subs map[string]Counts `json:"subs,omitempty"`
}

// Report is everything measured on a run. Timing is deliberately not part
// of it, so the same run always writes the same JSON.
type Report struct {
	Sets map[string]SetResult `json:"sets"`
}

// sortedSets returns the set names in a fixed order.
func (r *Report) sortedSets() []string {
	names := make([]string, 0, len(r.Sets))
	for name := range r.Sets {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// save writes the report as indented JSON.
func (r *Report) save(path string) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// loadReport reads a report saved by save.
func loadReport(path string) (*Report, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r Report
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	if r.Sets == nil {
		r.Sets = map[string]SetResult{}
	}
	return &r, nil
}

// compare compares the current report with a saved baseline and returns a
// line for every number that got worse or moved. A number got worse when
// right or top fell, extra or wrong rose, or the number of cases changed.
// A report is comparable with the baseline only when it holds the same
// sets and sub-counts.
func compare(base, cur *Report) []string {
	var problems []string
	check := func(what string, b, c Counts) {
		switch {
		case c.Cases != b.Cases:
			problems = append(problems, fmt.Sprintf("%s: cases changed from %d to %d", what, b.Cases, c.Cases))
		}
		checkNum := func(name string, b, c int, worse func(int, int) bool) {
			if worse(c, b) {
				problems = append(problems, fmt.Sprintf("%s: %s changed from %d to %d", what, name, b, c))
			}
		}
		checkNum("right", b.Right, c.Right, func(c, b int) bool { return c < b })
		checkNum("top", b.Top, c.Top, func(c, b int) bool { return c < b })
		checkNum("extra", b.Extra, c.Extra, func(c, b int) bool { return c > b })
		checkNum("wrong", b.Wrong, c.Wrong, func(c, b int) bool { return c > b })
	}
	for _, name := range base.sortedSets() {
		bs := base.Sets[name]
		cs, ok := cur.Sets[name]
		if !ok {
			problems = append(problems, fmt.Sprintf("set %q is missing from the current run", name))
			continue
		}
		check(fmt.Sprintf("set %q", name), bs.Counts, cs.Counts)
		for group, bc := range bs.Subs {
			cc, ok := cs.Subs[group]
			if !ok {
				problems = append(problems, fmt.Sprintf("set %q sub-count %q is missing from the current run", name, group))
				continue
			}
			check(fmt.Sprintf("set %q sub-count %q", name, group), bc, cc)
		}
	}
	return problems
}

// better reports whether any number improved, so the caller can suggest
// updating the baseline.
func better(base, cur *Report) bool {
	for _, name := range base.sortedSets() {
		bs := base.Sets[name]
		cs, ok := cur.Sets[name]
		if !ok {
			continue
		}
		if improved(bs.Counts, cs.Counts) {
			return true
		}
		for group, bc := range bs.Subs {
			if cc, ok := cs.Subs[group]; ok && improved(bc, cc) {
				return true
			}
		}
	}
	return false
}

// improved reports whether any number got better without any getting worse.
func improved(b, c Counts) bool {
	grew := c.Right > b.Right || c.Top > b.Top || c.Extra < b.Extra || c.Wrong < b.Wrong
	shrank := c.Right < b.Right || c.Top < b.Top || c.Extra > b.Extra || c.Wrong > b.Wrong
	return grew && !shrank && c.Cases == b.Cases
}

// countsLine renders one tally for the table.
func countsLine(label string, c Counts, msPerFile float64) string {
	return strings.Join([]string{
		label,
		fmt.Sprintf("%d", c.Cases),
		fmt.Sprintf("%d", c.Right),
		fmt.Sprintf("%d", c.Extra),
		fmt.Sprintf("%d", c.Wrong),
		fmt.Sprintf("%d", c.Missed),
		fmt.Sprintf("%d", c.Top),
		fmt.Sprintf("%.2f", msPerFile),
	}, "\t")
}
