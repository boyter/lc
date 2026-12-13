// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// These tests never load the licence data: they only check classification,
// the changes and the baseline comparison on data written here.

func TestClassifies(t *testing.T) {
	tests := []struct {
		name     string
		matches  []licenceMatch
		expected string
		want     Outcome
	}{
		{
			name:     "right with one match",
			matches:  []licenceMatch{{LicenseIDs: []string{"MIT"}, Score: 96}},
			expected: "MIT",
			want:     OutcomeRight,
		},
		{
			name: "right when the id is listed second",
			matches: []licenceMatch{
				{LicenseIDs: []string{"GPL-3.0-or-later", "GPL-3.0-only"}, Score: 95},
			},
			expected: "GPL-3.0-only",
			want:     OutcomeRight,
		},
		{
			name: "extra when the expected licence comes with others",
			matches: []licenceMatch{
				{LicenseIDs: []string{"MIT"}, Score: 96},
				{LicenseIDs: []string{"JSON"}, Score: 96},
			},
			expected: "MIT",
			want:     OutcomeExtra,
		},
		{
			name:     "wrong when nothing expected matches",
			matches:  []licenceMatch{{LicenseIDs: []string{"JSON"}, Score: 90}},
			expected: "MIT",
			want:     OutcomeWrong,
		},
		{
			name:     "missed when a licence is expected but nothing matches",
			matches:  nil,
			expected: "MIT",
			want:     OutcomeMissed,
		},
		{
			name:     "negative right when nothing matches",
			matches:  nil,
			expected: "",
			want:     OutcomeRight,
		},
		{
			name:     "negative wrong when anything matches",
			matches:  []licenceMatch{{LicenseIDs: []string{"MIT"}, Score: 80}},
			expected: "",
			want:     OutcomeWrong,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classifies(tt.matches, tt.expected); got != tt.want {
				t.Errorf("classifies() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTopIsExpected(t *testing.T) {
	tests := []struct {
		name     string
		matches  []licenceMatch
		expected string
		want     bool
	}{
		{
			name:     "top is the expected licence",
			matches:  []licenceMatch{{LicenseIDs: []string{"MIT"}, Score: 96}},
			expected: "MIT",
			want:     true,
		},
		{
			name: "top picks the highest score, not the first",
			matches: []licenceMatch{
				{LicenseIDs: []string{"JSON"}, Score: 97},
				{LicenseIDs: []string{"MIT"}, Score: 96},
			},
			expected: "MIT",
			want:     false,
		},
		{
			name: "top accepts an identical-text id",
			matches: []licenceMatch{
				{LicenseIDs: []string{"GPL-3.0-or-later", "GPL-3.0-only"}, Score: 95},
			},
			expected: "GPL-3.0-only",
			want:     true,
		},
		{
			name:     "negative top when nothing matches",
			matches:  nil,
			expected: "",
			want:     true,
		},
		{
			name:     "negative not top when something matches",
			matches:  []licenceMatch{{LicenseIDs: []string{"MIT"}, Score: 80}},
			expected: "",
			want:     false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := topIsExpected(tt.matches, tt.expected); got != tt.want {
				t.Errorf("topIsExpected() = %v, want %v", got, tt.want)
			}
		})
	}
}

const changeInput = "The Program\n\nis licensed here.\n\n" +
	"Copyright (c) <year> <copyright holders> and [yyyy] by [name of copyright owner].\n" +
	"Long paragraph that has more words than fit into sixty columns in one line and needs reflow.\n"

func TestChangeCopyright(t *testing.T) {
	got := changeCopyright(changeInput)
	for _, bad := range []string{"<year>", "[yyyy]", "<copyright holders>", "[name of copyright owner]"} {
		if strings.Contains(got, bad) {
			t.Errorf("changeCopyright left %q in the text", bad)
		}
	}
	for _, want := range []string{"2024", "Jane Doe", "Copyright (c) 2024 Jane Doe"} {
		if !strings.Contains(got, want) {
			t.Errorf("changeCopyright is missing %q:\n%s", want, got)
		}
	}
}

func TestChangeRewrap(t *testing.T) {
	got := changeRewrap(changeInput)
	if !strings.Contains(got, "\n\n") {
		t.Error("changeRewrap removed the paragraph break")
	}
	for i, line := range strings.Split(got, "\n") {
		if len(line) > 60 {
			t.Errorf("line %d is %d columns, want at most 60: %q", i+1, len(line), line)
		}
	}
}

func TestChangeSlashes(t *testing.T) {
	got := changeSlashes("one\ntwo\n")
	if got != "// one\n// two\n" {
		t.Errorf("changeSlashes() = %q", got)
	}
}

func TestChangeBlock(t *testing.T) {
	got := changeBlock("one\ntwo")
	want := "/*\n * one\n * two\n*/\n"
	if got != want {
		t.Errorf("changeBlock() = %q, want %q", got, want)
	}
}

func TestChangeSurrounded(t *testing.T) {
	got := changeSurrounded("LICENCE TEXT")
	if !strings.HasPrefix(got, surroundingProse) || !strings.HasSuffix(got, surroundingProse) {
		t.Error("changeSurrounded did not put prose before and after")
	}
	if !strings.Contains(got, "\nLICENCE TEXT\n") {
		t.Error("changeSurrounded lost the licence text")
	}
}

func TestChangeCut(t *testing.T) {
	in := strings.Repeat("ab", 100) // 200 bytes
	got := changeCut(in)
	if len(got) != 150 {
		t.Errorf("changeCut() length = %d, want 150", len(got))
	}
	if !strings.HasPrefix(in, got) {
		t.Error("changeCut did not keep the start of the text")
	}
}

func TestCapContent(t *testing.T) {
	big := make([]byte, 200_000)
	got := capContent(big)
	if len(got) != 100_000 {
		t.Errorf("capContent() length = %d, want 100000", len(got))
	}
	small := []byte("hello")
	if got := capContent(small); !slices.Equal(got, small) {
		t.Error("capContent changed a short input")
	}
}

func TestSampleCases(t *testing.T) {
	in := []Case{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}, {Name: "e"}}
	if got := sampleCases(in, 2); len(got) != 3 || got[0].Name != "a" || got[1].Name != "c" || got[2].Name != "e" {
		t.Errorf("sampleCases(2) = %v", got)
	}
	if got := sampleCases(in, 0); len(got) != 5 {
		t.Errorf("sampleCases(0) kept %d cases, want 5", len(got))
	}
	if got := sampleCases(in, 1); len(got) != 5 {
		t.Errorf("sampleCases(1) kept %d cases, want 5", len(got))
	}
}

func baseReport() *Report {
	right := Counts{Cases: 10, Right: 8, Wrong: 2, Top: 9}
	r := &Report{Sets: map[string]SetResult{
		"spdx": {Counts: right},
		"changed": {
			Counts: Counts{Cases: 20, Right: 10, Extra: 4, Wrong: 6, Top: 12},
			Subs:   map[string]Counts{"copyright": {Cases: 10, Right: 5, Wrong: 5, Top: 6}},
		},
	}}
	return r
}

func TestCompareSame(t *testing.T) {
	if problems := compare(baseReport(), baseReport()); len(problems) != 0 {
		t.Errorf("compare with itself = %v, want no problems", problems)
	}
}

func TestCompareWorse(t *testing.T) {
	cur := baseReport()
	// right falls, extra rises, wrong rises, top falls, cases change
	c := cur.Sets["spdx"].Counts
	c.Right, c.Extra, c.Wrong, c.Top, c.Cases = 6, 1, 3, 8, 11
	sp := cur.Sets["spdx"]
	sp.Counts = c
	cur.Sets["spdx"] = sp
	sub := cur.Sets["changed"].Subs["copyright"]
	sub.Right, sub.Wrong = 3, 7
	cur.Sets["changed"].Subs["copyright"] = sub
	problems := compare(baseReport(), cur)
	// five for the spdx set: cases, right, extra, wrong and top;
	// two for the copyright sub-count: right and wrong.
	if len(problems) != 7 {
		t.Fatalf("compare() = %v, want seven problems", problems)
	}
	joined := strings.Join(problems, "\n")
	for _, want := range []string{
		`set "spdx": cases changed from 10 to 11`,
		`set "spdx": right changed from 8 to 6`,
		`set "spdx": extra changed from 0 to 1`,
		`set "spdx": wrong changed from 2 to 3`,
		`set "spdx": top changed from 9 to 8`,
		`set "changed" sub-count "copyright": right changed from 5 to 3`,
		`set "changed" sub-count "copyright": wrong changed from 5 to 7`,
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("problems missing %q", want)
		}
	}
}

func TestCompareMissingSet(t *testing.T) {
	cur := baseReport()
	delete(cur.Sets, "changed")
	problems := compare(baseReport(), cur)
	if len(problems) != 1 || !strings.Contains(problems[0], `"changed"`) {
		t.Errorf("compare() = %v, want one problem about changed", problems)
	}
}

func TestCompareBetter(t *testing.T) {
	cur := baseReport()
	c := cur.Sets["spdx"].Counts
	c.Right, c.Wrong, c.Top = 10, 0, 10
	sp := cur.Sets["spdx"]
	sp.Counts = c
	cur.Sets["spdx"] = sp
	if problems := compare(baseReport(), cur); len(problems) != 0 {
		t.Fatalf("compare() = %v, want no problems", problems)
	}
	if !better(baseReport(), cur) {
		t.Error("better() = false, want true when only numbers improved")
	}
	if better(baseReport(), baseReport()) {
		t.Error("better() = true for an identical report")
	}
}

func TestExpectedLabels(t *testing.T) {
	src := spdxSource{Retired: map[string]bool{
		// The retired spellings of the 3.29.0 data, as the data holds
		// them: two still carry their own older wording.
		"GPL-2.0":       true,
		"GPL-2.0+":      true,
		"GPL-3.0+":      true,
		"LGPL-3.0+":     true,
		"Net-SNMP":      true,
		"GPL-2.0-only":  false,
		"LGPL-3.0-only": false,
	}, Same: map[string][]string{
		// A GNU family: one text under the -only and -or-later ids and
		// the bare id SPDX retired.
		"GPL-2.0-only":     {"GPL-2.0", "GPL-2.0-only", "GPL-2.0-or-later"},
		"GPL-2.0-or-later": {"GPL-2.0", "GPL-2.0-only", "GPL-2.0-or-later"},
		"GPL-2.0":          {"GPL-2.0", "GPL-2.0-only", "GPL-2.0-or-later"},
		// A twin that is not an only/or-later pair: the base, the
		// shortest id, is the answer.
		"MPL-2.0":                       {"MPL-2.0", "MPL-2.0-no-copyleft-exception"},
		"MPL-2.0-no-copyleft-exception": {"MPL-2.0", "MPL-2.0-no-copyleft-exception"},
		// A family whose variants each carry their own -only and
		// -or-later id over the one text: the answer is the -only of
		// the shortest name, as the matcher answers by.
		"GFDL-1.1": {"GFDL-1.1", "GFDL-1.1-invariants-only", "GFDL-1.1-invariants-or-later",
			"GFDL-1.1-no-invariants-only", "GFDL-1.1-no-invariants-or-later",
			"GFDL-1.1-only", "GFDL-1.1-or-later"},
		"GFDL-1.1-invariants-only": {"GFDL-1.1", "GFDL-1.1-invariants-only", "GFDL-1.1-invariants-or-later",
			"GFDL-1.1-no-invariants-only", "GFDL-1.1-no-invariants-or-later",
			"GFDL-1.1-only", "GFDL-1.1-or-later"},
		"GFDL-1.1-or-later": {"GFDL-1.1", "GFDL-1.1-invariants-only", "GFDL-1.1-invariants-or-later",
			"GFDL-1.1-no-invariants-only", "GFDL-1.1-no-invariants-or-later",
			"GFDL-1.1-only", "GFDL-1.1-or-later"},
		// An id on its own keeps its name.
		"MIT": {"MIT"},
		// A retired id whose older wording no current id carries.
		"GPL-3.0+":  {"GPL-3.0+"},
		"LGPL-3.0+": {"LGPL-3.0+"},
		"Net-SNMP":  {"Net-SNMP"},
	}}
	src.Texts = map[string]string{
		"GPL-3.0-only":  "text",
		"LGPL-3.0-only": "text",
		"GPL-3.0+":      "older text",
		"LGPL-3.0+":     "older text",
		"Net-SNMP":      "text",
	}
	gfdlAll := "GFDL-1.1-only"
	tests := []struct{ id, want string }{
		{"GPL-2.0-only", "GPL-2.0-only"},
		{"GPL-2.0-or-later", "GPL-2.0-only"},
		{"GPL-2.0", "GPL-2.0-only"},
		{"MPL-2.0", "MPL-2.0"},
		{"MPL-2.0-no-copyleft-exception", "MPL-2.0"},
		{"MIT", "MIT"},
		{"GFDL-1.1", gfdlAll},
		{"GFDL-1.1-invariants-only", gfdlAll},
		{"GFDL-1.1-or-later", gfdlAll},
		// The retired "+" spellings fold to the current -only id the
		// data holds for them, and one with no current id keeps its own.
		{"GPL-3.0+", "GPL-3.0-only"},
		{"LGPL-3.0+", "LGPL-3.0-only"},
		{"Net-SNMP", "Net-SNMP"},
	}
	for _, tt := range tests {
		if got := src.expected(tt.id); got != tt.want {
			t.Errorf("expected(%q) = %q, want %q", tt.id, got, tt.want)
		}
	}
}

func TestExpectedOnRealData(t *testing.T) {
	src, err := readLicenceTexts(filepath.Join("..", "database", "licenses"))
	if err != nil {
		t.Fatalf("readLicenceTexts: %v", err)
	}
	// The agreed rule, checked on every text the data holds: a bare GNU
	// text is labelled with its -only id, and a text shared by ids that
	// are not an only/or-later pair with the base id. Which ids those
	// are comes from the data, so none is named here.
	for id, group := range src.Same {
		if len(group) < 2 {
			continue
		}
		want := src.expected(id)
		for _, twin := range group {
			if got := src.expected(twin); got != want {
				t.Errorf("text of %s and %s: labels differ, %q and %q", id, twin, want, got)
			}
		}
		if !strings.HasSuffix(want, "-only") && len(want) != 0 {
			// A group labelled with something other than an -only id
			// must be labelled with its shortest id, the base.
			shortest := group[0]
			for _, g := range group {
				if len(g) < len(shortest) {
					shortest = g
				}
			}
			if want != shortest {
				t.Errorf("text of %s: label %q, want the base %q", id, want, shortest)
			}
		}
	}
	// And on the real data every retired id still spelled with the old
	// "+" of "or later", whose current -only form the release holds, is
	// labelled with that form: a retired spelling is never the answer
	// where a current id of the same licence exists.
	for id := range src.Retired {
		if !src.Retired[id] || !strings.HasSuffix(id, "+") {
			continue
		}
		cur := strings.TrimSuffix(id, "+") + "-only"
		if src.Texts[cur] == "" || src.Retired[cur] {
			continue
		}
		if got := src.expected(id); got != cur {
			t.Errorf("expected(%q) = %q, want the current %q", id, got, cur)
		}
	}
}
