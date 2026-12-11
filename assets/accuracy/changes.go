// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"fmt"
	"regexp"
	"strings"
)

// The changes applied to each SPDX text to make the "changed" set. Every
// function takes a licence text and returns a changed version of it. They
// are all pure, so the same input always gives the same output.

// surrounding prose used by changeSurrounded. It talks about standards,
// not licences, and deliberately contains no licence wording.
const surroundingProse = "Issued for internal records. The Nordic working group met in " +
	"October and agreed to review the numbering scheme before the next " +
	"release. Comments from the mailing list were collected and answered " +
	"one by one. The minutes and the ballot results are kept with the " +
	"papers of the group.\n"

var (
	// A placeholder holding a year, such as <year>, [yyyy], (yyyy) or
	// [YEAR]. The whole placeholder, brackets and all, becomes the value.
	yearPlaceholderRe = regexp.MustCompile(`(?i)[\[<(]\s*(?:year|yyyy|xxxx)\s*[\]>)]`)
	// A placeholder naming a person or an organisation, such as
	// "<copyright holders>", "<name of author>", "<OWNER>" or
	// "< signature of Ty Coon >".
	ownerPlaceholderRe = regexp.MustCompile(`(?i)<\s*[^<>]*\b(?:name of|copyright|owner|author|holders?|organization|organisation|ty coon)\b[^<>]*>`)
	// [name of copyright holder], [Owner Organization] and similar
	// bracketed placeholders.
	bracketOwnerRe = regexp.MustCompile(`(?i)\[\s*(?:name of [^]]*|owner organization|[^]]*\bauthor\b[^]]*)\s*\]`)
)

// changeCopyright replaces the placeholder fields of a licence with
// real looking values, the way a filled in copyright line would look.
func changeCopyright(s string) string {
	s = yearPlaceholderRe.ReplaceAllString(s, "2024")
	s = ownerPlaceholderRe.ReplaceAllString(s, "Jane Doe")
	s = bracketOwnerRe.ReplaceAllString(s, "Jane Doe")
	return s
}

// changeRewrap reflows the text to 60 columns. Blank lines are kept, so
// paragraphs survive, but the lines within them are re-wrapped.
func changeRewrap(s string) string {
	const width = 60
	var out strings.Builder
	for _, para := range strings.Split(s, "\n\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			continue
		}
		line := words[0]
		for _, w := range words[1:] {
			if len(line)+1+len(w) > width {
				out.WriteString(line)
				out.WriteByte('\n')
				line = w
			} else {
				line += " " + w
			}
		}
		out.WriteString(line)
		out.WriteString("\n\n")
	}
	return out.String()
}

// changeSlashes prefixes every line with "// ", the way a comment block at
// the top of a source file would.
func changeSlashes(s string) string {
	var out strings.Builder
	for _, line := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		out.WriteString("// ")
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String()
}

// changeBlock wraps the text in a /* ... */ comment, with " * " in front of
// every line.
func changeBlock(s string) string {
	var out strings.Builder
	out.WriteString("/*\n")
	for _, line := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		out.WriteString(" * ")
		out.WriteString(line)
		out.WriteByte('\n')
	}
	out.WriteString("*/\n")
	return out.String()
}

// changeSurrounded puts a paragraph of unrelated prose before and after
// the licence.
func changeSurrounded(s string) string {
	return surroundingProse + "\n" + s + "\n" + surroundingProse
}

// changeCut removes the last quarter of the text, the way a truncated
// paste would.
func changeCut(s string) string {
	return s[:len(s)*3/4]
}

// change is one named way of changing a licence text.
type change struct {
	name  string
	apply func(string) string
}

// changes lists every change, in the order they are applied.
var changes = []change{
	{"copyright", changeCopyright},
	{"rewrap", changeRewrap},
	{"slashes", changeSlashes},
	{"block", changeBlock},
	{"surrounded", changeSurrounded},
	{"cut", changeCut},
}

func (c change) String() string { return c.name }

// caseName returns the name of the changed case for a base name and this
// change, for example "MIT/copyright".
func (c change) caseName(base string) string {
	return fmt.Sprintf("%s/%s", base, c.name)
}
