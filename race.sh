#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Run this by hand, not from check.sh: the race detector makes the test
# suite take several minutes and several GB of memory.
#
# Usage: ./race.sh [extra go test flags]

set -euo pipefail

# Always run from the directory holding this script, so ./... (the
# processor facade, internal/detect and the rest) is found no matter
# where we are called from.
cd "$(dirname "$0")"

go test -race -timeout 30m "$@" ./...
