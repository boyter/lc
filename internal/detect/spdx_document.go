// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The SPDX constants of every document lc writes, shared by both the
// tag-value and the JSON writers so they cannot disagree.
const (
	// spdxVersion is the SPDX version of every document lc writes.
	spdxVersion = "SPDX-2.3"
	// spdxDataLicense is the licence of the document itself: the SPDX
	// specification requires CC0-1.0.
	spdxDataLicense = "CC0-1.0"
	// spdxDocumentID is the SPDXID of the document.
	spdxDocumentID = "SPDXRef-DOCUMENT"
	// spdxPackageID is the SPDXID of the one package lc describes.
	spdxPackageID = "SPDXRef-Package"
	// spdxNoAssertion is the SPDX value for "a legal conclusion would
	// be a guess": used wherever lc must not conclude a licence.
	spdxNoAssertion = "NOASSERTION"
	// spdxNone is the SPDX value for "no licence information at all".
	spdxNone = "NONE"
	// spdxExtractedText is what every licence lc invents for itself,
	// shown as the text of its extracted licensing info entry.
	spdxExtractedText = "lc found this id in an SPDX-License-Identifier line, with no licence text."
	// spdxNamespacePrefix starts every default document namespace.
	spdxNamespacePrefix = "https://spdx.org/spdxdocs/"
)

// spdxDocument is the one internal shape of an SPDX document. Both the
// tag-value and the JSON writer render it, so the two formats cannot
// disagree. The JSON tags follow the SPDX 2.3 JSON schema.
type spdxDocument struct {
	SPDXVersion string           `json:"spdxVersion"`
	DataLicense string           `json:"dataLicense"`
	SPDXID      string           `json:"SPDXID"`
	Name        string           `json:"name"`
	Namespace   string           `json:"documentNamespace"`
	Creation    spdxCreationInfo `json:"creationInfo"`
	// Comment is free text about the document, wrapped in <text>...</text>
	// by the tag-value writer.
	Comment  string        `json:"comment,omitempty"`
	Packages []spdxPackage `json:"packages"`
	// Files holds every file of the one package, left out when there
	// are none. They are a top-level array of the document, as the
	// SPDX 2.3 JSON schema requires.
	Files     []spdxFile             `json:"files,omitempty"`
	Relations []spdxRelationship     `json:"relationships"`
	Extracted []spdxExtractedLicence `json:"hasExtractedLicensingInfos,omitempty"`
}

// spdxCreationInfo is the creation info of the document. The SPDX 2.3
// JSON schema puts the licence list version here, not at the top of the
// document.
type spdxCreationInfo struct {
	Created  string   `json:"created"`
	Creators []string `json:"creators"`
	// LicenseListVersion is the version of the SPDX licence list the
	// ids in this document come from, as major.minor, which the SPDX
	// 2.3 document format requires.
	LicenseListVersion string `json:"licenseListVersion"`
}

// spdxPackage is the one package lc describes: every file of the scan.
type spdxPackage struct {
	Name          string `json:"name"`
	SPDXID        string `json:"SPDXID"`
	Download      string `json:"downloadLocation"`
	FilesAnalysed bool   `json:"filesAnalyzed"`
	// VerificationCode is left out, a nil pointer, when the package
	// has no files: the spec requires that.
	VerificationCode *spdxVerificationCode `json:"packageVerificationCode,omitempty"`
	LicenseConcluded string                `json:"licenseConcluded"`
	// LicenseInfoFromFiles is empty, and left out, when the package has
	// no files; otherwise it is never empty: "NONE" stands for no
	// licence information in any file.
	LicenseInfoFromFiles []string `json:"licenseInfoFromFiles,omitempty"`
	LicenseDeclared      string   `json:"licenseDeclared"`
	CopyrightText        string   `json:"copyrightText"`
	// Comment is free text, wrapped in <text>...</text> by the
	// tag-value writer.
	Comment string `json:"comment,omitempty"`
}

// spdxVerificationCode is the package verification code, an object in
// the JSON schema.
type spdxVerificationCode struct {
	Value string `json:"packageVerificationCodeValue"`
}

