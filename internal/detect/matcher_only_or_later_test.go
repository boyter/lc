// SPDX-License-Identifier: AGPL-3.0-only

package detect

// Plan 5.2 item 1: a full-text match for a licence whose record holds the
// -only and -or-later pair of one id, and whose own file states no grant
// of a later version, carries BOTH ids, the -only one first. The tables
// show the base and say in the Note column that the choice is not stated;
// JSON and CSV carry both ids; a notice or an SPDX line that states the
// clause keeps reporting exactly what it says.
//
// The texts are the real ones from assets/database/licenses, so the test
// reads what the database was built from and not a copy of it.

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// spdxAssetText returns the licenseText of one SPDX licence JSON under
// assets/database/licenses: the text a real repository's LICENSE holds.
func spdxAssetText(t *testing.T, id string) string {
	t.Helper()
	b, err := os.ReadFile("../../assets/database/licenses/" + id + ".json")
	if err != nil {
		t.Fatalf("reading the SPDX data for %s: %v", id, err)
	}
	var spdx struct {
		LicenseText string `json:"licenseText"`
	}
	if err := json.Unmarshal(b, &spdx); err != nil {
		t.Fatalf("decoding the SPDX data for %s: %v", id, err)
	}
	if spdx.LicenseText == "" {
		t.Fatalf("the SPDX data for %s holds no licenseText", id)
	}
	return spdx.LicenseText
}

// onlyOneID is the assertion every case below makes: the match carries
// exactly these ids, in this order.
func wantIDs(t *testing.T, what string, got []License, want []string) {
	t.Helper()
	if len(got) != 1 {
		t.Errorf("%s: %d matches, want one: %+v", what, len(got), got)
		return
	}
	if len(got[0].LicenseIds) != len(want) {
		t.Errorf("%s: ids = %v, want %v", what, got[0].LicenseIds, want)
		return
	}
	for i := range want {
		if got[0].LicenseIds[i] != want[i] {
			t.Errorf("%s: ids = %v, want %v", what, got[0].LicenseIds, want)
			return
		}
	}
	if got[0].MatchType != MatchTypeText {
		t.Errorf("%s: method = %q, want Text", what, got[0].MatchType)
	}
}

// TestBareGPL2TextCarriesBothIDs checks the Drupal case: a LICENSE.txt
// holding the bare GPL v2 text, and nothing about a later version,
// answers both ids. The text says neither only nor or-later.
func TestBareGPL2TextCarriesBothIDs(t *testing.T) {
	got := sharedMatcher().guess([]byte(spdxAssetText(t, "GPL-2.0-only")))
	wantIDs(t, "the bare GPL-2.0 text", got, []string{"GPL-2.0-only", "GPL-2.0-or-later"})
}

// TestBareGNUTextsCarryTheirPairs checks the same rule over the other GNU
// licences of the data: every record holding the pair answers both of its
// ids on a bare text.
func TestBareGNUTextsCarryTheirPairs(t *testing.T) {
	for _, id := range []string{"LGPL-2.1-only", "AGPL-3.0-only"} {
		want := []string{
			strings.TrimSuffix(id, "-only") + "-only",
			strings.TrimSuffix(id, "-only") + "-or-later",
		}
		got := sharedMatcher().guess([]byte(spdxAssetText(t, id)))
		wantIDs(t, "the bare "+id+" text", got, want)
	}
}

// The grant of a later version, in a file's own words and not the words
// of the licence itself: the license is named and the version is spelled
// the way the licence's own appendix does not spell it.
const gpl2OwnGrant = "Copyright 2026 Some Person. This file is free " +
	"software: you may redistribute it and/or change it under the terms " +
	"published by the Free Software Foundation; either version 2 of the " +
	"GNU General Public License, or (at your option) any later version. " +
	"The terms are set out below.\n\n"

// TestGPL2TextWithOwnGrantAnswersOrLater checks the file's own prose
// stating the clause answers the -or-later id alone: the pair is for a
// file that does not say.
func TestGPL2TextWithOwnGrantAnswersOrLater(t *testing.T) {
	got := sharedMatcher().guess([]byte(gpl2OwnGrant + spdxAssetText(t, "GPL-2.0-only")))
	wantIDs(t, "the GPL-2.0 text under the file's own grant", got,
		[]string{"GPL-2.0-or-later"})
}

