// SPDX-License-Identifier: AGPL-3.0-only

// Command gen prepares the inputs and the documents of
// scripts/spdxcheck.sh, the made-up edge cases and the library-caller
// document. It is run by the script, never from check.sh.
//
// Usage:
//
//	gen inputs  <workdir> <licence_database.json>
//	        writes the edge-case folders under <workdir>/inputs
//	gen library <workdir>
//	        writes <workdir>/inputs/library and, through
//	        processor.NewFormatter("spdx", FormatOptions{}) with no
//	        document name, <workdir>/docs/library.spdx and
//	        <workdir>/docs/library.spdx.json (plan 4.7, fuzz2 default)
//	gen exceptions <workdir>
//	        writes <workdir>/exception_ids.txt, the exception ids lc
//	        knows, so checks.py never rejects against a stale list
package main

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/boyter/lc/v2/internal/detect"
	"github.com/boyter/lc/v2/processor"
)

func main() {
	if len(os.Args) < 3 || len(os.Args) > 4 {
		fmt.Fprintln(os.Stderr, "usage: gen inputs|library|exceptions <workdir> [licence_database.json]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "inputs":
		if len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "gen inputs needs the licence database path")
			os.Exit(2)
		}
		err = writeInputs(os.Args[2], os.Args[3])
	case "library":
		err = writeLibrary(os.Args[2])
	case "exceptions":
		err = writeExceptions(os.Args[2])
	default:
		fmt.Fprintf(os.Stderr, "gen: unknown mode %q\n", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

// mitText is a plain MIT licence, for the inherit tree and the odd
// files: short, and unlike the corpus files.
const mitText = `MIT License

Permission is hereby granted, free of charge, to any person obtaining a
copy of this software and associated documentation files (the "Software"),
to deal in the Software without restriction, including without limitation
the rights to use, copy, modify, merge, publish, distribute, sublicense,
and/or sell copies of the Software, and to permit persons to whom the
Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
`

// licenceDB is the part of licence_database.json the generator reads:
// one licence text and one exception text, so the made-up
// GPL-2.0-with-Classpath file holds the real words lc matches on.
type licenceDB struct {
	Records []struct {
		LicenseIDs []string `json:"licenseIds"`
		Texts      []struct {
			Words []string `json:"words"`
		} `json:"texts"`
	} `json:"records"`
	Exceptions []struct {
		LicenseExceptionID string   `json:"licenseExceptionId"`
		Words              []string `json:"words"`
	} `json:"exceptions"`
}

func writeInputs(workdir, databasePath string) error {
	inputs := filepath.Join(workdir, "inputs")
	data, err := os.ReadFile(databasePath)
	if err != nil {
		return err
	}
	var db licenceDB
	if err := json.Unmarshal(data, &db); err != nil {
		return err
	}
	gpl2, classpath, err := findWords(&db, "GPL-2.0-only", "Classpath-exception-2.0")
	if err != nil {
		return err
	}
	amazonSL, err := readAmazonSL()
	if err != nil {
		return err
	}

	type file struct {
		dir  string
		name string
		data []byte
		mode os.FileMode
	}
	files := []file{
		// An unknown id in an SPDX line: a LicenseRef and an extracted
		// licensing info entry.
		{"unknown-id", "NOTICE", []byte("SPDX-License-Identifier: GPL-99.0-not-a-real-id\n"), 0o644},
		// GPL-2.0-only WITH Classpath-exception-2.0 from an SPDX line,
		// and the same exception found in the text (LicenseComments).
		{"with-exception", "spdx-line.txt", []byte("SPDX-License-Identifier: GPL-2.0-only WITH Classpath-exception-2.0\n"), 0o644},
		{"with-exception", "gpl2-classpath.txt", []byte(strings.Join(gpl2, "\n") + "\n\n" + strings.Join(classpath, "\n") + "\n"), 0o644},
		// Expressions: OR, and a bracketed (A AND B) OR C.
		{"expressions", "mit-or-apache.txt", []byte("SPDX-License-Identifier: MIT OR Apache-2.0\n"), 0o644},
		{"expressions", "bracketed.txt", []byte("SPDX-License-Identifier: (MIT AND Apache-2.0) OR BSD-3-Clause\n"), 0o644},
		// One unreadable file, and nothing else: the package must count
		// it and list no files.
		{"unreadable", "secret.txt", []byte("SPDX-License-Identifier: MIT\n"), 0o000},
		// A binary file, skipped as binary by the scan.
		{"binary", "blob.bin", binaryBlob(), 0o644},
		// Names with a space, non-ASCII, a "#" and a newline.
		{"weird-names", "with space.txt", []byte("SPDX-License-Identifier: MIT\n"), 0o644},
		{"weird-names", "ünïcøde.txt", []byte("SPDX-License-Identifier: MIT\n"), 0o644},
		{"weird-names", "中文.txt", []byte("SPDX-License-Identifier: MIT\n"), 0o644},
		{"weird-names", "hash#tag.txt", []byte("SPDX-License-Identifier: MIT\n"), 0o644},
		{"weird-names", "new\nline.txt", []byte("SPDX-License-Identifier: MIT\n"), 0o644},
		// A file cut by --max-size: an SPDX line up front, then more
		// than 100,000 bytes so the default would truncate it too.
		{"maxsize", "big.txt", append([]byte("SPDX-License-Identifier: MIT\n"), bytes('x', 200000)...), 0o644},
		// A licence lc carries itself, outside the SPDX licence list:
		// the SPDX writers declare its LicenseRef- id with the name and
		// whole text (plan 5.2, item 5).
		{"licenseref", "LICENSE", amazonSL, 0o644},
		// A bare GNU licence text, which names the licence and not
		// whether a later version is allowed: both ids go into
		// LicenseInfoInFile and the package's info-from-files, and the
		// comment says the choice is not stated (plan 5.2 item 1).
		{"gnu-pair", "LICENSE", []byte(strings.Join(gpl2, "\n") + "\n"), 0o644},
		// A tree for the inheritance runs: a licence at the root,
		// files below.
		{"inherit", "LICENSE", []byte(mitText), 0o644},
		{"inherit", "src/app.go", []byte("package main\n\nfunc main() {}\n"), 0o644},
		{"inherit", "src/sub/util.go", []byte("package sub\n\nfunc Util() {}\n"), 0o644},
	}
	for _, f := range files {
		p := filepath.Join(inputs, f.dir, f.name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, f.data, f.mode); err != nil {
			return err
		}
	}
	// The empty folder holds nothing, by design.
	if err := os.MkdirAll(filepath.Join(inputs, "empty"), 0o755); err != nil {
		return err
	}
	return nil
}

// licenceRefPath is the licence lc carries itself that is not in the
// SPDX licence list, read here so the SPDX documents check the same text
// lc carries.
const licenceRefPath = "assets/database/licenseref/LicenseRef-scancode-amazon-sl.json"

// readAmazonSL returns the text of that licence, from the JSON file the
// database builder reads.
func readAmazonSL() ([]byte, error) {
	data, err := os.ReadFile(licenceRefPath)
	if err != nil {
		return nil, fmt.Errorf("reading the licence lc carries itself, %s: %w", licenceRefPath, err)
	}
	var lic struct {
		LicenseID   string `json:"licenseId"`
		LicenseText string `json:"licenseText"`
	}
	if err := json.Unmarshal(data, &lic); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", licenceRefPath, err)
	}
	if lic.LicenseID != "LicenseRef-scancode-amazon-sl" || lic.LicenseText == "" {
		return nil, fmt.Errorf("%s holds no Amazon Software License", licenceRefPath)
	}
	return []byte(lic.LicenseText), nil
}

// findWords returns the words of one licence text and of one exception
// text from the licence database, as the matcher sees them.
func findWords(db *licenceDB, licenceID, exceptionID string) ([]string, []string, error) {
	for _, r := range db.Records {
		for _, id := range r.LicenseIDs {
			if id == licenceID && len(r.Texts) > 0 && len(r.Texts[0].Words) > 0 {
				for _, e := range db.Exceptions {
					if e.LicenseExceptionID == exceptionID && len(e.Words) > 0 {
						return r.Texts[0].Words, e.Words, nil
					}
				}
			}
		}
	}
	return nil, nil, fmt.Errorf("licence database holds no %q/%q", licenceID, exceptionID)
}

// binaryBlob is 4 KB holding every byte value, so it is binary by any
// reading: a null byte in the first kilobyte is enough for lc.
func binaryBlob() []byte {
	b := make([]byte, 0, 4096)
	for round := 0; round < 16; round++ {
		for i := 0; i < 256; i++ {
			b = append(b, byte(i))
		}
	}
	return b
}

func bytes(c byte, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = c
	}
	return b
}

