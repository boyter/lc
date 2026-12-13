# How it works

This document explains what `lc` checks and how it decides. It replaces the
old `NOTES.md` (detection rules, still current) and `what-we-look-at.md`
(described 1.3; kept below as history).

## Which file gets which detection

The file name alone is not enough: it catches source code (`bsd_socket.c`,
`legal.go`) and Java names (`org.apache.commons.lang.txt`). So every file
is put into one of four kinds (`processor/filekind.go`):

- **KindLicence**: a licence name with no extension or a plain-text one:
  `.md` `.markdown` `.txt` `.text` `.rst` `.html` `.htm` `.adoc` `.old`
  `.orig`, digits only (`LICENSE-2.0`), or an extension that is itself a
  licence name (`LICENSE.MIT`, `LICENSE.BSD-3-Clause`, `COPYING.LESSER`,
  `GPL-3.0`). Matched against the licence texts.
- **KindLicenceSource**: a licence name with any other extension
  (`license.go`, `bsd_socket.c`). Its first comment block is matched
  against the short notices.
- **KindReadme**: a README in any plain-text form (`README`, `README.md`,
  `readme.txt`). The whole file is matched against the texts and the
  notices, then its names are read.
- **KindOther**: everything else.

The name test itself looks for, in any letter case:

    "li[cs]en[cs]e(s?)", "legal", "copy(left|right|ing)", "unlicense",
    "notice(s?)", "l?gpl([-_ v]?)(\\d\\.?\\d)?", "bsd", "mit", "apache"

A licence word with a version glued straight onto it also counts, with no
dash or dot between: `COPYINGv2`, `LICENSEv3`, `COPYING2`. The suffix has
to start with a "v" and a digit or with a digit, and the licence word has
to be at the start of the name, so `permits.txt` is not a licence file
because it holds "mit".

A name like `licence` or `copying` is highly likely to hold a licence but
says nothing about which, and it may hold several (`COPYING` files that
bundle MIT and others). Names with more than two dots are allowed, so
`LICENSE-2.0.1.txt` counts; for such names the licence word must be at the
start of the name, which keeps out the Java names the old two-dot rule was
there for.

## What runs on each file

1. **Every kind, SPDX lines first.** A valid `SPDX-License-Identifier:`
   line, not malformed and holding a known id, is the answer `lc` can be
   certain of, so only those ids are reported and no text matching runs.

        // SPDX-License-Identifier: MIT OR Unlicense

2. **Licence files** are matched against the licence texts. A file that
   confirms no text at all
   is then matched against the short notices; a licence stated without its
   whole text answers as a notice at most 90. Real licence files that
   cannot be identified still show as unidentified.
3. **Notices also run on the other kinds**, where a licence is more likely
   to be stated than written out. A source file gives its first comment
   block: matched against the notice samples of the database, the standard
   headers and the short phrases derived from the texts of the licences
   without one, at most 90; a block big enough to hold a whole licence is
   also run through the texts. A README is scanned whole: texts and
   notices at most 60 first, then the bare names a README states
   ("License: MIT") at most 40. A README is inherited from only when its
   folder holds no licence file, so a `LICENSE` in the folder always
   wins.

A licence file that holds none of a licence's text but names it, and is
short enough to be a notice of one licence rather than a page about them,
answers with that licence at the same low confidence, marked `named`.

Everything a notice finds is marked as such: `notice`, `notice in
README`, `named in README` or `named`. The leftovers rule and the
whole-sentence veto apply to notices as they do to texts: a notice inside
the text of another licence, or one that names a different version than
the file does, answers nothing.

## Matching

Licence texts are matched by aligned span, not by keywords: each record in
the database holds its cleaned words plus the ranges the SPDX template
marks optional, and a match must align over enough of the text to be
confirmed. A file can hold several licences: the best match is taken out
and the rest is tried again, and a second licence counts only if it covers
different text. That is what keeps the old MIT-as-JSON false positive
away: JSON's text is mostly MIT's, but a real MIT file leaves nothing that
only JSON explains.

The licence data itself is SPDX licence list data: `assets/database` holds
the release lc carries, `assets/database/spdx-version` records which, and
`lc --version` prints it. Ids SPDX has retired are kept so their texts are
still found, but they answer with the current id of the same licence.

## Inheritance

A file that states no licence may inherit the licence of the nearest
identified licence file in its own folder or a parent folder, never above
the directory being scanned. If the nearest licence file could not be
identified, nothing is inherited rather than looking further up. Stated and
inherited licences are always kept apart; the table shows inheritance only
with `--inherit`, JSON and CSV always carry it.

## History: how 1.3 worked

This is the old `what-we-look-at.md`, which describes 1.3.1 and is kept
for reference only; the rules above are what 2.0 does.

`lc` compared files against the licence list supplied by
[SPDX](https://spdx.org/). Command line arguments were checked for files
or folders; for a folder, the whole folder was first scanned for files
whose name contained license, copying or readme (configurable with
`--licensefiles`), for example `LICENSE`, `LICENCE`, `license.md`,
`COPYING.txt`, `LICENSE-MIT`, `COPYRIGHT`, `UNLICENSE`, `README.md`.
These were potential root licences under which all other files would be
marked, with the check repeated in every folder and only the nearest root
licences counting.

A candidate licence file was checked against a list of unique n-grams; any
n-gram hit led to a vector space comparison of each licence, and a match
over the confidence value (85% by default) was a match. If nothing was
found that way, the file was checked against all licences by fuzzy
matching, which looked only at the top portion of the file. Matches were
sorted and the most likely one returned, so a licence file was considered
to hold only a single declared licence.

Individual files were also scanned for `SPDX-License-Identifier:` lines,
which took precedence over fuzzy matching but had to name a known SPDX
licence. The final answer combined the SPDX identifier if present, a fuzzy
match over the confidence value, and the root licence(s), with multiple
matches combined as an `AND`. For example:

```
Directory              File               License                        Confidence  Size
./examples/identifier  has_identifier.py  (MIT OR GPL-3.0+) AND GPL-2.0  100.00%     428B
```

The root licences were MIT and GPL-3.0+; the file itself carried a
GPL-2.0 identifier, so the answer was `(MIT OR GPL-3.0+) AND GPL-2.0`, per
the SPDX specification. `lc` did not say whether a project complied with
any licence. Licences were fuzzy matched, so a fork of a licence could be
a false positive, and licences missing from the SPDX data could be missed.
