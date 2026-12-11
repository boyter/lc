// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"fmt"
	"strings"
	"testing"
)

// spdxExprCase is one row of the parser table.
type spdxExprCase struct {
	name       string
	text       string
	wantText   string
	licenses   []ExpressionID
	exceptions []ExpressionID
	malformed  bool
}

func knownLic(id string) ExpressionID   { return ExpressionID{ID: id, Known: true} }
func unknownLic(id string) ExpressionID { return ExpressionID{ID: id} }
func knownExc(id string) ExpressionID   { return ExpressionID{ID: id, Known: true} }
func unknownExc(id string) ExpressionID { return ExpressionID{ID: id} }

func TestParseSpdxExpressionTable(t *testing.T) {
	cases := []spdxExprCase{
		{
			name:     "plain id",
			text:     "MIT",
			wantText: "MIT",
			licenses: []ExpressionID{knownLic("MIT")},
		},
		{
			name:     "OR",
			text:     "MIT OR Apache-2.0",
			wantText: "MIT OR Apache-2.0",
			licenses: []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0")},
		},
		{
			name:     "AND of a bracketed OR",
			text:     "MIT AND (Apache-2.0 OR GPL-2.0)",
			wantText: "MIT AND (Apache-2.0 OR GPL-2.0)",
			licenses: []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0"), knownLic("GPL-2.0")},
		},
		{
			name:     "bracketed OR loses its brackets",
			text:     "(MIT OR Apache-2.0)",
			wantText: "MIT OR Apache-2.0",
			licenses: []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0")},
		},
		{
			name:     "or later",
			text:     "GPL-2.0+",
			wantText: "GPL-2.0+",
			licenses: []ExpressionID{knownLic("GPL-2.0+")},
		},
		{
			name:     "or later keeps the plus for ids the table has no plus form of",
			text:     "MIT+",
			wantText: "MIT+",
			licenses: []ExpressionID{knownLic("MIT")},
		},
		{
			name:     "unknown or later keeps its spelling",
			text:     "FOO-1.0+",
			wantText: "FOO-1.0+",
			licenses: []ExpressionID{unknownLic("FOO-1.0+")},
		},
		{
			name:       "WITH",
			text:       "GPL-2.0 WITH Classpath-exception-2.0",
			wantText:   "GPL-2.0 WITH Classpath-exception-2.0",
			licenses:   []ExpressionID{knownLic("GPL-2.0")},
			exceptions: []ExpressionID{knownExc("Classpath-exception-2.0")},
		},
		{
			name:       "WITH binds tighter than AND",
			text:       "MIT WITH Classpath-exception-2.0 AND Apache-2.0",
			wantText:   "MIT WITH Classpath-exception-2.0 AND Apache-2.0",
			licenses:   []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0")},
			exceptions: []ExpressionID{knownExc("Classpath-exception-2.0")},
		},
		{
			name:       "unknown exception kept",
			text:       "MIT WITH Some-exception",
			wantText:   "MIT WITH Some-exception",
			licenses:   []ExpressionID{knownLic("MIT")},
			exceptions: []ExpressionID{unknownExc("Some-exception")},
		},
		{
			name:       "lower case is reported in SPDX's spelling",
			text:       "mit or apache-2.0 with classpath-exception-2.0",
			wantText:   "MIT OR Apache-2.0 WITH Classpath-exception-2.0",
			licenses:   []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0")},
			exceptions: []ExpressionID{knownExc("Classpath-exception-2.0")},
		},
		{
			name:     "LicenseRef",
			text:     "LicenseRef-x",
			wantText: "LicenseRef-x",
			licenses: []ExpressionID{knownLic("LicenseRef-x")},
		},
		{
			name:     "DocumentRef LicenseRef",
			text:     "DocumentRef-foo:LicenseRef-bar",
			wantText: "DocumentRef-foo:LicenseRef-bar",
			licenses: []ExpressionID{knownLic("DocumentRef-foo:LicenseRef-bar")},
		},
		{
			name:     "unknown id kept and flagged",
			text:     "FOO-Bar OR MIT",
			wantText: "FOO-Bar OR MIT",
			licenses: []ExpressionID{unknownLic("FOO-Bar"), knownLic("MIT")},
		},
		{
			name:     "AND is tighter than OR",
			text:     "MIT OR Apache-2.0 AND GPL-2.0",
			wantText: "MIT OR Apache-2.0 AND GPL-2.0",
			licenses: []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0"), knownLic("GPL-2.0")},
		},
		{
			name:     "AND needs brackets around an OR",
			text:     "MIT AND Apache-2.0 OR GPL-2.0",
			wantText: "MIT AND Apache-2.0 OR GPL-2.0",
			licenses: []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0"), knownLic("GPL-2.0")},
		},
		{
			name:     "brackets kept around an OR inside AND",
			text:     "(MIT OR Apache-2.0) AND GPL-2.0",
			wantText: "(MIT OR Apache-2.0) AND GPL-2.0",
			licenses: []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0"), knownLic("GPL-2.0")},
		},
		{
			name:     "AND chain in brackets loses its brackets",
			text:     "(MIT AND Apache-2.0) OR GPL-2.0",
			wantText: "MIT AND Apache-2.0 OR GPL-2.0",
			licenses: []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0"), knownLic("GPL-2.0")},
		},
		{
			name:     "OR chain flattens",
			text:     "(MIT OR Apache-2.0) OR GPL-2.0",
			wantText: "MIT OR Apache-2.0 OR GPL-2.0",
			licenses: []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0"), knownLic("GPL-2.0")},
		},
		{
			name:     "brackets around an atom fall away",
			text:     "(MIT)",
			wantText: "MIT",
			licenses: []ExpressionID{knownLic("MIT")},
		},
		{
			name:      "old space separated style is malformed",
			text:      "mit unlicense gpl-2.0",
			wantText:  "mit unlicense gpl-2.0",
			licenses:  []ExpressionID{knownLic("MIT"), knownLic("Unlicense"), knownLic("GPL-2.0")},
			malformed: true,
		},
		{
			name:      "prose after known ids lists only the known ones",
			text:      "MIT is a short and permissive licence",
			wantText:  "MIT is a short and permissive licence",
			licenses:  []ExpressionID{knownLic("MIT")},
			malformed: true,
		},
		{
			name:      "unbalanced brackets",
			text:      "(MIT OR Apache-2.0",
			wantText:  "(MIT OR Apache-2.0",
			licenses:  []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0")},
			malformed: true,
		},
		{
			name:      "stray closing bracket",
			text:      "MIT AND )",
			wantText:  "MIT AND )",
			licenses:  []ExpressionID{knownLic("MIT")},
			malformed: true,
		},
		{
			name:      "leftover tokens",
			text:      "MIT AND Apache-2.0 junk",
			wantText:  "MIT AND Apache-2.0 junk",
			licenses:  []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0")},
			malformed: true,
		},
		{
			name:      "WITH after a bracketed group is malformed",
			text:      "(MIT WITH Classpath-exception-2.0) WITH other",
			wantText:  "(MIT WITH Classpath-exception-2.0) WITH other",
			licenses:  []ExpressionID{knownLic("MIT")},
			malformed: true,
		},
		{
			name:      "too long is malformed",
			text:      "MIT OR " + strings.Repeat("FOO ", 600),
			licenses:  []ExpressionID{knownLic("MIT")},
			malformed: true,
		},
		{
			name:      "too deep is malformed",
			text:      strings.Repeat("(", 60) + "MIT" + strings.Repeat(")", 60),
			licenses:  []ExpressionID{knownLic("MIT")},
			malformed: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Cases with no wantText expect the collapsed original: a
			// malformed expression keeps its text as it was written.
			wantText := c.wantText
			if wantText == "" {
				wantText = collapseSpdxWhitespace(c.text)
			}

			got := parseSpdxExpression(c.text)
			if got.Text != wantText {
				t.Errorf("Text = %q, want %q", got.Text, wantText)
			}
			if got.Malformed != c.malformed {
				t.Errorf("Malformed = %v, want %v", got.Malformed, c.malformed)
			}
			if len(got.Licenses) != len(c.licenses) {
				t.Fatalf("Licenses = %v, want %v", got.Licenses, c.licenses)
			}
			for i, want := range c.licenses {
				if got.Licenses[i] != want {
					t.Errorf("Licenses[%d] = %+v, want %+v", i, got.Licenses[i], want)
				}
			}
			if len(got.Exceptions) != len(c.exceptions) {
				t.Fatalf("Exceptions = %v, want %v", got.Exceptions, c.exceptions)
			}
			for i, want := range c.exceptions {
				if got.Exceptions[i] != want {
					t.Errorf("Exceptions[%d] = %+v, want %+v", i, got.Exceptions[i], want)
				}
			}

			// Parsing the normalised text again gives the same text.
			again := parseSpdxExpression(got.Text)
			if again.Text != got.Text || again.Malformed != got.Malformed {
				t.Errorf("reparsing %q gave %q (malformed %v, was %v)", got.Text, again.Text, again.Malformed, got.Malformed)
			}
		})
	}
}

