// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"slices"
	"strings"
	"testing"
)

// The tests of plan 2.6, the short notices: a licence stated without its
// whole text. A standard header in a source file's first comment or in a
// licence file is a notice, at most 90; a notice in a README is a claim,
// at most 60; a bare name in a README is less, at most 40. The full
// texts keep their own answers, unchanged.

const gpl2OrLaterHeader = `This program is free software; you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation; either version 2 of the License, or (at your option) any later version.

This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for more details.

You should have received a copy of the GNU General Public License along with this program; if not, write to the Free Software Foundation, Inc., 51 Franklin Street, Fifth Floor, Boston, MA 02110-1301, USA.`

const gpl2OnlyHeader = `This program is free software; you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation; version 2.

This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for more details.

You should have received a copy of the GNU General Public License along with this program; if not, write to the Free Software Foundation, Inc., 51 Franklin Street, Fifth Floor, Boston, MA 02110-1301, USA.`

const apacheHeader = `Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.`

// prefixed lines puts a line comment marker in front of every line of a
// block, the way a real source file carries a header.
func prefixedLines(marker, body string) string {
	var out []string
	for _, line := range strings.Split(strings.TrimRight(body, "\n"), "\n") {
		if line == "" {
			out = append(out, marker)
		} else {
			out = append(out, marker+" "+line)
		}
	}
	return strings.Join(out, "\n")
}

// TestNoticeSourceCommentHeaders checks the header in the first comment
// of a source file, in the comment styles C, Python and HTML use: the
// header tells "only" from "or any later version", and the answer follows.
func TestNoticeSourceCommentHeaders(t *testing.T) {
	cases := []struct {
		name, file, want string
		body             string
	}{
		{"C or later", "a.c", "GPL-2.0-or-later",
			"/*\n * Copyright (C) 2023 Someone\n *\n * " + gpl2OrLaterHeader + "\n */\n\nint main(void){return 0;}\n"},
		{"Python or later", "a.py", "GPL-2.0-or-later",
			"#!/usr/bin/env python3\n" + prefixedLines("#", "Copyright (C) 2023 Someone\n\n"+gpl2OrLaterHeader) + "\n\nprint('hi')\n"},
		{"HTML or later", "a.html", "GPL-2.0-or-later",
			"<!--\nCopyright (C) 2023 Someone\n\n" + gpl2OrLaterHeader + "\n-->\n<html><body><p>hi</p></body></html>\n"},
		{"C only", "b.c", "GPL-2.0-only",
			"/*\n * Copyright (C) 2023 Someone\n *\n * " + gpl2OnlyHeader + "\n */\n\nint main(void){return 0;}\n"},
		{"Python only", "b.py", "GPL-2.0-only",
			prefixedLines("#", "Copyright (C) 2023 Someone\n\n"+gpl2OnlyHeader) + "\n\nprint('hi')\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := testDetector().Detect(c.file, []byte(c.body))
			if got.LicenceFile {
				t.Errorf("%s should not be seen as a licence file", c.file)
			}
			if len(got.Matches) != 1 {
				t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
			}
			m := got.Matches[0]
			if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != c.want {
				t.Errorf("LicenseIDs = %v, want [%s]", m.LicenseIDs, c.want)
			}
			if m.Method != MatchTypeNotice {
				t.Errorf("Method = %q, want %q", m.Method, MatchTypeNotice)
			}
			if m.Score <= 0 || m.Score > 90 {
				t.Errorf("Score = %v, want above 0 and at most 90", m.Score)
			}
		})
	}
}