// spdxFile is one file of the package.
type spdxFile struct {
	FileName           string         `json:"fileName"`
	SPDXID             string         `json:"SPDXID"`
	Checksums          []spdxChecksum `json:"checksums"`
	LicenseConcluded   string         `json:"licenseConcluded"`
	LicenseInfoInFiles []string       `json:"licenseInfoInFiles"`
	LicenseComments    string         `json:"licenseComments,omitempty"`
	CopyrightText      string         `json:"copyrightText"`
}

// spdxChecksum is one hash of a file.
type spdxChecksum struct {
	Algorithm string `json:"algorithm"`
	Value     string `json:"checksumValue"`
}

// spdxRelationship is one relationship of the document.
type spdxRelationship struct {
	Element string `json:"spdxElementId"`
	Type    string `json:"relationshipType"`
	Related string `json:"relatedSpdxElement"`
}

// spdxExtractedLicence is a licence id lc invented for itself, because a
// file stated an id that is not in the SPDX licence list.
type spdxExtractedLicence struct {
	LicenseID     string `json:"licenseId"`
	ExtractedText string `json:"extractedText"`
	LicenseName   string `json:"name"`
}

// newSpdxDocument builds the SPDX document of a report. Options may leave
// DocumentName, DocumentNamespace and Created empty: the document name
// falls back to the package name, then to "lc", the namespace to a random
// one built from the package name, and Created to now. Results that could not be
// read, files without an SHA-1 or not regular files are left out; when
// any file with an Err or without an SHA-1 was left out, the package
// says how many and the document comment names the files lc could not
// read, as the file entries would have named them.
func newSpdxDocument(report Report, options FormatOptions) *spdxDocument {
	packageName := options.PackageName
	documentName := options.DocumentName
	if documentName == "" {
		documentName = packageName
	}
	if documentName == "" {
		// Neither a name nor a package was given: a library caller
		// building FormatOptions{} from scratch (plan 4.7, TO-FIX
		// "Speed"/fuzz2) still gets a document with a name.
		documentName = "lc"
	}
	namespace := options.DocumentNamespace
	if namespace == "" {
		namespace = spdxDefaultNamespace(packageName)
	}
	created := options.Created
	if created.IsZero() {
		created = time.Now()
	}

	var files []FileResult
	var unreadable []string
	errFiles := 0
	for _, r := range report.Results {
		switch {
		case r.Err != nil:
			errFiles++
			unreadable = append(unreadable, r.Path)
		case r.NotRegular:
			// Left out, but not counted: it was not a read failure.
		case r.SHA1 == "":
			// Every file in the document carries an SHA-1. A file
			// without one is left out and counted with the unreadable
			// ones in the package comment.
			errFiles++
			unreadable = append(unreadable, r.Path)
		default:
			files = append(files, r)
		}
	}

	mapper := newSpdxLicenseRefMapper(files)
	root := spdxAbsolutePackageRoot(options.PackageRoot)

	// The SPDX file names are relative to the package root and must be
	// unique in the document: when two results give one name, the later
	// ones carry a short hash of their absolute path in their SPDXID.
	takenNames := map[string]bool{}
	docFiles := make([]spdxFile, 0, len(files))
	var licenseInfoFromFiles []string
	for _, r := range files {
		docFiles = append(docFiles, newSpdxFile(r, mapper, root, takenNames))
		licenseInfoFromFiles = append(licenseInfoFromFiles,
			mapper.licenseInfoInFile(r)...)
	}

	pkg := spdxPackage{
		Name:             spdxEscapeName(packageName),
		SPDXID:           spdxPackageID,
		Download:         spdxNoAssertion,
		FilesAnalysed:    len(docFiles) > 0,
		LicenseConcluded: spdxNoAssertion,
		LicenseDeclared:  spdxNoAssertion,
		CopyrightText:    spdxNoAssertion,
	}
	if errFiles > 0 {
		pkg.Comment = fmt.Sprintf("%d file(s) could not be read and are not part of this package.", errFiles)
	}
	// The document comment names every file left out for lack of a
	// checksum, with the file name the file entries would have given
	// it, sorted and distinct so the list is deterministic.
	var comment string
	if len(unreadable) > 0 {
		names := make([]string, 0, len(unreadable))
		for _, path := range unreadable {
			names = append(names, spdxFileName(path, root))
		}
		comment = "lc could not read: " + strings.Join(spdxSortedDistinct(names), ", ")
	}
	if len(docFiles) > 0 {
		// The spec: the verification code and the licence info from
		// files are only present when the files were analysed.
		pkg.VerificationCode = &spdxVerificationCode{Value: spdxVerificationCodeValue(docFiles)}
		pkg.LicenseInfoFromFiles = spdxSortedDistinct(licenseInfoFromFiles)
		if len(pkg.LicenseInfoFromFiles) == 0 {
			pkg.LicenseInfoFromFiles = []string{spdxNone}
		}
	}

	rels := []spdxRelationship{
		{Element: spdxDocumentID, Type: "DESCRIBES", Related: spdxPackageID},
	}
	for _, f := range docFiles {
		rels = append(rels, spdxRelationship{Element: spdxPackageID, Type: "CONTAINS", Related: f.SPDXID})
	}

	return &spdxDocument{
		SPDXVersion: spdxVersion,
		DataLicense: spdxDataLicense,
		SPDXID:      spdxDocumentID,
		Name:        spdxEscapeName(documentName),
		Namespace:   namespace,
		Comment:     comment,
		Creation: spdxCreationInfo{
			Created:  created.UTC().Format(time.RFC3339),
			Creators: []string{spdxCreator()},
			// The licence list the ids in the document are named
			// after, the release the embedded data was built from.
			LicenseListVersion: spdxLicenseListVersion(),
		},
		Packages:  []spdxPackage{pkg},
		Files:     docFiles,
		Relations: rels,
		Extracted: mapper.extractedLicences(),
	}
}

