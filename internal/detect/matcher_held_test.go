// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"slices"
	"testing"
)

// The two held files below are real licence texts from the held sets of
// the 2.5 experiments (plan/experiments/labels-and-files.tgz), kept here
// as regression tests for two HPND-family faults Ben reported (plan/
// TO-FIX.md, "From 2.5"): HPND reported as HPND-sell-variant, and an
// MIT + X11 file reported as HPND-sell-variant.
//
// The cause was the shortlist: HPND's unique ngrams all came from its
// title line, "Historical Permission Notice and Disclaimer", which real
// files omit, so the record held no hit and was dropped, leaving its
// sell variant — nearly the same words — to answer. SPDX 3.29.0 changed
// the data so the HPND record defines fewer than ngMin unique ngrams,
// which takes it out of the drop's reach; these tests pin the answers
// the current data gives, so the drop or the data cannot quietly bring
// the fault back.

// heldDEC is held file 1b7b141aee: the DEC permission notice, HPND's
// ancestor. The file has no title line, so HPND's ngrams never hit.
const heldDEC = `Copyright 1987, 1988, 1989, 1990, 1994 by Digital Equipment Corporation,
Maynard, MA

Permission to use, copy, modify, and distribute this software and its
documentation for any purpose and without fee is hereby granted,
provided that the above copyright notice appear in all copies and that
both that copyright notice and this permission notice appear in
supporting documentation, and that the name of Digital not be
used in advertising or publicity pertaining to distribution of the
software without specific, written prior permission.

DIGITAL DISCLAIMS ALL WARRANTIES WITH REGARD TO THIS SOFTWARE, INCLUDING
ALL IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS, IN NO EVENT SHALL
DIGITAL BE LIABLE FOR ANY SPECIAL, INDIRECT OR CONSEQUENTIAL DAMAGES OR
ANY DAMAGES WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS,
WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION,
ARISING OUT OF OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS
SOFTWARE.`

// TestHeldHPNDFileAnswersHPND checks held file 1b7b141aee answers
// HPND, not HPND-sell-variant: the file carries no title line, and the
// fault was HPND being dropped from the shortlist for its missing
// ngrams while the sell variant answered on the shared words.
func TestHeldHPNDFileAnswersHPND(t *testing.T) {
	m := sharedMatcher()
	// The fix stands on the drop not reaching HPND any more: with the
	// 3.29.0 data the record defines under ngMin unique ngrams, so a
	// file with no hit keeps it. If the data grows HPND's ngrams again
	// this fails loudly instead of quietly misreporting.
	rec := -1
	for i, r := range m.recs {
		if slices.Contains(r.answer, "HPND") {
			rec = i
			break
		}
	}
	if rec < 0 {
		t.Fatal("the data holds no record answering HPND")
	}
	if m.ngCount[rec] >= ngMin {
		t.Fatalf("the HPND record defines %d unique ngrams, at or over the drop floor: a held file without its title line may be dropped again", m.ngCount[rec])
	}

	got := m.guess([]byte(heldDEC))
	if len(got) != 1 {
		t.Fatalf("the DEC file gave %d matches, want one: %v", len(got), got)
	}
	if !slices.Contains(got[0].LicenseIds, "HPND") {
		t.Errorf("the DEC file gave %v, want HPND", got[0].LicenseIds)
	}
}

// heldMITX11 is held file 5663d7281a: an MIT notice over an X11-style
// notice with an advertising clause (Keith Packard). The fault was the
// X11-style half answering HPND-sell-variant.
const heldMITX11 = `Copyright (c) 2006, Oracle and/or its affiliates.

Permission is hereby granted, free of charge, to any person obtaining a
copy of this software and associated documentation files (the "Software"),
to deal in the Software without restriction, including without limitation
the rights to use, copy, modify, merge, publish, distribute, sublicense,
and/or sell copies of the Software, and to permit persons to whom the
Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice (including the next
paragraph) shall be included in all copies or substantial portions of the
Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.  IN NO EVENT SHALL
THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
DEALINGS IN THE SOFTWARE.

Copyright © 2003 Keith Packard

Permission to use, copy, modify, distribute, and sell this software and its
documentation for any purpose is hereby granted without fee, provided that
the above copyright notice appear in all copies and that both that copyright
notice and this permission notice appear in supporting documentation, and
that the name of Keith Packard not be used in advertising or publicity
pertaining to distribution of the software without specific, written prior
permission.  Keith Packard makes no representations about the suitability
of this software for any purpose.  It is provided "as is" without express
or implied warranty.

KEITH PACKARD DISCLAIMS ALL WARRANTIES WITH REGARD TO THIS SOFTWARE,
INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS, IN NO
EVENT SHALL KEITH PACKARD BE LIABLE FOR ANY SPECIAL, INDIRECT OR
CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER RESULTING FROM LOSS OF USE,
DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER
TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR
PERFORMANCE OF THIS SOFTWARE.`

// TestHeldMITX11FileIsNotHPNDSellVariant checks the MIT + X11 held
// file no longer answers HPND-sell-variant, the fault Ben reported, and
// still finds the MIT notice. The X11-style half is reported as HPND,
// which the held labels call an X11-style notice; the fault was the
// sell variant's name, not the near family.
func TestHeldMITX11FileIsNotHPNDSellVariant(t *testing.T) {
	m := sharedMatcher()
	got := m.guess([]byte(heldMITX11))
	var found []string
	for _, l := range got {
		if slices.Contains(l.LicenseIds, "HPND-sell-variant") {
			t.Errorf("the MIT + X11 file gave %v, which includes HPND-sell-variant, the reported fault", l.LicenseIds)
		}
		found = append(found, l.LicenseIds...)
	}
	if !slices.Contains(found, "MIT") {
		t.Errorf("the MIT + X11 file gave %v, want MIT among the answers", found)
	}
}
