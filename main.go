// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode"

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
	// flags holds the values of the flags outside processor.Options.
	flags := flagValues{}

	// exitCode is what the command should exit with; work sets it. When
	// Run never happens (--help, --version) nothing was asked for and
	// nothing failed.
	exitCode := exitFinished

	// Ctrl-C and SIGTERM cancel ctx, which stops the scanner's walk
	// cleanly: the file queue is drained, nothing is emitted and Scan
	// returns the context error. Once the first signal has arrived the
	// handler is removed (stop), so a second one kills the process at
	// once, the way a shell expects.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		stop()
	}()

	rootCmd := &cobra.Command{
		Use: "lc [flags] [files or directories]",
		Long: "Check directory/file for licenses and list what license(s) a file is under.\n" +
			"Version " + processor.VersionString() + "\n" +
			"Ben Boyter <ben@boyter.org>",
		Version: processor.VersionString(),
		Example: examples,
		Run: func(cmd *cobra.Command, args []string) {
			exitCode = work(cmd, args, &options, &flags)
		},
	}

	// The help text carries a "How to read the results:" section
	// between the examples and the flags, which cobra's default
	// usage template has no place for, so the template is set here.
	rootCmd.SetUsageTemplate(usageTemplate)
	// Bad usage prints "Error: ..." (cobra's own line) and a pointer
	// to the help, never the usage text: -h still prints the whole
	// help.
	rootCmd.SilenceUsage = true
	rootCmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return flagValueError(err)
	})

	cmdFlags := rootCmd.PersistentFlags()

	cmdFlags.BoolVar(
		&options.IncludeBinaryFiles,
		"binary",
		false,
		"include binary files",
	)
	cmdFlags.BoolVar(
		&options.IgnoreIgnoreFile,
		"no-ignore",
		false,
		"disables .ignore file logic",
	)
	cmdFlags.BoolVar(
		&options.IgnoreGitIgnore,
		"no-gitignore",
		false,
		"disables .gitignore file logic",
	)
	cmdFlags.BoolVar(
		&options.IncludeHidden,
		"hidden",
		false,
		"include hidden files",
	)
	cmdFlags.StringSliceVarP(
		&options.AllowListExtensions,
		"include-ext",
		"i",
		[]string{},
		"limit to file extensions [comma separated list: e.g. go,java,js,c,cpp] (licence-named files are always checked)",
	)
	cmdFlags.StringSliceVar(
		&options.ExcludeDirectories,
		"exclude-dir",
		[]string{},
		"directory names to skip [comma separated list: e.g. vendor,node_modules]",
	)
	cmdFlags.Int64Var(
		&options.MaxSize,
		"max-size",
		processor.DefaultMaxSize,
		"bytes read from each file; text past this is not checked",
	)
	cmdFlags.BoolVar(
		&flags.NoInherit,
		"no-inherit",
		false,
		"show only the licences each file states, not those inherited from the nearest licence file in the folders scanned",
	)
	cmdFlags.BoolVar(
		&flags.Wide,
		"wide",
		false,
		"print the 109-column table with a Note column (how a licence was found when not from its full text or an SPDX line, or the licence file an inherited licence came from), not the 79-column one",
	)
	cmdFlags.BoolVar(
		&flags.CI,
		"ci",
		false,
		"draw the table rules with ASCII dashes instead of the Unicode one, for logs that are not UTF-8",
	)
	cmdFlags.StringVarP(
		&flags.Format,
		"format",
		"f",
		"tabular",
		"set output format ["+strings.Join(processor.FormatNames(), ", ")+"] (case-insensitive)",
	)
	cmdFlags.StringVarP(
		&flags.Output,
		"output",
		"o",
		"",
		"write results to a file",
	)
	cmdFlags.StringVar(
		&flags.DocumentName,
		"document-name",
		"",
		"name of the SPDX document [default: the package name] (spdx formats only)",
	)
	cmdFlags.StringVar(
		&flags.PackageName,
		"package-name",
		"",
		"name of the SPDX package [default: the base name of the package root] (spdx formats only)",
	)
	cmdFlags.StringVar(
		&flags.DocumentNamespace,
		"document-namespace",
		"",
		"namespace of the SPDX document [default: a random one] (spdx formats only)",
	)
	if err := rootCmd.ExecuteContext(ctx); err != nil {
		// Cobra has printed its own "Error: ..." line; anything it
		// rejects is bad usage, and the pointer to the help follows.
		fmt.Fprintln(os.Stderr, "Run 'lc -h' for help.")
		return exitUsage
	}
	return exitCode
}

