// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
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
