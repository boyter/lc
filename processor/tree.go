// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/boyter/lc/v2/internal/detect"
)

// LinkKind says what a Link is.
type LinkKind int

const (
	// LinkFile is the file the chain starts at: what the file states
	// itself, an SPDX line or a match in its text.
	LinkFile LinkKind = iota
	// LinkLicence is a licence file in a folder on the way up.
	LinkLicence
	// LinkReadme is a README in a folder that holds no licence file,
	// whether it states a licence or not.
	LinkReadme
	// LinkGap is a place the chain is unknown: a file or folder the
	// caller marked unseen with Tree.MarkUnseen, which might hold a
	// licence lc never saw.
	LinkGap
)

// String returns the name of the kind.
func (k LinkKind) String() string {
	switch k {
	case LinkFile:
		return "file"
	case LinkLicence:
		return "licence"
	case LinkReadme:
		return "readme"
	case LinkGap:
		return "gap"
	}
	return fmt.Sprintf("LinkKind(%d)", int(k))
}

// Link is one step of a Chain: a file the file can be under, with what
// was found in it and where.
type Link struct {
	// Path is the path of the link: the file itself, a licence file,
	// a README, or, for a gap, the folder the chain climbs through
	// (a folder or a file in it was marked unseen) or, at the head of
	// the chain, the file itself when it was marked unseen.
	Path string
	// Kind says what the link is.
	Kind LinkKind
	// Matches holds what was found in the file, nearest first. Empty
	// means nothing was identified here: an unidentified licence file,
	// a README that states no licence, or a gap. Empty is unknown,
	// never "unlicensed".
	Matches []Match
}

// Chain is the answer for one file: every licence that can apply to it,
// nearest first, from the file itself up to the scan root. A file can
// be under two licences, as in SPDX; lc never invents an AND or an OR,
// it returns the sources and their matches.
//
// The zero Chain is empty. Chains come from Tree.Under.
type Chain struct {
	links     []Link
	effective []Match
}

// Links returns the whole chain, nearest first: the file itself, then
// each folder up to the root, and in each folder its licence files or,
// when it holds no licence file, its READMEs. A folder with an
// unidentified licence file is a Link with no Matches, and a README
// stating no licence is a Link with no Matches too, so a folder lc
// looked into and found nothing is visible as well as skipped: only a
// file or folder the caller marked unseen is a LinkGap, and there the
// chain is visibly broken, never silently skipped.
//
// The returned slice belongs to the caller.
func (c Chain) Links() []Link {
	return c.links
}

// Effective returns the nearest answer: the matches of the file itself
// when it states a licence, else the identified licences of the nearest
// folder holding a licence file, or of the nearest README in a folder
// with no licence file. It is the rule the command line's inheritance
// gives, over everything the Tree was told, with one addition: the
// answer stops at a gap. A folder between the file and the answer that
// holds something unseen and no identified licence of its own makes the
// answer empty (unknown), because the unseen thing there might be a
// licence closer than anything further up. A gap in the folder that
// gives the answer does not: the answer sits beside it. Links shows
// every gap either way.
//
// Empty means UNKNOWN: nothing identified was found, or a gap stands in
// the way, and a caller must render that as unknown, never as
// unlicensed. The returned slice belongs to the caller.
func (c Chain) Effective() []Match {
	return c.effective
}

// Tree accumulates the files of one repository, from a walk the caller
// owns, and answers which licences a file is under by climbing its
// folders. It is the library's answer for callers that hold their own
// walk: they read each file, call Detector.Detect on it and Tree.Add
// for it, in any order and from any goroutines, then Freeze and ask
// Under.
//
// Paths are slash-separated and relative to the repository root. Add,
// MarkUnseen and Under normalise a path the same way — the OS separator
// becomes a slash (backslashes on Windows), path.Clean removes "." and
// ".." elements and a trailing slash — so one file is one entry
// whatever spelling the walk used, and a Link's Path is the normalised
// path.
//
// The answer for a path never depends on the order files were Added:
// links are sorted by path and the inheritance rule is recomputed from
// what is there, not from what arrived first.
type Tree struct {
	mu     sync.RWMutex
	files  map[string]Detection
	unseen map[string]bool
	frozen bool
	index  *treeIndex
}