// badFlagValue matches the pflag error for a flag value it cannot
// read, with or without the shorthand, and its strconv cause:
//
//	invalid argument "maybe" for "-w, --wide" flag: strconv.ParseBool: parsing "maybe": invalid syntax
//	invalid argument "abc" for "--max-size" flag: strconv.ParseInt: parsing "abc": invalid syntax
//	invalid argument "99999999999999999999" for "--max-size" flag: strconv.ParseInt: parsing "...": value out of range
var badFlagValue = regexp.MustCompile(`^invalid argument "(.*)" for "(?:-\w, )?--(\S+)" flag: strconv\.Parse(Int|Bool): parsing "(.*)": (invalid syntax|value out of range)$`)

// flagValueError says pflag's raw text of strconv in lc's words;
// anything it does not recognise passes through unchanged.
func flagValueError(err error) error {
	m := badFlagValue.FindStringSubmatch(err.Error())
	if m == nil {
		return err
	}
	// m[1] the value given, m[2] the flag, m[3] ParseInt or ParseBool,
	// m[4] the value again (pflag's own text repeats it), m[5] the
	// cause.
	value, name, kind, cause := m[1], m[2], m[3], m[5]
	switch kind {
	case "Int":
		if cause == "value out of range" {
			return fmt.Errorf("--%s %q is too large", name, value)
		}
		return fmt.Errorf("--%s must be a whole number of bytes, got %q", name, value)
	case "Bool":
		return fmt.Errorf("--%s must be true or false, got %q", name, value)
	}
	return err
}

// usageFail reports bad usage the way cobra reports its own errors:
// "Error: ..." and a pointer to the help, never the usage text, and
// the usage exit code.
func usageFail(err error) int {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	fmt.Fprintln(os.Stderr, "Run 'lc -h' for help.")
	return exitUsage
}

// runFail reports a failure of the run itself, bad output file or
// output write included, with the same "Error: ..." prefix cobra
// gives usage errors, but no pointer to the help: these are not
// usage errors. Per-file scan failures are the exception: they are
// printed as "path: error" where they happen.
func runFail(err error) int {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	return exitRead
}

// examples is the Examples section of the help text: each example is a
// one-line description ending in a colon, then the command(s) indented
// below it. Every example here was checked by running it.
const examples = `  Check the current directory:
    lc

  Check a folder or files:
    lc myproject/
    lc LICENSE main.go

  Show every licence in full, with notes:
    lc --wide

  Show only what each file states:
    lc --no-inherit

  Output JSON or CSV with every id, line numbers and inheritance:
    lc -f json
    lc -f csv -o licences.csv

  Write an SPDX 2.3 document:
    lc -f spdx-json -o sbom.spdx.json

  Plain ASCII table for CI logs:
    lc --ci

  Skip vendored code:
    lc --exclude-dir vendor,node_modules`

// howToRead is the "How to read the results:" section of the help text,
// printed between the examples and the flags.
const howToRead = `  - The table is for quick checks: fixed columns, long names cut
    with "~"; JSON and CSV carry everything.
  - Every checked file is listed; a blank licence means nothing was
    found in that file. "unidentified" is a licence file whose text lc
    could not match.
  - Confidence is how closely the text matched; an
    SPDX-License-Identifier line is 100%.
  - Inheritance (shown by default in every format but SPDX, and
    hidden in the tables with --no-inherit): a file with no licence of
    its own takes the nearest licence file in its folder or a parent
    (never above what was scanned). The nearest decides alone:
    a nested licence (e.g. vendored code) replaces the one above, it is
    not dual licensing. Under a licence file lc cannot identify nothing
    is inherited. Dual licensing is reported only where stated (two
    licence files side by side, or "MIT OR Apache-2.0"). Naming a
    single file scans only that file, so it has nothing to inherit;
    scan its folder instead.
  - Exit codes: 0 finished, 1 a file could not be read or output
    failed, 2 bad usage.
  - Licence detection is fuzzy and is not legal advice.`