// writeLibrary writes the library-caller documents: a real file under
// inputs/library, and docs/library.spdx and docs/library.spdx.json
// written by processor.NewFormatter with an empty FormatOptions, from a
// hand-built result: the fuzz2 default, no document name.
func writeLibrary(workdir string) error {
	inputDir := filepath.Join(workdir, "inputs", "library")
	if err := os.MkdirAll(inputDir, 0o755); err != nil {
		return err
	}
	docsDir := filepath.Join(workdir, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		return err
	}
	content := []byte("package main\n\n// SPDX-License-Identifier: MIT\n\nfunc main() {}\n")
	path := filepath.Join(inputDir, "example.go")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return err
	}
	// The file names in the document are relative to the package root,
	// which an empty FormatOptions leaves at the working directory.
	if err := os.Chdir(inputDir); err != nil {
		return err
	}
	result := detectResult(path, content)
	report := processor.NewReport([]processor.FileResult{result})
	for name, file := range map[string]string{
		"spdx":      "library.spdx",
		"spdx-json": "library.spdx.json",
	} {
		formatter, err := processor.NewFormatter(name, processor.FormatOptions{})
		if err != nil {
			return err
		}
		f, err := os.Create(filepath.Join(docsDir, file))
		if err != nil {
			return err
		}
		if err := formatter.Format(f, report); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}