// treeIndex is the derived, sorted view of a Tree, built once by
// Freeze. Every slice is sorted by path, so every answer is the same
// whatever order the files were Added in.
type treeIndex struct {
	// licence and readme list, per directory, the paths of the licence
	// files and of the READMEs there, stating a licence or not.
	licence map[string][]string
	readme  map[string][]string
	// unseenIn lists, per directory, the paths of the files marked
	// unseen inside it; unseenFolders holds the directories marked
	// unseen whole.
	unseenIn      map[string][]string
	unseenFolders map[string]bool
	// dirs lists every directory the Tree knows about, sorted: the
	// directories of added files, of unseen files and of the root.
	dirs []string
	// inheritBase holds the licence files and the READMEs stating a
	// licence as results, for the inheritance rule of directories the
	// per-directory answers below do not cover.
	inheritBase []FileResult
	// inheritAnswers holds, per directory the Tree knows about, the
	// answer of the inheritance rule, worked out once by buildIndex:
	// the directory that decides and its identified matches, empty
	// when the climb finds nothing to inherit. A directory missing
	// from the map (one no file or mark was ever placed in) falls
	// back to ComputeInherited in effective.
	inheritAnswers map[string]dirInherit
	// readmeStating lists, per directory, the READMEs there that
	// state a licence, the ones the inheritance rule uses.
	readmeStating map[string][]string
}

// dirInherit is the answer of the inheritance rule for one directory:
// the directory that decided and the identified matches of its licence
// files, or of its READMEs stating a licence. Empty matches mean the
// answer is nothing, unknown.
type dirInherit struct {
	decided string
	matches []Match
}

// NewTree returns an empty Tree. It loads nothing.
func NewTree() *Tree {
	return &Tree{
		files:  map[string]Detection{},
		unseen: map[string]bool{},
	}
}

// normPath normalises a path the way the Tree stores and looks it up:
// the OS separator becomes a slash and the path is cleaned, which
// removes leading and embedded "." elements, resolves ".." and drops a
// trailing slash. See Tree for the rule.
func normPath(p string) string {
	return path.Clean(filepath.ToSlash(p))
}

// slashDir returns the directory of a slash-normalised path, the way
// the Tree stores them. It is path.Dir, not filepath.Dir: on Windows
// filepath.Dir would answer with backslash keys that never match the
// slash-normalised directories of the index.
func slashDir(p string) string {
	return path.Dir(p)
}

// slashParent returns the parent directory of a slash-normalised path,
// reporting false when it has none: p is "." or above the scanned
// directory (".." and its children), or p is the root of an absolute
// path. It is the climb rule of detect.parentDir for the slash form
// the Tree stores, so the Tree climbs where and when the inheritance
// rule climbs.
func slashParent(p string) (string, bool) {
	if p == "." {
		return "", false
	}
	dir := path.Dir(p)
	if dir == "" || dir == p {
		return "", false
	}
	if dir == "." && (p == ".." || strings.HasPrefix(p, "../")) {
		return "", false
	}
	return dir, true
}

// Add records what Detect found in one file, at path. The caller runs
// Detect and hands the result in: the Tree never reads the disk and
// never detects, so the caller keeps one Detector, its size limits and
// its own view of which files to check. A path Added twice replaces the
// earlier detection. A path that was marked unseen and is now Added
// loses its unseen mark: the detection wins, whatever the order of the
// two calls.
//
// The path is normalised (see Tree); one file is one entry whatever
// spelling the walk used. Add is safe from many goroutines at once and
// the answers never depend on the order of the Adds. Add after Freeze
// panics: the Tree is finished, not modified under a query.
func (t *Tree) Add(path string, d Detection) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.frozen {
		panic("processor: Tree.Add after Freeze")
	}
	t.files[normPath(path)] = d
}