// spdxLicenseListVersion is the licence-list version as the SPDX 2.3
// document format writes it: major.minor (spec clause 6.7), derived
// from the full release of the embedded data, so "3.29.0" becomes
// "3.29". SpdxDataVersion itself keeps the full release.
func spdxLicenseListVersion() string {
	parts := strings.SplitN(SpdxDataVersion(), ".", 3)
	if len(parts) > 2 {
		parts = parts[:2]
	}
	return strings.Join(parts, ".")
}

// spdxCreator is the Creator of every document: the tool name and
// version, with the spaces of the version turned into dashes.
func spdxCreator() string {
	return "Tool: licensechecker-" + strings.ReplaceAll(Version, " ", "-")
}

// spdxDefaultNamespace builds the default document namespace: the prefix,
// the package name with its URL-unsafe characters escaped, a dash and a
// random version 4 UUID.
func spdxDefaultNamespace(packageName string) string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 1
	uuid := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	return spdxNamespacePrefix + url.PathEscape(packageName) + "-" + uuid
}

// newSpdxFile converts one result into its document shape. The name is
// relative to the package root, and takenNames remembers every file
// name the document already used, so colliding names get distinct
// SPDXIDs.
func newSpdxFile(r FileResult, mapper *spdxLicenseRefMapper, root string, takenNames map[string]bool) spdxFile {
	name := spdxFileName(r.Path, root)
	info := mapper.licenseInfoInFile(r)
	if len(info) == 0 {
		// Nothing found in the file: NONE, unless the file was not
		// really checked. Binary and cut short files, and licence
		// files nothing was identified in, may hold a licence lc did
		// not see, so they say NOASSERTION.
		if r.Binary || r.Truncated || r.LicenceFile {
			info = []string{spdxNoAssertion}
		} else {
			info = []string{spdxNone}
		}
	}
	f := spdxFile{
		FileName:           name,
		SPDXID:             spdxFileID(name, r.Path, takenNames),
		LicenseConcluded:   mapper.concluded(r),
		LicenseInfoInFiles: info,
		LicenseComments:    mapper.licenseComments(r),
		CopyrightText:      spdxNoAssertion,
	}
	if r.MD5 != "" {
		f.Checksums = append(f.Checksums, spdxChecksum{Algorithm: "MD5", Value: r.MD5})
	}
	if r.SHA1 != "" {
		f.Checksums = append(f.Checksums, spdxChecksum{Algorithm: "SHA1", Value: r.SHA1})
	}
	if r.SHA256 != "" {
		f.Checksums = append(f.Checksums, spdxChecksum{Algorithm: "SHA256", Value: r.SHA256})
	}
	return f
}