// usageTemplate is cobra's usage layout for lc, which has no
// subcommands: Usage, Examples, the how-to-read section and Flags.
const usageTemplate = "Usage:\n  {{.UseLine}}\n\nExamples:\n{{.Example}}\n\nHow to read the results:\n" +
	howToRead + "\n\nFlags:\n{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}\n"

// flagValues holds the values of the flags that are not part of
// processor.Options: the output selection and the SPDX document
// settings.
type flagValues struct {
	// Format and Output are the values of the --format and --output
	// flags.
	Format, Output string
	// NoInherit hides the licence each file inherits from its folder
	// in the tables, the value of the --no-inherit flag.
	NoInherit bool
	// Wide prints the fixed 109-column table, the value of the
	// --wide flag.
	Wide bool
	// CI draws the table rules with ASCII dashes, the value of the
	// --ci flag.
	CI bool
	// The SPDX document settings, used by the spdx and spdx-json
	// formats.
	DocumentName, PackageName, DocumentNamespace string
}

// work scans what args names and returns the exit code: read failures,
// including a path argument that could not be read, output failures
// and an interrupted scan (Ctrl-C), exit 1; bad usage, exit 2.
// The results are formatted once, at the end, to stdout
// or, with --output, to a file written only after the whole scan, so a
// second run gives the same bytes as the first.
func work(cmd *cobra.Command, args []string, options *processor.Options, flags *flagValues) int {
	// The SPDX formats hash every file: only they show the hashes, so
	// only they ask the scanner for them. The file is still read once:
	// the hashes are computed as the scan reads each file.
	spdxFormat := strings.EqualFold(flags.Format, "spdx") || strings.EqualFold(flags.Format, "spdx-json")
	if spdxFormat {
		options.Hashes = true
	}
	// A flag the chosen format cannot change is said to have no effect,
	// once per flag, on stderr, and the exit code is left alone.
	warnNoEffect := func(name, why string) {
		fmt.Fprintf(os.Stderr, "lc: --%s has no effect with -f %s (%s)\n", name, flags.Format, why)
	}
	if !spdxFormat {
		// The SPDX document settings do nothing outside the SPDX
		// formats.
		for _, name := range []string{"document-name", "document-namespace", "package-name"} {
			if cmd.Flags().Changed(name) {
				warnNoEffect(name, "only spdx, spdx-json")
			}
		}
	}
	// Only the tables have a Note column and a rule, so --wide and
	// --ci change the tabular format alone.
	if !strings.EqualFold(flags.Format, "tabular") {
		if flags.Wide {
			warnNoEffect("wide", "only tabular")
		}
		if flags.CI {
			warnNoEffect("ci", "only tabular")
		}
	}
	// --no-inherit changes the two tables. JSON and CSV always carry
	// the inherited licences, and SPDX says only what each file shows.
	if flags.NoInherit {
		switch {
		case strings.EqualFold(flags.Format, "json"), strings.EqualFold(flags.Format, "csv"):
			warnNoEffect("no-inherit", "inheritance is always in json and csv")
		case spdxFormat:
			warnNoEffect("no-inherit", "spdx records only what each file shows")
		}
	}
	// The namespace of an SPDX document must be an absolute URI: a
	// scheme and a host or an opaque part, no spaces. Empty keeps the
	// random default. It is checked for the SPDX formats only: any
	// other format has already been told the flag has no effect, and
	// an unused value is not worth failing on.
	if spdxFormat {
		if err := checkDocumentNamespace(flags.DocumentNamespace); err != nil {
			return usageFail(err)
		}
	}
	// The SPDX file names are relative to the package root: the
	// directory every argument lives in. The default package name is
	// the base name of that root; the document name follows it, and the
	// namespace is built from it.
	packageRoot := spdxPackageRoot(args)
	if flags.PackageName == "" {
		flags.PackageName = spdxDefaultPackageName(packageRoot)
	}

	// A bad format is rejected here, before anything is loaded or printed.
	formatter, err := processor.NewFormatter(flags.Format, processor.FormatOptions{
		Inherit:           !flags.NoInherit,
		Wide:              flags.Wide,
		CI:                flags.CI,
		DocumentName:      flags.DocumentName,
		PackageName:       flags.PackageName,
		PackageRoot:       packageRoot,
		DocumentNamespace: flags.DocumentNamespace,
	})
	if err != nil {
		return usageFail(err)
	}

	// The output file is checked before anything is scanned: writing
	// results must never overwrite a file that was asked to be checked,
	// or fail somewhere in the middle of a long scan. Naming a path
	// being checked is bad usage, exit 2; a folder that does not exist
	// or an output that is a directory is an output failure, exit 1,
	// like any other failure to write the results.
	var outputInfo os.FileInfo
	if flags.Output != "" && flags.Output != "-" {
		if err := checkOutputConflict(flags.Output, args); err != nil {
			return usageFail(err)
		}
		if err := checkOutputPath(flags.Output); err != nil {
			return runFail(err)
		}
		if info, err := os.Stat(flags.Output); err == nil {
			outputInfo = info
		}
	}

	if options.MaxSize < 1 {
		return usageFail(fmt.Errorf("--max-size must be at least 1, got %d", options.MaxSize))
	}

	options.Paths = args
	scanner, err := processor.NewScanner(*options)
	if err != nil {
		return runFail(err)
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
		if errors.Is(scanErr, context.Canceled) {
			// Ctrl-C or SIGTERM: the scan stopped on purpose. It is
			// still a run that did not finish, so the exit code is 1,
			// and there are no results to report: return before
			// formatting so nothing goes to stdout and an -o file is
			// neither created nor truncated with an empty report.
			fmt.Fprintln(os.Stderr, "Error: interrupted")
			return exitRead
		} else {
			fmt.Fprintf(os.Stderr, "Error: %v\n", scanErr)
		}
		somethingFailed = true
	}

	report := processor.NewReport(results)
	if err := writeResults(formatter, report, flags.Output); err != nil {
		return runFail(err)
	}
	if somethingFailed {
		return exitRead
	}
	return exitFinished
}

