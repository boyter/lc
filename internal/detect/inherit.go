// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"path/filepath"
	"slices"
	"strings"
)

// Inherited is one licence a file inherits from a licence file in its
// directory or in the nearest parent directory that holds one. Path is
// the path of the licence file, as it appears in the results, and
// Matches is what was found in it: a copy of the licence file's own
// matches with their lines cleared, for the lines were found in the
// licence file, not in the file inheriting them.
type Inherited struct {
	Path    string
	Matches []Match
}

// computeInherited fills in the Inherited field of every result in a
// report, working on the paths as text and never touching the disk.
//
// A file inherits when it was checked (readable, regular, not skipped
// as binary), states nothing itself and is not a licence file. For such
// a file the nearest directory that holds any licence file decides:
// when one of its licence files was identified the file inherits from
// each identified one, listed by path; when none was, the licence
// there is unknown and the file inherits nothing. The climb never
// passes above the paths in the results, so nothing outside what was
// scanned can be used.
func computeInherited(results []FileResult) {
	// Index the licence files by directory, each list sorted by path.
	byDir := make(map[string][]FileResult)
	// readmeByDir indexes the READMEs that state a licence, for the
	// folders that hold no licence file: a README result is used only
	// when the folder has nothing better, and it never overrides a
	// LICENSE, identified or not (plan 2.6).
	readmeByDir := make(map[string][]FileResult)
	for _, r := range results {
		if !checked(r) {
			// A licence-named file lc could not examine — unreadable
			// or skipped as binary — is one lc cannot identify, and a
			// licence it cannot identify blocks inheritance in its
			// folder like any other unidentified licence file. It has
			// no matches, so the folder decides with nothing identified
			// unless another licence file there was identified. An
			// empty licence-named file never reaches here unchecked: it
			// was read, found to hold no words and is an ordinary file
			// (commit 382611c).
			if r.Err != nil || r.Binary {
				if KindOf(r.Path) == KindLicence {
					byDir[filepath.Dir(r.Path)] = append(byDir[filepath.Dir(r.Path)], r)
				}
			}
			continue
		}
		dir := filepath.Dir(r.Path)
		if r.LicenceFile {
			byDir[dir] = append(byDir[dir], r)
			continue
		}
		if isReadmeName(r.Path) && len(r.Matches) > 0 {
			readmeByDir[dir] = append(readmeByDir[dir], r)
		}
	}
	for _, files := range byDir {
		slices.SortFunc(files, func(a, b FileResult) int {
			return strings.Compare(a.Path, b.Path)
		})
	}
	for _, files := range readmeByDir {
		slices.SortFunc(files, func(a, b FileResult) int {
			return strings.Compare(a.Path, b.Path)
		})
	}

	// answers caches what a directory inherits so a run over many files
	// in one directory climbs once, not once per file. A directory with
	// no entry yet has no answer: it was never reached. A nil slice
	// with ok true is the answer "inherit nothing".
	answers := make(map[string][]Inherited)

	for i := range results {
		r := &results[i]
		if !checked(*r) || states(*r) || r.LicenceFile {
			continue
		}
		dir := filepath.Dir(r.Path)
		// visited are the directories climbed so far without a licence
		// file; they all share the answer of the directory that decided,
		// or of the climb that ended without one.
		var visited []string
		var inh []Inherited
		for {
			if cached, ok := answers[dir]; ok {
				inh = cached
				break
			}
			visited = append(visited, dir)
			if files, ok := byDir[dir]; ok {
				// The first directory holding any licence file decides,
				// identified or not: an unidentified licence there means
				// the licence is unknown and nothing is inherited, rather
				// than a guess from further up. A README in the same
				// folder never overrides it.
				inh = identifiedLicences(files)
				break
			}
			if files, ok := readmeByDir[dir]; ok {
				// No licence file in the folder: a README that states a
				// licence is what the folder has, and the files here
				// inherit from it.
				inh = identifiedLicences(files)
				break
			}
			parent, ok := parentDir(dir)
			if !ok {
				// The climb ended with no licence file at all: inh stays
				// nil, the answer "inherit nothing".
				break
			}
			dir = parent
		}
		for _, d := range visited {
			answers[d] = inh
		}
		r.Inherited = inh
	}
}

// isReadmeName reports whether a result path names a README in any of
// its plain-text forms, by the same test KindOf uses for the kind.
func isReadmeName(path string) bool {
	name := path
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.ToLower(name)
	if !readmeNameRe.MatchString(name) {
		return false
	}
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return textExtensions[name[i+1:]]
	}
	return true
}

// identifiedLicences returns one Inherited entry for each of files, a
// sorted list of licence files, that was identified, sorted by path.
func identifiedLicences(files []FileResult) []Inherited {
	var inherited []Inherited
	for _, f := range files {
		if len(f.Matches) == 0 {
			continue
		}
		// A copy with the lines cleared: they name a place in the
		// licence file, which says nothing about this file.
		matches := make([]Match, len(f.Matches))
		for i, m := range f.Matches {
			m.StartLine, m.EndLine = 0, 0
			matches[i] = m
		}
		inherited = append(inherited, Inherited{Path: f.Path, Matches: matches})
	}
	return inherited
}