// MarkUnseen records that the caller skipped a file: too big, minified,
// binary, or simply not read. A chain through a folder holding an
// unseen file shows a gap there, so a skipped file that might have been
// a licence file breaks the chain visibly instead of hiding it.
//
// An unseen path marks a folder when the Tree knows files inside it —
// files Added or other files marked unseen under it — and marks a file
// otherwise: the chain then shows the gap in the folder that holds it.
// A path marked unseen and later Added loses its unseen mark, like the
// reverse order (see Add). The path is normalised (see Tree).
//
// MarkUnseen is safe from many goroutines at once and panics after
// Freeze, like Add.
func (t *Tree) MarkUnseen(path string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.frozen {
		panic("processor: Tree.MarkUnseen after Freeze")
	}
	t.unseen[normPath(path)] = true
}

// Freeze finishes the Tree: it may not be Added to or marked again, and
// every later answer is computed from the sorted, derived view built
// here. It is safe from many goroutines at once; calling it twice does
// nothing the second time.
func (t *Tree) Freeze() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.frozen {
		return
	}
	t.index = t.buildIndex()
	t.frozen = true
}

// Under walks back from path and returns the Chain of every licence
// that can apply to it, nearest first. The file's own statement comes
// first, then each folder up to the root: its licence files, or its
// READMEs when it holds no licence file, and a gap wherever the caller
// marked something unseen. The path is normalised the way Add and
// MarkUnseen normalise (see Tree), so a path finds what was Added under
// any equivalent spelling.
//
// A path that was never Added and never marked unseen starts its chain
// at its folder: lc says nothing about the file itself.
//
// Under is safe from many goroutines at once, before and after Freeze.
// After Freeze it only reads the derived view.
func (t *Tree) Under(path string) Chain {
	path = normPath(path)
	t.mu.RLock()
	defer t.mu.RUnlock()
	index := t.index
	if index == nil {
		index = t.buildIndex()
	}
	var links []Link
	selfGap := false
	if d, ok := t.files[path]; ok {
		links = append(links, Link{Path: path, Kind: LinkFile, Matches: cloneMatches(d.Matches)})
	} else if t.unseen[path] {
		links = append(links, Link{Path: path, Kind: LinkGap})
		selfGap = true
	}
	dir := slashDir(path)
	for {
		if !selfGap || dir != slashDir(path) {
			links = append(links, t.folderLinks(index, dir)...)
		}
		parent, ok := slashParent(dir)
		if !ok {
			break
		}
		dir = parent
	}
	return Chain{links: links, effective: t.effective(index, path)}
}

// folderLinks returns the links of one directory: a gap when the
// directory or files were marked unseen inside it, then its licence
// files, or its READMEs when it holds no licence file, identified or
// not.
func (t *Tree) folderLinks(index *treeIndex, dir string) []Link {
	var links []Link
	if index.unseenFolders[dir] || len(index.unseenIn[dir]) > 0 {
		links = append(links, Link{Path: dir, Kind: LinkGap})
	}
	if files := index.licence[dir]; len(files) > 0 {
		for _, p := range files {
			links = append(links, Link{Path: p, Kind: LinkLicence, Matches: cloneMatches(t.files[p].Matches)})
		}
		return links
	}
	for _, p := range index.readme[dir] {
		links = append(links, Link{Path: p, Kind: LinkReadme, Matches: cloneMatches(t.files[p].Matches)})
	}
	return links
}

