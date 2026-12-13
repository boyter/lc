# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

`lc` (licensechecker) is a CLI tool that recursively scans directories to identify software licenses in files. It uses SPDX license identification with multiple detection strategies: SPDX header parsing, filename matching, and content analysis (keyword matching, vector space, Levenshtein distance). Written in Go, currently at v2.0.0 alpha.

## Build & Development Commands

```bash
go build                        # Build binary
go test ./...                   # Run all tests
go test -v -run TestName ./processor/  # Run a single test
gofmt -s -w main.go processor assets/database scripts  # Format code
golangci-lint run               # Lint
./check.sh                      # Full verification (fmt, vet, lint, test, cross-compile)
./race.sh                       # Full test run with race detection (run by hand; takes minutes and several GB)
./fuzz.sh 60                    # Fuzz all targets for 60s each (run by hand)
```

### Regenerating the License Database

```bash
./generate_database.sh          # Build DB, copy JSON, run go generate, test
```

This builds `assets/database/`, produces `licence_database.json` in the repository root, then `go generate` (via `scripts/include.go`) copies it to `processor/licence_database.json`, where `processor/licence_data.go` embeds it with `//go:embed`.

## Architecture

**Entry point:** `main.go` — Cobra CLI that creates `processor.NewProcess(".")` and calls `StartProcess()`.

**`processor/` package** (active v2 code):
- `processor.go` — Orchestrator: walks files via `gocodewalker`, reads content (max 100KB), routes through detection pipeline
- `detector_spdx.go` — Parses `SPDX-License-Identifier:` headers from source files (100% confidence)
- `guesser.go` — `LicenceGuesser` interface and framework; two instances: common licenses (fast path) and full database
- `guesser_keyword.go` — Keyword-based license detection using Aho-Corasick
- `guesser_vectorspace.go` — TF-IDF vector space similarity matching
- `guesser_blended.go` — Combines keyword + vector space scores
- `licence_data.go` — Embeds `licence_database.json` (built by `assets/database`, copied by `go generate`); `licence_database.json` in this directory is a copy, do not edit either by hand
- `structs.go` — Core data types (`FileResult`, `LicenseMatch`, etc.)
- `common.go` — Shared utilities and compiled regex patterns for license filename detection


**`assets/database/`** — Database builder that processes 425+ SPDX license definition files into `licence_database.json`.

## Detection Pipeline

1. Check if file is binary (null byte detection) — skip unless `--binary` flag
2. For files matching license filename patterns (license, copying, mit, apache, etc.): run through `LicenceGuesser` (keyword → vector space → blended)
3. For all other files: scan for `SPDX-License-Identifier:` headers