// TestGPL2TextWithTheAppendixGrantIsRefused pins what the grant rule does
// with the sentence every GPL v2 file carries in its own "how to apply"
// appendix: "This program is free software; you can redistribute it ...
// either version 2 of the License, or (at your option) any later
// version." Those are the licence's own words in order, so they are the
// licence and not the file's, and the answer stays the pair. That rule
// predates plan 5.2 item 1 and is unchanged by it; were it ever to
// change, this test changes with it.
func TestGPL2TextWithTheAppendixGrantIsRefused(t *testing.T) {
	after := spdxAssetText(t, "GPL-2.0-only") +
		"\n\nThis program is free software; you can redistribute it and/or " +
		"modify it under the terms of the GNU General Public License as " +
		"published by the Free Software Foundation; either version 2 of the " +
		"License, or (at your option) any later version.\n"
	got := sharedMatcher().guess([]byte(after))
	wantIDs(t, "the GPL-2.0 text with the appendix grant after it", got,
		[]string{"GPL-2.0-only", "GPL-2.0-or-later"})

	// The same sentence ahead of the text is no different.
	got = sharedMatcher().guess([]byte("This program is free software; you can " +
		"redistribute it and/or modify it under the terms of the GNU General " +
		"Public License as published by the Free Software Foundation; either " +
		"version 2 of the License, or (at your option) any later version.\n\n" +
		spdxAssetText(t, "GPL-2.0-only")))
	wantIDs(t, "the GPL-2.0 text with the appendix grant before it", got,
		[]string{"GPL-2.0-only", "GPL-2.0-or-later"})
}

// TestGPL2SpdxLineAnswersOnlyThat checks a line that states the clause
// keeps reporting exactly what it says: no second id is added to an SPDX
// line, whatever the licence.
func TestGPL2SpdxLineAnswersOnlyThat(t *testing.T) {
	res := NewDetector().Detect("main.go",
		[]byte("// SPDX-License-Identifier: GPL-2.0-only\npackage main\n"))
	if err := NewDetector().Err(); err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) != 1 {
		t.Fatalf("the SPDX line gave %d matches, want one: %+v", len(res.Matches), res.Matches)
	}
	m := res.Matches[0]
	if m.Method != MatchTypeSpdx {
		t.Errorf("method = %q, want SPDX", m.Method)
	}
	if len(m.LicenseIDs) != 1 || m.LicenseIDs[0] != "GPL-2.0-only" {
		t.Errorf("ids = %v, want [GPL-2.0-only]", m.LicenseIDs)
	}
}

// TestPairTablesShowTheBase checks the two tables over a bare GPL-2.0
// text: the Licence cell shows "GPL-2.0", with the suffix off, and the
// wide table's Note column says the choice is not stated. The rows are
// the whole table, so the columns are checked too.
func TestPairTablesShowTheBase(t *testing.T) {
	text := []byte(spdxAssetText(t, "GPL-2.0-only"))
	d := NewDetector()
	res := d.Detect("LICENSE", text)
	if err := d.Err(); err != nil {
		t.Fatal(err)
	}
	report := NewReport([]FileResult{{Path: "LICENSE", Detection: res}})

	for _, layout := range tableLayouts() {
		// The Note column is the wide table's alone: the narrow one
		// has no such column and shows none.
		wantNote := ""
		if layout.what == "wide" {
			wantNote = onlyOrLaterNote
		}
		f, err := NewFormatter("tabular", FormatOptions{Wide: layout.what == "wide"})
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := f.Format(&buf, report); err != nil {
			t.Fatalf("%s table: %v", layout.what, err)
		}
		out := buf.String()
		path, licence, gotNote, conf := rowCells(t, layout, pairTableRow(t, out))
		if path != "LICENSE" {
			t.Errorf("%s table row path = %q, want LICENSE", layout.what, path)
		}
		if licence != "GPL-2.0" {
			t.Errorf("%s table row licence = %q, want GPL-2.0", layout.what, licence)
		}
		if gotNote != wantNote {
			t.Errorf("%s table row note = %q, want %q", layout.what, gotNote, wantNote)
		}
		if conf != "100.0%" {
			t.Errorf("%s table row confidence = %q, want 100.0%%", layout.what, conf)
		}
		if strings.Contains(out, "GPL-2.0-only") || strings.Contains(out, "GPL-2.0-or-later") {
			t.Errorf("%s table shows a suffixed id:\n%s", layout.what, out)
		}
		switch layout.what {
		case "wide":
			checkExactWideWidth(t, out)
		default:
			checkExactNarrowWidth(t, out)
		}
	}
}

