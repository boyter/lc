# Changelog

There was no changelog before 2.0.0. Versions up to and including 1.3.1
(2018) were dual-licensed under MIT or the UNLICENSE; 2.0.0 is the first
release of the rewrite that began in 2023.

## 2.0.0

### Breaking changes

- **Licence: AGPL-3.0-only.** The whole project, including any code you
  import from it, is now under the GNU Affero General Public License v3.0
  only. Releases up to and including 1.3.1 remain MIT or Unlicense.
- **Module path.** The Go module is now `github.com/boyter/lc/v2`; install
  with `go install github.com/boyter/lc/v2@latest`.
- **Library API rewritten.** The v1 entry points `GuessLicense`,
  `LoadDatabase` and the `LicenceGuesser` type, and the exported `License`
  fields on the results, are gone. The library is now `Scanner`,
  `Detector`, `Report` and `Formatter` in `github.com/boyter/lc/v2/processor`.
- **Flags removed.** `--confidence`, `--deepguess`, `--filesize`,
  `--licensefiles`, `--pathblacklist` and `--extblacklist` no longer exist.
  `--exclude-dir` replaces `--pathblacklist` (`.git`, `.hg` and `.svn` are
  always excluded); `--include-ext` replaces the extension allowlist side
  of `--extblacklist`; `--max-size` replaces `--filesize` (now "bytes of
  each file to check", default 100000). The SPDX flags are renamed with
  dashes: `--document-name`, `--package-name`, `--document-namespace`.
- **Output formats.** `xlsx` and `progress` are gone. `json`, `csv`,
  `summary` and `tabular` are new in this shape, and `spdx` produces
  SPDX 2.3 documents (1.3.1 produced SPDX 2.1).
- **JSON layout changed.** Results are one JSON array with lower-case
  keys (`path`, `license_file`, `matches`, `expressions`, `inherited`,
  `truncated`, `binary`, `not_regular`, `error`), sorted by path, and every
  file is listed, found or not.
- **Files without a match.** 1.3.1 printed a best guess such as
  `NOASSERTION` for everything. 2.0.0 keeps them apart: the table lists
  only files with a result, then a count line of files with none; JSON and
  CSV list every file with empty matches. Nothing is guessed into an
  answer.
- **Output writing.** `-o` now overwrites its file, and writes it only
  after the whole scan. 1.3.1's CSV mode appended, so a second run doubled
  the file.

### Added

- Detection matches licence texts by aligned span instead of keywords, and
  reports several licences in one file (plan 2.5, 2.7).
- Short licence notices and standard headers in comments, and bare names
  in READMEs, are recognised, at reduced confidence and marked in the
  output (plan 2.6).
- `SPDX-License-Identifier:` lines are parsed as full SPDX expressions,
  with `AND`, `OR`, `WITH`, `+` and parentheses (plan 2.3).
- Files that state nothing show the licence inherited from the nearest
  licence file in their folder, kept apart from what the file states;
  `--inherit` shows it in the table (plan 1.6).
- An accuracy benchmark in `assets/accuracy`, run by `check.sh` so
  regressions fail CI (plan 2.1).
- Exit codes: 0 finished, 1 something could not be read or written, 2 bad
  usage (plan 1.4).
- Files are scanned in parallel (plan 3.2) and the licence data is embedded
  with `go:embed` and loaded lazily, so scanning starts quickly and uses
  little memory until detection runs (plan 3.1).
- The licence data is SPDX licence list data 3.29.0 (2026-09-16), 740
  licences and 86 exceptions, where 1.3.1 carried a hand-copied list of an
  unrecorded version. `scripts/fetch_spdx.sh VERSION` downloads, checks and
  copies in a release, and `lc --version` names the one this build carries
  (plan 4.1).
- The SPDX documents `lc -f spdx` and `-f spdx-json` write name the licence
  list their ids come from, in `LicenseListVersion` / `licenseListVersion`
  (plan 4.1).
- Read errors are reported per file instead of ignored, and only the first
  `--max-size` bytes of each file are checked (plan 1.4).
- Fixed long-standing false positives: MIT was often reported as JSON
  (plan 2.5.1) and ISC as 0BSD (plan 2.5.2).

### Fixed

- Every command line flag actually works; in 1.3.1 they did not
  (plan 1.3).
- A licence is reported as one id. A licence text says neither "only" nor
  "or later", so `GPL-2.0-only` and `GPL-2.0-or-later` were both reported
  for one `COPYING`. Now the text answers the `-only` id, which claims
  fewer rights, unless the file itself grants a later version outside the
  licence text (plan 2.5).
- Ids SPDX has retired are answered by their current id: `GPL-2.0` text
  answers `GPL-2.0-only`, where 2.0.0-rc.1 led with the retired bare id.
  A file whose SPDX line says `GPL-2.0` is still reported as it said it
  (plan 4.1).
- A licence whose 3.29.0 text is mostly one optional block — the LGPL v3
  text carries the whole GPL v3 inside it — is baked with and without
  that block, so the `COPYING.LESSER` files holding only the LGPL part
  still answer `LGPL-3.0-only`. A file stating the lead-in of a
  conditions paragraph no longer answers `MIT-0`, the licence with no
  conditions (plan 4.1).
- A file holding a GNU GPL v2 text without its appendix no longer answers
  `AGPL-1.0-only`: a candidate whose text is a near copy of a rival's
  answers only when the file holds the candidate's distinguishing words,
  the runs of its text the rival's lacks; when it does not, the rival
  answers if the file holds one of its own, and nothing answers if it
  holds neither (plan 4.1).
- A licence reported under two identical-text ids reports one: the base,
  the shortest. `MPL-2.0` came with `MPL-2.0-no-copyleft-exception` and
  `OFL-1.1` with `OFL-1.1-RFN`. Another id is answered only when the file
  carries its distinguishing words as one run of its own outside the
  licence text (plan 2.5).
- `COPYINGv2` and friends, a licence word with a version glued onto it,
  and the `NOTICE` file an Apache project ships are licence files, so
  their text is matched (plan 2.4).
