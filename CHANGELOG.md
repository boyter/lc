# Changelog

There was no changelog before 2.0.0. Versions up to and including 1.3.1
(2018) were dual-licensed under MIT or the UNLICENSE; 2.0.0 is the first
release of the rewrite that began in 2023.

## 2.0.0 (beta)

The whole project, including any code you import from it, is now under the
GNU Affero General Public License v3.0 only. The Go module is
`github.com/boyter/lc/v2`, so install with
`go install github.com/boyter/lc/v2@latest`.

Inherited licences are shown in the tables by default; `--no-inherit` shows only what each file states.

### Detection

- Texts are matched by aligned span instead of keywords: the words of a
  licence are aligned in order onto the file, and a match is confirmed only
  when enough of the licence is really there (plan 2.5).
- A file holding several licences reports every one: the best span is taken
  out and the rest is matched again. A span that runs a little past its
  licence into the next one keeps that tail for the next round, so a
  GPL-2.0 file with an MIT section after it reports both (plan 2.7).
- Licence texts are now SPDX licence list data 3.29.0: 740 licences and 86
  exceptions, where 1.3.1 carried a hand-copied list of an unrecorded
  version. `scripts/fetch_spdx.sh VERSION` downloads, checks and copies in
  a release (plan 4.1).
- A bare text says neither "only" nor "or later", so a text match for one
  of those licences reports both ids, `-only` first: a `COPYING` holding
  the GPL v2 text is `GPL-2.0-only` and `GPL-2.0-or-later`, shown as
  `GPL-2.0` in the table with "only or later not stated" in the `--wide`
  Note column (plan 5.2). One id answers when the file says which it is:
  a file that grants a later version in its own prose, of the same family
  and the same version, answers `-or-later` alone, and a notice or an
  SPDX line keeps reporting exactly what it states, so "GPL version 3 or
  any later version" no longer turns an AGPL-3.0 file into
  `AGPL-3.0-or-later` (plan 2.5).
- Ids whose texts are one and the same answer the base id, the shortest:
  `MPL-2.0` no longer comes with `MPL-2.0-no-copyleft-exception`, and
  `OFL-1.1` with `OFL-1.1-RFN`. Another id answers only when the file
  carries the words that set it apart.
- Ids SPDX has retired are answered by their current id: `GPL-2.0` text
  answers `GPL-2.0-only`. A file whose SPDX line says `GPL-2.0` is still
  reported as it said it (plan 4.1).
- A licence whose template marks most of its text optional is also baked
  without that block, so a file holding only the part before it can be
  matched. The LGPL v3 text carries the whole GPL v3 inside it, and
  `COPYING.LESSER` files still answer `LGPL-3.0-only` (plan 4.1).
- A licence whose text is a near copy of another's answers only when the
  file holds the words that tell it apart. A file that stops before the
  part that tells two near-identical licences apart answers nothing rather
  than guessing (plan 4.1).
- A licence with its end cut off still counts when everything present
  matches and at least 60% of it is there (plan 4.1).
- Short notices and standard headers are recognised where a licence is
  stated without its text: a licence file up to 90%, a source file's first
  comment block up to 90%, a README's notice up to 60% and a bare name in a
  README up to 40%, each marked in the output (plan 2.6).
- A short licence file that holds no text, only a licence's name ("This
  project is released under the MIT license"), answers that name marked
  `named`.
- CC0's human-readable waiver ("To the extent possible under law ...
  has waived all copyright and related or neighboring rights") is notice
  data for `CC0-1.0`, so CC0 READMEs are found.
- In licence files, a licence name written another way — `GNU AGPLv3`,
  `LGPLv2.1`, "version 2.0 of the Apache License" — is read too. In
  READMEs it is not, because there it as often describes a dependency or
  a logo. Nine more real files and four more projects of the
  go-license-detector dataset are right, with no new wrong or extra
  answers.
- A `NOTICE` file that holds licence texts and an Apache notice reports the
  notice beside them: when the texts leave a large part of the file
  unexplained, a notice that names its own licence stands beside them
  instead of being refused as a guess at the text.
- The Amazon Software License is the first licence lc carries that is not
  in the SPDX licence list: its text, taken verbatim from Amazon's own
  copy, answers `LicenseRef-scancode-amazon-sl`. Such licences live in
  `assets/database/licenseref`, one JSON file each, apart from the SPDX
  download, and are built into the database like any other
  (plan 5.2, item 5).
