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

	// licenceWords are the licence name words shared by the three regexps
	// below, from the same list licenseFileRe is built from.
	licenceWords = `li[cs]en[cs]e(s?)|legal|copy(left|right|ing)|unlicense|l?gpl|agpl|bsd|mit|apache`

	// licenceWordRe matches a word that is itself a licence name, used
	// for extensions such as LICENSE.MIT or COPYING.LESSER. "lessor" and
	// "lesser" cover COPYING.LESSER, which is no SPDX id.
	licenceWordRe = regexp.MustCompile(`^(?:` + licenceWords + `|lessor|lesser)(?:[-_.0-9].*)?$`)

	// licenceStartRe matches the start of a name that begins with a
	// licence word. Names with more than two dots, such as
	// org.apache.commons.lang.txt, must start with one, or a package
	// name mentioning a licence word would count.
	licenceStartRe = regexp.MustCompile(`^(?:` + licenceWords + `)`)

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

	if !licenseFileRe.MatchString(name) && !gluedSuffixRe.MatchString(name) {
		return KindOther
	}

	// The old rule that a name with more than two dots is never a licence
	// file existed for Java names such as org.apache.commons.lang.txt.
	// Such names may be licences, as long as the licence word is at the
	// start, which is what LICENSE-2.0.1.txt needs.
	if strings.Count(name, ".") > 2 && !licenceStartRe.MatchString(base) {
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
