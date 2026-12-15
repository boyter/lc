// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"regexp"
	"strings"
)

// FileKind is the kind lc gives a file from its name. The kind decides
// which detection steps run on the file; see Detector.Detect.
type FileKind int

const (
	// KindOther is a file not named after a licence or a README. Its
	// SPDX lines are read, and its first comment block is checked for
	// short notices and, when big enough, whole licence texts.
	KindOther FileKind = iota
	// KindLicence is a file named after a licence whose extension holds
	// plain text, or none: LICENSE, COPYING.txt, LICENSE.MIT, GPL-3.0.
	// Its content is matched against the licence texts as well.
	KindLicence
	// KindLicenceSource is a file named after a licence that is not plain
	// text: license.go, bsd_socket.c. It is read like KindOther.
	KindLicenceSource
	// KindReadme is a README file. It is read whole, for licence texts,
	// short notices and licences named in prose ("License: MIT").
	KindReadme
)

// String returns the name of the kind, for messages and tests.
func (k FileKind) String() string {
	switch k {
	case KindLicence:
		return "licence"
	case KindLicenceSource:
		return "licence-source"
	case KindReadme:
		return "readme"
	default:
		return "other"
	}
}

var (
	// readmeNameRe matches README in its usual forms: README, readme,
	// README.md, readme.txt, README-linux.
	readmeNameRe = regexp.MustCompile(`^readme(?:[-_. ].*)?$`)

	// licenceWords are the licence name words shared by the regexps
	// below. They name the licence a file holds: license, legal,
	// copying/copyright/copyleft, unlicense, GPL, LGPL, AGPL, BSD, MIT
	// and Apache. The list is the same one that used to be in
	// licenseFileRe in common.go, lifted from
	// https://github.com/go-enry/go-license-detector/blob/580c5627556917dee649cdb2b179cb42d6c56a60/licensedb/internal/investigation.go#L29
	// (SPDX-License-Identifier: Apache-2.0). NOTICE(S) is not in it:
	// notices are handled by isLicenceName's first-word rule.
	licenceWords = `li[cs]en[cs]e(s?)|legal|copy(left|right|ing)|unlicense|l?gpl|agpl|bsd|mit|apache`

	// licenceStems are the licence words that name a licence FILE rather
	// than the licence it holds: the LICENSE, LICENCE(S), COPYING,
	// COPYRIGHT, COPYLEFT, UNLICENSE and LEGAL family.
	// copy(left|right|ing) covers copying, copyright and copyleft.
	// NOTICE(S) is not one of them: a notice counts as a licence name
	// only as the first word of the name, or as third-party notices,
	// which isLicenceName states.
	licenceStems = `li[cs]en[cs]e(s?)|legal|copy(left|right|ing)|unlicense`

	// licenceWordRe matches a word that is itself a licence name, used
	// for extensions such as LICENSE.MIT or COPYING.LESSER. "lessor" and
	// "lesser" cover COPYING.LESSER, which is no SPDX id.
	licenceWordRe = regexp.MustCompile(`^(?:` + licenceWords + `|lessor|lesser)(?:[-_.0-9].*)?$`)

	// licenceStemWordRe matches a word that is on its own a licence
	// stem: LICENSE, LICENCE, COPYING, COPYRIGHT, COPYLEFT, UNLICENSE,
	// LEGAL. A word holding more than the stem, "licencehandler" or
	// "copies", is not one.
	licenceStemWordRe = regexp.MustCompile(`^(?:` + licenceStems + `)$`)

	// gluedSuffixRe matches a licence word with a version glued straight
	// onto it, no dash or dot between: COPYINGv2, LICENSEv3, COPYING2,
	// which is how glibc and others name the versions of a licence they
	// ship. The suffix has to start with a "v" and a digit or with a
	// digit, and the licence word has to be at the start of the name, or
	// "permits.txt" would count because it holds "mit".
	gluedSuffixRe = regexp.MustCompile(`^(?:` + licenceWords + `)v?[0-9].*$`)
)

// textExtensions are the extensions of files that hold plain text and can
// carry a whole licence. A licence-named file with one of them, or with
// no extension at all, is read as a licence text.
var textExtensions = map[string]bool{
	"md":       true,
	"markdown": true,
	"txt":      true,
	"text":     true,
	"rst":      true,
	"html":     true,
	"htm":      true,
	"adoc":     true,
	"old":      true,
	"orig":     true,
}

// KindOf reports the kind of a file from its name. The name may be a
// path; only the last element is looked at. Letter case is ignored.
func KindOf(filename string) FileKind {
	name := filename
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.ToLower(name)
	if name == "" {
		return KindOther
	}

	base, ext := name, ""
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		base, ext = name[:i], name[i+1:]
	}

	// README in any of its plain-text forms. README.go and friends fall
	// through to the licence test below and are not licence names.
	if readmeNameRe.MatchString(name) && (ext == "" || textExtensions[ext]) {
		return KindReadme
	}

	// A file is a licence file when its name is a licence name: one of
	// the three rules isLicenceName states. Dockerfile.apache,
	// important-notices.txt and permits.txt hold no licence name and
	// are KindOther.
	if !isLicenceName(name, base) {
		return KindOther
	}

	if ext == "" || textExtensions[ext] || isAllDigits(ext) || isLicenceWord(ext) {
		return KindLicence
	}

	// Licence names seen in the wild whose extension is no one's, such
	// as LICENSE.docs, LICENSE.POSTGRESQL, LICENSE.libyaml,
	// LICENSE.google and LICENSE.golden. When everything before the
	// first dot is exactly a licence name, the file is a licence text
	// whatever its extension, unless the last extension is one known to
	// hold code, data or binaries rather than plain text.
	if dot := strings.IndexByte(name, '.'); dot >= 0 && plainLicenceBaseNames[name[:dot]] {
		if codeExtensions[ext] {
			return KindLicenceSource
		}
		return KindLicence
	}

	return KindLicenceSource
}

