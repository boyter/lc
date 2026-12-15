#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# spdxcheck.sh validates lc's SPDX output, -f spdx and -f spdx-json,
# with the official SPDX tools (plan 4.8). The pinned tools live in a
# Docker image built from scripts/spdxcheck/Dockerfile, so nothing is
# installed on the host: only docker build touches the network, and the
# validator container runs read-only with --network none. The image
# holds the tools only: checks.py and the exception id list are
# bind-mounted at run time (the list is generated from lc itself), so
# neither an edit to a check nor a refreshed licence list needs a
# rebuild.
#
# Run by hand before a release, like ./race.sh and ./fuzz.sh, and from
# check.sh, which runs it when docker is found. Without docker the
# script says so and exits 0, so a machine without it never fails.
#
# Inputs (a fixed set, so results repeat): lc's own repo, a sample of the
# v1x corpus and of the go-license-detector dataset, the made-up edge
# cases under a temporary directory, and the library-caller documents.
# The corpus and dataset live outside the repo; when they are not on
# this machine (CI, a fresh checkout) the script falls back to the
# in-repo inputs and says which inputs it used. One line per input and
# check; any failure exits 1.

set -euo pipefail

cd "$(dirname "$0")/.."

# Bump the tag whenever the image contents change; the tools, their
# pins and the schema decide the tag, not the checks.
IMAGE="lc-spdxcheck:2.0.0"
CORPUS="${SPDXCHECK_CORPUS:-../v1x/corpus}"
DATASET="${SPDXCHECK_DATASET:-../dataset}"
CORPUS_SAMPLE=(1 42 100 1000)
DATASET_SAMPLE=(backbone cheerio)

if ! command -v docker >/dev/null 2>&1; then
  echo "spdxcheck: docker not found, skipped"
  exit 0
fi

step() { echo "==> $*"; }

BUILD="$(mktemp -d)"
trap 'rm -rf "$BUILD"' EXIT
WORK="$BUILD/work"
mkdir -p "$WORK/docs" "$WORK/inputs"

step "building lc"
go build -o "$BUILD/lc" .

step "preparing inputs"
# The inputs actually used, printed below so every run says what it
# checked. Starts with the repo; the corpus, dataset and the fallback
# add to it as they are found.
inputs_used=(repo)
missing=()

# lc's own repo (plan 4.2's done when), minus .git: the scan obeys the
# repo's .ignore, so vendor and the generated data stay out.
cp -a . "$WORK/inputs/repo"
rm -rf "$WORK/inputs/repo/.git"

for id in "${CORPUS_SAMPLE[@]}"; do
  src="$CORPUS/$id"
  if [[ -d "$src" ]]; then
    cp -a "$src" "$WORK/inputs/corpus-$id"
    inputs_used+=("corpus-$id")
  else
    missing+=("$src")
  fi
done
for name in "${DATASET_SAMPLE[@]}"; do
  src="$DATASET/$name"
  if [[ -d "$src" ]]; then
    cp -a "$src" "$WORK/inputs/dataset-$name"
    inputs_used+=("dataset-$name")
  else
    missing+=("$src")
  fi
done
# The corpus and dataset live outside the repo, so CI and other machines
# fall back to the in-repo inputs: the repo itself, the detect testdata
# and the generated edge cases below.
if ((${#missing[@]})); then
  echo "spdxcheck: not found, using in-repo inputs instead: ${missing[*]}"
  cp -a internal/detect/testdata "$WORK/inputs/testdata"
  inputs_used+=(testdata)
fi
# The made-up edge cases, under the temporary directory, and the
# library-caller documents (NewFormatter with an empty FormatOptions).
go run ./scripts/spdxcheck/gen inputs "$WORK" licence_database.json
go run ./scripts/spdxcheck/gen library "$WORK"

# The full list of what this run checks, so the output says which
# inputs were used: the copied inputs above, then the edge cases, the
# max-size run and the library caller.
echo "spdxcheck: inputs used: ${inputs_used[*]} unknown-id with-exception \
expressions empty binary weird-names inherit licenseref gnu-pair unreadable \
maxsize library"

# run_lc NAME [lc flags...] : both formats of one input. An input may
# list files lc cannot read, so its exit code is checked, not ignored.
run_lc() {
  local name="$1" want="$2"
  shift 2
  local code=0
  "$BUILD/lc" -f spdx "$@" -o "$WORK/docs/$name.spdx" "$WORK/inputs/$name" || code=$?
  if [[ "$code" != "$want" ]]; then
    echo "spdxcheck: lc -f spdx on $name exited $code, want $want" >&2
    exit 1
  fi
  code=0
  "$BUILD/lc" -f spdx-json "$@" -o "$WORK/docs/$name.spdx.json" "$WORK/inputs/$name" || code=$?
  if [[ "$code" != "$want" ]]; then
    echo "spdxcheck: lc -f spdx-json on $name exited $code, want $want" >&2
    exit 1
  fi
}

for name in "${inputs_used[@]}"; do
  run_lc "$name" 0
done
for name in unknown-id with-exception expressions empty \
            binary weird-names inherit licenseref gnu-pair; do
  run_lc "$name" 0
done
# The unreadable file makes lc exit 1, and --max-size cuts big.txt.
run_lc unreadable 1
run_lc maxsize 0 --max-size 1000
# --no-inherit over the same tree, to prove it changes no document:
# both runs scan inputs/inherit, so only the flag differs, and
# inherit-base holds the run without it.
"$BUILD/lc" -f spdx --no-inherit -o "$WORK/docs/inherit.spdx" "$WORK/inputs/inherit"
"$BUILD/lc" -f spdx-json --no-inherit -o "$WORK/docs/inherit.spdx.json" "$WORK/inputs/inherit"
"$BUILD/lc" -f spdx -o "$WORK/docs/inherit-base.spdx" "$WORK/inputs/inherit"
"$BUILD/lc" -f spdx-json -o "$WORK/docs/inherit-base.spdx.json" "$WORK/inputs/inherit"

step "writing the exception id list lc knows"
# Generated from lc at run time, so it cannot go stale when the SPDX
# data is refreshed; checks.py rejects an exception id with it.
go run ./scripts/spdxcheck/gen exceptions "$WORK"

step "building $IMAGE if missing (the only network step)"
if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
  docker build -t "$IMAGE" scripts/spdxcheck
fi

step "running the validators (read-only, no network)"
docker run --rm --network none \
  -v "$WORK":/work:ro \
  -v "$PWD/scripts/spdxcheck/checks.py":/opt/spdxcheck.py:ro \
  -v "$WORK/exception_ids.txt":/opt/exception_ids.txt:ro \
  "$IMAGE" \
  python3 /opt/spdxcheck.py /work
