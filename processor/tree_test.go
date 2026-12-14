// SPDX-License-Identifier: AGPL-3.0-only

// Tests for the Tree after REVIEW3: the read-lock leak in Under, the
// gap rule of Effective, the folder gap path of MarkUnseen, the
// precedence of Add over MarkUnseen, path normalisation, and the link
// for a README that states no licence. Like api_test.go they use only
// the public API, from outside the package.

package processor_test

import (
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/boyter/lc/v2/processor"
)

// lic is the detection of an identified licence file.
func lic(ids ...string) processor.Detection {
	return processor.Detection{
		LicenceFile: true,
		Matches:     []processor.Match{{LicenseIDs: ids, Method: processor.MatchTypeText}},
	}
}

// plain is the detection of a file that states nothing.
func plain() processor.Detection { return processor.Detection{} }

// link describes one link the way the tests compare them: kind, path,
// and the ids found in it.
func link(l processor.Link) string {
	ids := make([]string, 0, len(l.Matches))
	for _, m := range l.Matches {
		ids = append(ids, m.LicenseIDs...)
	}
	return l.Kind.String() + " " + l.Path + " " + strings.Join(ids, ",")
}

func links(chain processor.Chain) []string {
	out := make([]string, 0, len(chain.Links()))
	for _, l := range chain.Links() {
		out = append(out, link(l))
	}
	return out
}

func ids(ms []processor.Match) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.LicenseIDs...)
	}
	return out
}

// TestUnderDoesNotLockTheTreeOut checks the REVIEW3 finding 1: Under
// used to hold the read lock forever, so every later Add, MarkUnseen or
// Freeze blocked for good. Each step runs in a goroutine with a
// timeout: a locked Tree fails the test instead of hanging the run.
func TestUnderDoesNotLockTheTreeOut(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		tree := processor.NewTree()
		tree.Add("LICENSE", lic("Apache-2.0"))
		tree.Add("docs/x.go", plain())
		tree.Under("docs/x.go")
		tree.Add("docs/y.go", plain())
		tree.MarkUnseen("vendor/skipme.go")
		tree.Under("docs/y.go")
		tree.Freeze()
		tree.Under("docs/y.go")
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("a Tree call after Under did not finish: the read lock leaked")
	}
}