// TestParseSpdxExpressionLimitUsesCollapsedText is the unit test for
// what fuzzing found: the 1,000 byte limit used to apply to the raw
// text, so a 1,001 byte expression that collapses to 1,000 bytes came
// out malformed, and parsing its own text again gave a different,
// well-formed result. The limit now applies to the collapsed text.
func TestParseSpdxExpressionLimitUsesCollapsedText(t *testing.T) {
	in := "(" + strings.Repeat("0", 997) + "  )"
	if len(in) != 1001 {
		t.Fatalf("test input is %d bytes, want 1001", len(in))
	}
	if len(collapseSpdxWhitespace(in)) != 1000 {
		t.Fatal("test input does not collapse to exactly 1000 bytes")
	}

	expr := parseSpdxExpression(in)
	again := parseSpdxExpression(expr.Text)
	if again.Text != expr.Text || again.Malformed != expr.Malformed {
		t.Fatalf("parsing %q again gave %q (malformed %v, was %v)",
			in, again.Text, again.Malformed, expr.Malformed)
	}
}

func TestParseSpdxExpressionNothing(t *testing.T) {
	for _, in := range []string{"", "   ", "\t", "()"} {
		got := parseSpdxExpression(in)
		switch in {
		case "()":
			// A bracket pair with nothing in it cannot be read.
			if !got.Malformed || got.Text != "()" {
				t.Errorf("parseSpdxExpression(%q) = %+v, want malformed %q", in, got, "()")
			}
		default:
			if got.Text != "" {
				t.Errorf("parseSpdxExpression(%q) = %+v, want no expression", in, got)
			}
		}
	}
}