// detectResult builds one FileResult as the scanner would have for a
// small file with an SPDX line and its hashes filled in.
func detectResult(path string, content []byte) processor.FileResult {
	m5 := md5.Sum(content)
	s1 := sha1.Sum(content)
	s256 := sha256.Sum256(content)
	return processor.FileResult{
		Path: path,
		Detection: processor.Detection{
			Expressions: []processor.Expression{{
				Text:     "MIT",
				Licenses: []processor.ExpressionID{{ID: "MIT", Known: true}},
			}},
		},
		MD5:    hex.EncodeToString(m5[:]),
		SHA1:   hex.EncodeToString(s1[:]),
		SHA256: hex.EncodeToString(s256[:]),
	}
}

// writeExceptions writes the SPDX exception ids lc knows, one per line,
// to <workdir>/exception_ids.txt. The list comes from lc itself at run
// time, so it cannot go stale when the SPDX data is refreshed; the file
// is mounted into the validator container and read by checks.py.
func writeExceptions(workdir string) error {
	var b strings.Builder
	b.WriteString("# SPDX exception ids lc knows, generated at run time by\n")
	b.WriteString("# go run ./scripts/spdxcheck/gen exceptions. One id per\n")
	b.WriteString("# line, '#' starts a comment.\n")
	for _, id := range detect.SpdxExceptionIds() {
		b.WriteString(id)
		b.WriteString("\n")
	}
	return os.WriteFile(filepath.Join(workdir, "exception_ids.txt"), []byte(b.String()), 0o644)
}
