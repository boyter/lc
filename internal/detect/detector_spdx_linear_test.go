// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// spdxDetectOld is the pre-linear implementation of SpdxDetect, kept
// here only so TestSpdxDetectLinearMatchesOld can check the new one
// gives exactly the same results. It scans from every marker to the
// end of its line, which is quadratic on a long line of many markers.
func spdxDetectOld(content string) []Expression {
	// cheap check to see if there might be one in the source code
	if !strings.Contains(content, fileLicenceIdentifier) {
		return nil
	}

	var expressions []Expression

	// Single quotes count too, as in the linear scan: the "mentioned"
	// rule was widened for the Codex review finding 3, and this copy of
	// the old quadratic algorithm mirrors the current rule so the test
	// still checks the linear scan against an independent one.
	scanned, quotes, ticks, singles := 0, 0, 0, 0
	next := 0
	for next < len(content) {
		idx := strings.Index(content[next:], fileLicenceIdentifier)
		if idx < 0 {
			break
		}
		marker := next + idx

		for j := scanned; j < marker; j++ {
			switch content[j] {
			case '"':
				quotes++
			case '\'':
				singles++
			case '`':
				ticks++
			case '\n', '\r':
				quotes, ticks, singles = 0, 0, 0
			}
		}
		mentioned := quotes%2 == 1 || singles%2 == 1 || ticks%2 == 1
		scanned = marker

		start := marker + len(fileLicenceIdentifier)
		rest := content[start:]
		end := len(rest)
		if cut := strings.IndexAny(rest, "\n\r"); cut >= 0 {
			end = cut
		}
		if cut := strings.Index(rest, fileLicenceIdentifier); cut >= 0 && cut < end {
			end = cut
		}
		if !mentioned {
			if expr, ok := parseSpdxMarkerLine(rest[:end]); ok {
				expressions = append(expressions, expr)
			}
		}
		next = start + end
	}
	return expressions
}

// TestSpdxDetectLinearMatchesOld: the linear SpdxDetect must return
// exactly what the old quadratic one did, on the fixed examples and on
// random text built to keep hitting the corners: markers split across
// the alphabet, quotes and backticks that make a marker "mentioned",
// \n, \r\n and lone \r line ends, and marker-like partial words.
func TestSpdxDetectLinearMatchesOld(t *testing.T) {
	detector := SpdxDetector{}

	cases := append([]string(nil), spdxTextInput()...)
	cases = append(cases,
		"",
		"SPDX-License-Identifier:",
		"SPDX-License-Identifier: MIT",
		"SPDX-License-Identifier: MIT\rSPDX-License-Identifier: Apache-2.0\nSPDX-License-Identifier: GPL-3.0-or-later",
		"SPDX-License-Identifier:SPDX-License-Identifier: MIT",
		"SPDX-License-IdenSPDX-License-Identifier: MIT\ntifier",
		"\"SPDX-License-Identifier: MIT\"\n`SPDX-License-Identifier: MIT`\n// SPDX-License-Identifier: MIT\n",
		"// SPDX-License-Identifier: MIT */\n",
		"# SPDX-License-Identifier: MIT --><!-- SPDX-License-Identifier: MIT\n",
		strings.Repeat("# SPDX-License-Identifier: MIT ", 100),
		strings.Repeat("SPDX-License-Identifier: MIT\n", 100),
	)

	for _, in := range cases {
		want := spdxDetectOld(in)
		got := detector.SpdxDetect(in)
		if len(want) != len(got) {
			t.Errorf("old and new disagree on %q: old %v, new %v", in, want, got)
			continue
		}
		for i := range want {
			if !reflect.DeepEqual(want[i], got[i]) {
				t.Errorf("old and new disagree on %q at %d: old %+v, new %+v", in, i, want[i], got[i])
			}
		}
	}

	pieces := []string{
		"SPDX-License-Identifier:", "SPDX-License-Identi", "SPDX",
		"MIT", "Apache-2.0", "GPL-3.0-or-later", " ", "\t", ";",
		"*/", "-->", "#}", "\"", "`", "'", ",", "\n", "\r\n", "\r",
		"//", "#", "(", ")", "+", "WITH", "x", "  later version  ",
	}

	rng := rand.New(rand.NewSource(20261213))
	for i := 0; i < 50000; i++ {
		var b strings.Builder
		n := rng.Intn(40)
		for j := 0; j < n; j++ {
			b.WriteString(pieces[rng.Intn(len(pieces))])
		}
		in := b.String()
		want := spdxDetectOld(in)
		got := detector.SpdxDetect(in)
		if len(want) != len(got) {
			t.Fatalf("old and new disagree on %q: old %v, new %v", in, want, got)
		}
		for k := range want {
			if !reflect.DeepEqual(want[k], got[k]) {
				t.Fatalf("old and new disagree on %q at %d: old %+v, new %+v", in, k, want[k], got[k])
			}
		}
	}
}
