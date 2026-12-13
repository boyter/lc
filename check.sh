#!/usr/bin/env bash
#
# Runs every check on the code: formatting, vet (including the fuzz code
# built with -tags fuzz), lint, tests, SPDX output validation (when
# docker is found) and builds for all supported platforms. Exits
# non-zero on the first failure. The race detector and
# the fuzz targets are NOT part of this: run them by hand with ./race.sh
# and ./fuzz.sh.

set -euo pipefail

if [[ -t 1 ]]; then
  YELLOW='\033[0;33m'
  GREEN='\033[0;32m'
  RED='\033[0;31m'
  NC='\033[0m'
else
  YELLOW=''
  GREEN=''
  RED=''
  NC=''
fi

step() { echo -e "${YELLOW}==> $*${NC}"; }
good() { echo -e "${GREEN}OK:${NC} $*"; }
bad() {
  echo -e "${RED}FAILED:${NC} $*" >&2
  exit 1
}

# Build output goes to a temporary directory removed on exit, success or not.
BUILD_DIR="$(mktemp -d)"
trap 'rm -rf "$BUILD_DIR"' EXIT

# 1. Formatting. Our own Go files, never vendor.
step "checking formatting"
mapfile -t unformatted < <(
  find . -name '*.go' \
    -not -path './vendor/*' \
    -print0 | xargs -0 gofmt -s -l
)
if ((${#unformatted[@]})); then
  printf '%s\n' "${unformatted[@]}"
  bad "these files are not gofmt clean, run: gofmt -s -w"
fi
good "formatting"

# 2. Vet, including the fuzz code so it cannot rot.
step "go vet"
go vet ./... || bad "go vet"
go vet -tags fuzz ./... || bad "go vet -tags fuzz"
good "go vet"

# 3. Lint.
step "golangci-lint"
if ! command -v golangci-lint >/dev/null 2>&1; then
  bad "golangci-lint is not installed, see https://golangci-lint.io"
fi
golangci-lint run || bad "golangci-lint"
good "golangci-lint"

# 4. Tests. The race detector runs by hand with ./race.sh.
step "go test"
go test ./... || bad "go test"
good "go test"

# 5. Accuracy. Spdx and negative in full, every 4th changed case (the same
# sample the baseline was saved with), compared against the saved counts.
step "accuracy"
go build -o "$BUILD_DIR/accuracy" ./assets/accuracy || bad "build accuracy"
"$BUILD_DIR/accuracy" --set spdx --set changed --set negative --sample 4 \
  --check assets/accuracy/baseline.json || bad "accuracy dropped"
good "accuracy"

# 6. SPDX output, validated with the official tools in a pinned Docker
# image (plan 4.8). The first run builds the image, the only network
# step; later runs reuse it. Never fails for a missing or unanswering
# docker: the step is skipped with a clear line instead.
step "spdx"
if ! command -v docker >/dev/null 2>&1; then
  echo "SKIPPED: spdx (docker not found)"
elif ! docker info >/dev/null 2>&1; then
  echo "SKIPPED: spdx (docker daemon not answering)"
else
  echo "   note: the first run builds the validator image; later runs reuse it"
  spdx_start=$SECONDS
  ./scripts/spdxcheck.sh || bad "spdxcheck"
  good "spdx ($((SECONDS - spdx_start))s)"
fi

# 7. Cross builds.
step "cross builds"
for goos in linux darwin windows; do
  for goarch in amd64 arm64; do
    echo "   $goos/$goarch"
    GOOS="$goos" GOARCH="$goarch" go build -o "$BUILD_DIR/lc-$goos-$goarch" . ||
      bad "build for $goos/$goarch"
  done
done
good "cross builds"

echo -e "${GREEN}================================${NC}"
echo -e "${GREEN}ALL CHECKS PASSED${NC}"
echo -e "${GREEN}================================${NC}"