// TestNoticeApacheAndMPLInSource checks the Apache and MPL headers in Go
// and Java files: line comments and block comments alike.
func TestNoticeApacheAndMPLInSource(t *testing.T) {
	cases := []struct {
		name, file, want, body string
	}{
		{"Apache in Go", "a.go", "Apache-2.0",
			prefixedLines("//", "Copyright 2023 Someone\n\n"+apacheHeader) + "\n\npackage main\n\nfunc main() {}\n"},
		{"Apache in Java", "A.java", "Apache-2.0",
			"/*\n * Copyright 2023 Someone\n *\n * " + apacheHeader + "\n */\n\npublic class A {}\n"},
		{"MPL in C", "a.c", "MPL-2.0",
			"/* This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at http://mozilla.org/MPL/2.0/. */\n\nint main(void){return 0;}\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := testDetector().Detect(c.file, []byte(c.body))
			if len(got.Matches) != 1 {
				t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
			}
			m := got.Matches[0]
			if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != c.want {
				t.Errorf("LicenseIDs = %v, want [%s]", m.LicenseIDs, c.want)
			}
			if m.Method != MatchTypeNotice {
				t.Errorf("Method = %q, want %q", m.Method, MatchTypeNotice)
			}
			if m.Score <= 0 || m.Score > 90 {
				t.Errorf("Score = %v, want above 0 and at most 90", m.Score)
			}
		})
	}
}

// TestNoticeInLicenceFile checks a licence file holding nothing but the
// header of a licence, the shape the mousetrap vendor file has.
func TestNoticeInLicenceFile(t *testing.T) {
	got := testDetector().Detect("LICENSE", []byte("Copyright 2023 Someone\n\n"+apacheHeader+"\n"))
	if !got.LicenceFile {
		t.Errorf("LICENSE should be seen as a licence file")
	}
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "Apache-2.0" {
		t.Errorf("LicenseIDs = %v, want [Apache-2.0]", m.LicenseIDs)
	}
	if m.Method != MatchTypeNotice {
		t.Errorf("Method = %q, want %q", m.Method, MatchTypeNotice)
	}
	if m.Score <= 0 || m.Score > 90 {
		t.Errorf("Score = %v, want above 0 and at most 90", m.Score)
	}
}

// TestNoticeInReadme checks the README cases: a notice stated in a README
// is a claim and scores at most 60, a bare name at most 40, and a file
// that only speaks about licences answers nothing.
func TestNoticeInReadme(t *testing.T) {
	t.Run("notice", func(t *testing.T) {
		got := testDetector().Detect("README.md", []byte("# My project\n\nThis project is Licensed under the Apache License, Version 2.0.\n\nSee LICENSE for details.\n"))
		if len(got.Matches) != 1 {
			t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
		}
		m := got.Matches[0]
		if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "Apache-2.0" {
			t.Errorf("LicenseIDs = %v, want [Apache-2.0]", m.LicenseIDs)
		}
		if m.Method != MatchTypeReadmeNotice {
			t.Errorf("Method = %q, want %q", m.Method, MatchTypeReadmeNotice)
		}
		if m.Score <= 0 || m.Score > 60 {
			t.Errorf("Score = %v, want above 0 and at most 60", m.Score)
		}
	})
	t.Run("bare name", func(t *testing.T) {
		got := testDetector().Detect("README.md", []byte("# Widget\n\nLicense: MIT\n"))
		if len(got.Matches) != 1 {
			t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
		}
		m := got.Matches[0]
		if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "MIT" {
			t.Errorf("LicenseIDs = %v, want [MIT]", m.LicenseIDs)
		}
		if m.Method != MatchTypeReadmeName {
			t.Errorf("Method = %q, want %q", m.Method, MatchTypeReadmeName)
		}
		if m.Score <= 0 || m.Score > 40 {
			t.Errorf("Score = %v, want above 0 and at most 40", m.Score)
		}
	})
	t.Run("no version stated", func(t *testing.T) {
		got := testDetector().Detect("README.md", []byte("# Old thing\n\nreleased under the GPL\n"))
		if len(got.Matches) != 0 {
			t.Errorf("a licence without a version should answer nothing, got %+v", got.Matches)
		}
	})
	t.Run("documentation about licences", func(t *testing.T) {
		body := "# About licences\n\nThere are many software licences. The Apache License is a permissive\nlicence often used by projects. The GNU General Public License v2.0\nis copyleft. This file is documentation about licences, not a project\nwith one. No licence applies to these words.\n"
		if got := testDetector().Detect("README-about-licences.md", []byte(body)); len(got.Matches) != 0 {
			t.Errorf("documentation about licences should answer nothing, got %+v", got.Matches)
		}
		if got := testDetector().Detect("docs-about-licences.md", []byte(body)); len(got.Matches) != 0 {
			t.Errorf("documentation about licences should answer nothing, got %+v", got.Matches)
		}
	})
}

