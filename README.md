# licensechecker (lc)

`lc` scans directories and files and reports the licence of each file, using
the licence list from the [SPDX](https://spdx.org/) project. It reads
licence files (`LICENSE`, `COPYING`, ...), `SPDX-License-Identifier:`
headers, licence notices in comments and READMEs, and full licence texts.
It produces tabular, JSON, CSV, summary and SPDX output, and is designed to
run inside CI systems.

[![Go](https://github.com/boyter/lc/actions/workflows/go.yml/badge.svg)](https://github.com/boyter/lc/actions/workflows/go.yml)
[![Scc Count Badge](https://sloc.xyz/github/boyter/lc/)](https://github.com/boyter/lc/)

**`lc` is not a lawyer and this is not legal advice.** Licence detection is
fuzzy: read [what it gets wrong](#what-it-gets-wrong) before trusting it
with anything important.

### Installation

The binary is called `lc`. Download one from
[releases](https://github.com/boyter/lc/releases), or with Go:

```
go install github.com/boyter/lc/v2@latest
```

### Usage

```
Check directory/file for licenses and list what license(s) a file is under.
Version 2.0.0 (beta) (commit <commit>, SPDX data 3.29.0)
Ben Boyter <ben@boyter.org>

Usage:
  lc [flags] [files or directories]

Examples:
  Check the current directory:
    lc

  Check a folder or files:
    lc myproject/
    lc LICENSE main.go

  Show every licence in full, with notes:
    lc --wide

  Show only what each file states:
    lc --no-inherit

  Output JSON or CSV with every id, line numbers and inheritance:
    lc -f json
    lc -f csv -o licences.csv

  Write an SPDX 2.3 document:
    lc -f spdx-json -o sbom.spdx.json

  Plain ASCII table for CI logs:
    lc --ci

  Skip vendored code:
    lc --exclude-dir vendor,node_modules

How to read the results:
  - The table is for quick checks: fixed columns, long names cut
    with "~"; JSON and CSV carry everything.
  - Every checked file is listed; a blank licence means nothing was
    found in that file. "unidentified" is a licence file whose text lc
    could not match.
  - Confidence is how closely the text matched; an
    SPDX-License-Identifier line is 100%.
  - Inheritance (shown by default in every format but SPDX, and
    hidden in the tables with --no-inherit): a file with no licence of
    its own takes the nearest licence file in its folder or a parent
    (never above what was scanned). The nearest decides alone:
    a nested licence (e.g. vendored code) replaces the one above, it is
    not dual licensing. Under a licence file lc cannot identify nothing
    is inherited. Dual licensing is reported only where stated (two
    licence files side by side, or "MIT OR Apache-2.0"). Naming a
    single file scans only that file, so it has nothing to inherit;
    scan its folder instead.
  - Exit codes: 0 finished, 1 a file could not be read or output
    failed, 2 bad usage.
  - Licence detection is fuzzy and is not legal advice.

Flags:
      --binary                      include binary files
      --ci                          draw the table rules with ASCII dashes instead of the Unicode one, for logs that are not UTF-8
      --document-name string        name of the SPDX document [default: the package name] (spdx formats only)
      --document-namespace string   namespace of the SPDX document [default: a random one] (spdx formats only)
      --exclude-dir strings         directory names to skip [comma separated list: e.g. vendor,node_modules]
  -f, --format string               set output format [tabular, json, csv, summary, spdx, spdx-json] (case-insensitive) (default "tabular")
  -h, --help                        help for lc
      --hidden                      include hidden files
  -i, --include-ext strings         limit to file extensions [comma separated list: e.g. go,java,js,c,cpp] (licence-named files are always checked)
      --max-size int                bytes read from each file; text past this is not checked (default 100000)
      --no-gitignore                disables .gitignore file logic
      --no-ignore                   disables .ignore file logic
      --no-inherit                  show only the licences each file states, not those inherited from the nearest licence file in the folders scanned
  -o, --output string               write results to a file
      --package-name string         name of the SPDX package [default: the base name of the package root] (spdx formats only)
  -v, --version                     version for lc
      --wide                        print the 109-column table with a Note column (how a licence was found when not from its full text or an SPDX line, or the licence file an inherited licence came from), not the 79-column one
```

With no arguments `lc` scans the current directory. `.git`, `.hg` and `.svn`
are always skipped; `.gitignore` and `.ignore` rules are obeyed unless
`--no-gitignore` or `--no-ignore` is given. A symlink to a file inside the
tree is followed and scanned like the file it points at; broken links,
loops and links `lc` cannot follow (such as a link to a directory found
inside the tree) are listed as not regular files and never read.

| Flag | What it does |
|---|---|
| `-f`, `--format` | Output format: `tabular` (default), `json`, `csv`, `summary`, `spdx` or `spdx-json`. |
| `-o`, `--output` | Write the results to a file instead of stdout (`-` means stdout). The file is written once, after the whole scan, and replaces what was there. |
| `--no-inherit` | Show only what each file states, and not the licence each file inherits from the nearest identified licence file in its folder or a parent folder. Without it the table gives each inherited id a row of its own with the confidence left blank, and `--wide` puts the path of the licence file in the Note column. |
| `--wide` | Print the fixed 109-column table, like `scc`'s wide table: fixed column widths, a long licence or note cut at the end with `~`, a path shortened from the front. The Note column says how a licence was found when it did not come from its full text or an `SPDX-License-Identifier:` line (`notice`, `notice in README`, `named in README`, `named`, `proprietary`, `cut short`, `unknown licence`, `malformed`), that a bare GNU text does not say whether a later version is allowed (`only or later not stated`), the whole id of a licence lc took from ScanCode's list (the Licence column shows its short key, `amazon-sl`, so the Note gives `LicenseRef-scancode-amazon-sl`), or the licence file an inherited licence came from. |
| `--ci` | Draw the table rules with ASCII `-` instead of `─`, in both table widths, for logs that are not UTF-8. |
| `-i`, `--include-ext` | Only check files with these extensions. Licence-named files are still checked. |
| `--exclude-dir` | Directory names to skip. |
| `--binary` | Also scan binary files. Without it, files with a null byte are skipped. |
| `--hidden` | Include hidden files. |
| `--no-ignore` | Do not obey `.ignore` files. |
| `--no-gitignore` | Do not obey `.gitignore` files. |
| `--max-size` | Bytes of each file to check, default 100000. Longer files are marked truncated in the output. |
| `--document-name` | SPDX formats: name of the SPDX document. Default: the package name. |
| `--package-name` | SPDX formats: name of the SPDX package. Default: the base name of the package root: the working directory with no arguments, or the deepest directory holding every argument (`package` if that root is `/`). |
| `--document-namespace` | SPDX formats: namespace of the document. Default: a random one. |
| `-h`, `--help` | Show help. |
| `-v`, `--version` | Show the version. |

### Examples

The examples below use this small directory:

```
demo/
├── LICENSE      MIT licence text
├── README.md    "Licensed under the MIT License." in prose
└── src/
    ├── main.go  // SPDX-License-Identifier: Apache-2.0
    └── util.py  Apache-2.0 notice inside a # comment block
```

Run from inside `demo/`:

```
$ lc
───────────────────────────────────────────────────────────────────────────────
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
LICENSE                                          MIT                     100.0%
README.md                                        MIT                           
src/main.go                                      Apache-2.0              100.0%
src/util.py                                      Apache-2.0               90.0%
───────────────────────────────────────────────────────────────────────────────
4 files checked: 3 with a licence, 0 with none, 1 inherited
───────────────────────────────────────────────────────────────────────────────
```

The default table fits 79 columns, rules included, in the style of
`scc`: a rule above and below the header, and at the end a closing
rule, the counts line between the rules and a final rule. The
confidence is always the rightmost column and right-aligned so every
header and row ends at column 79, and every column has a fixed width
that never moves from run to run: Path 47, Licence 18, Confidence 10,
two-space gaps, the path taking the width that is left. Long paths are
shortened from the front with `~` while keeping the file name; licence
ids up to 18 characters (GPL-2.0-or-later, LGPL-2.1-or-later,
AGPL-3.0-or-later, BSD-3-Clause-Clear) print whole, and a longer one
is cut at the end with `~` as its last character, so a long WITH
expression shows as "GPL-2.0-only WITH~". The default table has no Note
column: the notes, `notice`, `named`, `README`, `short`, `unknown`,
`malformed` and the rest, are shown by `--wide` only. The table is for
quick checks; `-f json` and `-f csv` carry every value whole, including
the whole id of a licence lc took from ScanCode's list, which the tables
show by its short key (`LicenseRef-scancode-amazon-sl` as `amazon-sl`).

Every file is listed in `json` and `csv`, whether or not a licence was
found, and so is the table: a file that was checked and holds nothing
gets a row with the Licence and Confidence cells left blank, so it is
never taken for not checked. Unreadable, binary and not-regular files
were not checked and get no row; the footer counts them. Then a counts
line between the closing rule and the final rule: "N files checked: A
with a licence, B with none", then one clause per count not zero, in
order: the licence files nothing was identified in, the files that only
inherited one (shown unless `--no-inherit` is given), the files cut short, the binary files
skipped, the unreadable files and the not regular files. The first two
of those clauses are taken out of B, so A plus B plus them is N. The
line is wrapped at ", " boundaries inside the rules when it is wider
than the table.

Each match also carries `start_line` and `end_line`: the 1-based,
inclusive lines the match was found on. An SPDX line is its own line; a
licence text or a notice, including a notice inside a comment, is the
span it was matched over; a licence named in prose, the words that name
it. Inherited matches carry none: they come from another file. Part of `lc -f json`:

```
$ lc -f json
[
  {
    "path": "LICENSE",
    "license_file": true,
    "matches": [
      {
        "license_ids": [
          "MIT"
        ],
        "score": 100,
        "method": "Text",
        "start_line": 1,
        "end_line": 18
      }
    ],
    ...
  },
  {
    "path": "src/main.go",
    ...
    "matches": [
      {
        "license_ids": [
          "Apache-2.0"
        ],
        "score": 100,
        "method": "SPDX",
        "start_line": 1,
        "end_line": 1
      }
    ],
    ...
  }
]
```

CSV, one row per file, with `start_line` and `end_line` giving the same
lines as the JSON, joined with `; ` where a file holds several matches
and empty where lc cannot say:

```
$ lc -f csv
path,licenses,confidence,start_line,end_line,expressions,license_file,truncated,binary,not_regular,inherited_licenses,inherited_from,error
LICENSE,MIT,100.0,1,18,,true,false,false,false,,,
README.md,,,,,,false,false,false,false,MIT,LICENSE,
src/main.go,Apache-2.0,100.0,1,1,Apache-2.0,false,false,false,false,,,
src/util.py,Apache-2.0,90.0,3,13,,false,false,false,false,,,
```

A summary of licences and how many files hold each:

```
$ lc -f summary
Licence     Files
Apache-2.0  2
MIT         1

4 files checked: 3 with a licence, 0 with none, 1 inherited
```

Inheritance is shown by default: what the nearest licence file in a
folder says, kept apart from what the file itself states, so the table
gives each inherited id a row of its own with the confidence blank and
`--wide` shows the path of the licence file in the Note column,
shortened with `~` if it is too long for the column. `--no-inherit`
shows only what each file states:

The nearest licence file decides, and only it. A licence file in a
subfolder usually marks a separate component, such as vendored code
under its own terms, so the licence of the folders above does not also
apply to it; dual licensing is something a project states (two licence
files side by side, or `MIT OR Apache-2.0`), not something lc infers
from nesting. When the nearest licence file is one lc cannot identify,
the files below it inherit nothing, rather than the licence further up:
that file may well say something else, and a guess could be wrong. Such a
file shows as `unidentified` in the table; read it yourself. An empty
licence-named file is not a licence file and does not count. Inheritance
never looks above the folders you scan. A library caller who wants every
licence up to the root can use `processor.Tree`: `Under(path).Links()`
gives the whole chain, nearest first.

```
$ lc --no-inherit
───────────────────────────────────────────────────────────────────────────────
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
LICENSE                                          MIT                     100.0%
README.md                                                                      
src/main.go                                      Apache-2.0              100.0%
src/util.py                                      Apache-2.0               90.0%
───────────────────────────────────────────────────────────────────────────────
4 files checked: 3 with a licence, 1 with none
───────────────────────────────────────────────────────────────────────────────
```

`--wide` prints the fixed 109-column table, in the style of `scc`'s wide
table: fixed column widths that never grow - Path 36, Licence 28,
Note 32, Confidence 10, one-space gaps - every line ending at column
109; a licence or note wider than its column is cut at the end with
`~`, and a path is shortened from the front with `~` if it is too long
for its column.

```
$ lc --wide
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
Path                                 Licence                      Note                             Confidence
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
LICENSE                              MIT                                                               100.0%
README.md                            MIT                          LICENSE                                    
src/main.go                          Apache-2.0                                                        100.0%
src/util.py                          Apache-2.0                   notice                                90.0%
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
4 files checked: 3 with a licence, 0 with none, 1 inherited
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
```

`--ci` draws the rules with ASCII dashes, in both table widths, for
logs that are not UTF-8.

```
$ lc --ci
-------------------------------------------------------------------------------
Path                                             Licence             Confidence
-------------------------------------------------------------------------------
LICENSE                                          MIT                     100.0%
README.md                                        MIT                           
src/main.go                                      Apache-2.0              100.0%
src/util.py                                      Apache-2.0               90.0%
-------------------------------------------------------------------------------
4 files checked: 3 with a licence, 0 with none, 1 inherited
-------------------------------------------------------------------------------
```

Files and directories can be mixed as arguments, and their results merged:

```
$ lc src
───────────────────────────────────────────────────────────────────────────────
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
src/main.go                                      Apache-2.0              100.0%
src/util.py                                      Apache-2.0               90.0%
───────────────────────────────────────────────────────────────────────────────
2 files checked: 2 with a licence, 0 with none
───────────────────────────────────────────────────────────────────────────────

$ lc LICENSE src/main.go
───────────────────────────────────────────────────────────────────────────────
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
LICENSE                                          MIT                     100.0%
src/main.go                                      Apache-2.0              100.0%
───────────────────────────────────────────────────────────────────────────────
2 files checked: 2 with a licence, 0 with none
───────────────────────────────────────────────────────────────────────────────
```

Limit the scan to one language (`-i go`; licence files are always checked):

```
$ lc -i go
───────────────────────────────────────────────────────────────────────────────
Path                                             Licence             Confidence
───────────────────────────────────────────────────────────────────────────────
LICENSE                                          MIT                     100.0%
src/main.go                                      Apache-2.0              100.0%
───────────────────────────────────────────────────────────────────────────────
2 files checked: 2 with a licence, 0 with none
───────────────────────────────────────────────────────────────────────────────
```

Write the results to a file:

```
$ lc -f csv -o results.csv .
```

`spdx` and `spdx-json` write an SPDX 2.3 document, in tag-value or JSON,
with an MD5, SHA1 and SHA256 checksum of every file. `--no-inherit` does
not change the SPDX output: SPDX records only what each file itself
shows.
Files `lc` could not read get no entry, and the document comment names
them. The output is not reproducible between runs: the `Created:` field
is the time of the run,
and the document namespace is random by default. Pinning
`--document-namespace` removes only the namespace; `Created:` still
differs. `SOURCE_DATE_EPOCH` is not honoured. `check.sh` validates both
formats with the official SPDX tools when docker is present (see
Development).

### Licence exceptions

Licences with exceptions are answered as SPDX WITH expressions, for
example `Apache-2.0 WITH LLVM-exception`. The exception is found from its
own text: a licence file holding the Apache-2.0 text and the LLVM
exception text answers the expression, and lc never answers WITH unless
the base licence's own text is there. The table shows the expression, cut
at the column end with `~` like any long id (`GPL-2.0-only WITH~` in the
79-column table); CSV and summary carry the expression whole; JSON adds
an `exceptions` field to the match beside the base id.

In the SPDX output a match lc found in text keeps
`LicenseConcluded: NOASSERTION`, as for any such match, and records the
expression in `LicenseComments`:

```
LicenseConcluded: NOASSERTION
LicenseInfoInFile: Apache-2.0
LicenseComments: <text>lc found: Apache-2.0 WITH LLVM-exception</text>
```

An `SPDX-License-Identifier:` line that names the exception is the file's
own statement, so it is concluded as written
(`LicenseConcluded: Apache-2.0 WITH LLVM-exception`).

### Exit codes

| Code | Meaning |
|---|---|
| 0 | Finished. |
| 1 | A file could not be read, the licence data failed to load, the results could not be written, or the scan was interrupted with Ctrl-C (`Error: interrupted` on stderr). A second Ctrl-C kills the process at once, which the shell reports as 130. |
| 2 | Bad usage: an unknown flag, an unknown format, or a value like `--max-size 0`. |

A flag the chosen format cannot change prints one line per flag on stderr
and the run finishes with 0: `--document-name`, `--document-namespace` and
`--package-name` outside the SPDX formats (`only spdx, spdx-json`),
`--wide` and `--ci` outside `tabular` (`only tabular`), and `--no-inherit`
with `json` or `csv` (inheritance is always in both) and with the SPDX
formats (SPDX records only what each file shows).

```
$ lc nope
nope: no such file or directory
───────────────────────────────────────────────────────────────────────────────
0 files checked: 0 with a licence, 0 with none
───────────────────────────────────────────────────────────────────────────────
$ echo $?
1

$ lc -f nonsense
unknown format "nonsense", valid formats: tabular, json, csv, summary, spdx, spdx-json
$ echo $?
2

$ lc --max-size 0
--max-size must be at least 1, got 0
$ echo $?
2

$ lc --max-size abc
Error: --max-size must be a whole number of bytes, got "abc"
Run 'lc -h' for help.
$ echo $?
2

$ lc --wide=maybe
Error: --wide must be true or false, got "maybe"
Run 'lc -h' for help.
$ echo $?
2
```

### How it decides

In short: a valid `SPDX-License-Identifier:` line wins outright; a licence
file is matched against the full licence texts; a short notice in a comment
or a README answers with a reduced confidence and is marked `notice`,
`notice in README`, `named in README` or `named`; a file that states nothing
inherits the licence of the nearest identified licence file in its folder.
See
[docs/how-it-works.md](docs/how-it-works.md) for the full rules.

The bundled licence data holds the 740 licences and 86 exceptions of SPDX
licence list data 3.29.0 (2026-09-16). `lc --version` names the release it
carries, and `scripts/fetch_spdx.sh VERSION` downloads, checks and copies
in a newer one, so a refresh is that one command and `go generate ./...`
after it. Ids SPDX has retired are kept for their texts, but the data
answers with the current id: `GPL-2.0` text answers `GPL-2.0-only`.

### Accuracy

`assets/accuracy` runs detection over three offline sets. Numbers below are
from `go run ./assets/accuracy` in this repository:

| Set | Files | Right | Extra | Wrong | Missed |
|---|---|---|---|---|---|
| SPDX texts, unmodified | 740 | 739 | 0 | 1 | 0 |
| SPDX texts, changed (comments, rewrapping, filled-in copyright lines, prose around, text cut off) | 4440 | 4346 | 2 | 16 | 76 |
| Files with no licence | 35 | 35 | 0 | 0 | 0 |

"Right" means exactly the expected licence, "extra" means the right one plus
others, and identical-text ids such as `GPL-3.0` and `GPL-3.0-or-later`
count as the same. Each text expects one id, chosen by the rule in
`assets/accuracy/cases.go`: the `-only` id of a bare GNU text, the base id
of any other text several ids share, and the current `-only` id of a
retired `+` spelling. The first set is a floor, not real accuracy: the
database was built from those texts. The weakest part of the second set is
cut-off text (last quarter removed): 661 of 740 right, 11 wrong and 68
missed.

### Compared with other tools

Measured in December 2026, over the go-license-detector dataset: 958 real projects,
886 of them with a licence label (`labels-v2.jsonl`; retired spellings
mapped to current ids for every tool). For each project, every id reported
anywhere in it by all four tools is compared with the label. Wall time is
one whole run over the dataset; lc v1 is the previous, version 1 tool.

| Tool | Right | Extra | Wrong | Missed | Wall time |
|---|--:|--:|--:|--:|--:|
| lc v2 | 790 | 52 | 5 | 35 | 3.43 s |
| askalono | 749 | 13 | 12 | 110 | 1.07 s |
| go-license-detector | 90 | 771 | 15 | 7 | 10.79 s |
| lc v1 | 414 | 347 | 32 | 93 | 263.92 s |

Read plainly: askalono is the fastest and reports the fewest extras, but
is wrong or misses on far more projects; go-license-detector reports every
id scoring over 75%, so 771 of the 886 projects get extras; lc v2 is about
three times slower than askalono, reports more extras than it, and is
right on the most projects, with the fewest wrong answers. None
of this covers licences missing from a tool's data, and a label is a
human's reading of a project, not the law.

### What it gets wrong

Known failures, from the benchmark and from files found in the wild:

- A licence text with its end cut off is the most likely to be wrong: 11
  of 740 cut texts get another licence, and 68 get nothing.
- Files holding more than one licence can be reported as a third one:
  MIT plus X11 was reported as HPND-sell-variant, and a 0BSD followed by
  a Nunit header as Zlib.
- Some texts that are not licences at all have been reported as MIT, BSD or
  Plexus.
- CAL-1.0 and CAL-1.0-Combined-Work-Exception are reported together; the
  texts differ only slightly.
- `Community-Spec-1.0` gets `CC-BY-4.0`: the text carries that SPDX line
  itself, and a stated line is honoured over the text it sits in.
- Licences are matched fuzzily, so a fork of a licence can be a false
  positive, and licences missing from the bundled data cannot be found.

A miss is preferred over a wrong answer where the two conflict, but nothing
here replaces reading the licence yourself.

### Licence

Licensed under the GNU Affero General Public License v3.0 only
(AGPL-3.0-only), see [LICENSE](LICENSE). Releases up to and including
1.3.1 were dual-licensed under MIT or the [UNLICENSE](http://unlicense.org).

### Support

Using `lc` commercially? If you want priority support you can purchase a
year of direct email support from the developer at
https://boyter.gumroad.com/l/vixqn.

### Why

From http://ben.balter.com/licensee/:

- You've got an open source project. How do you know what you can and
  can't do with the software?
- You've got a bunch of open source projects, how do you know what their
  licenses are?
- You've got a project with a license file, but which license is it? Has it
  been modified?

Further reading:

- http://www.openlogic.com/resources/enterprise-blog/archive/use-spdx-for-open-source-license-compliance
- https://thenewstack.io/spdx-open-source-cheap-compliance-license-can-expensive/
- https://www.infoworld.com/article/2839560/open-source-software/sticking-a-license-on-everything.html

### Using lc as a library

`lc` is also a Go library, `github.com/boyter/lc/v2/processor`.
`Detector.Detect(filename, content)` takes the bytes of one file and
returns everything detected in it. For folder-aware answers, add each
file to a `Tree` (`Tree.Add`), mark files you skipped, such as binary or
oversized ones, with `Tree.MarkUnseen`, call `Tree.Freeze`, and ask
`Tree.Under(path)`: it returns the `Chain` of licences the file can be
under, nearest first. `Chain.Links` lists the whole chain — the file, the
folder licence files and READMEs on the way up — where a folder lc looked
into and found nothing, an unidentified licence file or a README that
states no licence, is a link with no matches, and only what you marked
unseen is a gap. `Chain.Effective` gives the nearest answer, the rule the
command line's inheritance uses, and stops at a gap: an unseen folder
between the file and the licence that would decide it answers empty
(unknown), because it may hold a closer licence. Empty always means
unknown, never unlicensed. `Add`, `MarkUnseen` and `Under` normalise
paths the same way — the OS separator becomes a slash, `.` and `..`
elements and a trailing `/` are removed — so one file is one entry
whatever spelling the walk used. All of it is safe to call from many
goroutines; `Add` and `MarkUnseen` panic after `Freeze`.

```go
package main

import (
	"fmt"

	"github.com/boyter/lc/v2/processor"
)

func main() {
	d := processor.NewDetector()
	tree := processor.NewTree()
	add := func(path, content string) {
		tree.Add(path, d.Detect(path, []byte(content)))
	}
	add("LICENSE", "SPDX-License-Identifier: Apache-2.0\n")
	add("vendor/LICENSE", "SPDX-License-Identifier: MIT\n")
	add("vendor/foo/bar.go", "// SPDX-License-Identifier: GPL-3.0-only\npackage foo\n")
	tree.Freeze()

	chain := tree.Under("vendor/foo/bar.go")
	for _, link := range chain.Links() {
		fmt.Println(link.Kind, link.Path)
	}
	for _, m := range chain.Effective() {
		fmt.Println("under:", m.LicenseIDs)
	}
}
```

It prints:

```
file vendor/foo/bar.go
licence vendor/LICENSE
licence LICENSE
under: [GPL-3.0-only]
```

### Development

```
./check.sh        # formatting, vet, lint, tests, accuracy, SPDX output, cross builds
./race.sh         # race detector (by hand; minutes and several GB)
./fuzz.sh 60      # fuzz targets for 60s each (by hand)
./scripts/clicheck.sh DIR...  # CLI table invariants over real folders (by hand)
./scripts/spdxcheck.sh   # validate the SPDX output with the official tools (needs docker)
./scripts/fetch_spdx.sh 3.29.0  # fetch and check a SPDX licence list release
./generate_database.sh   # rebuild the licence database from it
```

check.sh validates the SPDX output (`-f spdx`, `-f spdx-json`) with the
official SPDX tools when docker is found: it builds them into a pinned
Docker image (the first run builds it, later runs reuse it) and the
validators run in a container with `--network none`. Without docker the
step prints "SKIPPED: spdx (docker not found)" and carries on, so a
machine without it never fails. The corpus and dataset samples used by
the validation live outside the repo; when they are not on the machine
(in CI, a fresh checkout) it falls back to the in-repo inputs — the repo
itself, the detect testdata and generated edge cases — and says which
inputs it used. CI runs check.sh as it is, docker included.

See [CLAUDE.md](CLAUDE.md) for the architecture.
