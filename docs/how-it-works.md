# How it works

This document explains what `lc` checks and how it decides. It replaces the
old `NOTES.md` (detection rules, still current) and `what-we-look-at.md`
(described 1.3; kept below as history).

## Which files are read

Directories are walked with `.git`, `.hg` and `.svn` always skipped, and
`.gitignore` and `.ignore` rules obeyed unless `--no-gitignore` or
`--no-ignore` says otherwise. Anything not named on the command line is
reached by the walk; a path named directly is always scanned.

A symlink to a file inside the tree is followed and read like the file it
points at. Broken links, links in a loop, and links `lc` cannot follow —
such as a link to a directory found inside a walk — are never opened:
they are listed as not regular files, counted in the counts line and left
out of every format's rows.

## Which file gets which detection

The file name alone is not enough: it catches source code (`bsd_socket.c`,
`legal.go`) and Java names (`org.apache.commons.lang.txt`). So every file
is put into one of four kinds (`internal/detect/filekind.go`):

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
- **KindOther**: everything else. A whole licence text in a file with
  another name (`MITFULL.txt`, `docs/licensing.md`) is not matched as a
  licence text, only its first comment block for notices: a document
  quoting licences is far more often about them than under them, and
  measured on 958 real projects, matching such files changed one answer.

The name test itself asks three questions of the name, in any letter
case, with the name split into words at the dash, dot, underscore and
space. A name answers to any one of them and is a licence name:

- One of its words, anywhere, is a licence FILE word: "license",
  "licence" or either plural, "copying", "copyright", "copyleft",
  "unlicense" or "legal". `LICENSE`, `LICENSE-MIT`, `MIT-LICENSE`,
  `COPYING.LESSER`, `COMM-LICENSE`, `LOGO_LICENSE.md`,
  `hppc-LICENSE-ASL.txt` and `MIT and GPL2 licenses.md` all count.
- It starts with "notice" or "notices": `NOTICE`, `NOTICE.txt`,
  `NOTICES.md`. So does a third-party notices file in any of its
  spellings — `third-party-notices`, `thirdpartynotices`,
  `third_party_notices` — with any extension. A notice held behind
  another word, `important-notices.txt`, does not count.
- It starts with a licence word or an SPDX licence id — "mit", "bsd",
  "apache", "gpl", "lgpl", "agpl" — optionally after a first word
  "gnu": `gpl-3.0.txt`, `LGPL-2.1.txt`, `apache-2.0.txt`, `MIT.txt`,
  `BSD-grpc.txt`, `GNU-AGPL-3.0.txt`.

A licence word with a version glued straight onto it, no dash or dot
between, also counts: `COPYINGv2`, `LICENSEv3`, `COPYING2`. The glued
suffix has to start with a "v" and a digit or with a digit, and the
licence word has to be at the start of the name, so `permits.txt` is not
a licence file because it holds "mit".

What no rule reaches: a licence word held as the extension or behind
another word — `Dockerfile.apache` (apache is only its extension),
`org.apache.commons.lang.txt`, `foo-mit-bar.txt`, `flock_bsd.go` — and
"notices" that is not the first word. A name like `licence` or `copying`
is highly likely to hold a licence but says nothing about which, and it
may hold several (`COPYING` files that bundle MIT and others).

Which of the two licence kinds a licence name becomes is decided by its
extension alone, as it always has been: `LICENSE.apache` and
`LICENSE.MIT` hold plain text and are matched against the licence texts,
while `bsd_socket.c`, `apache-config.php` and `license.go` are sources
whose first comment block is checked for notices.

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

A licence file that holds none of a licence's text but names it ("This
project is released under the MIT license"), and is short enough to be a
notice of one licence rather than a page about them, answers with that
licence at a reduced confidence, marked `named`. A file that only names
licences in the long run is left alone.