// TestNoticeVersionConflict checks the old GPL boilerplate that fits
// another version's header a word at a time: the version the file names
// is the one it is under, so the answer follows the file, not the header
// that happens to fit best.
func TestNoticeVersionConflict(t *testing.T) {
	body := []byte(` hfsutils - tools for reading and writing Macintosh HFS volumes
 Copyright (C) 1996-1998 Robert Leslie

 This program is free software; you can redistribute it and/or modify
 it under the terms of the GNU General Public License as published by
 the Free Software Foundation; either version 2 of the License, or
 (at your option) any later version.

 This program is distributed in the hope that it will be useful,
 but WITHOUT ANY WARRANTY; without even the implied warranty of
 MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 GNU General Public License for more details.

 You should have received a copy of the GNU General Public License
 along with this program; if not, write to the Free Software
 Foundation, Inc., 675 Mass Ave, Cambridge, MA 02139, USA.
`)
	got := testDetector().Detect("LICENSE", body)
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "GPL-2.0-or-later" {
		t.Errorf("LicenseIDs = %v, want [GPL-2.0-or-later]", m.LicenseIDs)
	}
	if m.Method != MatchTypeNotice {
		t.Errorf("Method = %q, want %q", m.Method, MatchTypeNotice)
	}
}

// TestFullTextUnchanged checks that a licence file holding a whole text
// still answers with the text and its own score: the notices are a second
// pass for the files that confirm no text, never a replacement.
func TestFullTextUnchanged(t *testing.T) {
	got := testDetector().Detect("LICENSE", []byte(mitLicenceText))
	if len(got.Matches) == 0 {
		t.Fatalf("the MIT licence text should still be found")
	}
	m := got.Matches[0]
	if m.Method != MatchTypeText {
		t.Errorf("Method = %q, want %q", m.Method, MatchTypeText)
	}
	if m.Score < 99 {
		t.Errorf("Score = %v, want the text's own score", m.Score)
	}
}

// The TO-FIX fixes of 2026-12-13, the README notices.

// gfdlOrLaterHeader is the standard header of the GFDL "or any later
// version" licence: it says "or any later version" and holds both the
// Free Software Foundation clause and the Invariant Sections clause.
const gfdlOrLaterHeader = `Copyright (c) 2023 Someone. Permission is granted to copy, distribute and/or modify this document under the terms of the GNU Free Documentation License, Version 1.3 or any later version published by the Free Software Foundation; with no Invariant Sections, no Front-Cover Texts, and no Back-Cover Texts. A copy of the license is included in the section entitled GNU Free Documentation License.`

// TestNoticeReadmeGfdlOrLater is the TO-FIX case: a README stating the
// "or any later version" notice reported both the -only and the -or-later
// id of the record, because the notice of the retired bare id explained
// the whole notice and its answer lists every current id. It must answer
// the one id the notice says: GFDL-1.3-or-later.
func TestNoticeReadmeGfdlOrLater(t *testing.T) {
	body := "# Docs\n\n" + gfdlOrLaterHeader + "\n"
	got := testDetector().Detect("README.md", []byte(body))
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "GFDL-1.3-or-later" {
		t.Errorf("LicenseIDs = %v, want [GFDL-1.3-or-later]", m.LicenseIDs)
	}
	if m.Method != MatchTypeReadmeNotice {
		t.Errorf("Method = %q, want %q", m.Method, MatchTypeReadmeNotice)
	}
}