// parentDir returns the parent directory of p. It reports false when p
// has no parent: p is "." (the directory being scanned), p is ".." or a
// path above it such as "../..", or p is the root of an absolute path
// or a Windows volume. Note that filepath.Dir("..") is ".", so the
// climb from a path above the scanned directory to "." is refused here:
// a result path like "../x/a.go" must never reach the "." that holds
// "./LICENSE".
func parentDir(p string) (string, bool) {
	if p == "." {
		return "", false
	}
	dir := filepath.Dir(p)
	if dir == "" || dir == p {
		// The root of an absolute path or a Windows volume:
		// filepath.Dir("/") is "/" and filepath.Dir(`C:\`) is `C:\`.
		return "", false
	}
	if dir == "." && (p == ".." || strings.HasPrefix(p, ".."+string(filepath.Separator))) {
		// ".." and "../.." sit above the scanned directory; climbing
		// from them to "." would pick up the scanned directory.
		return "", false
	}
	return dir, true
}

// licenceKey is what makes two matches one and the same licence: the
// same ids and the same exceptions, in the same order, which is how the
// database hands them round for one record.
type licenceKey struct {
	ids        string
	exceptions string
}

func keyOf(m Match) licenceKey {
	return licenceKey{
		ids:        strings.Join(m.LicenseIDs, "|"),
		exceptions: strings.Join(m.Exceptions, "|"),
	}
}

// inheritedGroup is one licence in a folder: the strongest match of the
// licence across the folder's evidence and the path of the file it was
// found in.
type inheritedGroup struct {
	path  string
	match Match
}

// folderLicences is the one rule that turns the evidence of a folder —
// the []Inherited of the licence files there, as computeInherited gives
// it — into the licences of that folder: one entry per licence, each
// with a single match, and the path of the file the kept match came
// from. The CSV's inherited_licenses and inherited_from, the table's
// inherited rows and Chain.Effective all go through it, so the command
// line and the library cannot answer a folder differently (plan 5.2
// item 3).
//
// Two rules shape the answer:
//
//   - matches that carry the same ids and exceptions are one licence.
//     The strongest one of them is kept — an SPDX line first, then a
//     full text, then a vector or ambiguous match, then a notice or a
//     licence named in prose and anything else; ties go to the higher
//     score and then to the lower path — and inherited_from names the
//     path of the kept one.
//   - a bare GNU pair (plan 5.2 item 1: one match carrying both
//     [X-only, X-or-later] because the text states neither) folds into
//     the id another file of the same folder states for the same
//     licence: the folder answers the stated id alone. When the folder
//     states both X-only and X-or-later there is nothing to choose
//     between, and all three stay as they are.
//
// Every other licence passes through, in the order the evidence
// arrives. JSON's inherited keeps every file and every match: this
// function answers what the folder's licence is, not what is in it.
func folderLicences(inherited []Inherited) []Inherited {
	var order []licenceKey
	groups := make(map[licenceKey]*inheritedGroup)
	for _, in := range inherited {
		for _, m := range in.Matches {
			key := keyOf(m)
			g, ok := groups[key]
			if !ok {
				g = &inheritedGroup{}
				groups[key] = g
				order = append(order, key)
			}
			candidate := m
			// The lines were found in the licence file, which says
			// nothing about the file inheriting them (the same clearing
			// identifiedLicences does).
			candidate.StartLine, candidate.EndLine = 0, 0
			if g.path == "" || strongerEvidence(candidate, in.Path, g.match, g.path) {
				g.path, g.match = in.Path, candidate
			}
		}
	}
	// How many files state the clause of one licence, by the base of
	// the -only and -or-later ids: none, one, or both.
	stated := make(map[string]int)
	for _, key := range order {
		if base, ok := statedBase(groups[key].match); ok {
			stated[base]++
		}
	}
	var out []Inherited
	for _, key := range order {
		g := groups[key]
		if base := onlyOrLaterBase(g.match); base != "" && stated[base] == 1 {
			// The bare pair, and the folder states the choice for it:
			// the stated id is the folder's answer and the pair adds
			// nothing to it.
			continue
		}
		out = append(out, Inherited{Path: g.path, Matches: []Match{g.match}})
	}
	return out
}

// statedBase returns the base of the -only or -or-later id when the
// match states the clause on one id of its own, and false for any other
// set of ids: a stated licence answers exactly what it says.
func statedBase(m Match) (string, bool) {
	if len(m.LicenseIDs) != 1 {
		return "", false
	}
	id := m.LicenseIDs[0]
	var base string
	switch {
	case strings.HasSuffix(id, onlyIDSuffix), strings.HasSuffix(id, orLaterIDSuffix):
		base = strings.TrimSuffix(strings.TrimSuffix(id, onlyIDSuffix), orLaterIDSuffix)
	default:
		return "", false
	}
	if base == "" {
		return "", false
	}
	return base, true
}

// strongerEvidence reports whether the match found in path is the
// stronger of the two for one and the same licence: first by the method,
// an SPDX line over a full text over a vector or an ambiguous match over
// a notice and everything else; then by the higher score; then by the
// lower path, so the answer never depends on the order the evidence was
// listed in.
func strongerEvidence(a Match, aPath string, b Match, bPath string) bool {
	rank := func(m Match) int {
		switch m.Method {
		case MatchTypeSpdx:
			return 0
		case MatchTypeText:
			return 1
		case MatchTypeVector, MatchTypeAmbiguous:
			return 2
		case MatchTypeNotice, MatchTypeReadmeNotice, MatchTypeReadmeName:
			return 3
		default:
			return 4
		}
	}
	if ra, rb := rank(a), rank(b); ra != rb {
		return ra < rb
	}
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	return strings.Compare(aPath, bPath) < 0
}
