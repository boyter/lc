// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"bytes"
	"slices"
	"testing"
)

// Plan 5.2 item 3: a folder holds one licence per licence, however many
// licence files state it, and a bare GNU pair (item 1) folds into the id
// another file of the same folder states. These tests work on the
// evidence directly, as []Inherited, and on the CSV that prints it.

// evidence builds the []Inherited of a folder from (path, match) pairs.
func evidence(pairs ...[]any) []Inherited {
	out := make([]Inherited, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, Inherited{Path: p[0].(string), Matches: []Match{p[1].(Match)}})
	}
	return out
}

// match builds a match of one id by one method.
func evMatch(method string, score float64, ids ...string) Match {
	return Match{LicenseIDs: ids, Score: score, Method: method}
}

// folderAnswer returns the licences of the evidence: the ids of the kept
// matches and their paths, in the order folderLicences gives them.
func folderAnswerOf(t *testing.T, in []Inherited) (ids []string, paths []string) {
	t.Helper()
	got := folderLicences(in)
	for _, x := range got {
		if len(x.Matches) != 1 {
			t.Fatalf("inherited entry for %q holds %d matches, want one: %+v", x.Path, len(x.Matches), x.Matches)
		}
		if x.Matches[0].StartLine != 0 || x.Matches[0].EndLine != 0 {
			t.Errorf("inherited match from %q carries lines %+v", x.Path, x.Matches[0])
		}
		ids = append(ids, x.Matches[0].LicenseIDs...)
		paths = append(paths, x.Path)
	}
	return ids, paths
}

// TestFolderLicencesOnePerApacheLicence is the searchcode case: a
// LICENSE holding the Apache-2.0 text and a NOTICE naming the same
// licence are one licence, Apache-2.0, kept from the text.
func TestFolderLicencesOnePerApacheLicence(t *testing.T) {
	in := evidence(
		[]any{"LICENSE", evMatch(MatchTypeText, 96.7, "Apache-2.0")},
		[]any{"NOTICE", evMatch(MatchTypeNotice, 90.0, "Apache-2.0")},
	)
	ids, paths := folderAnswerOf(t, in)
	if !slices.Equal(ids, []string{"Apache-2.0"}) || !slices.Equal(paths, []string{"LICENSE"}) {
		t.Errorf("folder licences = %v from %v, want [Apache-2.0] from [LICENSE]", ids, paths)
	}
}

// TestFolderLicencesKeepsDifferentLicences checks two different licences
// in one folder are both kept, in the order the evidence arrives.
func TestFolderLicencesKeepsDifferentLicences(t *testing.T) {
	in := evidence(
		[]any{"LICENSE-MIT", evMatch(MatchTypeText, 96.7, "MIT")},
		[]any{"LICENSE-APACHE", evMatch(MatchTypeText, 96.7, "Apache-2.0")},
	)
	ids, paths := folderAnswerOf(t, in)
	if !slices.Equal(ids, []string{"MIT", "Apache-2.0"}) || !slices.Equal(paths, []string{"LICENSE-MIT", "LICENSE-APACHE"}) {
		t.Errorf("folder licences = %v from %v, want [MIT Apache-2.0] from [LICENSE-MIT LICENSE-APACHE]", ids, paths)
	}
}