// TestNoticeReadmeGfdlOnly is the other side of the same record: a
// README stating the -only notice (no "or any later version") answers
// GFDL-1.3-only alone.
func TestNoticeReadmeGfdlOnly(t *testing.T) {
	body := "# Docs\n\nCopyright (c) 2023 Someone. Permission is granted to copy, distribute and/or modify this document under the terms of the GNU Free Documentation License, Version 1.3 with no Invariant Sections, no Front-Cover Texts, and no Back-Cover Texts. A copy of the license is included in the section entitled GNU Free Documentation License.\n"
	got := testDetector().Detect("README.md", []byte(body))
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "GFDL-1.3-only" {
		t.Errorf("LicenseIDs = %v, want [GFDL-1.3-only]", m.LicenseIDs)
	}
}

// TestNoticeReadmeGplLgplAgpl checks the same for the GPL, LGPL and AGPL
// notices a README states, in a licence file and in a source comment:
// one id, the one the notice names, never both of a record's ids.
func TestNoticeReadmeGplLgplAgpl(t *testing.T) {
	cases := []struct {
		name, file, want, header string
	}{
		{"GPL 2 or later in README", "README.md", "GPL-2.0-or-later", gpl2OrLaterHeader},
		{"GPL 2 only in README", "README.md", "GPL-2.0-only", gpl2OnlyHeader},
		{"AGPL 3 in README", "README.md", "AGPL-3.0-or-later", "Copyright (C) 2023 Someone\n\n" +
			"This program is free software: you can redistribute it and/or modify it under " +
			"the terms of the GNU Affero General Public License as published by the Free " +
			"Software Foundation, either version 3 of the License, or (at your option) any " +
			"later version.\n\nThis program is distributed in the hope that it will be useful, " +
			"but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or " +
			"FITNESS FOR A PARTICULAR PURPOSE. See the GNU Affero General Public License for " +
			"more details.\n\nYou should have received a copy of the GNU Affero General Public " +
			"License along with this program. If not, see <https://www.gnu.org/licenses/>."},
		{"GPL 2 or later in a licence file", "LICENSE", "GPL-2.0-or-later", gpl2OrLaterHeader},
		{"GPL 2 or later in a source comment", "a.c", "GPL-2.0-or-later", gpl2OrLaterHeader},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var body string
			switch c.file {
			case "LICENSE":
				body = "Copyright (C) 2023 Someone\n\n" + c.header + "\n"
			case "a.c":
				body = "/*\n" + prefixedLines(" *", c.header) + "\n */\n\nint main(void){return 0;}\n"
			default:
				body = "# Project\n\n" + c.header + "\n"
			}
			got := testDetector().Detect(c.file, []byte(body))
			if len(got.Matches) != 1 {
				t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
			}
			m := got.Matches[0]
			for _, id := range m.LicenseIDs {
				if id != c.want {
					t.Errorf("LicenseIDs = %v, want [%s]", m.LicenseIDs, c.want)
					return
				}
			}
		})
	}
}

// TestNoticeReadmeCcBySaNotBy is the TO-FIX case: a README stating the
// CC-BY-SA notice was reported CC-BY-3.0, because the name match let the
// word "ShareAlike" be skipped as a gap and the shorter name matched.
// The answer must be CC-BY-SA-3.0 or nothing, never CC-BY-3.0.
func TestNoticeReadmeCcBySaNotBy(t *testing.T) {
	body := "# Spec\n\nThis spec is licensed under the Creative Commons Attribution-ShareAlike 3.0 Unported License.\n"
	got := testDetector().Detect("README.md", []byte(body))
	for _, m := range got.Matches {
		for _, id := range m.LicenseIDs {
			if id == "CC-BY-3.0" {
				t.Errorf("the ShareAlike notice reported %v; want CC-BY-SA-3.0 or nothing", m.LicenseIDs)
			}
		}
	}
}