- A licence file lc could not identify is not left blank when one paragraph
  of it reserves all rights and grants nothing: "all rights reserved"
  beside "proprietary", "confidential", "may not be copied" and the rest
  answers `LicenseRef-scancode-proprietary-license`, at 100 and marked
  `Proprietary`, on the lines of that paragraph. Only licence-named files
  are looked at, and only when nothing else was found, so no BSD or MIT
  file changes. A licence file that only reserves rights is proprietary
  too: at most fifty words, no word for a grant, "all rights reserved" on
  its own answers the same id, because that indicates there is one to look
  for. Over searchcode's ~470 repositories, of 905 licence files
  36 had nothing found and the rule names none of them: `dataset/nuclide/
  LICENSE` keeps its reservation and its "proprietary rights" in different
  paragraphs (plan 5.2, item 4).
- `SPDX-License-Identifier:` lines are parsed as full SPDX expressions,
  with `AND`, `OR`, `WITH`, `+` and parentheses (plan 2.3).
- Licence exceptions are found in texts and reported as `BASE WITH
  EXCEPTION` in every output format: a file holding the Apache-2.0 text
  and the LLVM exception text answers `Apache-2.0 WITH LLVM-exception`,
  and the deprecated combined ids answer as their base licence plus
  exception. WITH is never answered unless the base licence's own text is
  there.
- Files that state nothing inherit the licence of the nearest identified
  licence file in their folder or a parent folder (plan 1.6).
- `COPYINGv2` and friends, a licence word with a version glued onto it, the
  `NOTICE` file an Apache project ships, and names beginning `AGPL` count
  as licence files.
- Fixed long-standing false positives: MIT was often reported as JSON
  (plan 2.5.1) and ISC as 0BSD (plan 2.5.2). A file stating the lead-in of
  a conditions paragraph no longer answers `MIT-0`.
- The accuracy benchmark in `assets/accuracy` runs over the three sets
  offline, and `check.sh` fails on a drop (plan 2.1).

### Output

- One row per licence per file, as above: a bare GNU text is one row
  showing `GPL-2.0`, not two rows, one per id. `json`, `csv` and the
  library carry both ids. So do the SPDX documents, which now list both
  ids in `LicenseInfoInFile` and in the package's
  `PackageLicenseInfoFromFiles`, with a `LicenseComments` of "lc found:
  GPL-2.0-only or GPL-2.0-or-later (only or later not stated)". Any other
  match states its first id only, and nothing lc concludes changes: only a
  declared `SPDX-License-Identifier:` line concludes a licence
  (plan 5.2 item 1).
- A folder answers one licence per licence: a `LICENSE` holding the
  Apache-2.0 text and a `NOTICE` naming it are Apache-2.0 once in
  `inherited_licenses` / `inherited_from`, in the table's inherited rows
  and in `Chain.Effective`, keeping the strongest evidence — an SPDX
  line, then a full text, then a notice. A bare GNU pair folds into the
  id the same folder states, so Drupal's bare GPL v2 `LICENSE.txt` beside
  a `COPYRIGHT.txt` saying "any later version" is `GPL-2.0-or-later`
  (plan 5.2, item 3). JSON's `inherited` still carries every file.
- Every file is listed in `json`, `csv` and the table, found or not: a
  file that was checked and holds nothing gets a row with the licence and
  confidence blank. 1.3.1 listed only files with a result and printed a
  best guess such as `NOASSERTION` for everything.
- JSON layout changed: one array with lower-case keys (`path`,
  `license_file`, `matches`, `expressions`, `inherited`, `truncated`,
  `binary`, `not_regular`, `error`), sorted by path.
- The default table fits 79 columns in the style of `scc`, with fixed
  column widths that never move and no Note column; `--wide` gives a
  fixed 109-column table with the notes whole; `--ci` draws the rules
  with ASCII dashes. Long ids and notes are cut with `~` at the column
  end, paths from the front. Each inherited licence gets its own row,
  unless `--no-inherit` is given.
- `spdx` and `spdx-json` produce SPDX 2.3 documents naming the licence list
  their ids come from, and give every file an MD5, SHA-1 and SHA-256
  checksum (1.3 gave SHA-1 and SHA-256 only; 1.3.1 produced SPDX 2.1).
- `-f summary` honours inheritance like the table: its counts line
  carries the same "N inherited" clause, files that only inherited being
  counted as inherited instead of as files with none, and `--no-inherit`
  leaves both out.
- An SPDX expression with an exception is counted whole in the summary:
  `Apache-2.0 WITH LLVM-exception` no longer counts as plain Apache-2.0.
  A match lc found in text is recorded in the SPDX documents'
  `LicenseComments` with the conclusion left `NOASSERTION`.