// TestFolderLicencesKeepsTheStrongest checks the kept match of a licence
// stated twice: an SPDX line over a text over a notice, then the higher
// score, then the lower path.
func TestFolderLicencesKeepsTheStrongest(t *testing.T) {
	cases := []struct {
		what       string
		in         []Inherited
		wantPath   string
		wantMethod string
		wantScore  float64
	}{
		{"an SPDX line beats a text", evidence(
			[]any{"LICENSE", evMatch(MatchTypeText, 96.7, "MIT")},
			[]any{"COPYING", evMatch(MatchTypeSpdx, 100, "MIT")},
		), "COPYING", MatchTypeSpdx, 100},
		{"a text beats a notice", evidence(
			[]any{"NOTICE", evMatch(MatchTypeNotice, 90.0, "MIT")},
			[]any{"LICENSE", evMatch(MatchTypeText, 80.0, "MIT")},
		), "LICENSE", MatchTypeText, 80.0},
		{"a tie goes to the higher score", evidence(
			[]any{"LICENSE", evMatch(MatchTypeText, 80.0, "MIT")},
			[]any{"COPYING", evMatch(MatchTypeText, 96.7, "MIT")},
		), "COPYING", MatchTypeText, 96.7},
		{"a tie goes to the lower path", evidence(
			[]any{"LICENSE", evMatch(MatchTypeText, 90.0, "MIT")},
			[]any{"COPYING", evMatch(MatchTypeText, 90.0, "MIT")},
		), "COPYING", MatchTypeText, 90.0},
		{"the order of the evidence does not decide", evidence(
			[]any{"LICENSE", evMatch(MatchTypeText, 90.0, "MIT")},
			[]any{"zzz.txt", evMatch(MatchTypeText, 90.0, "MIT")},
		), "LICENSE", MatchTypeText, 90.0},
	}
	for _, c := range cases {
		got := folderLicences(c.in)
		if len(got) != 1 {
			t.Errorf("%s: %d licences, want one: %+v", c.what, len(got), got)
			continue
		}
		m := got[0].Matches[0]
		if got[0].Path != c.wantPath || m.Method != c.wantMethod || m.Score != c.wantScore {
			t.Errorf("%s: kept %q score %v from %q, want %q score %v from %q",
				c.what, m.Method, m.Score, got[0].Path, c.wantMethod, c.wantScore, c.wantPath)
		}
	}
}

// TestFolderLicencesGroupsByExceptions checks a match carrying an
// exception is a licence of its own: the same licence with and without
// the exception are two entries.
func TestFolderLicencesGroupsByExceptions(t *testing.T) {
	plain := evMatch(MatchTypeText, 96.7, "GPL-2.0-only")
	withExc := evMatch(MatchTypeText, 96.7, "GPL-2.0-only")
	withExc.Exceptions = []string{"Classpath-exception-2.0"}
	in := evidence(
		[]any{"LICENSE", plain},
		[]any{"LICENSE-WITH", withExc},
	)
	got := folderLicences(in)
	if len(got) != 2 {
		t.Errorf("folder licences = %+v, want two, one with the exception", got)
	}
}

// TestFolderLicencesBarePairAlone checks a bare GNU pair in a folder of
// its own stays as it is: nothing states the clause, so the folder
// carries both ids.
func TestFolderLicencesBarePairAlone(t *testing.T) {
	in := evidence(
		[]any{"LICENSE.txt", evMatch(MatchTypeText, 96.7, "GPL-2.0-only", "GPL-2.0-or-later")},
	)
	ids, _ := folderAnswerOf(t, in)
	if !slices.Equal(ids, []string{"GPL-2.0-only", "GPL-2.0-or-later"}) {
		t.Errorf("folder licences = %v, want both ids of the pair", ids)
	}
}

// TestFolderLicencesPairFoldsIntoTheStatedID is the Drupal case: a bare
// GPL v2 text and a COPYRIGHT.txt that states "any later version" leave
// the folder with GPL-2.0-or-later alone, kept from COPYRIGHT.txt.
func TestFolderLicencesPairFoldsIntoTheStatedID(t *testing.T) {
	cases := []struct {
		what     string
		stated   []string
		wantPath string
	}{
		{"into the -or-later the project states", []string{"GPL-2.0-or-later"}, "COPYRIGHT.txt"},
		{"into the -only the project states", []string{"GPL-2.0-only"}, "COPYRIGHT.txt"},
	}
	for _, c := range cases {
		in := evidence(
			[]any{"LICENSE.txt", evMatch(MatchTypeText, 96.7, "GPL-2.0-only", "GPL-2.0-or-later")},
			[]any{"COPYRIGHT.txt", evMatch(MatchTypeText, 80.8, c.stated...)},
		)
		ids, paths := folderAnswerOf(t, in)
		if !slices.Equal(ids, c.stated) || !slices.Equal(paths, []string{c.wantPath}) {
			t.Errorf("%s: folder licences = %v from %v, want %v from [%s]", c.what, ids, paths, c.stated, c.wantPath)
		}
	}
}