// TestNoticeReadmeLateNotice is the TO-FIX case beside it: a README whose
// Apache notice sits late in the file, past the first 4 KB, was missed
// because only the first 4 KB of a README was looked at. A notice later
// in the file is still the file's.
func TestNoticeReadmeLateNotice(t *testing.T) {
	prose := "This is a paragraph of specification prose that goes on and on " +
		"about the details of the format being specified here for implementers to read. "
	body := "# Spec\n\nThis spec is licensed under the Creative Commons " +
		"Attribution-ShareAlike 3.0 Unported License.\n\n## Background\n\n" +
		strings.Repeat(prose, 60) + "\n\n## Code\n\n" + apacheHeader + "\n"
	if len(body) < 8192 {
		t.Fatalf("the test README must be past the old 4 KB limit, is %d bytes", len(body))
	}
	got := testDetector().Detect("README.md", []byte(body))
	var found bool
	for _, m := range got.Matches {
		if len(m.LicenseIDs) == 1 && m.LicenseIDs[0] == "Apache-2.0" {
			found = true
		}
	}
	if !found {
		t.Errorf("the Apache notice later in the README was missed: %+v", got.Matches)
	}
}

// TestNoticeLgplIsNotGpl is the corpus case of the libnvidia-container
// NOTICE: the file states an LGPL notice, and the GPL-3.0 standard header
// fits it a word at a time, "lesser" the only difference. The GPL header
// must be refused: the notice names another licence, so nothing is
// reported rather than the wrong one. A miss beats a wrong answer.
func TestNoticeLgplIsNotGpl(t *testing.T) {
	body := `Copyright (c) 2017-2018, NVIDIA CORPORATION. All rights reserved.

This software is licensed under the terms of the "BSD 3-clause" license
For details, refer to the LICENSE file located alongside this notice.

If this program is being compiled and dynamically linked against libelf
from the elfutils package, the following license notice covers the use
of said library along with the terms from the COPYING and COPYING.LESSER
files located alongside this notice:

elfutils is free software: you can redistribute it and/or modify it under
the terms of the GNU Lesser General Public License as published by the
Free Software Foundation, either version 3 of the License, or (at your
option) any later version.

elfutils is distributed in the hope that it will be useful, but WITHOUT
ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or
FITNESS FOR A PARTICULAR PURPOSE. See the GNU Lesser General Public
License for more details.
`
	got := testDetector().Detect("NOTICE", []byte(body))
	for _, m := range got.Matches {
		for _, id := range m.LicenseIDs {
			if id == "GPL-3.0-only" || id == "GPL-3.0-or-later" {
				t.Errorf("the LGPL notice reported %v; want nothing or LGPL, never GPL-3.0", m.LicenseIDs)
				return
			}
		}
	}
}

// mitTestText is a whole MIT licence text, as a NOTICE file holds for the
// code it covers.
const mitTestText = `The MIT License (MIT)

Copyright (c) 2007-2011 Projet RNRT SAPHIR

Permission is hereby granted, free of charge, to any person obtaining a
copy of this software and associated documentation files (the "Software"),
to deal in the Software without restriction, including without limitation
the rights to use, copy, modify, merge, publish, distribute, sublicense,
and/or sell copies of the Software, and to permit persons to whom the
Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
DEALINGS IN THE SOFTWARE.`

// TestNoticeBundleApacheAndMIT is the corpus case of the qpdf NOTICE: a
// file that declares Apache-2.0 with its boilerplate notice and holds the
// MIT text of the code it covers. The notice states the file's licence
// and the text is what it covers, so both are reported, as plan 2.7
// reports every licence a file holds.
func TestNoticeBundleApacheAndMIT(t *testing.T) {
	prose := "The distribution also contains other components. " +
		"The build system is written in CMake and the tests run under " +
		"the project's own harness. Please see the manual for the list " +
		"of the parts and where each of them comes from before " +
		"redistributing anything at all.\n"
	body := "Widget is copyright (c) 2005-2021 Jay Berkenbilt\n\n" +
		apacheHeader + "\n\n" + prose + "\n" + mitTestText + "\n"
	got := testDetector().Detect("NOTICE.md", []byte(body))
	var apache, mit bool
	for _, m := range got.Matches {
		for _, id := range m.LicenseIDs {
			switch id {
			case "Apache-2.0":
				apache = true
			case "MIT":
				mit = true
			}
		}
	}
	if !apache || !mit {
		t.Errorf("want Apache-2.0 and MIT, got %+v", got.Matches)
	}
}

