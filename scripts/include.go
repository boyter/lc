// SPDX-License-Identifier: AGPL-3.0-only

// Command include copies the licence database into the detect package,
// where the //go:embed of internal/detect/licence_data.go picks
// it up (plan 3.1).
// It used to write the database out as base64 in a generated source file,
// which cost a 9 MB source file and a decode at every start.
//
// Run it with "go generate" from the repository root, or by
// ./generate_database.sh, after assets/database has built the JSON.

package main

import (
	"fmt"
	"os"
)

const (
	source = "./licence_database.json"
	dest   = "./internal/detect/licence_database.json"
)

func run() error {
	data, err := os.ReadFile(source)
	if err != nil {
		return fmt.Errorf("reading the licence database, run ./generate_database.sh first: %w", err)
	}
	if len(data) == 0 {
		return fmt.Errorf("%s is empty", source)
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", dest, err)
	}
	fmt.Printf("copied %s to %s (%d bytes)\n", source, dest, len(data))
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