// effective is the nearest answer for path, by the inheritance rule of
// inherit.go: the file's own matches when it states a licence, else the
// identified licences of the nearest folder holding a licence file, or
// of the nearest README there. A gap in a folder between the file and
// the folder that decided stops the answer, because the unseen thing
// there might be a closer licence: a gap in the deciding folder itself
// does not, the answer sits beside it. Empty means unknown.
//
// The per-directory answer is worked out once by buildIndex for every
// directory the Tree knows about; a file's own matches come back before
// any inheritance work, and a path in a directory nobody was placed in
// falls back to ComputeInherited.
func (t *Tree) effective(index *treeIndex, path string) []Match {
	// The states rule the inheritance uses, shared with the command
	// line: a file whose own detection states a licence — a match, or
	// an SPDX expression holding a licence id even an unknown one —
	// inherits nothing (Codex review finding 7).
	if d, ok := t.files[path]; ok && detect.States(d) {
		return cloneMatches(d.Matches)
	}
	dir := slashDir(path)
	di, ok := index.inheritAnswers[dir]
	if !ok {
		return t.effectiveFallback(index, path)
	}
	if len(di.matches) == 0 {
		return nil
	}
	// The folder that decided: climb from the file's folder to it and
	// stop the answer at the first gap on the way: the unseen thing in
	// a folder without an identified answer of its own might be a
	// licence closer than the one found.
	for d := dir; d != di.decided; {
		if index.unseenFolders[d] || len(index.unseenIn[d]) > 0 {
			return nil
		}
		parent, ok := slashParent(d)
		if !ok {
			break
		}
		d = parent
	}
	return cloneMatches(di.matches)
}

// effectiveFallback answers a path in a directory the Tree knows
// nothing about, by the inheritance rule over the whole inheritance
// base, the way Tree.effective used to.
func (t *Tree) effectiveFallback(index *treeIndex, path string) []Match {
	own := FileResult{Path: path}
	if d, ok := t.files[path]; ok {
		own.Detection = d
	}
	results := make([]FileResult, 0, len(index.inheritBase)+1)
	results = append(results, own)
	results = append(results, index.inheritBase...)
	detect.ComputeInherited(results)
	if detect.States(own.Detection) {
		return cloneMatches(own.Matches)
	}
	inherited := detect.MergeInherited(results[0].Inherited)
	if len(inherited) == 0 {
		return nil
	}
	// The folder that decided: every entry of the answer comes from
	// the one directory the climb stopped at, so its first entry names
	// it. Climb from the file's folder to it and stop the answer at the
	// first gap on the way.
	decided := slashDir(inherited[0].Path)
	for dir := slashDir(path); dir != decided; {
		if index.unseenFolders[dir] || len(index.unseenIn[dir]) > 0 {
			return nil
		}
		parent, ok := slashParent(dir)
		if !ok {
			break
		}
		dir = parent
	}
	var eff []Match
	for _, inh := range inherited {
		eff = append(eff, cloneMatches(inh.Matches)...)
	}
	return eff
}