// TestExplainedFileAddsNoNotice keeps the bundle from leaking into files
// the texts explain: a whole MIT licence answers with MIT alone, never
// with a sibling whose header fits the permission paragraph a word at a
// time, as the ICU and the X11 headers fit MIT text.
func TestExplainedFileAddsNoNotice(t *testing.T) {
	body := "MIT License\n\nCopyright (c) 2019 Some Guy\n\n" + mitTestText + "\n"
	got := testDetector().Detect("LICENSE", []byte(body))
	if len(got.Matches) != 1 {
		t.Fatalf("want exactly one match, got %+v", got.Matches)
	}
	if len(got.Matches[0].LicenseIDs) != 1 || got.Matches[0].LicenseIDs[0] != "MIT" {
		t.Errorf("want [MIT], got %v", got.Matches[0].LicenseIDs)
	}
}

// TestNamedLicenceFile is plan 4.6: a licence file that holds none of a
// licence's text but names it states the licence as surely as a README
// does, and the answer is marked "named". A file too long to be a notice
// of one licence, though, only talks about licences: it answers nothing,
// which is how the third-party lists that ship as a LICENSE are kept out.
func TestNamedLicenceFile(t *testing.T) {
	t.Run("named by its SPDX name", func(t *testing.T) {
		got := testDetector().Detect("LICENSE", []byte("Creative Commons Attribution 4.0 International License (CC BY 4.0)\n\nhttp://creativecommons.org/licenses/by/4.0/\n"))
		if len(got.Matches) != 1 {
			t.Fatalf("want one match, got %+v", got.Matches)
		}
		m := got.Matches[0]
		if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "CC-BY-4.0" {
			t.Errorf("LicenseIDs = %v, want [CC-BY-4.0]", m.LicenseIDs)
		}
		if m.Method != MatchTypeNamed {
			t.Errorf("Method = %q, want %q", m.Method, MatchTypeNamed)
		}
		if m.Score <= 0 || m.Score > 60 {
			t.Errorf("Score = %v, want above 0 and at most 60", m.Score)
		}
	})
	t.Run("named with the id before the word", func(t *testing.T) {
		got := testDetector().Detect("LICENSE", []byte("MarionetteJS is distributed under the MIT license.\n"))
		if len(got.Matches) != 1 {
			t.Fatalf("want one match, got %+v", got.Matches)
		}
		m := got.Matches[0]
		if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "MIT" {
			t.Errorf("LicenseIDs = %v, want [MIT]", m.LicenseIDs)
		}
		if m.Method != MatchTypeNamed {
			t.Errorf("Method = %q, want %q", m.Method, MatchTypeNamed)
		}
		if m.Score <= 0 || m.Score > 40 {
			t.Errorf("Score = %v, want above 0 and at most 40", m.Score)
		}
	})
	t.Run("a README may say it of another project", func(t *testing.T) {
		// The same words in a README are not the README's own licence:
		// a list of other people's software says "MIT licensed" of it.
		got := testDetector().Detect("README.md", []byte("# Games\n\n* Godot - Fully featured, MIT licensed, game engine.\n"))
		if len(got.Matches) != 0 {
			t.Errorf("a README naming another project's licence should answer nothing, got %+v", got.Matches)
		}
	})
	t.Run("prose about several licences", func(t *testing.T) {
		body := "This file lists the licences of the software that is redistributed beside it. " +
			"Each entry below names the licence of one of those projects, and none of them is the " +
			"licence of this repository. Dygraphs is released under the MIT License. jQuery Sparklines " +
			"carries the New BSD License. Moment is under the MIT License. Chart.js is under the MIT " +
			"License. Highlight.js is under the BSD license. Print.js is under the GPL v3 license. " +
			"Bootswatch is under the MIT License. Select2 is under the MIT License. Typeahead.js is " +
			"under the MIT License. Read every entry before drawing a conclusion about any of them.\n"
		if n := len(strings.Fields(LcCleanText(body))); n <= namedFileWords {
			t.Fatalf("the case holds %d words, want more than namedFileWords", n)
		}
		got := testDetector().Detect("LICENSE-REDISTRIBUTED", []byte(body))
		if len(got.Matches) != 0 {
			t.Errorf("a long file naming several licences should answer nothing, got %+v", got.Matches)
		}
	})
}

