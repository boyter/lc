// SPDX-License-Identifier: AGPL-3.0-only

// Command accuracy measures how often licence detection gets the licence
// right, so later changes can be judged. It calls processor.Detect on three
// offline sets: "spdx" (the SPDX texts themselves), "changed" (those texts
// under small changes) and "negative" (files with no licence in them).
//
//	go run ./assets/accuracy --set spdx
//	go run ./assets/accuracy --failures
//	go run ./assets/accuracy --set spdx --set negative --sample 10 --check baseline.json
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/boyter/lc/v2/processor"
)

// setNames lists the sets in the order they are run and printed.
var setNames = []string{"spdx", "changed", "negative"}

// setFlag collects repeated --set flags.
type setFlag []string

func (s *setFlag) String() string { return strings.Join(*s, ",") }

func (s *setFlag) Set(v string) error {
	switch v {
	case "spdx", "changed", "negative":
		*s = append(*s, v)
		return nil
	default:
		return fmt.Errorf("unknown set %q, want one of: %s", v, strings.Join(setNames, ", "))
	}
}

type options struct {
	sets      setFlag
	failures  bool
	jsonFile  string
	checkFile string
	sample    int
	licenses  string
}

// workerCount is how many goroutines run detection. The Detector is safe to
// share, but each Detect holds working memory, so the count is capped at 8
// and at what the scheduler allows.
func workerCount() int {
	n := runtime.NumCPU()
	if p := runtime.GOMAXPROCS(0); p > 0 && p < n {
		n = p
	}
	if n > 8 {
		n = 8
	}
	if n < 1 {
		n = 1
	}
	return n
}

// sampleCases keeps every n-th case in order, deterministically. n of 0 or
// 1 keeps everything.
func sampleCases(cases []Case, n int) []Case {
	if n <= 1 {
		return cases
	}
	out := make([]Case, 0, len(cases)/n+1)
	for i := range cases {
		if i%n == 0 {
			out = append(out, cases[i])
		}
	}
	return out
}

// failure records one case that went wrong, for --failures.
type failure struct {
	set      string
	name     string
	expected string
	outcome  Outcome
	got      []licenceMatch
}

// timings holds the average time of one Detect call for a set, and for each
// of its sub-counts. Each call is timed on its own, so the averages do not
// depend on how many workers ran.
type timings struct {
	all     time.Duration
	byGroup map[string]time.Duration
}

// runCases runs detection on every case and tallies the outcomes. Cases are
// handed out in order and results are stored by index, so the tally and the
// failure list are the same on every run whatever order the workers finish
// in.
func runCases(det *processor.Detector, cases []Case, recordFailures bool) (SetResult, timings, []failure) {
	outcomes := make([]Outcome, len(cases))
	tops := make([]bool, len(cases))
	durations := make([]time.Duration, len(cases))
	// Failures are stored by index too and built afterwards in case order,
	// so no lock is needed and the list is deterministic.
	failByIndex := make([]failure, len(cases))
	isFailure := make([]bool, len(cases))
	workers := workerCount()
	if workers > len(cases) {
		workers = len(cases)
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				c := &cases[i]
				start := time.Now()
				d := det.Detect(licenceFileName, c.Content)
				durations[i] = time.Since(start)
				matches := make([]licenceMatch, 0, len(d.Matches))
				for _, m := range d.Matches {
					matches = append(matches, licenceMatch{LicenseIDs: m.LicenseIDs, Score: m.Score})
				}
				outcomes[i] = classifies(matches, c.Expected)
				tops[i] = topIsExpected(matches, c.Expected)
				if recordFailures && outcomes[i] != OutcomeRight {
					failByIndex[i] = failure{
						set: c.Set, name: c.Name, expected: c.Expected, outcome: outcomes[i], got: matches,
					}
					isFailure[i] = true
				}
			}
		}()
	}
	for i := range cases {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	s := SetResult{Subs: map[string]Counts{}}
	t := timings{byGroup: map[string]time.Duration{}}
	total := time.Duration(0)
	failures := make([]failure, 0)
	for i, c := range cases {
		s.Counts.record(outcomes[i], tops[i])
		total += durations[i]
		if c.Group != "" {
			sub := s.Subs[c.Group]
			sub.record(outcomes[i], tops[i])
			s.Subs[c.Group] = sub
			t.byGroup[c.Group] += durations[i]
		}
		if isFailure[i] {
			failures = append(failures, failByIndex[i])
		}
	}
	if n := len(cases); n > 0 {
		t.all = total / time.Duration(n)
	}
	for g, sum := range t.byGroup {
		t.byGroup[g] = sum / time.Duration(s.Subs[g].Cases)
	}
	return s, t, failures
}

// findDir walks up from the working directory until dir exists, so the
// program works from anywhere inside the repository.
func findDir(dir string) string {
	here, _ := os.Getwd()
	for {
		try := filepath.Join(here, dir)
		if _, err := os.Stat(try); err == nil {
			return try
		}
		parent := filepath.Dir(here)
		if parent == here {
			return ""
		}
		here = parent
	}
}

