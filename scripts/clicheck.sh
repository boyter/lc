#!/usr/bin/env bash
#
# Runs the CLI invariant checks (internal/clicheck) over the folders
# given on the command line: every table line at the table width, one
# row or more per checked file and nothing else, the counts adding up
# and matching the rows, the inherited licences shown showing the
# licence each file inherits, fixed column positions, and a clean exit.
# Builds lc into a
# temporary directory, then checks each folder read-only. Run by hand,
# not part of check.sh, which runs the same checks over the generated
# test tree with go test.
#
# Usage: ./scripts/clicheck.sh DIR...

set -euo pipefail

if [ $# -lt 1 ]; then
  echo "usage: $0 DIR..." >&2
  exit 2
fi

# Build output goes to a temporary directory removed on exit, success
# or not.
BUILD_DIR="$(mktemp -d)"
trap 'rm -rf "$BUILD_DIR"' EXIT

go build -o "$BUILD_DIR/lc" .
go run ./scripts/clicheck -lc "$BUILD_DIR/lc" "$@"