// gpl2OwnWordsHeader is a real Python header, the one of a Red Hat file
// in the notice test set, stating the licence in wording the data's
// header samples do not carry: "the GNU General Public License v.2, or
// (at your option) any later version" instead of "as published by the
// Free Software Foundation; either version 2 of the License, or (at your
// option) any later version".
const gpl2OwnWordsHeader = `Copyright (C) 2023  Red Hat, Inc.

This copyrighted material is made available to anyone wishing to use,
modify, copy, or redistribute it subject to the terms and conditions of
the GNU General Public License v.2, or (at your option) any later version.
This program is distributed in the hope that it will be useful, but WITHOUT
ANY WARRANTY expressed or implied, including the implied warranties of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the GNU General
Public License for more details.  You should have received a copy of the
GNU General Public License along with this program; if not, write to the
Free Software Foundation, Inc., 51 Franklin Street, Fifth Floor, Boston,
MA 02110-1301, USA.  Any Red Hat trademarks that are incorporated in the
source code or documentation are not subject to the GNU General Public
License and may only be used or replicated with the express permission of
Red Hat, Inc.
`

// TestNoticeOwnWordsGrantAnswersOrLater is the TO-FIX case of 2.6: the
// header above answered GPL-2.0-only, because the sample of the -only id
// explains a hair more of the file than the sample of the -or-later one
// does, and the grant in the file's own words was never read on a
// notice. The file grants a later version of the licence it names, so the
// answer is the -or-later id; take the grant out and no -or-later id may
// come of it.
func TestNoticeOwnWordsGrantAnswersOrLater(t *testing.T) {
	got := testDetector().Detect("a.py", []byte(prefixedLines("#", gpl2OwnWordsHeader)+"\n\nprint('hi')\n"))
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "GPL-2.0-or-later" {
		t.Errorf("LicenseIDs = %v, want [GPL-2.0-or-later]", m.LicenseIDs)
	}
	if m.Method != MatchTypeNotice {
		t.Errorf("Method = %q, want %q", m.Method, MatchTypeNotice)
	}

	// The same header with the grant taken out: nothing may come of it as
	// or-later. A miss is allowed here, a -only id or nothing.
	bare := strings.Replace(gpl2OwnWordsHeader,
		"v.2, or (at your option) any later version", "v.2.", 1)
	if bare == gpl2OwnWordsHeader {
		t.Fatal("the grant was not found in the header, so nothing was checked")
	}
	got = testDetector().Detect("b.py", []byte(prefixedLines("#", bare)+"\n\nprint('hi')\n"))
	for _, m := range got.Matches {
		if slices.Contains(m.LicenseIDs, "GPL-2.0-or-later") {
			t.Errorf("a header with no grant gave %v, want no or-later id", m.LicenseIDs)
		}
	}
}

// gpl3OwnWordsHeader is the Red Hat header of the notice test set with
// its version changed to 3: "the GNU General Public License v.3, or (at
// your option) any later version". The GPL-2 header samples fit it a
// word at a time, and the version the file states, "v.3", must refuse
// them: the TO-FIX case answered GPL-2.0-only at 78.4%.
const gpl3OwnWordsHeader = `Copyright (C) 2023  Red Hat, Inc.

This copyrighted material is made available to anyone wishing to use,
modify, copy, or redistribute it subject to the terms and conditions of
the GNU General Public License v.3, or (at your option) any later version.
This program is distributed in the hope that it will be useful, but WITHOUT
ANY WARRANTY expressed or implied, including the implied warranties of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the GNU General
Public License for more details.  You should have received a copy of the
GNU General Public License along with this program; if not, write to the
Free Software Foundation, Inc., 51 Franklin Street, Fifth Floor, Boston,
MA 02110-1301, USA.  Any Red Hat trademarks that are incorporated in the
source code or documentation are not subject to the GNU General Public
License and may only be used or replicated with the express permission of
Red Hat, Inc.
`