- An SPDX document names every file `lc` could not read: such files get
  no entry (no checksum is possible) and the document-level comment
  (`DocumentComment` in tag-value, `comment` in JSON) lists their paths,
  sorted. `--no-inherit` changes no SPDX document: SPDX records only what
  each file itself shows.
- Every `LicenseRef-` id an SPDX document uses is declared with its name
  and its whole text, as SPDX 2.3 requires of a
  `hasExtractedLicensingInfos` entry (`LicenseID`, `ExtractedText` and
  `LicenseName` in tag-value): a licence lc carries itself is declared
  with the licence's own name and text, and an id a file stated and lc
  could not name with what lc did with it. No reference the document does
  not use is declared. `scripts/spdxcheck.sh` checks all three
  (plan 5.2, item 5).
- `check.sh` validates both SPDX formats with the official SPDX tools
  (`scripts/spdxcheck.sh`) when docker is present.
- A match says how it was made: `Text`, `SPDX`, `Notice`, `notice in
  README`, `named in README`, `named` or `Proprietary`.
- The table and the summary show ScanCode's short key for a licence lc
  took from ScanCode's list — `amazon-sl` and `proprietary-license`, not
  `LicenseRef-scancode-amazon-sl`, which names a service and not a
  licence — in every row, an inherited one included, and the `--wide`
  Note column gives the whole id (`LicenseRef-scancode-amazon-sl`) and
  `proprietary` for a proprietary match. `json`, `csv`, SPDX and the
  library keep the full id, and a `LicenseRef-` id from nowhere near
  ScanCode's list is shown as it is (plan 5.2, "Display of LicenseRef
  ids").
- Every match carries the lines it was found on: `start_line` and
  `end_line` in JSON, two columns of the same names in CSV, 1-based and
  inclusive. An SPDX line is its own line; a licence text or a notice,
  including a notice inside a comment, is the span it was matched over.
  A licence named in prose carries the lines of the words that named
  it. Only an inherited match carries none, and the SPDX formats are
  unchanged: SPDX 2.3 has no per-file line range.
- Read errors are reported per file instead of ignored (plan 1.4).
- `-o` overwrites its file and writes it only after the whole scan. 1.3.1's
  CSV mode appended, so a second run doubled the file.
- A panic in one file's detection becomes a typed internal error
  (`errors.Is(err, ErrInternal)`, with the panic value and the stack) and
  `Scan` returns it too. One bad file does not stop the scan.

### CLI

- Cobra replaces urfave/cli; short flag letters for the long flags are gone
  (`-c`, `-dg`, `-fs`, `-lf`, `-pbl`, `-xbl`, `-dn`, `-pn`, `-dns`).
- `--ci`, `--hidden`, `--no-inherit`, `--wide` are new.
- Exit codes: 0 finished, 1 something could not be read or written or the
  scan was interrupted, 2 bad usage (plan 1.4). Every output failure
  exits 1: a missing `-o` folder, an `-o` naming a directory or an
  unwritable one; only `-o` naming a path being checked stays a usage
  conflict, exit 2.
- `--document-namespace` must be an absolute URI (a scheme and a host or
  an opaque part, no spaces); for the SPDX formats anything else exits 2.
  A format that ignores the flag only says so, see below.
- Bad usage prints `Error: ...` and `Run 'lc -h' for help.` and nothing
  else; the usage text is only printed by `-h`. `-f` is case-insensitive,
  as the flag help says. Output failures (a missing `-o` folder, `-o`
  naming a directory, an unwritable `-o`, a write error) print with the
  same `Error: ` prefix but no help pointer, being no usage errors.
  Per-file failures stay a bare "path: error" line.
- `--document-name`, `--document-namespace` or `--package-name` given
  with a non-SPDX format prints one line per flag on stderr saying it
  has no effect; the exit code is unchanged. So do `--wide` and `--ci`
  given with any format but `tabular` (`only tabular`), and `--no-inherit`
  given with `json` or `csv`, where inheritance is always reported
  (`inheritance is always in json and csv`), and with the SPDX formats,
  which record only what each file shows (`spdx records only what each
  file shows`).
- `--max-size` and every boolean flag, `--help` and `--version` included,
  are read by lc, so a value lc cannot read is named in lc's words instead
  of the raw text of strconv: `--max-size must be a whole number of bytes,
  got "abc"`, a value too large for an int64 `--max-size "99999999999999999999"
  is too large`, and `--binary must be true or false, got "maybe"`. All
  exit 2, with the pointer to the help.