A licence file nothing was found in is not always unidentified. When one
paragraph of it reserves all rights and grants nothing — "all rights
reserved" beside "proprietary", "confidential", "unauthorized copying",
"may not be copied / reproduced / distributed / used", "without the prior
written permission" and the rest — it answers `LicenseRef-scancode-proprietary-
license`, ScanCode's id, at 100, marked `Proprietary`, on the lines of that
paragraph (plan 5.2, item 4). Both halves have to sit in the one paragraph:
"may not be used" is the Apache-2.0 endorsement clause and "All Rights
Reserved" the CMU copyright line, and a file-wide test called a cut Net-SNMP
text proprietary. A file too short to hold both halves — at most fifty words,
holding nothing but the reservation and no word for a grant — matches on the
reservation alone: a licence file that only reserves rights is proprietary,
"that indicates there is one to look for" (Ben, 2026-12-15). The rule runs on licence-named files only, and only when
no licence, notice, name or SPDX line was found, because "all rights
reserved" sits in the copyright line of nearly every BSD and MIT file, where
the licence is found all the same. lc carries no text for the id, there
being no licence to carry, so the SPDX writers declare it as "Proprietary
license" with a text saying what lc found.

Everything a notice finds is marked as such: `notice`, `notice in
README`, `named in README` or `named`. The leftovers rule and the
whole-sentence veto apply to notices as they do to texts: a notice inside
the text of another licence, or one that names a different version than
the file does, answers nothing.

## Matching

Licence texts are matched by aligned span, not by keywords. Each record in
the database holds its cleaned words plus the ranges the SPDX
`standardLicenseTemplate` marks optional, and a match is confirmed only
when the licence's words are found in order on one diagonal of the file's
words. A whole run of words the span does not explain, or of licence words
missing from it, rules the licence out. A licence with its end missing
still counts when everything present matches and at least 60% of it is
there.

A file can hold several licences: the best match is taken out and the rest
is tried again, and a second licence counts only if it covers different
text. That is what keeps the old MIT-as-JSON false positive away: JSON's
text is mostly MIT's, but a real MIT file leaves nothing that only JSON
explains. A span may run a little past its own licence into the next one
and hide it; that tail is kept for the next round, so a GPL-2.0 file with
an MIT section after it reports both. A short licence is never hidden
behind a long one by the ranking either: spans are weighed for their size,
and a rival vetoes only when it covers at least 90% as much.

A record whose unique phrases are not in the file is not dropped at once
when its word coverage is at the top and nothing ties it: real files often
leave out the title lines the phrases came from, which is how font
licences were being missed. A tie stays a miss.

### Licences that are near copies of each other

Several licences are one text with a small difference, so the matcher has
rules that refuse to guess:

- A candidate whose text is a near copy of a rival's — 90% of its words
  sit in the rival's, and it is no longer than the rival's — answers only
  when the file holds the words that set it apart: the runs of its text
  the rival's text lacks. When it does not, the rival answers if the file
  holds one of the rival's own, and nothing answers when it holds none.
- When a file stops before the part that tells two near-identical licences
  apart, the shorter licence fits the head of the longer one and nothing
  else decides it, so lc answers nothing for that span.
- Identical texts answer the base id. `MPL-2.0-no-copyleft-exception` has
  exactly `MPL-2.0`'s text, so a file gets `MPL-2.0` unless it carries the
  words of the other name outside the licence text.

The same care goes into naming a licence:

- A licence text says neither "only" nor "or later", so a text match for
  one of those licences carries BOTH ids, `-only` first:
  `["GPL-2.0-only", "GPL-2.0-or-later"]`. The table shows the version with
  no suffix, `GPL-2.0`, and the `--wide` Note column says "only or later
  not stated". One id answers when the file says which it is: a file whose
  own prose grants a later version of the licence lc found — the same
  family (Lesser, Affero, Free Documentation or plain GPL) and the same
  version — answers `-or-later` alone, and so does a notice or an SPDX
  line, which keeps reporting exactly what it states. "GPL version 3 or any
  later version" in an AGPL-3.0 file does not make it
  `AGPL-3.0-or-later`: the grant has to be of the licence found.
- A licence whose template marks most of its text optional — the LGPL v3
  text carries the whole GPL v3 inside one optional block — is also baked
  as the part before that block, so a `COPYING.LESSER` file holding only
  the LGPL part still answers `LGPL-3.0-only`.

### Bundles

A `NOTICE` file, or a `COPYING` file, may hold licence texts and the
notice of the code they cover. When the texts leave a large part of the
file unexplained, a notice that names its own licence stands beside them
and both are reported; when the texts explain the file, a notice inside
them is only a guess at the text and is refused. A header that names a
licence family the file's own text contradicts is refused too: LGPL-3.0
has no standard header of its own, and its notice was being answered with
the GPL-3.0 header.

## The licence data

The data is SPDX licence list data: `assets/database` holds the release lc
carries (list 3.29.0, 740 licences), `assets/database/spdx-version`
records which, and `lc --version` prints it. Ids SPDX has retired are kept
so their texts are still found, but they answer with the current id of the
same licence. A text whose template is mostly optional is baked twice,
whole and without the optional block, so a file that stops before the
block is still proposed.

## Inheritance

A file that states no licence may inherit the licence of the nearest
identified licence file in its own folder or a parent folder, never above
the directory being scanned. If the nearest licence file could not be
identified, nothing is inherited rather than looking further up: a licence
file nearer the file usually governs it alone (vendored code, a separate
component), and one lc cannot read may say anything, so guessing the
licence further up could give a wrong answer. A licence-named file with no
words in it is not a licence file and never blocks. Dual licensing is
reported only where it is stated, never inferred from nesting. Stated and
inherited licences are always kept apart; every format shows inheritance
except the SPDX ones, and the tables hide it with `--no-inherit`, which
JSON and CSV ignore. The `spdx` and `spdx-json` output does not change
with `--no-inherit`: an SPDX document records only what each file itself
shows.

A folder answers one licence per licence, however many of its licence
files state it: matches carrying the same ids and exceptions are one
licence, and the strongest evidence is the one kept — an SPDX line, then a
full text, then a vector or ambiguous match, then a notice — so a LICENSE
holding the Apache-2.0 text and a NOTICE naming it are Apache-2.0 once,
with the path of the kept evidence in `inherited_from`. A bare GNU pair
folds into the id another file of the same folder states: the folder then
answers the stated id alone, which is what makes Drupal — a bare GPL v2
LICENSE.txt and a COPYRIGHT.txt saying "any later version" —
GPL-2.0-or-later, while a folder that states both ids has nothing to
choose between and keeps all three. Every piece of the evidence stays in
JSON's `inherited`.

## The lines of a match

Every match in the JSON and CSV output carries the 1-based, inclusive
lines of the file it was found on: `start_line` and `end_line` in JSON,
two columns of the same names in CSV.

- An SPDX match is the line its `SPDX-License-Identifier:` marker sits
  on, so `start_line` and `end_line` are that one line.
- A licence text match is the first and last line of the span the text
  was aligned onto; a notice match, including a notice inside a comment,
  is the first and last line of the notice itself.
- A licence named in prose is the line or lines of the words that name
  it.
- Inherited matches carry no lines: they were found in the licence file
  they come from, not in the file inheriting them.

The lines are of the content lc read: for a file cut by `--max-size`, the
cut part. An `SPDX-License-Identifier:` line that runs into the cut, the
last line read with no line ending after it, is a fragment and is ignored
rather than answered; expressions on complete lines before the cut still
count. SPDX 2.3 has no per-file line range, so the `spdx` and
`spdx-json` output carries none of these.

## The table

The default table is 79 columns wide, rules included, like `scc`'s: a rule
above and below the header and one at the end, the confidence always the
rightmost column, right-aligned to one decimal so every header and row
ends at column 79, and every column is a fixed width that never moves
from run to run: Path 47, Licence 18, Confidence 10, two-space gaps,
the path taking the width that is left. Long paths are shortened from
the front with `~` while keeping the file name; a licence id longer
than its 18-column cell is cut at the end with `~` as its last
character, the start of the id being the informative part. The
default table has no Note column; the notes, `notice`, `named`, `README`,
`inh.`, `short`, `unknown`, `malformed` and the rest, are shown by
`--wide` only.

A licence file nothing was identified in prints "unidentified" as its
licence, not as a note. Every checked file gets a row: one holding
nothing prints its path with the Licence and Confidence cells left
blank, never "-" or NOASSERTION, so a scan without licences still lists
what it checked.

`--wide` prints a fixed 109-column table instead, path, licence, note,
confidence, every column a fixed width - Path 36, Licence 28, Note 32,
Confidence 10 - that never grows, a licence or note wider than its
column cut at the end with `~` and a path shortened from the front only
if it is still too long for its column, every line ending at column
109. `--ci` draws the
rules with ASCII `-` in both widths, for logs that are not UTF-8.
Unless `--no-inherit` is given every inherited licence gets its own row: the id in the
Licence column with the confidence blank, and the path of the licence
file as the note in the wide table only. A file with SPDX expressions
gets one row per distinct expression text. Unreadable, binary and
not-regular files were not checked and get no row. The line at the end says how many files
were checked and what became of them: how many have a licence and how
many have none, with a clause for the licence files nothing was
identified in, the files that only inherited one (unless `--no-inherit` hides them), the files
cut short, the binary files skipped, the unreadable files and the not
regular files. The line is wrapped at ", " boundaries inside the rules
when it is wider than the table.

## Failures, panics and stopping

A file that cannot be read is that file's error: the path and the message
go to stderr, the other files carry on, and the exit code is 1.

A panic inside one file's detection is a bug in lc, not a bad file. It is
turned into an `InternalPanicError` that carries the panic value and the
stack and matches `errors.Is(err, ErrInternal)`. That file's result
carries it, so it is printed like any other failure, and `Scan` returns an
error matching `ErrInternal` too, so a caller that only checks the
returned error still sees the failure. One bad file does not stop the
scan.

The scan takes a `context.Context`. Ctrl-C or SIGTERM cancels it: the walk
stops, files still waiting in the queue are dropped rather than detected,
the queue is drained, nothing is emitted and `Scan` returns
`context.Canceled`. `lc` prints "Error: interrupted" on stderr and exits 1. A
second Ctrl-C kills the process at once.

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