// spdxAbsolutePackageRoot is the absolute directory the SPDX file names
// are relative to: the option when it holds a directory, otherwise the
// working directory.
func spdxAbsolutePackageRoot(root string) string {
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "."
		}
		root = wd
	}
	if abs, err := filepath.Abs(root); err == nil {
		return abs
	}
	return root
}

// spdxFileName is the SPDX file name of a path: "./" in front of the
// path relative to the absolute package root, slashes made forward. When
// the path cannot be made relative to the root, or lies outside it, the
// absolute path without its leading slash or volume name is used instead,
// so the name is never absolute and never starts with "..". Escaping
// hostile names comes last.
func spdxFileName(path, root string) string {
	name := ""
	if abs, err := filepath.Abs(path); err == nil {
		if rel, err := filepath.Rel(root, abs); err == nil && spdxIsInsideRoot(rel) {
			name = "./" + filepath.ToSlash(rel)
		}
		if name == "" {
			name = "./" + filepath.ToSlash(spdxStripAbsolute(abs))
		}
	}
	if name == "" {
		name = path
	}
	return spdxEscapeName(name)
}

// spdxIsInsideRoot reports whether rel, a path relative to the package
// root, stays inside it: neither the root itself nor anything above it.
func spdxIsInsideRoot(rel string) bool {
	if rel == "." || rel == ".." {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator)) &&
		!strings.HasPrefix(rel, ".."+"/")
}