// pairTableRow returns the one row of a table of one file, the line
// between the second rule and the closing one.
func pairTableRow(t *testing.T, out string) string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) < 6 {
		t.Fatalf("the table holds %d lines, want at least six:\n%s", len(lines), out)
	}
	return lines[3]
}

// TestPairWithExceptionShowsBaseWithException checks a text match that
// also carries an exception: the pair shows as the base with the WITH
// after it, as it does today, and CSV carries both ids.
func TestPairWithExceptionShowsBaseWithException(t *testing.T) {
	m := Match{
		LicenseIDs: []string{"GPL-2.0-only", "GPL-2.0-or-later"},
		Exceptions: []string{"Classpath-exception-2.0"},
		Score:      99.9, Method: MatchTypeText,
	}
	if got, want := matchDisplay(m), "GPL-2.0 WITH Classpath-exception-2.0"; got != want {
		t.Errorf("matchDisplay = %q, want %q", got, want)
	}
	if got, want := matchNote(m), onlyOrLaterNote; got != want {
		t.Errorf("matchNote = %q, want %q", got, want)
	}
	if got, want := matchCell(m), "GPL-2.0-only|GPL-2.0-or-later WITH Classpath-exception-2.0"; got != want {
		t.Errorf("matchCell = %q, want %q", got, want)
	}

	// CSV carries the ids of a match as it carries any ids, both of
	// them joined with "|".
	f, err := NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	report := NewReport([]FileResult{{
		Path:      "LICENSE",
		Detection: Detection{Matches: []Match{m}},
	}})
	if err := f.Format(&buf, report); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("the CSV holds %d rows, want a header and one: %q", len(rows), buf.String())
	}
	want := "GPL-2.0-only|GPL-2.0-or-later WITH Classpath-exception-2.0"
	if rows[1][1] != want {
		t.Errorf("the CSV licenses column = %q, want %q", rows[1][1], want)
	}
}

// TestOnlyOrLaterBase checks which matches show the base: exactly the two
// ids of one pair. A match of one id, or of a pair with anything else
// beside it, shows its ids as they are.
func TestOnlyOrLaterBase(t *testing.T) {
	for _, tt := range []struct {
		name string
		ids  []string
		want string
	}{
		{name: "the pair", ids: []string{"X-1.0-only", "X-1.0-or-later"}, want: "X-1.0"},
		{name: "the pair the other way round", ids: []string{"X-1.0-or-later", "X-1.0-only"}, want: "X-1.0"},
		{name: "one id", ids: []string{"X-1.0-only"}, want: ""},
		{name: "the pair beside another licence", ids: []string{"X-1.0-only", "X-1.0-or-later", "MIT"}, want: ""},
		{name: "two licences", ids: []string{"X-1.0-only", "Y-2.0-or-later"}, want: ""},
		{name: "no pair", ids: []string{"X-1.0"}, want: ""},
		{name: "no ids", ids: nil, want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := onlyOrLaterBase(Match{LicenseIDs: tt.ids}); got != tt.want {
				t.Errorf("onlyOrLaterBase(%v) = %q, want %q", tt.ids, got, tt.want)
			}
		})
	}
}

// rowCells splits one row of a table into its cells by the column widths
// of the layout, the gaps between them aside. Every cell of the rows this
// test reads is ASCII, so a display column is also a byte and the row can
// be cut by index; a wide character would need displayWidth.
func rowCells(t *testing.T, layout tableLayout, row string) (path, licence, note, conf string) {
	t.Helper()
	for i := 0; i < len(row); i++ {
		if row[i] >= 0x80 {
			t.Fatalf("the row %q is not ASCII, so it cannot be cut by index", row)
		}
	}
	off := 0
	cell := func(width int) string {
		if off+width > len(row) {
			t.Fatalf("the row %q is %d bytes, short of the %d columns of the %s table", row, len(row), off+width, layout.what)
		}
		s := strings.TrimRight(row[off:off+width], " ")
		off += width + len(layout.gap)
		return s
	}
	path = cell(layout.pathWidth)
	licence = cell(layout.licenceWidth)
	if layout.what == "wide" {
		note = cell(wideNoteWidth)
	}
	conf = strings.TrimSpace(row[min(off, len(row)):])
	return path, licence, note, conf
}
