// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/boyter/lc/v2/processor"
	"github.com/spf13/cobra"
)

// Exit codes: 0 finished, 1 something could not be read or the licence
// data failed to load, 2 bad usage.
const (
	exitFinished = 0
	exitRead     = 1
	exitUsage    = 2
)

//go:generate go run scripts/include.go
func main() {
	os.Exit(run())
}

// run does the work and returns the process exit code. main calls
// os.Exit once.
func run() int {
	//f, _ := os.Create("profile.pprof")
	//pprof.StartCPUProfile(f)
	//defer pprof.StopCPUProfile()

	var options processor.Options
	// format is the value of the --format flag.
	var format string

	// validFormats are the output formats --format accepts.
	validFormats := []string{"tabular"}

	// exitCode is what the command should exit with; work sets it. When
	// Run never happens (--help, --version) nothing was asked for and
	// nothing failed.
	exitCode := exitFinished

	rootCmd := &cobra.Command{
		Use: "lc [flags] [files or directories]",
		Long: "Check directory/file for licenses and list what license(s) a file is under.\n" +
			"Version " + processor.Version + "\n" +
			"Ben Boyter <ben@boyter.org>",
		Version: processor.Version,
		Run: func(cmd *cobra.Command, args []string) {
			exitCode = work(cmd, args, &options, format, validFormats)
		},
	}

	flags := rootCmd.PersistentFlags()

	flags.BoolVar(
		&options.IncludeBinaryFiles,
		"binary",
		false,
		"include binary files",
	)
	flags.BoolVar(
		&options.IgnoreIgnoreFile,
		"no-ignore",
		false,
		"disables .ignore file logic",
	)
	flags.BoolVar(
		&options.IgnoreGitIgnore,
		"no-gitignore",
		false,
		"disables .gitignore file logic",
	)
	flags.BoolVar(
		&options.IncludeHidden,
		"hidden",
		false,
		"include hidden files",
	)
	flags.StringSliceVarP(
		&options.AllowListExtensions,
		"include-ext",
		"i",
		[]string{},
		"limit to file extensions [comma separated list: e.g. go,java,js,c,cpp]",
	)
	flags.StringSliceVar(
		&options.ExcludeDirectories,
		"exclude-dir",
		[]string{},
		"directory names to skip [comma separated list: e.g. vendor,node_modules]",
	)
	flags.Int64Var(
		&options.MaxSize,
		"max-size",
		processor.DefaultMaxSize,
		"bytes of each file to check",
	)
	flags.StringVarP(
		&format,
		"format",
		"f",
		"tabular",
		"set output format [tabular]",
	)

	if err := rootCmd.Execute(); err != nil {
		// Cobra has already printed its own error text and usage, as it
		// does for an unknown flag. Anything it rejects is bad usage.
		return exitUsage
	}
	return exitCode
}

// work scans what args names and returns the exit code: read failures,
// including a path argument that could not be read, exit 1; bad flag
// values exit 2.
func work(cmd *cobra.Command, args []string, options *processor.Options, format string, validFormats []string) int {
	// A bad format is rejected here, before anything is loaded or printed.
	if !slices.ContainsFunc(validFormats, func(f string) bool {
		return strings.EqualFold(f, format)
	}) {
		fmt.Fprintf(os.Stderr, "unknown format %q, valid formats: %s\n", format, strings.Join(validFormats, ", "))
		return exitUsage
	}
	if options.MaxSize < 1 {
		fmt.Fprintf(os.Stderr, "--max-size must be at least 1, got %d\n", options.MaxSize)
		return exitUsage
	}

	options.Paths = args
	scanner, err := processor.NewScanner(*options)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitRead
	}

	// somethingFailed records that at least one file could not be read,
	// which makes the exit code 1 even when Scan itself found nothing
	// else to report.
	somethingFailed := false
	err = scanner.Scan(cmd.Context(), func(result processor.FileResult) {
		if result.Err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", result.Path, result.Err)
			somethingFailed = true
		}
		if err := processor.PrintText(os.Stdout, result); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitRead
	}
	if somethingFailed {
		return exitRead
	}
	return exitFinished
}
