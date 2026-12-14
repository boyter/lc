# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

`lc` (licensechecker) is a CLI tool that recursively scans directories and files to identify software licences. It matches files against the SPDX licence list using: SPDX expression parsing (`SPDX-License-Identifier:` lines), span matching of full licence texts, and short notices and headers in comments and READMEs. Written in Go, currently at 2.0.0 (beta). Licence detection is fuzzy and is not legal advice. See `docs/how-it-works.md` for the detection rules.

## Build & Development Commands

```bash
go build                        # Build binary
go test ./...                   # Run all tests
go test -v -run TestName ./internal/detect/  # Run a single test
gofmt -s -w main.go processor internal assets/database scripts  # Format code
golangci-lint run               # Lint
./check.sh                      # Full verification (fmt, vet, lint, test, accuracy, cross-compile)
./race.sh                       # Full test run with race detection (run by hand; takes minutes and several GB)
./fuzz.sh 60                    # Fuzz all targets for 60s each (run by hand)
```

Tests are slow: the `internal/detect` package takes about 22 s. Race and fuzz tests are run by hand, never by default.

### Regenerating the License Database

```bash
./generate_database.sh          # Build DB, copy JSON, run go generate, test
```

This builds `assets/database/`, produces `licence_database.json` in the repository root, then `go generate` (via `scripts/include.go`) copies it to `internal/detect/licence_database.json`, where `internal/detect/licence_data.go` embeds it with `//go:embed`. The data loads lazily, only when detection first runs.

### Accuracy benchmark

```bash
go run ./assets/accuracy        # Run all sets, print a table
```

`check.sh` runs a sampled set and fails if accuracy drops against `assets/accuracy/baseline.json`. Baselines are only updated when numbers improve or cases change on purpose. See `assets/accuracy/README.md`.

## Architecture

**Entry point:** `main.go` — Cobra CLI. Flags go into `processor.Options`; `run()` builds a `Scanner`, scans, collects `processor.FileResult`s and prints once via a `processor.Formatter`. Exit codes: 0 finished, 1 read/write failure, 2 bad usage.

**`processor/` package** — the public facade of the library (plan 4.7), two files:
- `api.go` — the public surface: type aliases over `internal/detect` (`Detector`, `Scanner`, `Options`, `FileResult`, `Report`, `Formatter`, ...), `NewDetector`, `NewScanner`, `NewFormatter`, `NewReport`, `VersionString`, `SpdxDataVersion`, `ErrInternal`
- `tree.go` — `Tree`: callers add each file's `Detection`, mark skipped files unseen, `Freeze`, then `Under` returns the `Chain` of licences a file is under; `Chain.Links` and `Chain.Effective`

Everything else, the detection engine, lives in `internal/detect/`, which nothing outside the module can import.

**`internal/detect/` package** (the engine):
- `scanner.go` — `Scanner.Scan`: walks and reads files (via `gocodewalker`, honouring `.gitignore`/`.ignore`, parallel), calls `Detect` per file, emits one `FileResult` per file, including files with no match
- `detector.go` — `Detector.Detect`: all detection for one file's contents; loads the database once
- `detector_spdx.go` — parses `SPDX-License-Identifier:` lines; `spdx_expression.go` parses the expressions
- `filekind.go` — sorts files into kinds (licence file, licence-named source, README, other); detection differs per kind
- `matcher.go` — span matching of licence texts; `matcher_notice.go` — short notices and headers
- `matcher_align.go`, `vectorspace.go` — alignment and vector space similarity used by the matcher
- `licence_clean.go` — the cleaning into words and word marking the database builder and the matcher share
- `licence_rules.go` — the "not evil" and ISC/0BSD safety-net rules that run on whatever the matcher found
- `inherit.go` — the licence each file inherits from the nearest licence file in its folder
- `processor.go` — `Version` and `SpdxDataVersion`; `export.go` — the rules exposed to `processor` for the public `Tree`; `errors_unix.go`/`errors_other.go` — symlink-loop detection on the walk
- `spdx_document.go` — the SPDX constants shared by the tag-value and JSON writers; `spdx_ids.go` — generated: the SPDX id list and data version
- `format.go` — `Formatter` interface and `NewFormatter`; one file per format (`format_tabular.go`, `format_json.go`, `format_csv.go`, `format_summary.go`, `format_spdx.go`); a new format is a new file and one line in `format.go`
- `licence_data.go` — embeds `licence_database.json` (built by `assets/database`, copied by `go generate`); do not edit either by hand
- `structs.go` — `License`, one licence a file matched
- `common.go` — shared utilities; contains code copied from go-license-detector (Apache-2.0), keep that credit

**`assets/database/`** — Database builder that processes the SPDX licence JSON files into `licence_database.json`.

**`assets/accuracy/`** — The accuracy benchmark (plan 2.1); run by `check.sh`.

## Detection Pipeline

1. Read at most `--max-size` bytes; skip binary files (null byte) unless `--binary`
2. Read `SPDX-License-Identifier:` lines first: a valid expression with known ids is the answer and no text matching runs
3. Licence-named plain-text files are matched against the licence texts, then the short notices
4. Notices also run on the other kinds: a source file gives its first comment block (first 4 KB) to the notices, at most 90, and a block big enough to hold a whole licence is also run through the texts; a README is scanned whole: texts and notices at most 60, then its bare names ("License: MIT") at most 40
5. Files with no stated licence inherit the nearest identified licence file's licence, kept apart from what the file states

## Conventions

- New Go files start with `// SPDX-License-Identifier: AGPL-3.0-only`. Do not add that line to code copied from elsewhere.
- Race and fuzz findings get an ordinary unit test.
- Plan documents for in-flight work live in `plan/`.
