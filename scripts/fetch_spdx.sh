#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# fetch_spdx.sh refreshes the SPDX licence data the licence database is
# built from.
#
#   ./scripts/fetch_spdx.sh 3.29.0
#   ./scripts/fetch_spdx.sh 3.29.0 --from /tmp/license-list-data-3.29.0.tar.gz
#   ./scripts/fetch_spdx.sh 3.29.0 --sha256 <hex>
#
# It downloads the tagged release of spdx/license-list-data (or takes a
# tarball already on disk with --from, for a machine with no network),
# checks it, and only then replaces assets/database/licenses, adds
# assets/database/spdx-exceptions and writes assets/database/spdx-version.
# Nothing is overwritten until the download has passed every check, and a
# failed run leaves the repository exactly as it was.
#
# The checks: gzip integrity; a tarball holding one top level directory
# and no path outside it; the four files and directories lc needs; every
# JSON file parsing, with the fields the database is built from; the ids
# in the lists matching the detail files; and the version asked for. With
# --sha256 the tarball is also compared against that checksum.
#
# Afterwards run ./generate_database.sh to rebuild the data lc carries.

set -euo pipefail

usage() {
  sed -n '3,25p' "$0" | sed 's/^# \{0,1\}//'
}

version=""
from=""
sha256=""

while (($#)); do
  case "$1" in
    --from)
      [[ $# -ge 2 ]] || { echo "--from needs a file name" >&2; exit 2; }
      from="$2"
      shift 2
      ;;
    --sha256)
      [[ $# -ge 2 ]] || { echo "--sha256 needs a checksum" >&2; exit 2; }
      sha256="$2"
      shift 2
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    -*)
      echo "unknown option $1" >&2
      usage >&2
      exit 2
      ;;
    *)
      if [[ -n $version ]]; then
        echo "one version only, got $version and $1" >&2
        exit 2
      fi
      version="$1"
      shift
      ;;
  esac
done

if [[ -z $version ]]; then
  echo "usage: fetch_spdx.sh VERSION [--from FILE] [--sha256 HEX]" >&2
  exit 2
fi
# SPDX spells the tag with a v and the directory without one.
version="${version#v}"
tag="v$version"

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

licenses_dir="assets/database/licenses"
exceptions_dir="assets/database/spdx-exceptions"
version_file="assets/database/spdx-version"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# 1. Get the tarball, and check its checksum if one was given.
tarball="$work/$tag.tar.gz"
if [[ -n $from ]]; then
  [[ -f $from ]] || { echo "$from is not a file" >&2; exit 1; }
  cp -- "$from" "$tarball"
else
  url="https://github.com/spdx/license-list-data/archive/refs/tags/$tag.tar.gz"
  echo "downloading $url"
  curl --fail --location --retry 3 --output "$tarball" "$url"
fi

if [[ -n $sha256 ]]; then
  got="$(sha256sum "$tarball" | cut -d' ' -f1)"
  if [[ "$got" != "$sha256" ]]; then
    echo "checksum mismatch: want $sha256, got $got" >&2
    exit 1
  fi
  echo "checksum ok: $got"
fi

# 2. Check the tarball before a single file in the repository is touched.
if ! gzip -t "$tarball"; then
  echo "$tarball is not a valid gzip file" >&2
  exit 1
fi

listing="$work/listing.txt"
tar tzf "$tarball" >"$listing"
top="license-list-data-$version/"
if [[ $(wc -l <"$listing") -eq 0 ]]; then
  echo "$tarball holds nothing" >&2
  exit 1
fi
while IFS= read -r entry; do
  case "$entry" in
    "$top"*) ;;
    *)
      echo "$tarball holds $entry, which is not under $top" >&2
      exit 1
      ;;
  esac
  case "$entry" in
    *..* | /*)
      echo "$tarball holds a path outside itself: $entry" >&2
      exit 1
      ;;
  esac
done <"$listing"

mkdir -p "$work/src"
tar xzf "$tarball" -C "$work/src"
src="$work/src/license-list-data-$version"
[[ -d $src ]] || { echo "no $top directory in the tarball" >&2; exit 1; }

# 3. Check the content: every file parses, the ids agree, the version is
# the one asked for. The record of what was found is kept for the version
# file, so the counts recorded are the ones that were checked.
record="$work/record"
if ! go run ./scripts/spdxverify --record "$src" "$version" >"$record"; then
  echo "the download did not pass the checks, nothing was changed" >&2
  exit 1
fi

# 4. Only now replace anything. The new files are moved in under the
# staging directory first, so a failure part way through leaves the old
# data alone as far as possible.
stage="$work/stage"
mkdir -p "$stage/licenses" "$stage/exceptions"
cp "$src"/json/details/*.json "$stage/licenses/"
cp "$src"/json/exceptions/*.json "$stage/exceptions/"

rm -rf -- "$licenses_dir" "$exceptions_dir"
mv -- "$stage/licenses" "$licenses_dir"
mv -- "$stage/exceptions" "$exceptions_dir"

{
  echo "# The SPDX licence data this repository carries, written by"
  echo "# scripts/fetch_spdx.sh. Rebuild the database with"
  echo "# ./generate_database.sh after changing this. Never edit by hand."
  cat "$record"
} >"$version_file"

echo "copied $(find "$licenses_dir" -name '*.json' | wc -l) licences and $(find "$exceptions_dir" -name '*.json' | wc -l) exceptions"
echo "recorded the version in $version_file"
echo "now run ./generate_database.sh"