// TestParseSpdxExpressionForeignChars: the tokenizer drops characters
// that cannot be in an id, so "%s" and "$LICENSE" used to come out as
// well-formed unknown ids. Any such character now makes the whole
// expression malformed, while the known ids in it are still listed.
func TestParseSpdxExpressionForeignChars(t *testing.T) {
	for _, in := range []string{"%s", "$LICENSE", "%{x}", "see LICENSE.md"} {
		got := parseSpdxExpression(in)
		if !got.Malformed {
			t.Errorf("parseSpdxExpression(%q) = %+v, want malformed", in, got)
		}
		if len(got.Licenses) != 0 || len(got.Exceptions) != 0 {
			t.Errorf("parseSpdxExpression(%q) = %+v, want no ids", in, got)
		}
	}

	// The known ids are still listed, in order, and the unknown words
	// around them are not.
	for _, c := range []struct {
		in   string
		want []ExpressionID
	}{
		{"MIT, see LICENSE", []ExpressionID{knownLic("MIT")}},
		{"MIT/Apache-2.0", []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0")}},
		{"MIT OR Apache-2.0; and then some", []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0")}},
	} {
		got := parseSpdxExpression(c.in)
		if !got.Malformed {
			t.Errorf("parseSpdxExpression(%q) = %+v, want malformed", c.in, got)
		}
		if fmt.Sprint(got.Licenses) != fmt.Sprint(c.want) {
			t.Errorf("parseSpdxExpression(%q) Licenses = %v, want %v", c.in, got.Licenses, c.want)
		}
		if len(got.Exceptions) != 0 {
			t.Errorf("parseSpdxExpression(%q) Exceptions = %v, want none", c.in, got.Exceptions)
		}
	}

	// Nothing about an expression made only of id characters, brackets
	// and white space changes.
	if got := parseSpdxExpression("MIT OR Apache-2.0"); got.Malformed {
		t.Errorf("a plain expression is malformed: %+v", got)
	}
}

// TestParseSpdxExpressionTrailingFullStop: a full stop ends a sentence,
// not an id. No SPDX id ends in one.
func TestParseSpdxExpressionTrailingFullStop(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string
		ids  []ExpressionID
	}{
		{"MIT.", "MIT", []ExpressionID{knownLic("MIT")}},
		{"Apache-2.0.", "Apache-2.0", []ExpressionID{knownLic("Apache-2.0")}},
		{"MIT. OR Apache-2.0.", "MIT OR Apache-2.0", []ExpressionID{knownLic("MIT"), knownLic("Apache-2.0")}},
	} {
		got := parseSpdxExpression(c.in)
		if got.Malformed {
			t.Errorf("parseSpdxExpression(%q) = %+v, want well-formed", c.in, got)
		}
		if got.Text != c.want {
			t.Errorf("parseSpdxExpression(%q) Text = %q, want %q", c.in, got.Text, c.want)
		}
		if fmt.Sprint(got.Licenses) != fmt.Sprint(c.ids) {
			t.Errorf("parseSpdxExpression(%q) Licenses = %v, want %v", c.in, got.Licenses, c.ids)
		}
	}
}