- Ctrl-C or SIGTERM stops the scan cleanly and exits 1 with
  "Error: interrupted"; a second Ctrl-C kills it at once.
- `--version` prints the commit and the licence list version.

### Library

- The detection engine moved to `internal/detect`, which nothing outside
  the module can import. `github.com/boyter/lc/v2/processor` is now a
  thin public package — `Detector`, `Scanner` and `Options`, the
  formatters, the result types, `ErrInternal`, `SpdxDataVersion`,
  `VersionString` and `Tree` — safe to use from many goroutines.
- A caller that walks files itself adds each file's `Detection` to a
  `Tree` (`Tree.Add`), in any order and from many goroutines, marks the
  files it skipped with `Tree.MarkUnseen`, calls `Tree.Freeze` and asks
  `Tree.Under(path)` for the `Chain` of licences the file can be under,
  nearest first. `Chain.Links` shows the whole chain: a folder lc looked
  into and found nothing — an unidentified licence file, a README that
  states no licence — is a link with no matches, and only what the caller
  marked unseen is a gap. `Chain.Effective` gives the nearest answer and
  stops at a gap: an unseen folder between the file and the licence that
  would decide it answers empty (unknown), since it may hold a closer
  licence. Empty always means unknown, never unlicensed.
- `Tree` normalises paths the same way in `Add`, `MarkUnseen` and `Under`
  (the OS separator becomes a slash; `.` and `..` elements and a trailing
  `/` are removed), so one file is one entry whatever spelling the walk
  used, and adding a path that was marked unseen clears its unseen mark.
- A panic in detection comes back as `ErrInternal` (`errors.Is(err,
  ErrInternal)`) on the file's result and from `Scan`: a bug in lc is
  told apart from a bad file, and one bad file does not stop a caller's
  walk.
- `Scanner.Scan` takes a `context.Context`: cancelling it stops the walk,
  drops queued files and returns `context.Canceled`.
- `Detector` loads the licence data on the first file that needs it, so a
  scan of SPDX lines alone never pays for the load.
- The vector comparison helpers `Concordance`, `BuildConcordance` and
  `Relation` went into the internal engine with the rest, and nothing in
  lc scores a file with them any more.

### Performance

- Files are scanned in parallel, one worker per CPU, with the results
  collected at the end sorted by path (plan 3.2).
- The licence data is embedded with `go:embed` and loaded only when needed,
  and the binary dropped the 9 MB generated source file: the binary is
  smaller and an empty directory costs milliseconds and a few MB (plan 3.1).
- A long `SPDX-License-Identifier:` line is scanned in linear time instead
  of time with the square of its length.
- A source file's first comment block is matched against the notices
  through an index: the samples' word counts are inverted once at load,
  so a file's words are walked once over the index instead of every
  sample's counts once per file. The totals are the same integers and
  answers are byte-identical; on the Go standard library a source file
  drops from 0.8 ms to 18 us (median) and lc takes 4 s of CPU instead of
  13.
- GoReleaser builds linux, macOS and Windows on amd64 and arm64 with
  checksums, and every archive carries `LICENSE` and the vendored
  dependencies' licences.

### Removed

- **Library API.** `LicenceGuesser`, `GuessLicense` and `LoadDatabase` are
  gone, as is the exported `LicenseData` type. On the results, the exported
  `License` fields `Trie`, `WordSet`, `Keywords`, `LicenseTexts` and
  `Concordance` are gone: `License` now holds only the ids, the score and
  the match type. The `aho-corasick` and `levenshtein` dependencies went
  with them.
- **Flags.** v1's `--confidence` (`-c`), `--deepguess` (`-dg`),
  `--filesize` (`-fs`), `--licensefiles` (`-lf`), `--pathblacklist` (`-pbl`)
  and `--extblacklist` (`-xbl`) no longer exist. `--exclude-dir` replaces
  `--pathblacklist` (`.git`, `.hg` and `.svn` are always excluded),
  `--include-ext` replaces the extension allowlist side of
  `--extblacklist`, and `--max-size` replaces `--filesize` (now "bytes of
  each file to check", default 100000). The SPDX flags are renamed with
  dashes: `--document-name`, `--package-name`, `--document-namespace`.
- **Formats.** `progress` and `xlsx` are gone; `json`, `csv`, `summary` and
  `tabular` are new in this shape.
- **Matching.** The keyword guesser, the vector-space guesser and the
  blended guesser, and their confidence cutoff, are gone with the span
  matcher that replaced them.

Thanks to @yarikoptic for the spelling fixes (pull request #53).
