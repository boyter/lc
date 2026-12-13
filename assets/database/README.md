# The licence database

## Where the data comes from

`licenses/` is a release of [spdx/license-list-data](https://github.com/spdx/license-list-data)
and `spdx-exceptions/` its exceptions. `spdx-version` records which
release that is. Refresh them with:

    ./scripts/fetch_spdx.sh 3.29.0

which downloads the tagged release, checks it (gzip, the paths, every
file parsing, the ids agreeing with the two list files, the version
asked for) and only then replaces them. Nothing is overwritten before the
download has passed every check. `--from FILE` takes a tarball already on
disk, and `--sha256 HEX` checks the tarball against a checksum.

The checks live in `scripts/spdxverify`, a Go program the script runs on
the staged extraction, so they can be tested.

## Building

`build_database.go` builds the data lc matches with, from the licence
JSON under `licenses/`, the exception JSON under `spdx-exceptions/`, the
version in `spdx-version`, the extra MIT and BSD-3-Clause samples in
`mit_extra.go` and `bsd_extra.go`, and each licence's
`standardLicenseTemplate`. Run it from the repository root with
`./generate_database.sh`, which writes:

- `licence_database.json`, which `go generate` copies to
  `processor/licence_database.json`, where `processor/licence_data.go`
  embeds it;
- `processor/spdx_ids.go`, the SPDX licence and exception id lists the
  detector reads and `lc --version`'s SPDX version. Those used to be
  pasted into the source by hand; they are generated now, from the same
  release the texts come from.

It stops at the first error it meets, so a half built database is never
left behind.

What the matcher needs is all here, cleaned by the same processor code
detection runs on files, so the two never disagree:

- per text: the cleaned words, a harmless mark and a heading mark per
  word (packed into one string), and the ranges the template marks
  optional;
- per record: the ngrams (word windows of 3 to 6 words) that no other
  record's text holds, placeholder ngrams and ngrams holding part of a
  link left out, spread over the sizes and the length of the text, up to
  300 a record.

A ngram is unique when it appears in every text of its record and in no
other record's text. A ngram holding part of a link is left out because
every copy of a licence spells its own links differently: a file may
write an address with spaces, and a ngram taken through one is one no
file need hold.

## Records, and the ids SPDX has retired

Two licences whose texts are identical after cleaning are one record with
both ids, so `GPL-3.0-only` and `GPL-3.0-or-later` answer together and
the record keeps each id's header and name.

A record whose every id SPDX has retired is folded into the record of the
licence its text is, when the two share at least 92% of their 3-word
sequences (`retiredTwinShare`, the figure the matcher's `dupSim` uses).
SPDX keeps the old text of a retired id: `GPL-3.0+` is `GPL-3.0-only`'s
text down to one word, an FSF address. Left as two records, a file
holding that text matches both, they land inside each other's rival
margin and the matcher reports nothing rather than guess, which lost the
whole `GPL-3.0` and `LGPL-3.0` families. Only a record of retired ids is
folded, and only into one that still answers for a current id.
