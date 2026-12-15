// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Very specific cleaner which is designed to clean to the format lc uses to match things
// so be very careful if you choose to use this
//
// The two replacements are byte loops rather than the regexps they stand
// for, which is what the corpus spends its time on: every byte outside
// [a-z0-9 ] becomes a space, and then every run of spaces becomes one.
// The answer is the answer the regexps gave. A non-ASCII rune covered by
// the first regexp became one space and its bytes become several here,
// but the second step collapses a run of spaces either way, and the
// bytes of a rune are never in [a-z0-9 ]: what survives the first step
// is only lowercase letters, digits and spaces, so the only whitespace
// left to collapse is a space.
func LcCleanText(content string) string {
	content = strings.ToLower(content)

	if !needsCleaning(content) {
		return strings.TrimSpace(content)
	}
	clean := make([]byte, 0, len(content))
	space := false
	for i := 0; i < len(content); i++ {
		c := content[i]
		if c < 'a' || c > 'z' {
			if c < '0' || c > '9' {
				// Everything else is a space: what the first regexp
				// replaced and the whitespace the second collapsed.
				c = ' '
			}
		}
		if c == ' ' {
			// A space only ever stands for one, and never opens the
			// cleaned text: the leading ones go with TrimSpace.
			if space || len(clean) == 0 {
				continue
			}
			space = true
		} else {
			space = false
		}
		clean = append(clean, c)
	}
	return strings.TrimSpace(string(clean))
}

// needsCleaning reports whether content holds anything the cleaner
// changes: an uppercase letter, a byte outside [a-z0-9 ] or two spaces
// in a row. A string that holds none goes back as it came.
func needsCleaning(content string) bool {
	for i := 0; i < len(content); i++ {
		c := content[i]
		switch {
		case c >= 'a' && c <= 'z':
		case c >= '0' && c <= '9':
		case c == ' ':
			if i+1 < len(content) && content[i+1] == ' ' {
				return true
			}
		default:
			return true
		}
	}
	return false
}

const (
	MatchTypeSpdx      = "SPDX"
	MatchTypeVector    = "Vector"
	MatchTypeText      = "Text"
	MatchTypeAmbiguous = "Ambiguous"
	// The ways a short notice (plan 2.6) is reported: a standard header
	// or notice in a licence file or a source file's first comment, a
	// notice a README states, a bare name a README gives, and a licence
	// named in a licence file that holds none of its text. The table
	// prints them as "notice", "notice in README", "named in README"
	// and "named".
	MatchTypeNotice       = "Notice"
	MatchTypeReadmeNotice = "Notice in README"
	MatchTypeReadmeName   = "Named in README"
	MatchTypeNamed        = "Named"
	// MatchTypeProprietary is the one match of a file lc names without
	// finding a licence in it: a licence-named file that reserves all
	// rights in its own words and grants nothing (plan 5.2, item 4,
	// licence_proprietary.go). It is not a licence, and never shares a
	// file with another match.
	MatchTypeProprietary = "Proprietary"
)

// IsLicenceFile reports whether filename is a licence file: KindOf says
// KindLicence, a file whose name is a licence name and whose extension
// can hold a whole licence text. The --include-ext filter uses it.
func IsLicenceFile(filename string) bool {
	return KindOf(filename) == KindLicence
}

func ContainsString(ids []string, lst []string) bool {
	for _, j := range ids {
		for _, i := range lst {
			if i == j {
				return true
			}
		}
	}

	return false
}

// holdsLetterOrDigit reports whether content holds a letter in any
// script or an ASCII digit: the "does this file hold anything" test for
// a licence-named file (Detect). It is not LcCleanText: that keeps only
// ASCII letters and digits, which read a licence file written in another
// script as empty, and an empty one must not be a licence file while a
// Chinese one must (Codex review finding 1). Bytes that are not valid
// UTF-8 hold no letter.
func holdsLetterOrDigit(content string) bool {
	for i := 0; i < len(content); {
		r, size := utf8.DecodeRuneInString(content[i:])
		if unicode.IsLetter(r) || (r >= '0' && r <= '9') {
			return true
		}
		i += size
	}
	return false
}