// buildIndex derives the sorted view of the Tree. The caller must hold
// at least the read lock: buildIndex only reads files and unseen and
// returns a new index, it changes nothing of the Tree's. Freeze holds
// the write lock and stores the result; Under only reads the read lock
// and keeps what it builds for itself, so before Freeze every Under
// may build its own view.
func (t *Tree) buildIndex() *treeIndex {
	index := &treeIndex{
		licence:        map[string][]string{},
		readme:         map[string][]string{},
		unseenIn:       map[string][]string{},
		unseenFolders:  map[string]bool{},
		inheritAnswers: map[string]dirInherit{},
		readmeStating:  map[string][]string{},
	}
	// known holds every directory a file or unseen mark sits inside or
	// above, so a path marked unseen can be told apart as a folder mark
	// (files or marks are known inside it) or a file mark. Every
	// ancestor counts, not only the immediate parent: a file at
	// docs/sub/x.go makes docs a folder too.
	known := map[string]bool{".": true}
	markKnown := func(p string) {
		for dir := slashDir(p); ; {
			known[dir] = true
			parent, ok := slashParent(dir)
			if !ok {
				return
			}
			dir = parent
		}
	}
	for p := range t.files {
		markKnown(p)
	}
	for p := range t.unseen {
		markKnown(p)
	}
	seen := map[string]bool{".": true}
	add := func(p string) {
		dir := slashDir(p)
		if seen[dir] {
			return
		}
		seen[dir] = true
		index.dirs = append(index.dirs, dir)
	}
	for p := range t.files {
		d := t.files[p]
		dir := slashDir(p)
		add(p)
		switch {
		case d.LicenceFile:
			index.licence[dir] = append(index.licence[dir], p)
		case detect.IsReadmeName(p):
			index.readme[dir] = append(index.readme[dir], p)
			if len(d.Matches) > 0 {
				index.readmeStating[dir] = append(index.readmeStating[dir], p)
			}
		}
	}
	for p := range t.unseen {
		if _, added := t.files[p]; added {
			// A path that was Added wins over the unseen mark, in
			// either order: the detection is in hand, the skip is not.
			continue
		}
		add(p)
		if known[p] {
			index.unseenFolders[p] = true
			continue
		}
		index.unseenIn[slashDir(p)] = append(index.unseenIn[slashDir(p)], p)
	}
	byPath := func(a, b string) int { return strings.Compare(a, b) }
	for _, m := range []map[string][]string{index.licence, index.readme, index.readmeStating, index.unseenIn} {
		for _, list := range m {
			slices.SortFunc(list, byPath)
		}
	}
	slices.SortFunc(index.dirs, byPath)

	// The inheritance base: every licence file and every README that
	// states a licence, as results, sorted by path. READMEs with no
	// matches are left out: the rule never uses them.
	for _, m := range []map[string][]string{index.licence, index.readme} {
		for _, files := range m {
			for _, p := range files {
				if !t.files[p].LicenceFile && len(t.files[p].Matches) == 0 {
					continue
				}
				index.inheritBase = append(index.inheritBase, FileResult{Path: p, Detection: t.files[p]})
			}
		}
	}
	slices.SortFunc(index.inheritBase, func(a, b FileResult) int { return byPath(a.Path, b.Path) })

	// The per-directory inheritance answers: every directory the Tree
	// knows about climbs the same way the inheritance rule climbs —
	// the nearest folder with any licence file decides, identified or
	// not, else the nearest README stating a licence, else the parent.
	for _, dir := range index.dirs {
		var di dirInherit
		for d := dir; ; {
			if files := index.licence[d]; len(files) > 0 {
				di.decided = d
				di.matches = append(di.matches, folderAnswer(files, t.files)...)
				break
			}
			if files := index.readmeStating[d]; len(files) > 0 {
				di.decided = d
				di.matches = append(di.matches, folderAnswer(files, t.files)...)
				break
			}
			parent, ok := slashParent(d)
			if !ok {
				break
			}
			d = parent
		}
		index.inheritAnswers[dir] = di
	}
	return index
}

// folderAnswer returns the matches of the folder's files as one list of
// licences, the licences of the folder: one match per licence, the
// strongest evidence kept, by the rule detect's folderLicences gives the
// CSV, the table and every other answer (plan 5.2 item 3). The lines are
// cleared, as inheritedMatches does.
func folderAnswer(paths []string, files map[string]Detection) []Match {
	inherited := make([]detect.Inherited, 0, len(paths))
	for _, p := range paths {
		matches := inheritedMatches(files[p].Matches)
		if len(matches) == 0 {
			continue
		}
		inherited = append(inherited, detect.Inherited{Path: p, Matches: matches})
	}
	var out []Match
	for _, in := range detect.MergeInherited(inherited) {
		out = append(out, in.Matches...)
	}
	return out
}

// inheritedMatches copies matches for an inheritance answer, with the
// lines cleared: the lines were found in the licence file, which says
// nothing about the file inheriting them, and Match documents inherited
// matches as carrying none, as detect's own inheritance already gives
// (Codex review finding 8).
func inheritedMatches(matches []Match) []Match {
	out := make([]Match, len(matches))
	for i, m := range matches {
		m.StartLine, m.EndLine = 0, 0
		out[i] = m
	}
	return out
}

// cloneMatches copies matches, and the id and exception slices inside
// them, so a caller editing an answer cannot change what the Tree or a
// Detector holds.
func cloneMatches(matches []Match) []Match {
	if len(matches) == 0 {
		return nil
	}
	out := make([]Match, len(matches))
	for i, m := range matches {
		m.LicenseIDs = slices.Clone(m.LicenseIDs)
		m.Exceptions = slices.Clone(m.Exceptions)
		out[i] = m
	}
	return out
}
