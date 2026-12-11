// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"fmt"
	"os"

	"github.com/boyter/lc/v2/processor"
	"github.com/spf13/cobra"
)

//go:generate go run scripts/include.go
func main() {
	//f, _ := os.Create("profile.pprof")
	//pprof.StartCPUProfile(f)
	//defer pprof.StopCPUProfile()

	var options processor.Options

	rootCmd := &cobra.Command{
		Use: "lc [flags] [files or directories]",
		Long: "Check directory/file for licenses and list what license(s) a file is under.\n" +
			"Version " + processor.Version + "\n" +
			"Ben Boyter <ben@boyter.org>",
		Version: processor.Version,
		Run: func(cmd *cobra.Command, args []string) {
			options.Paths = args
			scanner, err := processor.NewScanner(options)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			err = scanner.Scan(cmd.Context(), func(result processor.FileResult) {
				if err := processor.PrintText(os.Stdout, result); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
			})
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		},
	}

	flags := rootCmd.PersistentFlags()

	flags.BoolVar(
		&options.IncludeBinaryFiles,
		"binary",
		false,
		"set to disable binary file detection",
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
		"limit to file extensions case sensitive [comma separated list: e.g. go,java,js,C,cpp]",
	)
	flags.StringVarP(
		&options.Format,
		"format",
		"f",
		"tabular",
		"set output format [progress, tabular, json, spdx, xlsx, csv]",
	)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
