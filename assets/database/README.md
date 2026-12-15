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

## The licences that are not in the SPDX list

`licenseref/` holds the licences lc carries that are **not** in
[spdx/license-list-data](https://github.com/spdx/license-list-data), one
JSON file each, in the shape an SPDX licence file has plus one field of
lc's own:

    {
      "licenseId": "LicenseRef-scancode-amazon-sl",
      "name": "Amazon Software License",
      "isDeprecatedLicenseId": false,
      "licenseText": "...the whole licence, verbatim...",
      "sourceUrl": "https://github.com/aws-amplify/aws-sdk-android/blob/main/LICENSE.AMAZON.txt"
    }

`sourceUrl` names where the text was taken from; a licence lc carries
itself has to say. `loadLicenseRefs` in `licenseref.go` reads them and
refuses the build on anything it cannot carry: an id that is not a
`LicenseRef-` reference, no name, no text, no source, a licence marked
deprecated (SPDX retires none of lc's own), or one id in two files. An
empty folder is no licences and no error.

They are kept apart from `licenses/` on purpose: that folder is a release
and `scripts/fetch_spdx.sh` replaces it whole, so a refresh of the SPDX
data never touches these. They are read as licence records like any other
and baked into the database the same way, and their ids join the id list
the generator writes, so `SPDX-License-Identifier: LicenseRef-...` is read
as a known id.

An SPDX document has to declare every `LicenseRef-` reference it uses with
a name and a text, so the builder also writes
`internal/detect/licenseref_data.go`, holding each one's name and whole
text for the SPDX writers (`spdxLicenseRefMapper.extractedLicences`) to
declare.

Adding a licence is a new file here, then `./generate_database.sh`.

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
  release the texts come from;
- `internal/detect/licenseref_data.go`, the name and whole text of every
  licence under `licenseref/`, for the SPDX documents to declare.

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
