Detection Rules
---------------

Check the filename

    "li[cs]en[cs]e(s?)",
    "legal",
    "copy(left|right|ing)",
    "unlicense",
    "l?gpl([-_ v]?)(\\d\\.?\\d)?",
    "bsd",
    "mit",
    "apache",

in any letter case. If it falls into one of the above, its highly likely
it is a licence, and should be tested. Note that the name itself highly
indicates the licence itself, with unlicense for example indicating it is
the unlicence.

Something like licence, legal, or copy(left|right|ing) needs to be checked
because while it is highly likely to have a licence we cannot be sure as
to which licence it actually is. Its also possible that these examples
could have multiple licenses in them. Example github.com/valkey/valkey/COPYING

Since the name test alone catches source code (bsd_socket.c, legal.go) and
Java names (org.apache.commons.lang.txt), KindOf in
processor/filekind.go puts every file into one of four kinds:

    KindLicence        licence name, with no extension or a plain-text or
                       licence one: .md .markdown .txt .text .rst .html
                       .htm .adoc .old .orig, digits only (LICENSE-2.0),
                       or an extension that is itself a licence name
                       (LICENSE.MIT, LICENSE.BSD-3-Clause, COPYING.LESSER,
                       GPL-3.0). Text matched against the licence texts.
    KindLicenceSource  licence name, any other extension (license.go,
                       bsd_socket.c). Its first comment block is matched
                       against the short notices (plan 2.6).
    KindReadme         README in any plain-text form (README, README.md,
                       readme.txt). Its first 4 KB are matched against
                       the texts and the notices, then its names are
                       read (plan 2.6).
    KindOther          everything else.

Names with more than two dots are not ruled out any more, so
LICENSE-2.0.1.txt counts; but for such names the licence word must be at
the start of the name, which keeps out the Java names the old two-dot
rule was there for.

What runs on each file, in Detect:

1. Every kind: read SPDX-License-Identifier lines first. A valid
   expression, not malformed and holding a known id, is the answer lc can
   be certain of, so only those ids are reported and no text matching
   runs.

        // SPDX-License-Identifier: MIT OR Unlicense

2. Otherwise, KindLicence files only are matched against the licence
   texts (common database, then full). A file that confirms no text at
   all is then matched against the short notices: a licence stated
   without its whole text, answered as a notice at most 90 (plan 2.6).
   The expressions found are kept. Real licence files that cannot be
   identified still show as unidentified. Its possible there are
   multiple licences in the file, which needs to be dealt with
   (plan 2.7).

3. The short notices of plan 2.6 also run on the other kinds, where a
   licence is more likely to be stated than written out. A source file
   gives its first comment block: matched against the notice samples of
   the database, the standard headers and the short phrases derived from
   the texts of the licences without one, at most 90, and a block big
   enough to hold a whole licence is also run through the texts. A
   README gives its first 4 KB: texts first, then notices at most 60,
   then the bare names a README states ("License: MIT") at most 40. A
   README result is used only when the folder holds nothing better, so a
   LICENSE in the folder always wins. Everything a notice finds is
   marked as such, notice, notice in README or named in README, and the
   leftovers rule and the whole-sentence veto apply to notices as they
   do to texts: a notice inside the text of another licence, or one that
   names a different version than the file does, answers nothing.
