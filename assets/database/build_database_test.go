// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"testing"
)

func TestDedupeStrings(t *testing.T) {
	got := dedupeStrings([]string{"b", "b", "a"})
	if len(got) != 2 || got[0] != "b" || got[1] != "a" {
		t.Errorf("got %v", got)
	}
	got = dedupeStrings(nil)
	if got != nil {
		t.Errorf("nil in, nil out, got %v", got)
	}
}
