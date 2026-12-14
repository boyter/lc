// SPDX-License-Identifier: AGPL-3.0-only

// Tests for the findings of Codex's review of PR #55 (../codex-review.md)
// that land in Tree: 7, Effective must not inherit past a file whose own
// detection states a licence (even an unknown id), and 8, inherited
// matches carry no line numbers.

package processor_test

import (
	"testing"

	"github.com/boyter/lc/v2/processor"
)

// Codex finding 7: a file stating only an unknown id was treated as
// stating nothing, so it inherited the folder's licence file. The CLI's
// rule (states: a match, or any SPDX expression holding a licence id)
// must apply here too.
func TestCodexReview7EffectiveStopsAtStatedUnknown(t *testing.T) {
	statesUnknown := processor.Detection{Expressions: []processor.Expression{{
		Text:     "MyPrivateLicense",
		Licenses: []processor.ExpressionID{{ID: "MyPrivateLicense"}},
	}}}

	tree := processor.NewTree()
	tree.Add("sub/LICENSE", lic("MIT"))
	tree.Add("sub/x.go", statesUnknown)
	tree.Freeze()

	if eff := tree.Under("sub/x.go").Effective(); len(eff) != 0 {
		t.Errorf("Effective = %v, want empty: x.go states MyPrivateLicense, so inheritance stops", ids(eff))
	}
}

// Codex finding 8: inherited matches from the precomputed path kept the
// licence file's line numbers; Match documents lines as 0 for inherited
// matches, and the fallback path already gave 0.
func TestCodexReview8InheritedMatchesCarryNoLines(t *testing.T) {
	mitLines := processor.Detection{
		LicenceFile: true,
		Matches: []processor.Match{{
			LicenseIDs: []string{"MIT"},
			Method:     processor.MatchTypeText,
			StartLine:  3,
			EndLine:    5,
		}},
	}

	tree := processor.NewTree()
	tree.Add("sub/LICENSE", mitLines)
	tree.Add("sub/x.go", plain())
	tree.Freeze()

	eff := tree.Under("sub/x.go").Effective()
	if len(eff) != 1 || eff[0].LicenseIDs[0] != "MIT" {
		t.Fatalf("Effective = %v, want one MIT", ids(eff))
	}
	if eff[0].StartLine != 0 || eff[0].EndLine != 0 {
		t.Errorf("inherited match lines = %d-%d, want 0-0: the lines were found in the licence file", eff[0].StartLine, eff[0].EndLine)
	}
}
