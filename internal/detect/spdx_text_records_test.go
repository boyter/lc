// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"reflect"
	"slices"
	"testing"
)

// TestSpdxExpressionsAnswerWithoutLoad covers the searchcode finding:
// a valid SPDX line whose ids name different licence texts used to load
// the licence database to ask the matcher whether they were one and the
// same text. The generated spdx_text_records.go answers that without
// the data, so the Detector must stay unloaded and give the very answer
// the loaded path gives.
func TestSpdxExpressionsAnswerWithoutLoad(t *testing.T) {
	exprs := []string{
		"MIT OR Apache-2.0",
		"Apache-2.0 WITH LLVM-exception",
		"GPL-2.0-only AND MIT",
	}
	for _, expr := range exprs {
		t.Run(expr, func(t *testing.T) {
			content := []byte("// SPDX-License-Identifier: " + expr + "\npackage main\n")

			unloaded := NewDetector()
			got := unloaded.Detect("main.go", content)
			if unloaded.matcher != nil {
				t.Error("the licence data loaded for a line whose ids name different texts")
			}

			loaded := NewDetector()
			loaded.prepare()
			if loaded.matcher == nil {
				t.Fatal("the licence data failed to load for the comparison")
			}
			want := loaded.Detect("main.go", content)

			if !reflect.DeepEqual(got, want) {
				t.Errorf("unloaded answer %+v, loaded answer %+v", got, want)
			}
			if !slices.ContainsFunc(got.Matches, func(m Match) bool { return m.Method == MatchTypeSpdx }) {
				t.Errorf("no SPDX match in %+v", got.Matches)
			}
		})
	}
}

// TestSpdxAmbiguousNamesStillMatchesText checks the other side of the
// same finding: ids that are all names of one and the same licence text
// are not a certain answer, so those expressions still go to the text
// matcher, which does load the data.
func TestSpdxAmbiguousNamesStillMatchesText(t *testing.T) {
	d := NewDetector()
	got := d.Detect("main.go", []byte("// SPDX-License-Identifier: GPL-3.0-only OR GPL-3.0-or-later\npackage main\n"))
	if d.matcher == nil {
		t.Fatal("the text matcher did not load for names of one licence text")
	}
	if !spdxAmbiguousNames(got.Expressions) {
		t.Error("GPL-3.0-only OR GPL-3.0-or-later is not several names of one text")
	}
}

// TestTextRecordsMatchMatcher checks the generated spdx_text_records.go
// against the map the run-time matcher builds from the licence data:
// the builder computes the table with the same signatures, collapse and
// answer ids the matcher uses, and this is what keeps the copy from
// drifting.
func TestTextRecordsMatchMatcher(t *testing.T) {
	m := sharedMatcher()
	for id, recs := range m.idRecs {
		got := spdxTextRecords[id]
		if !slices.Equal(got, recs) {
			t.Errorf("spdxTextRecords[%q] = %v, the matcher has %v", id, got, recs)
		}
	}
	for id := range spdxTextRecords {
		if _, ok := m.idRecs[id]; !ok {
			t.Errorf("spdxTextRecords holds %q, which no record of the matcher answers", id)
		}
	}
}

// TestOneRecordText guards the semantics of the generated table's check
// with a hand-made pair: a shared record is one text, a record of its
// own is not, and an id no record answers is not.
func TestOneRecordText(t *testing.T) {
	shared := "spdx-test-shared"
	twin := "spdx-test-twin"
	other := "spdx-test-other"
	saved := spdxTextRecords
	spdxTextRecords = map[string][]int{shared: {1, 2}, twin: {2}, other: {3}}
	defer func() { spdxTextRecords = saved }()

	if !oneRecordText(map[string]bool{shared: true, twin: true}) {
		t.Error("ids of one record not reported as one text")
	}
	if oneRecordText(map[string]bool{shared: true, other: true}) {
		t.Error("ids of different records reported as one text")
	}
	if oneRecordText(map[string]bool{shared: true, "NOASSERTION": true}) {
		t.Error("an id no record answers reported as one text")
	}
}
