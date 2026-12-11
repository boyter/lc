// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// wantLicences holds the licence ids a test expects, in order.
func wantLicences(ids ...string) []ExpressionID {
	out := make([]ExpressionID, 0, len(ids))
	for _, id := range ids {
		out = append(out, ExpressionID{ID: id, Known: true})
	}
	return out
}

func checkExpression(t *testing.T, expr Expression, wantText string, wantLicences []ExpressionID, wantMalformed bool) {
	t.Helper()

	if expr.Text != wantText {
		t.Errorf("Text = %q, want %q", expr.Text, wantText)
	}
	if expr.Malformed != wantMalformed {
		t.Errorf("Malformed = %v, want %v", expr.Malformed, wantMalformed)
	}
	if fmt.Sprint(expr.Licenses) != fmt.Sprint(wantLicences) {
		t.Errorf("Licenses = %v, want %v", expr.Licenses, wantLicences)
	}
}

func TestSpdxGuesser(t *testing.T) {
	lg := SpdxDetector{}

	if actual := lg.SpdxDetect("test"); len(actual) != 0 {
		t.Errorf("Should be no matches, got %v", actual)
	}

	actual := lg.SpdxDetect("# SPDX-License-Identifier: GPL-2.0")
	if len(actual) != 1 {
		t.Fatalf("Should match one expression, got %v", actual)
	}
	checkExpression(t, actual[0], "GPL-2.0", wantLicences("GPL-2.0"), false)

	actual = lg.SpdxDetect("/* SPDX-License-Identifier: GPL-2.0 */")
	if len(actual) != 1 {
		t.Fatalf("Should match one expression, got %v", actual)
	}
	checkExpression(t, actual[0], "GPL-2.0", wantLicences("GPL-2.0"), false)

	actual = lg.SpdxDetect("# SPDX-License-Identifier: GPL-2.0 ")
	if len(actual) != 1 {
		t.Fatalf("Should match one expression, got %v", actual)
	}
	checkExpression(t, actual[0], "GPL-2.0", wantLicences("GPL-2.0"), false)

	actual = lg.SpdxDetect("# SPDX-License-Identifier: GPL-2.0 \n # SPDX-License-Identifier: GPL-3.0+")
	if len(actual) != 2 {
		t.Fatalf("Should match two expressions, got %v", actual)
	}
	checkExpression(t, actual[0], "GPL-2.0", wantLicences("GPL-2.0"), false)
	checkExpression(t, actual[1], "GPL-3.0+", wantLicences("GPL-3.0+"), false)

	actual = lg.SpdxDetect(`# SPDX-License-Identifier: GPL-2.0

import cherrypy

class Example(object):

    # SPDX-License-Identifier: GPL-3.0+
    @cherrypy.expose
    def index(self, **params):
        return 'Hello World'


if __name__ == '__main__':
    cherrypy.config.update({
        'server.socket_host': '0.0.0.0',
        'server.socket_port': 8080,
        'server.thread_pool': 30,
    })
    cherrypy.quickstart(Example())
`)
	if len(actual) != 2 {
		t.Fatalf("Should match two expressions, got %v", actual)
	}
	checkExpression(t, actual[0], "GPL-2.0", wantLicences("GPL-2.0"), false)
	checkExpression(t, actual[1], "GPL-3.0+", wantLicences("GPL-3.0+"), false)
}

func TestSpdxGuesserMultipleOr(t *testing.T) {
	lg := SpdxDetector{}

	actual := lg.SpdxDetect("# SPDX-License-Identifier: MIT OR Unlicense")
	if len(actual) != 1 {
		t.Fatalf("Should match one expression, got %v", actual)
	}
	checkExpression(t, actual[0], "MIT OR Unlicense", wantLicences("MIT", "Unlicense"), false)
}

func TestSpdxGuesserMultipleAnd(t *testing.T) {
	lg := SpdxDetector{}

	actual := lg.SpdxDetect("# SPDX-License-Identifier: MIT AND Unlicense")
	if len(actual) != 1 {
		t.Fatalf("Should match one expression, got %v", actual)
	}
	checkExpression(t, actual[0], "MIT AND Unlicense", wantLicences("MIT", "Unlicense"), false)
}

