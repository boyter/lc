# The licence database

`build_database.go` builds `licence_database.json` from the SPDX JSON
files under `licenses/`, the extra MIT and BSD-3-Clause samples in
`mit_extra.go` and `bsd_extra.go`, and each licence's
`standardLicenseTemplate`. Run it with `./generate_database.sh` from the
repository root, which then copies the result to
`processor/licence_database.json`, where `processor/licence_data.go`
embeds it.

What the matcher needs is all here, cleaned by the same processor code
detection runs on files, so the two never disagree:

- per text: the cleaned words, a harmless mark and a heading mark per
  word (packed into one string), and the ranges the template marks
  optional;
- per record: the ngrams (word windows of 3 to 6 words) that no other
  record's text holds, placeholder ngrams left out, spread over the sizes
  and the length of the text, up to 300 a record.

A ngram is unique when it appears in every text of its record and in no
other record's text.
