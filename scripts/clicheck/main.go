// SPDX-License-Identifier: AGPL-3.0-only

// Command clicheck runs the CLI invariant checks of internal/clicheck
// over the folders named on the command line: every table line at the
// table width, one row or more per checked file and nothing else, the
// counts adding up and matching the rows, the inherited licences shown
// showing the licence each file inherits, fixed column positions, and
// a clean exit.
// It is run by hand with scripts/clicheck.sh, not by check.sh.
//
// Usage:
//
//	clicheck -lc PATH DIR...
//
// It exits 0 when every folder holds every invariant, 1 when a
// violation was found, and 2 for bad usage.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/boyter/lc/v2/internal/clicheck"
)

func main() {
	lc := flag.String("lc", "", "path to the lc binary to check")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: clicheck -lc PATH DIR...")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *lc == "" || flag.NArg() < 1 {
		flag.Usage()
		os.Exit(2)
	}

	// Resolve the path to lc once, before the loop: clicheck.run runs
	// the child with the checked folder as its working directory, so a
	// relative -lc given here would be resolved from there instead of
	// from here. A bare command name keeps its PATH lookup; a path is
	// then made absolute.
	lcPath := *lc
	if !strings.ContainsRune(lcPath, os.PathSeparator) && !strings.ContainsRune(lcPath, '/') {
		if resolved, err := exec.LookPath(lcPath); err == nil {
			lcPath = resolved
		}
	}
	if abs, err := filepath.Abs(lcPath); err == nil {
		lcPath = abs
	}

	var violations []clicheck.Violation
	for _, dir := range flag.Args() {
		fmt.Fprintf(os.Stderr, "checking %s\n", dir)
		violations = append(violations, clicheck.CheckDir(lcPath, dir)...)
	}
	for _, v := range violations {
		fmt.Println(v)
	}
	if len(violations) > 0 {
		fmt.Fprintf(os.Stderr, "%d violations\n", len(violations))
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "all invariants hold")
}