// TestConcurrentUnder runs many Under calls at once, before and after
// Freeze, and checks every answer equals the one-threaded answer. Run
// it with -race (race.sh).
func TestConcurrentUnder(t *testing.T) {
	build := func() *processor.Tree {
		tree := processor.NewTree()
		tree.Add("LICENSE", lic("Apache-2.0"))
		tree.Add("vendor/LICENSE", lic("GPL-2.0-only"))
		tree.Add("vendor/foo/bar.go", plain())
		tree.MarkUnseen("vendor/skipme.go")
		tree.MarkUnseen("docs")
		tree.Add("docs/guide.go", plain())
		return tree
	}
	ref := build()
	ref.Freeze()
	want := map[string]processor.Chain{}
	for _, p := range []string{"vendor/foo/bar.go", "vendor/skipme.go", "docs/guide.go", "LICENSE", "nope/x.go"} {
		want[p] = ref.Under(p)
	}

	tree := build() // not frozen yet: Under builds the index itself
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				p := []string{"vendor/foo/bar.go", "docs/guide.go", "LICENSE"}[i%3]
				got := tree.Under(p)
				if !slices.Equal(links(got), links(want[p])) {
					t.Errorf("unfrozen Under(%q) = %v, want %v", p, links(got), links(want[p]))
					return
				}
			}
		}(g)
	}
	wg.Wait()
	tree.Freeze()
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				for p, w := range want {
					got := tree.Under(p)
					if !slices.Equal(links(got), links(w)) ||
						!slices.Equal(ids(got.Effective()), ids(w.Effective())) {
						t.Errorf("frozen Under(%q) = %v, want %v", p, links(got), links(w))
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}

// TestEffectiveStopsAtGap checks the REVIEW3 finding 2: a folder with
// something unseen and no identified licence of its own breaks the
// answer, because the unseen thing might be a closer licence, while
// Links still shows the whole chain.
func TestEffectiveStopsAtGap(t *testing.T) {
	// The REVIEW3 case: docs/LICENSE was skipped, docs/x.go states
	// nothing. The answer must be unknown, not the root Apache-2.0.
	tree := processor.NewTree()
	tree.Add("LICENSE", lic("Apache-2.0"))
	tree.Add("docs/x.go", plain())
	tree.MarkUnseen("docs/LICENSE")
	tree.Freeze()

	got := tree.Under("docs/x.go")
	wantLinks := []string{"file docs/x.go ", "gap docs ", "licence LICENSE Apache-2.0"}
	if !slices.Equal(links(got), wantLinks) {
		t.Errorf("chain of docs/x.go = %v, want %v", links(got), wantLinks)
	}
	if eff := got.Effective(); len(eff) != 0 {
		t.Errorf("effective of docs/x.go = %v, want empty (unknown): the unseen docs/LICENSE might be a closer licence", ids(eff))
	}

	// Without the gap the same tree answers the root licence.
	clear := processor.NewTree()
	clear.Add("LICENSE", lic("Apache-2.0"))
	clear.Add("docs/x.go", plain())
	clear.Freeze()
	if eff := clear.Under("docs/x.go").Effective(); !slices.Equal(ids(eff), []string{"Apache-2.0"}) {
		t.Errorf("effective without a gap = %v, want Apache-2.0", ids(eff))
	}

	// A gap in the folder that gives the answer does not stop it: the
	// answer sits beside the gap, nothing closer can hide in that
	// folder.
	beside := processor.NewTree()
	beside.Add("LICENSE", lic("Apache-2.0"))
	beside.Add("vendor/LICENSE", lic("MIT"))
	beside.MarkUnseen("vendor/skipme.go")
	beside.Add("vendor/foo/bar.go", plain())
	beside.Freeze()
	got = beside.Under("vendor/foo/bar.go")
	wantLinks = []string{"file vendor/foo/bar.go ", "gap vendor ", "licence vendor/LICENSE MIT", "licence LICENSE Apache-2.0"}
	if !slices.Equal(links(got), wantLinks) {
		t.Errorf("chain of vendor/foo/bar.go = %v, want %v", links(got), wantLinks)
	}
	if eff := got.Effective(); !slices.Equal(ids(eff), []string{"MIT"}) {
		t.Errorf("effective with the gap beside the answer = %v, want MIT", ids(eff))
	}
}

// TestMarkUnseenFolderGapPath checks the REVIEW3 finding 3: marking a
// folder unseen shows the gap at the folder itself, in the chains that
// climb through it and nowhere else, and adding a file clears its
// unseen mark whatever the order of the two calls.
func TestMarkUnseenFolderGapPath(t *testing.T) {
	tree := processor.NewTree()
	tree.Add("LICENSE", lic("Apache-2.0"))
	tree.Add("docs/x.go", plain())
	tree.Add("main.go", plain())
	tree.MarkUnseen("docs")
	tree.MarkUnseen("docs/a.go") // inside the marked folder: one gap, not two
	tree.Freeze()

	got := tree.Under("docs/x.go")
	wantLinks := []string{"file docs/x.go ", "gap docs ", "licence LICENSE Apache-2.0"}
	if !slices.Equal(links(got), wantLinks) {
		t.Errorf("chain of docs/x.go = %v, want the gap at docs itself: %v", links(got), wantLinks)
	}
	if eff := got.Effective(); len(eff) != 0 {
		t.Errorf("effective of docs/x.go = %v, want empty (unknown)", ids(eff))
	}

	// A file outside the unseen folder sees no gap at all.
	got = tree.Under("main.go")
	wantLinks = []string{"file main.go ", "licence LICENSE Apache-2.0"}
	if !slices.Equal(links(got), wantLinks) {
		t.Errorf("chain of main.go = %v, want no gap (docs is unseen, main.go is not under it): %v", links(got), wantLinks)
	}
	if eff := got.Effective(); !slices.Equal(ids(eff), []string{"Apache-2.0"}) {
		t.Errorf("effective of main.go = %v, want Apache-2.0", ids(eff))
	}
}

// TestAddBeatsMarkUnseen checks that a path Added and marked unseen,
// in either order, is a file link and never a phantom gap.
func TestAddBeatsMarkUnseen(t *testing.T) {
	build := func(addFirst bool) *processor.Tree {
		tree := processor.NewTree()
		tree.Add("LICENSE", lic("Apache-2.0"))
		add := func() { tree.Add("vendor/skipme.go", plain()) }
		mark := func() { tree.MarkUnseen("vendor/skipme.go") }
		if addFirst {
			add()
			mark()
		} else {
			mark()
			add()
		}
		tree.Freeze()
		return tree
	}
	want := []string{"file vendor/skipme.go ", "licence LICENSE Apache-2.0"}
	for _, tc := range []struct {
		name     string
		addFirst bool
	}{
		{"add then mark", true},
		{"mark then add", false},
	} {
		got := build(tc.addFirst).Under("vendor/skipme.go")
		if !slices.Equal(links(got), want) {
			t.Errorf("%s: chain = %v, want %v, with no gap for the file", tc.name, links(got), want)
		}
	}
}

// TestPathNormalisation checks that Add, MarkUnseen and Under all
// normalise a path the same way: a trailing slash no longer drops the
// entry, "./" is gone, and the lookups agree with the storage.
func TestPathNormalisation(t *testing.T) {
	tree := processor.NewTree()
	tree.Add("sub/LICENSE/", lic("MIT")) // used to file it under "sub/LICENSE"
	tree.Add("./a/b.go", plain())
	tree.MarkUnseen("./vendor/skipme.go")
	tree.Freeze()

	// The licence with the trailing slash is found by the climb from a
	// path in the same folder.
	got := tree.Under("sub/x.go")
	if want := []string{"licence sub/LICENSE MIT"}; !slices.Equal(links(got), want) {
		t.Errorf("chain of sub/x.go = %v, want %v", links(got), want)
	}

	// "./a/b.go" and "a/b.go" are the one file, stored clean.
	dot := tree.Under("./a/b.go")
	clean := tree.Under("a/b.go")
	if !slices.Equal(links(dot), links(clean)) {
		t.Errorf("Under(\"./a/b.go\") = %v, Under(\"a/b.go\") = %v, want the same", links(dot), links(clean))
	}
	if len(dot.Links()) != 1 || dot.Links()[0].Path != "a/b.go" || dot.Links()[0].Kind != processor.LinkFile {
		t.Errorf("chain of a/b.go = %+v, want one file link at the clean path", dot.Links())
	}

	// MarkUnseen normalises too: the gap sits in vendor.
	got = tree.Under("vendor/x.go")
	if want := []string{"gap vendor "}; !slices.Equal(links(got), want) {
		t.Errorf("chain of vendor/x.go = %v, want %v", links(got), want)
	}

	// A backslash is the OS separator on Windows and an ordinary
	// character elsewhere; on both, Add and Under agree. On Windows
	// the file sits in the folder "win" and is its own link; elsewhere
	// it is one file in the root and, being a licence file, links into
	// the root folder too, like the root LICENSE does. Either way the
	// file link carries its own detection, ISC included: Under shows
	// what was stored, on every OS.
	win := processor.NewTree()
	win.Add(`win\LICENSE`, lic("ISC"))
	win.Freeze()
	got = win.Under(`win\LICENSE`)
	wantLinks := []string{"file win\\LICENSE ISC", "licence win\\LICENSE ISC"}
	if runtime.GOOS == "windows" {
		wantLinks = []string{"file win/LICENSE ISC", "licence win/LICENSE ISC"}
	}
	if !slices.Equal(links(got), wantLinks) {
		t.Errorf("chain of win\\LICENSE = %v, want %v", links(got), wantLinks)
	}
}

// TestReadmeWithoutMatchIsLinked checks the REVIEW3 finding 5: a
// README that states no licence is a link with no matches, like an
// unidentified licence file, so a folder lc looked into and found
// nothing is visible; the inheritance rule still ignores it.
func TestReadmeWithoutMatchIsLinked(t *testing.T) {
	tree := processor.NewTree()
	tree.Add("LICENSE", lic("Apache-2.0"))
	tree.Add("docs/README.md", plain())
	tree.Add("docs/x.go", plain())
	tree.Freeze()

	got := tree.Under("docs/x.go")
	wantLinks := []string{"file docs/x.go ", "readme docs/README.md ", "licence LICENSE Apache-2.0"}
	if !slices.Equal(links(got), wantLinks) {
		t.Errorf("chain of docs/x.go = %v, want %v", links(got), wantLinks)
	}
	if eff := got.Effective(); !slices.Equal(ids(eff), []string{"Apache-2.0"}) {
		t.Errorf("effective of docs/x.go = %v, want Apache-2.0: the README states no licence", ids(eff))
	}

	// With nothing else in the repository, unknown stays unknown.
	bare := processor.NewTree()
	bare.Add("docs/README.md", plain())
	bare.Freeze()
	got = bare.Under("docs/x.go")
	if want := []string{"readme docs/README.md "}; !slices.Equal(links(got), want) {
		t.Errorf("chain of docs/x.go = %v, want %v", links(got), want)
	}
	if eff := got.Effective(); len(eff) != 0 {
		t.Errorf("effective = %v, want empty (unknown)", ids(eff))
	}
}

// TestReturnedMatchesAreCopies checks the caller-owned contract of the
// answers: editing an id, exception or whole match of an Effective or
// Links result must not change any later answer of the Tree.
func TestReturnedMatchesAreCopies(t *testing.T) {
	build := func() *processor.Tree {
		tree := processor.NewTree()
		tree.Add("LICENSE", processor.Detection{
			LicenceFile: true,
			Matches: []processor.Match{{
				LicenseIDs: []string{"MIT"},
				Exceptions: []string{"EXCEPTION"},
				Method:     processor.MatchTypeText,
			}},
		})
		tree.Add("a.go", plain())
		tree.Add("sub/b.go", plain())
		tree.Freeze()
		return tree
	}

	tree := build()
	eff := tree.Under("a.go").Effective()
	if len(eff) != 1 || len(eff[0].LicenseIDs) != 1 {
		t.Fatalf("effective of a.go = %+v, want one MIT match", eff)
	}
	eff[0].LicenseIDs[0] = "HACKED"
	eff[0].Exceptions[0] = "HACKED"
	eff[0].StartLine = 99

	lks := tree.Under("a.go").Links()
	if len(lks) < 2 || len(lks[1].Matches) != 1 {
		t.Fatalf("links of a.go = %v, want the licence link with its match", links(processor.Chain{}))
	}
	lks[1].Matches[0].Exceptions[0] = "HACKED"
	lks[1].Matches[0].LicenseIDs[0] = "HACKED"

	// A file two folders down inherits the same stored licence: its
	// answers must be untouched too.
	fresh := tree.Under("sub/b.go")
	if got := ids(fresh.Effective()); !slices.Equal(got, []string{"MIT"}) {
		t.Errorf("effective of sub/b.go after edits = %v, want MIT: the answers share backing arrays", got)
	}
	if got := links(fresh); !slices.Equal(got, []string{
		"file sub/b.go ", "licence LICENSE MIT",
	}) {
		t.Errorf("links of sub/b.go after edits = %v, want the match whole and unedited", got)
	}
	for _, m := range fresh.Links()[1].Matches {
		if !slices.Equal(m.Exceptions, []string{"EXCEPTION"}) {
			t.Errorf("links of sub/b.go match exceptions = %v, want [EXCEPTION]: the exception slice is shared", m.Exceptions)
		}
	}
}

// TestMarkUnseenFolderUnderDeepFile checks a folder marked unseen is a
// folder mark when the Tree knows files deeper inside it: adding
// docs/sub/x.go and marking docs unseen puts the gap at docs, not at
// the root, and the answer stops there instead of inheriting the root
// licence through the unseen folder.
func TestMarkUnseenFolderUnderDeepFile(t *testing.T) {
	tree := processor.NewTree()
	tree.Add("LICENSE", lic("Apache-2.0"))
	tree.Add("docs/sub/x.go", plain())
	tree.MarkUnseen("docs")
	tree.Freeze()

	got := tree.Under("docs/sub/x.go")
	wantLinks := []string{"file docs/sub/x.go ", "gap docs ", "licence LICENSE Apache-2.0"}
	if !slices.Equal(links(got), wantLinks) {
		t.Errorf("chain of docs/sub/x.go = %v, want the gap at docs itself: %v", links(got), wantLinks)
	}
	if eff := got.Effective(); len(eff) != 0 {
		t.Errorf("effective of docs/sub/x.go = %v, want empty (unknown): docs is unseen", ids(eff))
	}
}