func run(o options) error {
	sets := o.sets
	if len(sets) == 0 {
		sets = setNames
	}
	for _, s := range sets {
		if s != "spdx" && s != "changed" && s != "negative" {
			return fmt.Errorf("unknown set %q", s)
		}
	}

	licDir := findDir(o.licenses)
	if licDir == "" {
		return fmt.Errorf("cannot find %s, pass --licenses", o.licenses)
	}
	negDir := findDir(filepath.Join("assets", "accuracy", "negatives"))
	if negDir == "" {
		return fmt.Errorf("cannot find assets/accuracy/negatives")
	}

	src, err := readLicenceTexts(licDir)
	if err != nil {
		return err
	}

	// Build the case list in a fixed order so runs are comparable.
	type built struct {
		name  string
		cases []Case
	}
	var builtSets []built
	add := func(name string, cases []Case) { builtSets = append(builtSets, built{name, cases}) }
	spdx, err := buildSpdxCases(src)
	if err != nil {
		return err
	}
	negatives, err := buildNegativeCases(negDir)
	if err != nil {
		return err
	}
	add("spdx", spdx)
	add("changed", buildChangedCases(src))
	add("negative", negatives)

	// Keep only the chosen sets; --sample thins the changed set.
	chosen := map[string]bool{}
	for _, s := range sets {
		chosen[s] = true
	}
	runBySet := map[string][]Case{}
	for _, b := range builtSets {
		if !chosen[b.name] {
			continue
		}
		cases := b.cases
		if b.name == "changed" {
			cases = sampleCases(cases, o.sample)
		}
		runBySet[b.name] = cases
	}

	// The Detector loads the licence data on the first case that needs
	// it, so a failed load only shows up afterwards.
	det := processor.NewDetector()

	report := &Report{Sets: map[string]SetResult{}}
	failures := make([]failure, 0)
	timingsPerSet := map[string]timings{}
	for _, name := range sets {
		cases := runBySet[name]
		if len(cases) == 0 {
			continue
		}
		s, t, f := runCases(det, cases, o.failures)
		report.Sets[name] = s
		timingsPerSet[name] = t
		failures = append(failures, f...)
	}

	if err := det.Err(); err != nil {
		return fmt.Errorf("licence data did not load: %w", err)
	}

	printTable(report, timingsPerSet)
	if o.failures {
		printFailures(failures)
	}
	if o.jsonFile != "" {
		if err := report.save(o.jsonFile); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", o.jsonFile)
	}
	if o.checkFile != "" {
		base, err := loadReport(o.checkFile)
		if err != nil {
			return fmt.Errorf("reading baseline: %w", err)
		}
		problems := compare(base, report)
		if len(problems) > 0 {
			fmt.Fprintln(os.Stderr, "accuracy dropped:")
			for _, p := range problems {
				fmt.Fprintln(os.Stderr, " -", p)
			}
			os.Exit(1)
		}
		if better(base, report) {
			fmt.Println("accuracy is at least as good as the baseline and some numbers improved; consider updating the baseline")
		} else {
			fmt.Println("accuracy matches the baseline")
		}
	}
	return nil
}

func printTable(report *Report, times map[string]timings) {
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	// Printing to stdout cannot fail in any way worth stopping for.
	print := func(format string, a ...any) {
		_, _ = fmt.Fprintf(w, format, a...)
	}
	print("set\tcases\tright\textra\twrong\tmissed\ttop\tms each\n")
	for _, name := range report.sortedSets() {
		s := report.Sets[name]
		t := times[name]
		print("%s\n", countsLine(name, s.Counts, msEach(t.all)))
		groups := make([]string, 0, len(s.Subs))
		for g := range s.Subs {
			groups = append(groups, g)
		}
		sort.Strings(groups)
		// Each sub-count shows the average ms of one Detect call within
		// that group.
		for _, g := range groups {
			print("  %s/%s\t%s\n", name, g, countsLine("", s.Subs[g], msEach(t.byGroup[g])))
		}
	}
	if err := w.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
	}
}

// msEach returns d in milliseconds; d is the average duration of one case.
func msEach(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}

func printFailures(failures []failure) {
	fmt.Printf("\n%d failures:\n", len(failures))
	for _, f := range failures {
		expected := f.expected
		if expected == "" {
			expected = "(none)"
		}
		got := make([]string, 0, len(f.got))
		for _, m := range f.got {
			got = append(got, fmt.Sprintf("%s %.1f%%", strings.Join(m.LicenseIDs, "|"), m.Score))
		}
		if len(got) == 0 {
			got = append(got, "(nothing)")
		}
		fmt.Printf("  %s  %s  %s  expected %s  got %s\n", f.set, f.name, f.outcome, expected, strings.Join(got, ", "))
	}
}

func main() {
	var o options
	fs := flag.NewFlagSet("accuracy", flag.ContinueOnError)
	fs.Var(&o.sets, "set", "set to run, repeatable: spdx, changed, negative (default: all)")
	fs.BoolVar(&o.failures, "failures", false, "list every case that went wrong")
	fs.StringVar(&o.jsonFile, "json", "", "write the counts as JSON to this file")
	fs.StringVar(&o.checkFile, "check", "", "compare with a saved baseline, exit 1 on any drop")
	fs.IntVar(&o.sample, "sample", 0, "run only every n-th changed case, deterministically")
	fs.StringVar(&o.licenses, "licenses", filepath.Join("assets", "database", "licenses"), "directory holding the SPDX licence texts")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