// spdxDefaultPackageName is the default SPDX package name: the base
// name of the package root. A root that has no name of its own, "/" or
// ".", gets the name "package".
func spdxDefaultPackageName(root string) string {
	name := filepath.Base(filepath.Clean(root))
	if name == "/" || name == "." {
		return "package"
	}
	return name
}

// spdxPackageRoot is the directory the SPDX file names are relative to:
// the working directory with no arguments, the argument itself when one
// directory is given, and otherwise the deepest directory that holds
// every argument, a file counting as its folder. Each argument is made
// absolute first; missing arguments are fine and only narrow the root.
func spdxPackageRoot(args []string) string {
	if len(args) == 0 {
		if wd, err := os.Getwd(); err == nil {
			return wd
		}
		return "."
	}
	dirs := make([]string, 0, len(args))
	for _, arg := range args {
		abs, err := filepath.Abs(arg)
		if err != nil {
			abs = arg
		}
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			abs = filepath.Dir(abs)
		}
		dirs = append(dirs, filepath.Clean(abs))
	}
	if len(dirs) == 1 {
		return dirs[0]
	}
	common := dirs[0]
	for _, dir := range dirs[1:] {
		for !spdxPathInside(common, dir) {
			parent := filepath.Dir(common)
			if parent == common {
				break
			}
			common = parent
		}
	}
	return common
}

// spdxPathInside reports whether p is dir or lives under it, computed
// as text with path/filepath. An equal path is inside: filepath.Rel
// gives "." for it, and a folder is the root of its own files.
func spdxPathInside(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// checkOutputConflict reports the bad usage around the --output file:
// it must not be one of the paths to check. That is a usage conflict,
// exit 2; everything else about the output file is an output failure,
// exit 1, checked by checkOutputPath.
func checkOutputConflict(output string, args []string) error {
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
	return nil
}

// checkOutputPath reports an --output file lc cannot write to: it must
// not be a directory, and the folder it goes in must exist.
func checkOutputPath(output string) error {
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

// checkDocumentNamespace checks the --document-namespace value: empty
// keeps the random default, otherwise it must be an absolute URI:
// url.Parse must accept it and it must carry a scheme and a host or an
// opaque part, with no spaces anywhere.
func checkDocumentNamespace(namespace string) error {
	if namespace == "" {
		return nil
	}
	if strings.ContainsFunc(namespace, unicode.IsSpace) {
		return fmt.Errorf("--document-namespace must be an absolute URI without spaces, got %q", namespace)
	}
	u, err := url.Parse(namespace)
	if err != nil || u.Scheme == "" || (u.Host == "" && u.Opaque == "") {
		return fmt.Errorf("--document-namespace must be an absolute URI (a scheme and a host or an opaque part), got %q", namespace)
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