// TestSpdxGuesserOldSpaceSeparatedStyle keeps the old behaviour working:
// ids with no operators are still listed, but the expression is flagged
// malformed.
func TestSpdxGuesserOldSpaceSeparatedStyle(t *testing.T) {
	lg := SpdxDetector{}

	actual := lg.SpdxDetect("# SPDX-License-Identifier: mit unlicense gpl-2.0")
	if len(actual) != 1 {
		t.Fatalf("Should match one expression, got %v", actual)
	}
	checkExpression(t, actual[0], "mit unlicense gpl-2.0", wantLicences("MIT", "Unlicense", "GPL-2.0"), true)
}

// TestSpdxGuesserDuplicates: two markers give two expressions, as the
// plan says to list each expression and never join them. Deduplication
// happens in Detection.Matches, not here.
func TestSpdxGuesserDuplicates(t *testing.T) {
	lg := SpdxDetector{}

	actual := lg.SpdxDetect(`# SPDX-License-Identifier: mit
# SPDX-License-Identifier: mit`)

	if len(actual) != 2 {
		t.Errorf("should get 2 expressions got %v", actual)
	}
	for _, expr := range actual {
		checkExpression(t, expr, "MIT", wantLicences("MIT"), false)
	}
}

// TestSpdxDetectEmptyMarkerLooksOnlyAtItsOwnLine covers the false
// positive where an empty marker took its licence from the next line.
func TestSpdxDetectEmptyMarkerLooksOnlyAtItsOwnLine(t *testing.T) {
	lg := SpdxDetector{}

	for _, in := range []string{
		"SPDX-License-Identifier:\nMIT is a university\n",
		"SPDX-License-Identifier:\r\nMIT\r\n",
		"SPDX-License-Identifier: MIT\nGPL-2.0\n",
		"SPDX-License-Identifier:\n",
		"SPDX-License-Identifier:",
	} {
		if actual := lg.SpdxDetect(in); in == "SPDX-License-Identifier: MIT\nGPL-2.0\n" {
			if len(actual) != 1 {
				t.Errorf("%q: should find only MIT, got %v", in, actual)
			} else {
				checkExpression(t, actual[0], "MIT", wantLicences("MIT"), false)
			}
		} else if len(actual) != 0 {
			t.Errorf("%q: should find nothing, got %v", in, actual)
		}
	}
}

// TestSpdxDetectCommentEndings checks every comment ending the parser
// strips from the end of a marker line.
func TestSpdxDetectCommentEndings(t *testing.T) {
	lg := SpdxDetector{}

	ends := []string{"*/", "-->", "#}", "*)", `"`, "'", "`", ",", ";"}
	for _, end := range ends {
		actual := lg.SpdxDetect("# SPDX-License-Identifier: MIT " + end + "\n")
		if len(actual) != 1 {
			t.Errorf("ending %q: should find MIT, got %v", end, actual)
			continue
		}
		checkExpression(t, actual[0], "MIT", wantLicences("MIT"), false)
	}

	// A comment wrapping the whole line.
	actual := lg.SpdxDetect("/** SPDX-License-Identifier: MIT */\n")
	if len(actual) != 1 {
		t.Fatalf("wrapped comment: should find MIT, got %v", actual)
	}
	checkExpression(t, actual[0], "MIT", wantLicences("MIT"), false)
}

// TestSpdxDetectNoJunk covers lines that hold source code or prose
// rather than an expression.
func TestSpdxDetectNoJunk(t *testing.T) {
	lg := SpdxDetector{}

	junk := []string{
		// A marker quoted inside source code, followed by code.
		"x := \"SPDX-License-Identifier:\" + \"some/code\"\n",
		"s := \"SPDX-License-Identifier:\"\nfmt.Println(s)\n",
		// Prose: no known id and more than six words.
		"SPDX-License-Identifier: this marker is mentioned in a long paragraph of prose about licences\n",
	}
	for _, in := range junk {
		if actual := lg.SpdxDetect(in); len(actual) != 0 {
			t.Errorf("%q: should find nothing, got %v", in, actual)
		}
	}
}

// TestSpdxDetectSeveralLines lists each expression in a file with
// several markers, unjoined and in order.
func TestSpdxDetectSeveralLines(t *testing.T) {
	lg := SpdxDetector{}

	actual := lg.SpdxDetect("a\nSPDX-License-Identifier: MIT\nb\n/* SPDX-License-Identifier: Apache-2.0 */\n")
	if len(actual) != 2 {
		t.Fatalf("should get 2 expressions, got %v", actual)
	}
	checkExpression(t, actual[0], "MIT", wantLicences("MIT"), false)
	checkExpression(t, actual[1], "Apache-2.0", wantLicences("Apache-2.0"), false)
}