// TestNoticeVersionRefusesAnotherVersion is the TO-FIX case: a header
// stating v.3 in the file's own words was answered GPL-2.0-only, because
// the "v.3" of the file never read as a version against the "version 2"
// of the GPL-2 header samples. The version the file states refuses the
// notice of another version: the answer is the -or-later id of version 3,
// and no GPL-2 id may come of it. A miss is allowed; a GPL-2 id is not.
func TestNoticeVersionRefusesAnotherVersion(t *testing.T) {
	got := testDetector().Detect("a.py", []byte(prefixedLines("#", gpl3OwnWordsHeader)+"\n\nprint('hi')\n"))
	for _, m := range got.Matches {
		for _, id := range m.LicenseIDs {
			if strings.HasPrefix(id, "GPL-2") || strings.HasPrefix(id, "LGPL") {
				t.Errorf("a header stating v.3 reported %v; want version 3 or nothing", m.LicenseIDs)
			}
		}
	}
	if len(got.Matches) != 1 {
		t.Fatalf("want one match, got %d: %+v", len(got.Matches), got.Matches)
	}
	m := got.Matches[0]
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "GPL-3.0-or-later" {
		t.Errorf("LicenseIDs = %v, want [GPL-3.0-or-later]", m.LicenseIDs)
	}
	if m.Method != MatchTypeNotice {
		t.Errorf("Method = %q, want %q", m.Method, MatchTypeNotice)
	}
}

// TestFirstVersionReadsTheAbbreviation checks the version word read: the
// "version" of a spelled-out version and the "v" of the abbreviation
// "v.3", which MatchWords cleans to "v 3". A run naming neither, or a
// digitless word after the version word, states no version.
func TestFirstVersionReadsTheAbbreviation(t *testing.T) {
	tests := []struct {
		name  string
		words []string
		want  string
		ok    bool
	}{
		{name: "spelled out", words: strings.Fields("either version 2 of the license"),
			want: "2", ok: true},
		{name: "the abbreviation v.3", words: strings.Fields("the gnu general public license v 3 or at your option"),
			want: "3", ok: true},
		{name: "the abbreviation comes first", words: strings.Fields("license v 3 later version 2"),
			want: "3", ok: true},
		{name: "no version word", words: strings.Fields("general public license 3"),
			want: "", ok: false},
		{name: "no number after the word", words: strings.Fields("version of the license"),
			want: "", ok: false},
		{name: "empty", words: nil, want: "", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := firstVersion(tt.words)
			if got != tt.want || ok != tt.ok {
				t.Errorf("firstVersion(%q) = %q, %v, want %q, %v", tt.words, got, ok, tt.want, tt.ok)
			}
		})
	}
}

// TestVersionConflictReadsTheAbbreviation checks the refusal itself: a
// "version 2" header sample against a span stating "v 3" conflicts, the
// same version does not, and a span stating no version conflicts with
// nothing.
func TestVersionConflictReadsTheAbbreviation(t *testing.T) {
	sample := strings.Fields("either version 2 of the license or any later version")
	tests := []struct {
		name string
		span []string
		want bool
	}{
		{name: "a span stating v 3", span: strings.Fields("the gnu general public license v 3 or any later version"),
			want: true},
		{name: "a span stating version 2", span: strings.Fields("either version 2 of the license"),
			want: false},
		{name: "a span stating no version", span: strings.Fields("the gnu general public license or any later version"),
			want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := versionConflict(sample, tt.span); got != tt.want {
				t.Errorf("versionConflict() = %v, want %v", got, tt.want)
			}
		})
	}
}
