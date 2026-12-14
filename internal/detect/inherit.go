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