// spdxStripAbsolute returns an absolute path without its leading slash
// or volume name, so it can follow the "./" of a file name without
// becoming an absolute path itself.
func spdxStripAbsolute(abs string) string {
	if v := filepath.VolumeName(abs); v != "" {
		abs = abs[len(v):]
	}
	return strings.TrimLeft(abs, `/\`)
}

// spdxFileID is the SPDXID of a file: a hash of its file name, plus a
// short hash of its absolute path when an earlier file already took that
// name, so every SPDXID in the document is unique.
func spdxFileID(name, path string, takenNames map[string]bool) string {
	base := "SPDXRef-File-" + spdxHashHex(sha1.New(), []byte(name))
	if !takenNames[name] {
		takenNames[name] = true
		return base
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	id := base + "-" + spdxShortHash(abs)
	for takenNames[id] {
		id += "-1"
	}
	takenNames[id] = true
	return id
}

// spdxVerificationCode is the package verification code: the SHA-1 of
// the file checksums sorted and concatenated, as the spec defines.
func spdxVerificationCodeValue(files []spdxFile) string {
	hashes := make([]string, 0, len(files))
	for _, f := range files {
		for _, c := range f.Checksums {
			if c.Algorithm == "SHA1" {
				hashes = append(hashes, c.Value)
			}
		}
	}
	slices.Sort(hashes)
	return spdxHashHex(sha1.New(), []byte(strings.Join(hashes, "")))
}

// spdxHashHex writes data through h and returns the lower-case hex of
// the sum.
func spdxHashHex(h hash.Hash, data []byte) string {
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// spdxSortedDistinct returns the values sorted with duplicates removed.
func spdxSortedDistinct(values []string) []string {
	slices.Sort(values)
	return slices.Compact(values)
}

// spdxEscapeName escapes a name that came from an untrusted disk for use
// as a field value. A name that is valid UTF-8 with no control
// characters, including no new lines, is returned unchanged. Otherwise
// every byte that is a control character, part of invalid UTF-8 or a
// percent sign is percent-encoded, so the value can neither start a new
// line nor forge a field, and a percent sign in such a name cannot pass
// off as one of the escapes.
func spdxEscapeName(name string) string {
	if !spdxNameNeedsEscape(name) {
		return name
	}
	var b strings.Builder
	b.Grow(len(name) + 8)
	for i := 0; i < len(name); {
		r, size := utf8.DecodeRuneInString(name[i:])
		switch {
		case r == utf8.RuneError && size <= 1:
			// An invalid byte of its own: encode it.
			fmt.Fprintf(&b, "%%%02X", name[i])
			i++
		case unicode.IsControl(r):
			// Controls are all below 0x80, one byte each.
			for j := 0; j < size; j++ {
				fmt.Fprintf(&b, "%%%02X", name[i+j])
			}
			i += size
		case name[i] == '%':
			b.WriteString("%25")
			i++
		default:
			b.WriteString(name[i : i+size])
			i += size
		}
	}
	return b.String()
}

// spdxNameNeedsEscape reports whether a name holds anything that cannot
// go into a field unchanged: a control character or invalid UTF-8.
func spdxNameNeedsEscape(name string) bool {
	if !utf8.ValidString(name) {
		return true
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// spdxLicenseRefMapper turns the licence ids lc cannot use as they are
// into SPDX ids of their own. An id that is not in the SPDX licence list
// becomes "LicenseRef-" followed by the id with anything outside letters,
// digits, "." and "-" replaced by "-". Two different ids must never map
// to the same reference: when sanitising collides, a short hash of the
// original id is appended. Every reference used is remembered, so the
// document can carry an extracted licensing info entry for it.
type spdxLicenseRefMapper struct {
	// refs maps an original id to the reference used for it, for the
	// ids that are not SPDX ids of their own.
	refs map[string]string
	// used remembers every LicenseRef the document uses, mapped to the
	// id lc started from, so the extracted licensing info can list them.
	used map[string]string
}

// newSpdxLicenseRefMapper collects the ids that are not SPDX ids from
// the results and works out the reference for each, deterministically:
// the original ids are considered in sorted order.
func newSpdxLicenseRefMapper(files []FileResult) *spdxLicenseRefMapper {
	// seen deduplicates the ids as they are collected: the list is sorted
	// below, so the order of first sight does not matter, but a set keeps
	// this linear where a slices.Contains over the list is quadratic
	// (REVIEW finding 2).
	var unknowns []string
	seen := map[string]bool{}
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			unknowns = append(unknowns, id)
		}
	}
	for _, r := range files {
		for _, e := range r.Expressions {
			for _, id := range e.Licenses {
				if !id.Known {
					add(id.ID)
				}
			}
		}
		for i := range r.Matches {
			if len(r.Matches[i].LicenseIDs) > 0 {
				if id := r.Matches[i].LicenseIDs[0]; !spdxIsKnownID(id) {
					add(id)
				}
			}
		}
	}
	slices.Sort(unknowns)

	m := &spdxLicenseRefMapper{refs: map[string]string{}, used: map[string]string{}}
	// Count the bases first, so ids that collide are all treated alike
	// and the result does not depend on which came first.
	bases := make(map[string]int, len(unknowns))
	for _, raw := range unknowns {
		bases[spdxLicenseRefBase(raw)]++
	}
	taken := map[string]string{}
	// Reserve the reference ids the files stated themselves, so a
	// reference generated for another id can never land on one and make
	// the document share a single extracted record between two licences
	// (Codex review finding 10).
	for _, r := range files {
		for _, e := range r.Expressions {
			for _, id := range e.Licenses {
				if isKnownSpdxLicenseRef(id.ID) {
					taken[id.ID] = id.ID
				}
			}
		}
		for i := range r.Matches {
			if len(r.Matches[i].LicenseIDs) > 0 {
				if id := r.Matches[i].LicenseIDs[0]; isKnownSpdxLicenseRef(id) {
					taken[id] = id
				}
			}
		}
	}
	for _, raw := range unknowns {
		base := spdxLicenseRefBase(raw)
		ref := base
		if bases[base] > 1 {
			ref = base + "-" + spdxShortHash(raw)
		}
		for n := 1; ; n++ {
			owner, ok := taken[ref]
			if !ok || owner == raw {
				break
			}
			ref = base + "-" + spdxShortHash(raw) + "-" + strconv.Itoa(n)
		}
		m.refs[raw] = ref
		taken[ref] = raw
	}
	return m
}

// spdxIsKnownID reports whether an id can be used as it is: in the SPDX
// licence list, or a LicenseRef or DocumentRef reference.
func spdxIsKnownID(id string) bool {
	if _, ok := spdxLicenseIdMap()[strings.ToLower(id)]; ok {
		return true
	}
	return isKnownSpdxLicenseRef(id)
}

// spdxLicenseRefBase is the reference a non-SPDX id gets before any
// collision handling: "LicenseRef-" and the id with anything but
// letters, digits, "." and "-" replaced by "-". An id that sanitises to
// nothing gets a hash instead, so the reference is never just the prefix.
func spdxLicenseRefBase(raw string) string {
	var b strings.Builder
	b.WriteString("LicenseRef-")
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '-':
			b.WriteByte(c)
		default:
			b.WriteByte('-')
		}
	}
	if b.Len() == len("LicenseRef-") {
		return "LicenseRef-" + spdxShortHash(raw)
	}
	return b.String()
}

// spdxShortHash is the first 16 hex digits of the SHA-256 of s, used to
// keep references distinct when sanitising two ids together.
func spdxShortHash(s string) string {
	return spdxHashHex(sha256.New(), []byte(s))[:16]
}

// ref returns the id to use in the document for an id found in a file.
// Ids that are SPDX ids of their own are kept; LicenseRef references
// found in files are kept and remembered for the extracted licensing
// info; anything else becomes, and is remembered as, its mapped
// reference.
func (m *spdxLicenseRefMapper) ref(id string) string {
	if ref, ok := m.refs[id]; ok {
		m.used[ref] = id
		return ref
	}
	if !spdxIsKnownID(id) {
		// Should not happen: newSpdxLicenseRefMapper collected every
		// unknown id. Never let an unusable id into the document.
		ref := spdxLicenseRefBase(id)
		m.used[ref] = id
		return ref
	}
	if strings.HasPrefix(strings.ToLower(id), "licenseref-") {
		m.used[id] = id
	}
	return id
}

// licenseInfoInFile is what a file states: every licence id from its
// SPDX expressions, known or not, and the ids of each match, as SPDX
// references, sorted and distinct. A match normally states its first id
// only; a bare GNU pair (plan 5.2 item 1) states both, since the text
// carries the licence and not the choice, and the document comment says
// so. A DocumentRef id states nothing lc can carry, so it is left out.
func (m *spdxLicenseRefMapper) licenseInfoInFile(r FileResult) []string {
	var ids []string
	add := func(id string) {
		if id == "" || strings.HasPrefix(strings.ToLower(id), "documentref-") {
			return
		}
		ids = append(ids, m.ref(id))
	}
	for _, e := range r.Expressions {
		for _, lic := range e.Licenses {
			add(lic.ID)
		}
	}
	for i := range r.Matches {
		if len(r.Matches[i].LicenseIDs) > 0 {
			if only, later, ok := onlyOrLaterPair(r.Matches[i]); ok {
				add(only)
				add(later)
				continue
			}
			add(r.Matches[i].LicenseIDs[0])
		}
	}
	return spdxSortedDistinct(ids)
}

// concluded is the licence a file concludes: the text of its SPDX
// expressions when there is at least one, every expression has the same
// text, none is malformed and none carries an exception lc does not
// know. Otherwise lc makes no conclusion and it is NOASSERTION. The
// text is rebuilt token by token, so unknown ids become their
// references however they overlap.
func (m *spdxLicenseRefMapper) concluded(r FileResult) string {
	if len(r.Expressions) == 0 {
		return spdxNoAssertion
	}
	text := r.Expressions[0].Text
	for _, e := range r.Expressions {
		if e.Malformed || e.Text != text {
			return spdxNoAssertion
		}
		for _, x := range e.Exceptions {
			if !x.Known {
				return spdxNoAssertion
			}
		}
		for _, lic := range e.Licenses {
			// A DocumentRef points at another document lc has not
			// seen, so nothing can be concluded about it.
			if strings.HasPrefix(strings.ToLower(lic.ID), "documentref-") {
				return spdxNoAssertion
			}
		}
	}
	return m.renderExpression(text)
}

// licenseComments records what lc found in the file's own text when a
// match carries an exception ("lc found: BASE WITH EXC") or is a bare GNU
// pair ("lc found: GPL-2.0-only or GPL-2.0-or-later (only or later not
// stated)"), one entry per such match, joined with "; ". A text match
// never concludes a licence — only a declared SPDX line does — so this is
// where the exception lc matched in the text and the choice a bare GNU
// text does not state are written, as the LicenseComments field of SPDX
// 2.3 (file element, tag-value and JSON alike). It is empty when no match
// carries an exception or a bare pair, and those files keep their output
// byte-identical.
func (m *spdxLicenseRefMapper) licenseComments(r FileResult) string {
	var out []string
	for i := range r.Matches {
		x := &r.Matches[i]
		// A bare GNU pair states both of its ids and says the choice is
		// not made; a match carrying exceptions also says what it
		// carries, and no match lc makes today is both.
		if only, later, ok := onlyOrLaterPair(*x); ok {
			out = append(out, fmt.Sprintf("lc found: %s or %s (%s)", m.ref(only), m.ref(later), onlyOrLaterNote))
		}
		if len(x.Exceptions) == 0 || len(x.LicenseIDs) == 0 {
			continue
		}
		var b strings.Builder
		b.WriteString("lc found: ")
		b.WriteString(m.ref(x.LicenseIDs[0]))
		for _, e := range x.Exceptions {
			b.WriteString(" WITH ")
			// The lookup map is keyed on the lowercased id and
			// holds the canonical spelling: print that when SPDX
			// lists the exception, the match's own text otherwise.
			if canon, ok := spdxExceptionIdMap()[strings.ToLower(e)]; ok {
				b.WriteString(canon)
			} else {
				b.WriteString(e)
			}
		}
		out = append(out, b.String())
	}
	return strings.Join(out, "; ")
}

// renderExpression rebuilds a normalised expression with unknown ids
// replaced by their references, token by token: it re-parses the text
// and renders the tree, never replacing text, so an id that is part of
// another is never touched. The text comes from the parser, so the
// re-parse cannot fail; if it somehow does, the text is returned as it
// is rather than dropping the file from the document.
func (m *spdxLicenseRefMapper) renderExpression(text string) string {
	p := &spdxParser{tokens: spdxTokenize(text)}
	node := p.parseExpression(0)
	if p.malformed || node == nil || p.pos != len(p.tokens) {
		return text
	}
	var render func(n *spdxNode) string
	render = func(n *spdxNode) string {
		switch n.kind {
		case spdxNodeAtom:
			return m.ref(n.id.ID) + strings.TrimPrefix(n.text, n.id.ID)
		case spdxNodeWith:
			return m.ref(n.id.ID) + " WITH " + n.exc.ID
		default:
			sep := " AND "
			if n.kind == spdxNodeOr {
				sep = " OR "
			}
			parts := make([]string, 0, len(n.ops))
			for _, op := range n.ops {
				s := render(op)
				if n.kind == spdxNodeAnd && op.kind == spdxNodeOr {
					s = "(" + s + ")"
				}
				parts = append(parts, s)
			}
			return strings.Join(parts, sep)
		}
	}
	return render(node)
}

// extractedLicences returns one entry per LicenseRef the document uses,
// sorted by licence id, and only those: SPDX 2.3 asks for a
// hasExtractedLicensingInfos entry for every reference an element uses,
// and for none it does not.
//
// A reference lc carries itself — a licence lc holds that is not in the
// SPDX licence list, under assets/database/licenseref — is declared with
// its own name and whole text, and so is one lc reports from a rule and
// carries no text for (licence_proprietary.go). Any other reference is an
// id some file stated and lc could not name: its name is the id itself
// and its text says what lc did with it.
func (m *spdxLicenseRefMapper) extractedLicences() []spdxExtractedLicence {
	ids := make([]string, 0, len(m.used))
	for id := range m.used {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]spdxExtractedLicence, 0, len(ids))
	for _, id := range ids {
		e := spdxExtractedLicence{
			LicenseID:     id,
			ExtractedText: spdxExtractedText,
			LicenseName:   m.used[id],
		}
		if info, ok := licenceRefInfoFor(id); ok {
			e.ExtractedText = info.Text
			e.LicenseName = info.Name
		}
		out = append(out, e)
	}
	return out
}

// licenceRefInfoFor returns the name and the text the SPDX document
// declares for one reference lc itself accounts for: the licences lc
// carries from outside the SPDX licence list first, then the ids lc
// reports from a rule and holds no text for. False for a reference
// neither covers, which is one a file stated and lc could not name.
func licenceRefInfoFor(id string) (licenceRefInfo, bool) {
	if info, ok := licenceRefInfos[id]; ok {
		return info, true
	}
	info, ok := proprietaryLicenseRefInfos[id]
	return info, ok
}

// licenceRefInfo is the name and the whole text of a licence lc carries
// that is not in the SPDX licence list, baked into licenseref_data.go by
// the database builder, for the SPDX document to declare.
type licenceRefInfo struct {
	Name string
	Text string
}
