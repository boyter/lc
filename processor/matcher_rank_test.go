// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWholeLicenceBeatsSmallFalseFit is fault C from the v1 cross-check:
// candidate spans were ranked by share only, so a 164-word false MIT fit
// on the warranty words the file shares with every licence outranked the
// whole 3,087-word GPL-2.0 text and the rival veto ruled the file out:
// nothing was reported (v1x/corpus/761, the fail2ban COPYING: a whole
// GPL-2.0 text with an MIT notice pasted after it). The span-size weight
// in the ranking and the rivalCover gate on the veto fix it. The testdata
// file is the real one: the fault is knife-edge in the text, and files
// built from assets/database/licenses do not reproduce it.
func TestWholeLicenceBeatsSmallFalseFit(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "issues", "crosscheck-761-gpl-mit.txt"))
	if err != nil {
		t.Fatalf("reading the test file: %v", err)
	}
	got := sharedMatcher().guess(data)
	var ids []string
	for _, g := range got {
		ids = append(ids, g.LicenseIds...)
	}
	found := false
	for _, id := range ids {
		if id == "GPL-2.0-only" || id == "GPL-2.0" {
			found = true
		}
	}
	if !found {
		t.Errorf("whole GPL-2.0 text with an MIT notice after it: want GPL-2.0 among %v, got %v", ids, got)
	}
}
