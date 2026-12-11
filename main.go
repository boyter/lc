// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/boyter/lc/v2/processor"
	"github.com/spf13/cobra"
)

// Exit codes: 0 finished, 1 something could not be read, the licence
// data failed to load or the results could not be written, 2 bad usage.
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
	// format and output are the values of the --format and --output flags.
	var format, output string
	// inherit is the value of the --inherit flag: show the licence each
	// file inherits from its folder in the table.
	var inherit bool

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
			exitCode = work(cmd, args, &options, format, output, inherit)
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
	flags.BoolVar(
		&inherit,
		"inherit",
		false,
		"show the licence each file inherits from its folder in the table",
	)
	flags.StringVarP(
		&format,
		"format",
		"f",
		"tabular",
		"set output format ["+strings.Join(processor.FormatNames(), ", ")+"]",
	)
	flags.StringVarP(
		&output,
		"output",
		"o",
		"",
		"write results to a file",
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
// values exit 2. The results are formatted once, at the end, to stdout
// or, with --output, to a file written only after the whole scan, so a
// second run gives the same bytes as the first.
func work(cmd *cobra.Command, args []string, options *processor.Options, format, output string, inherit bool) int {
	// A bad format is rejected here, before anything is loaded or printed.
	formatter, err := processor.NewFormatter(format, processor.FormatOptions{Inherit: inherit})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsage
	}

	// The output file is checked before anything is scanned: writing
	// results must never overwrite a file that was asked to be checked,
	// or fail somewhere in the middle of a long scan.
	var outputInfo os.FileInfo
	if output != "" && output != "-" {
		if err := checkOutput(output, args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitUsage
		}
		if info, err := os.Stat(output); err == nil {
			outputInfo = info
		}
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

	// Results are collected during the scan and formatted once at the
	// end. somethingFailed records that something could not be read or
	// written, which makes the exit code 1; the results are written
	// either way.
	var results []processor.FileResult
	somethingFailed := false
	scanErr := scanner.Scan(cmd.Context(), func(result processor.FileResult) {
		// The output file from an earlier run must not appear in the
		// results, or the second run would differ from the first.
		if outputInfo != nil {
			if info, err := os.Stat(result.Path); err == nil && os.SameFile(outputInfo, info) {
				return
			}
		}
		if result.Err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", result.Path, result.Err)
			somethingFailed = true
		}
		results = append(results, result)
	})
	if scanErr != nil {
		fmt.Fprintln(os.Stderr, scanErr)
		somethingFailed = true
	}

	report := processor.NewReport(results)
	if err := writeResults(formatter, report, output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitRead
	}
	if somethingFailed {
		return exitRead
	}
	return exitFinished
}

// checkOutput reports bad usage around the --output file: it must not be
// one of the paths to check, it must not be a directory, and the folder
// it goes in must exist.
func checkOutput(output string, args []string) error {
	for _, arg := range args {
		if filepath.Clean(arg) == filepath.Clean(output) {
			return fmt.Errorf("output file %q is also a path to check", output)
		}
		argInfo, argErr := os.Stat(arg)
		outInfo, outErr := os.Stat(output)
		if argErr == nil && outErr == nil && os.SameFile(argInfo, outInfo) {
			return fmt.Errorf("output file %q is also a path to check", output)
		}
	}
	if info, err := os.Stat(output); err == nil && info.IsDir() {
		return fmt.Errorf("output %q is a directory", output)
	}
	if _, err := os.Stat(filepath.Dir(output)); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("output directory %q does not exist", filepath.Dir(output))
		}
		return fmt.Errorf("output directory %q cannot be used: %w", filepath.Dir(output), err)
	}
	return nil
}

// writeResults formats the report, to stdout when output is empty or "-",
// and otherwise into a buffer that is written to the file only once the
// whole report has been formatted, replacing what was there.
func writeResults(formatter processor.Formatter, report processor.Report, output string) error {
	if output == "" || output == "-" {
		return formatter.Format(os.Stdout, report)
	}
	var buf bytes.Buffer
	if err := formatter.Format(&buf, report); err != nil {
		return err
	}
	return os.WriteFile(output, buf.Bytes(), 0o644)
}
