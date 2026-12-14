#!/bin/bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Run every fuzz target in turn, stopping on the first failure.
# Usage: ./fuzz.sh [seconds]   (default 10)
#
# Memory: Go starts one fuzzing process per CPU and the shared licence
# database takes about 100 MB, so we always pass -parallel=2 and check
# available memory before the matcher targets.

set -euo pipefail

# Always run from the directory holding this script, so ./internal/detect and
# the corpus under internal/detect/testdata are found no matter where we are
# called from.
cd "$(dirname "$0")"

SECS=${1:-10}

TARGETS=(
	FuzzLcCleanText
	FuzzSpdxDetect
	FuzzSpdxDetectBuiltLine
	FuzzSpdxExpression
	FuzzIsLicenceFile
	FuzzIsBinary
	FuzzRelation
	FuzzMatch
	FuzzDetect
	FuzzNotice
	FuzzAlign
	FuzzMultipleLicences
	FuzzFormatters
	FuzzTableLayout
)

# Targets that share one loaded licence database (~100 MB). FuzzDetect
# loads its own through the Detector, so it counts twice.
GUESS_TARGETS=" FuzzMatch FuzzDetect FuzzNotice FuzzMultipleLicences "

run_target() {
	local target=$1
	if [[ $GUESS_TARGETS == *" $target "* ]]; then
		if ! command -v free >/dev/null 2>&1; then
			# macOS and other systems without procps have no free(1).
			echo "warning: 'free' not found, skipping the memory check for $target" >&2
		else
			local avail
			avail=$(free --mebi | awk '/^Mem:/ {print $7}')
			if (( avail < 2048 )); then
				echo "refusing to fuzz $target: only ${avail} MiB available, need 2048 MiB" >&2
				exit 1
			fi
		fi
	fi
	echo "== $target for ${SECS}s"
	go test -tags fuzz ./internal/detect/ -run '^$' -parallel=2 -fuzz "^${target}\$" -fuzztime "${SECS}s" -count=1
	echo "== $target done"
}

for t in "${TARGETS[@]}"; do
	run_target "$t"
done

echo "all ${#TARGETS[@]} targets fuzzed for ${SECS}s each"
