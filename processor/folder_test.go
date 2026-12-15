// SPDX-License-Identifier: AGPL-3.0-only

// Plan 5.2 item 3 over the library's answer: Chain.Effective gives one
// match per licence of a folder, however many licence files state it,
// and a bare GNU pair folds into the id the folder states. The rule is
// the command line's own (detect's folderLicences), reached through
// detect.MergeInherited, and these tests check the Tree goes through it.
//
// Like tree_test.go they use only the public API, from outside the
// package.

package processor_test

import (
	"slices"
	"testing"

	"github.com/boyter/lc/v2/processor"
)

// licenceFile builds the detection of a licence file identified by one
// method at one score.
func licenceFile(method string, score float64, ids ...string) processor.Detection {
	return processor.Detection{
		LicenceFile: true,
		Matches: []processor.Match{{
			LicenseIDs: ids, Method: method, Score: score,
		}},
	}
}

// TestEffectiveOneMatchPerLicence is the searchcode case: LICENSE holds
// the Apache-2.0 text and NOTICE names the same licence, so the folder
// has one licence and the file under it inherits one match.
func TestEffectiveOneMatchPerLicence(t *testing.T) {
	tree := processor.NewTree()
	tree.Add("LICENSE", licenceFile(processor.MatchTypeText, 96.7, "Apache-2.0"))
	tree.Add("NOTICE", licenceFile(processor.MatchTypeNotice, 90.0, "Apache-2.0"))
	tree.Add("src/a.go", processor.Detection{})
	tree.Freeze()

	chain := tree.Under("src/a.go")
	eff := chain.Effective()
	if len(eff) != 1 || !slices.Equal(eff[0].LicenseIDs, []string{"Apache-2.0"}) {
		t.Fatalf("effective of src/a.go = %+v, want one Apache-2.0 match", eff)
	}
	if eff[0].Method != processor.MatchTypeText {
		t.Errorf("effective method = %q, want the text of LICENSE", eff[0].Method)
	}
	// The chain still shows every licence file of the folder: the merge
	// is the answer, not the evidence.
	want := []string{
		"file src/a.go ",
		"licence LICENSE Apache-2.0",
		"licence NOTICE Apache-2.0",
	}
	if !slices.Equal(links(chain), want) {
		t.Errorf("chain of src/a.go = %v, want %v", links(chain), want)
	}
}

// TestEffectiveKeepsTwoLicences checks two different licences in one
// folder are both in the answer.
func TestEffectiveKeepsTwoLicences(t *testing.T) {
	tree := processor.NewTree()
	tree.Add("LICENSE-MIT", licenceFile(processor.MatchTypeText, 96.7, "MIT"))
	tree.Add("LICENSE-APACHE", licenceFile(processor.MatchTypeText, 96.7, "Apache-2.0"))
	tree.Add("a.go", processor.Detection{})
	tree.Freeze()

	// Sorted by path, as the chain lists the licence files.
	if eff := tree.Under("a.go").Effective(); !slices.Equal(ids(eff), []string{"Apache-2.0", "MIT"}) {
		t.Errorf("effective of a.go = %v, want Apache-2.0 and MIT", ids(eff))
	}
}

// TestEffectivePairFoldsIntoTheStatedID is the Drupal case: a bare GPL v2
// text and a COPYRIGHT.txt stating "any later version" answer
// GPL-2.0-or-later alone, and a folder holding the bare pair and nothing
// else keeps both ids.
func TestEffectivePairFoldsIntoTheStatedID(t *testing.T) {
	drupal := processor.NewTree()
	drupal.Add("LICENSE.txt", licenceFile(processor.MatchTypeText, 96.7, "GPL-2.0-only", "GPL-2.0-or-later"))
	drupal.Add("COPYRIGHT.txt", licenceFile(processor.MatchTypeText, 80.8, "GPL-2.0-or-later"))
	drupal.Add("src/a.module", processor.Detection{})
	drupal.Freeze()
	if eff := drupal.Under("src/a.module").Effective(); !slices.Equal(ids(eff), []string{"GPL-2.0-or-later"}) {
		t.Errorf("effective of src/a.module = %v, want GPL-2.0-or-later alone", ids(eff))
	}

	bare := processor.NewTree()
	bare.Add("LICENSE.txt", licenceFile(processor.MatchTypeText, 96.7, "GPL-2.0-only", "GPL-2.0-or-later"))
	bare.Add("src/a.module", processor.Detection{})
	bare.Freeze()
	if eff := bare.Under("src/a.module").Effective(); !slices.Equal(ids(eff), []string{"GPL-2.0-only", "GPL-2.0-or-later"}) {
		t.Errorf("effective of the bare pair = %v, want both ids of the pair", ids(eff))
	}

	// The fallback path, for a file in a directory the Tree knows
	// nothing about, goes through the same rule.
	fallback := processor.NewTree()
	fallback.Add("LICENSE.txt", licenceFile(processor.MatchTypeText, 96.7, "GPL-2.0-only", "GPL-2.0-or-later"))
	fallback.Add("COPYRIGHT.txt", licenceFile(processor.MatchTypeText, 80.8, "GPL-2.0-or-later"))
	fallback.Freeze()
	if eff := fallback.Under("never/added.go").Effective(); !slices.Equal(ids(eff), []string{"GPL-2.0-or-later"}) {
		t.Errorf("effective of never/added.go = %v, want GPL-2.0-or-later alone", ids(eff))
	}
}