func TestSpdxDetector_SpdxDetectAll(t *testing.T) {
	lg := SpdxDetector{}
	for _, l := range spdxLicenseIds {
		actual := lg.SpdxDetect(fmt.Sprintf(`# SPDX-License-Identifier: %s`, l))
		if len(actual) != 1 {
			t.Fatalf("expected %s got %v", l, actual)
		}
		if actual[0].Text != l || len(actual[0].Licenses) != 1 || actual[0].Licenses[0].ID != l {
			t.Errorf("expected %s got %+v", l, actual[0])
		}
	}
}

func TestSpdxDetector_SpdxDetectAllLower(t *testing.T) {
	lg := SpdxDetector{}
	for _, l := range spdxLicenseIds {
		actual := lg.SpdxDetect(fmt.Sprintf(`# SPDX-License-Identifier: %s`, strings.ToLower(l)))
		if len(actual) != 1 {
			t.Fatalf("expected %s got %v", l, actual)
		}
		if actual[0].Text != l || len(actual[0].Licenses) != 1 || actual[0].Licenses[0].ID != l {
			t.Errorf("expected %s got %+v", l, actual[0])
		}
	}
}

// TestSpdxDetectQuotedMarkerIsAMention: a marker inside a string or a
// span of code mentions the marker rather than stating a licence, and
// a missed licence beats a wrong one. The part of the line before the
// marker holding an odd number of double quotes or backticks marks it
// as such. Unquoted markers still work, comment endings included.
func TestSpdxDetectQuotedMarkerIsAMention(t *testing.T) {
	lg := SpdxDetector{}

	for _, in := range []string{
		"x := \"// SPDX-License-Identifier: MIT\\n\"\n",
		"Use `SPDX-License-Identifier: GPL-3.0-only` for this file.\n",
		"var s = \"SPDX-License-Identifier: Apache-2.0\"\n",
		"// an unclosed \" quote SPDX-License-Identifier: MIT\n",
	} {
		if actual := lg.SpdxDetect(in); len(actual) != 0 {
			t.Errorf("%q: a quoted marker is a mention, got %v", in, actual)
		}
	}

	// Balanced quotes leave the line before the marker alone, and an
	// unquoted marker on its own line is a statement.
	for _, in := range []string{
		"/** SPDX-License-Identifier: GPL-2.0 */\n",
		"// SPDX-License-Identifier: GPL-2.0\n",
		"x := \"quoted\"; // SPDX-License-Identifier: MIT\n",
		"a `span` and // SPDX-License-Identifier: MIT\n",
		"// SPDX-License-Identifier: MIT\ns := \"a \"quoted\" b\"\n",
	} {
		if actual := lg.SpdxDetect(in); len(actual) != 1 {
			t.Errorf("%q: should find one expression, got %v", in, actual)
			continue
		}
	}
}

// TestSpdxDetectLongLineWithManyMarkers: one long line of markers used
// to cost every marker the rest of the line, which is quadratic. An
// expression ends at the next marker and the search resumes there.
func TestSpdxDetectLongLineWithManyMarkers(t *testing.T) {
	lg := SpdxDetector{}

	for _, bytes := range []int{100000, 200000} {
		in := strings.Repeat("# SPDX-License-Identifier: MIT ", bytes/30) + "\n"
		if len(in) < bytes {
			t.Fatalf("test input is only %d bytes, want %d or more", len(in), bytes)
		}

		done := make(chan []Expression, 1)
		go func() { done <- lg.SpdxDetect(in) }()
		select {
		case got := <-done:
			if len(got) == 0 {
				t.Errorf("%d bytes of markers on one line gave no expressions", bytes)
			}
		case <-time.After(time.Second):
			t.Errorf("%d bytes of markers on one line took over a second", bytes)
		}
	}

	// Two markers on one line give two expressions, each cut short at
	// the next marker.
	got := lg.SpdxDetect("SPDX-License-Identifier: MIT SPDX-License-Identifier: Apache-2.0\n")
	if len(got) != 2 {
		t.Fatalf("two markers on one line should give two expressions, got %v", got)
	}
	checkExpression(t, got[0], "MIT", wantLicences("MIT"), false)
	checkExpression(t, got[1], "Apache-2.0", wantLicences("Apache-2.0"), false)
}