// TestFolderLicencesPairWithBothStatedStays checks a folder that states
// both ids of one licence keeps all three: there is nothing to choose
// between, so nothing is folded away.
func TestFolderLicencesPairWithBothStatedStays(t *testing.T) {
	in := evidence(
		[]any{"LICENSE.txt", evMatch(MatchTypeText, 96.7, "GPL-2.0-only", "GPL-2.0-or-later")},
		[]any{"COPYRIGHT.txt", evMatch(MatchTypeText, 80.8, "GPL-2.0-only")},
		[]any{"NOTICE", evMatch(MatchTypeNotice, 70.0, "GPL-2.0-or-later")},
	)
	ids, paths := folderAnswerOf(t, in)
	want := []string{"GPL-2.0-only", "GPL-2.0-or-later", "GPL-2.0-only", "GPL-2.0-or-later"}
	if !slices.Equal(ids, want) || !slices.Equal(paths, []string{"LICENSE.txt", "COPYRIGHT.txt", "NOTICE"}) {
		t.Errorf("folder licences = %v from %v, want %v from [LICENSE.txt COPYRIGHT.txt NOTICE]", ids, paths, want)
	}
}

// TestFolderLicencesPairOfAnotherLicenceStays checks a stated GPL-3.0 in
// the same folder as a bare GPL v2 pair folds nothing: the version is
// part of the licence.
func TestFolderLicencesPairOfAnotherLicenceStays(t *testing.T) {
	in := evidence(
		[]any{"LICENSE.txt", evMatch(MatchTypeText, 96.7, "GPL-2.0-only", "GPL-2.0-or-later")},
		[]any{"COPYING", evMatch(MatchTypeText, 80.8, "GPL-3.0-or-later")},
	)
	ids, _ := folderAnswerOf(t, in)
	want := []string{"GPL-2.0-only", "GPL-2.0-or-later", "GPL-3.0-or-later"}
	if !slices.Equal(ids, want) {
		t.Errorf("folder licences = %v, want %v", ids, want)
	}
}

// TestFolderLicencesInCSV checks the CSV's two inherited columns go
// through the same rule: Apache-2.0 stated by a LICENSE text and a
// NOTICE is one entry, from the LICENSE.
func TestFolderLicencesInCSV(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			evMatch(MatchTypeText, 96.7, "Apache-2.0"),
		}}},
		{Path: "NOTICE", Detection: Detection{LicenceFile: true, Matches: []Match{
			evMatch(MatchTypeNotice, 90.0, "Apache-2.0"),
		}}},
		inheritPlain("a.go"),
	}
	f, err := NewFormatter("csv", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	want := "path,licenses,confidence,start_line,end_line,expressions,license_file,truncated,binary,not_regular,inherited_licenses,inherited_from,error\n" +
		"LICENSE,Apache-2.0,96.7,,,,true,false,false,false,,,\n" +
		"NOTICE,Apache-2.0,90.0,,,,true,false,false,false,,,\n" +
		"a.go,,,,,,false,false,false,false,Apache-2.0,LICENSE,\n"
	if buf.String() != want {
		t.Errorf("csv format =\n%q\nwant\n%q", buf.String(), want)
	}
}

// TestFolderLicencesInTable checks the wide table shows one inherited
// row for the folder, with the path of the kept evidence.
func TestFolderLicencesInTable(t *testing.T) {
	results := []FileResult{
		{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
			evMatch(MatchTypeText, 96.7, "Apache-2.0"),
		}}},
		{Path: "NOTICE", Detection: Detection{LicenceFile: true, Matches: []Match{
			evMatch(MatchTypeNotice, 90.0, "Apache-2.0"),
		}}},
		inheritPlain("a.go"),
	}
	f, err := NewFormatter("tabular", FormatOptions{Inherit: true})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if n := bytes.Count([]byte(out), []byte("Apache-2.0")); n != 3 {
		t.Errorf("table mentions Apache-2.0 %d times, want 3 (two licence rows and the inherited row):\n%s", n, out)
	}
	// The inherited rows of the file that only inherits: one, for the
	// licence of the folder, from the file the strongest evidence is in.
	rows := inheritedRows(inheritedOf(t, NewReport(results), "a.go"))
	if len(rows) != 1 || rows[0] != (inheritedLicence{"Apache-2.0", "LICENSE"}) {
		t.Errorf("inherited rows = %+v, want one row for Apache-2.0 from LICENSE", rows)
	}
}