// plainLicenceBaseNames are the words that, on their own and whatever
// follows after a dot, name a licence file: LICENSE.docs is a licence,
// not a document about licences.
var plainLicenceBaseNames = map[string]bool{
	"license":   true,
	"licence":   true,
	"licenses":  true,
	"licences":  true,
	"copying":   true,
	"copyright": true,
	"unlicense": true,
}

// codeExtensions are the extensions of files known to hold code, data
// or binaries rather than a licence text. A licence-named file with one
// of them only has its SPDX lines read.
var codeExtensions = map[string]bool{
	"go": true, "c": true, "h": true, "cc": true, "cpp": true, "hpp": true,
	"cs": true, "java": true, "kt": true, "js": true, "jsx": true,
	"mjs": true, "cjs": true, "ts": true, "tsx": true, "vue": true,
	"py": true, "rb": true, "rs": true, "php": true, "pl": true,
	"lua": true, "swift": true, "m": true, "mm": true, "scala": true,
	"sh": true, "bash": true, "bat": true, "ps1": true, "sql": true,
	"r": true, "tcl": true, "vim": true, "css": true, "scss": true,
	"less": true, "json": true, "xml": true, "yml": true, "yaml": true,
	"toml": true, "ini": true, "cfg": true, "conf": true, "proto": true,
	"prototext": true, "csv": true, "tsv": true, "lock": true,
	"svg": true, "png": true, "jpg": true, "jpeg": true, "gif": true,
	"ico": true, "pdf": true, "doc": true, "docx": true, "zip": true,
	"gz": true, "tar": true, "key": true, "pem": true, "crt": true,
	"class": true, "jar": true, "o": true, "so": true, "dll": true,
	"exe": true, "map": true, "snap": true, "tmpl": true,
}

// isLicenceName reports whether a file name, already lower case, is a
// licence name, under any of three rules (plan 5.2 item 2):
//
//   - a licence stem (LICENSE, LICENCE(S), COPYING, COPYRIGHT,
//     COPYLEFT, UNLICENSE, LEGAL) is one of its words, anywhere:
//     LICENSE, LICENSE-MIT, MIT-LICENSE, COPYING.LESSER, COMM-LICENSE,
//     LOGO_LICENSE.md, hppc-LICENSE-ASL.txt, "MIT and GPL2 licenses.md".
//     A version glued onto a licence word, COPYINGv2 or LICENSE2, is
//     gluedSuffixRe's rule.
//   - NOTICE or NOTICES is the first word, as in NOTICE, NOTICE.txt or
//     NOTICES.md, or the name is third-party notices in any of its
//     spellings: third-party-notices, thirdpartynotices,
//     third_party_notices.
//   - the first word is a licence word or an SPDX licence id isLicenceWord
//     accepts (mit, bsd, apache, gpl, lgpl, agpl), optionally after a
//     first word "gnu": BSD-grpc.txt, MIT-jsontestsuite.txt,
//     GNU-AGPL-3.0.txt, gpl-3.0.txt, LGPL-2.1.txt, apache-2.0.txt,
//     MIT.txt.
//
// base is the name without its last extension, for the third-party
// notices check. Names holding a licence word under none of the rules,
// Dockerfile.apache, important-notices.txt, permits.txt,
// org.apache.commons.lang.txt, foo-mit-bar.txt, are not licence names.
func isLicenceName(name, base string) bool {
	if gluedSuffixRe.MatchString(name) {
		return true
	}
	words := splitNameWords(name)
	if len(words) == 0 {
		return false
	}
	for _, w := range words {
		if licenceStemWordRe.MatchString(w) {
			return true
		}
	}
	if words[0] == "notice" || words[0] == "notices" {
		return true
	}
	if stripNameSeparators(base) == "thirdpartynotices" {
		return true
	}
	i := 0
	if words[0] == "gnu" {
		i = 1
	}
	return i < len(words) && isLicenceWord(words[i])
}

// splitNameWords splits a file name into its words at the dash, dot,
// underscore and space the licence file names are built from, in either
// spelling, "MIT-LICENSE" and "MIT and GPL2 licenses.md".
func splitNameWords(name string) []string {
	return strings.FieldsFunc(name, isNameSeparatorRune)
}

// isNameSeparatorRune reports whether r separates two words of a file
// name: the dash, dot, underscore and space.
func isNameSeparatorRune(r rune) bool {
	switch r {
	case '-', '_', '.', ' ':
		return true
	}
	return false
}

// stripNameSeparators removes the word separators from s, so that
// third-party-notices, thirdpartynotices and third_party_notices all
// come out the same.
func stripNameSeparators(s string) string {
	return strings.Map(func(r rune) rune {
		if isNameSeparatorRune(r) {
			return -1
		}
		return r
	}, s)
}

// isAllDigits reports whether s is made of digits only, at least one of
// them: the extension of names such as LICENSE-2.0.
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// isLicenceWord reports whether the word (already lower case) is itself
// a licence name: one of the words lc looks for in file names, or an
// SPDX licence id holding a "-" or a digit, so LICENSE.MIT,
// LICENSE.BSD-3-Clause and LICENSE.MPL-2.0 all count. The "-" or digit
// is what keeps file type ids such as TCL, Vim and DOC, which are also
// SPDX licence ids, from counting as licences.
func isLicenceWord(word string) bool {
	if licenceWordRe.MatchString(word) {
		return true
	}
	id, ok := spdxLicenseIdMap()[word]
	if !ok {
		return false
	}
	return strings.ContainsAny(id, "-") || strings.ContainsAny(id, "0123456789")
}
