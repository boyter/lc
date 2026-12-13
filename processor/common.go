// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"fmt"
	"regexp"
	"strings"
)

var alphaNumericRegex = regexp.MustCompile("[^a-zA-Z0-9 ]")
var multipleSpacesRegex = regexp.MustCompile(`\s+`)

// Very specific cleaner which is designed to clean to the format lc uses to match things
// so be very careful if you choose to use this
func LcCleanText(content string) string {
	content = strings.ToLower(content)

	content = alphaNumericRegex.ReplaceAllString(content, " ")
	content = multipleSpacesRegex.ReplaceAllString(content, " ")
	content = strings.TrimSpace(content)

	return content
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
)

// Lifted from https://github.com/go-enry/go-license-detector/blob/580c5627556917dee649cdb2b179cb42d6c56a60/licensedb/internal/investigation.go#L29
// SPDX-License-Identifier: Apache-2.0
var (
	// Base names of guessable license files. "notice" is the NOTICE file
	// an Apache project ships, which holds the copyright and licence
	// notices of the project. A licence word with a version glued onto
	// it, "COPYINGv2" for one, is not in this list: licenseFileRe needs
	// a dash, a dot or a space either side, and gluedSuffixRe in
	// filekind.go covers those names.
	licenseFileNames = []string{
		"li[cs]en[cs]e(s?)",
		"legal",
		"copy(left|right|ing)",
		"unlicense",
		"notice(s?)",
		"(?:agpl|l?gpl)([-_ v]?)(\\d\\.?\\d)?",
		"bsd",
		"mit",
		"apache",
	}

	licenseFileRe = regexp.MustCompile(
		fmt.Sprintf("^(|.*[-_. ])(%s)(|[-_. ].*)$",
			strings.Join(licenseFileNames, "|")))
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
