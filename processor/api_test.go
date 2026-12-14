// SPDX-License-Identifier: AGPL-3.0-only

// The tests in this file use only the public API of the processor
// package, from outside it (plan 4.7): a caller of lc, not lc itself.

package processor_test

import (
	"bytes"
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/boyter/lc/v2/processor"
)

// publicFiles is the set of files the concurrency and order tests add.
// Every file states its licence with an SPDX line, so detection is the
// certain SPDX answer: no licence data loads and every answer is fixed.
var publicFiles = map[string]string{
	"LICENSE":               "SPDX-License-Identifier: Apache-2.0\n",
	"README.md":             "# lc\n\nSPDX-License-Identifier: MIT\n",
	"docs/README.md":        "Docs\n\nSPDX-License-Identifier: MIT\n",
	"docs/guide.go":         "// SPDX-License-Identifier: GPL-3.0-only\npackage docs\n",
	"docs/sub/deep.go":      "// SPDX-License-Identifier: BSD-3-Clause\npackage sub\n",
	"vendor/LICENSE":        "SPDX-License-Identifier: GPL-2.0-only\n",
	"vendor/foo/bar.go":     "// SPDX-License-Identifier: MIT\npackage foo\n",
	"vendor/foo/baz/qux.go": "// SPDX-License-Identifier: Apache-2.0\npackage qux\n",
	"main.go":               "// SPDX-License-Identifier: MIT\npackage main\n",
}

// detectAll runs Detect over every file, single threaded, and returns
// the detections keyed by path.
func detectAll(t *testing.T, d *processor.Detector) map[string]processor.Detection {
	t.Helper()
	out := make(map[string]processor.Detection, len(publicFiles))
	for path, content := range publicFiles {
		out[path] = d.Detect(path, []byte(content))
	}
	return out
}

func sortedPaths() []string {
	paths := make([]string, 0, len(publicFiles))
	for path := range publicFiles {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}

// checkChains compares two chains the way a caller sees them.
func checkChains(t *testing.T, what string, got, want processor.Chain, path string) {
	t.Helper()
	if !reflect.DeepEqual(got.Links(), want.Links()) {
		t.Errorf("%s: Under(%q) links = %+v, want %+v", what, path, got.Links(), want.Links())
	}
	if !reflect.DeepEqual(got.Effective(), want.Effective()) {
		t.Errorf("%s: Under(%q) effective = %+v, want %+v", what, path, got.Effective(), want.Effective())
	}
}

// TestPublicDetectAndTreeConcurrent runs Detect and Add from many
// goroutines at once, on one shared Detector, then queries the frozen
// tree from many goroutines and checks every answer against a tree
// built in one order on one thread. Run it with -race (race.sh).
func TestPublicDetectAndTreeConcurrent(t *testing.T) {
	d := processor.NewDetector()
	detections := detectAll(t, d)

	// The reference: one thread, one order, then Freeze.
	ref := processor.NewTree()
	for _, path := range sortedPaths() {
		ref.Add(path, detections[path])
	}
	ref.MarkUnseen("vendor/skipme.go")
	ref.Freeze()

	// The real tree: the same files, from many goroutines, any order,
	// with the skipped file marked while the walk runs.
	tree := processor.NewTree()
	paths := sortedPaths()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := g; i < len(paths); i += 8 {
				path := paths[i]
				tree.Add(path, d.Detect(path, []byte(publicFiles[path])))
			}
		}(g)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		tree.MarkUnseen("vendor/skipme.go")
	}()
	wg.Wait()
	tree.Freeze()

	// Many goroutines answer, before and after the tree is frozen:
	// every answer must be the reference answer.
	var qwg sync.WaitGroup
	for g := 0; g < 8; g++ {
		qwg.Add(1)
		go func() {
			defer qwg.Done()
			for _, path := range paths {
				checkChains(t, "concurrent", tree.Under(path), ref.Under(path), path)
			}
		}()
	}
	qwg.Wait()

	if err := d.Err(); err != nil {
		t.Errorf("detector error: %v", err)
	}
}

// TestTreeAddOrderIndependent checks that the answer for every path is
// the same whatever order the files were Added in: the order of a walk
// never reaches a result.
func TestTreeAddOrderIndependent(t *testing.T) {
	d := processor.NewDetector()
	detections := detectAll(t, d)
	paths := sortedPaths()

	build := func(order []string) *processor.Tree {
		tr := processor.NewTree()
		for _, path := range order {
			tr.Add(path, detections[path])
		}
		tr.MarkUnseen("vendor/skipme.go")
		tr.Freeze()
		return tr
	}

	inOrder := build(paths)
	reversed := slices.Clone(paths)
	slices.Reverse(reversed)
	check := build(reversed)

	shuffled := slices.Clone(paths)
	rng := rand.New(rand.NewSource(47))
	rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	shuffledTree := build(shuffled)

	for _, path := range paths {
		checkChains(t, "reversed", check.Under(path), inOrder.Under(path), path)
		checkChains(t, "shuffled", shuffledTree.Under(path), inOrder.Under(path), path)
	}
}

// TestChainLicenceReadmeAndSkipped builds one repository with a root
// licence, a README, a vendor licence and a skipped file, and checks
// the chains a caller walks back.
func TestChainLicenceReadmeAndSkipped(t *testing.T) {
	d := processor.NewDetector()
	tree := processor.NewTree()
	add := func(path, content string) { tree.Add(path, d.Detect(path, []byte(content))) }
	add("LICENSE", "SPDX-License-Identifier: Apache-2.0\n")
	add("README.md", "# lc\n\nSPDX-License-Identifier: MIT\n")
	add("docs/README.md", "Docs\n\nSPDX-License-Identifier: MIT\n")
	add("docs/guide.go", "// SPDX-License-Identifier: GPL-3.0-only\npackage docs\n")
	add("vendor/LICENSE", "SPDX-License-Identifier: GPL-2.0-only\n")
	add("vendor/foo/bar.go", "// SPDX-License-Identifier: MIT\npackage foo\n")
	// The caller skipped a file that might have been a licence file,
	// and one deeper down that certainly was not read either.
	tree.MarkUnseen("vendor/skipme.go")
	tree.MarkUnseen("vendor/foo/big.min.js")
	tree.Freeze()

	// The chain of a file under two folders with licences and a
	// skipped file beside them: nearest first, gap where the skip is.
	bar := tree.Under("vendor/foo/bar.go")
	var got []string
	for _, l := range bar.Links() {
		ids := make([]string, 0, len(l.Matches))
		for _, m := range l.Matches {
			ids = append(ids, m.LicenseIDs...)
		}
		got = append(got, fmt.Sprintf("%s %s %v", l.Kind, l.Path, ids))
	}
	want := []string{
		"file vendor/foo/bar.go [MIT]",
		"gap vendor/foo []",
		"gap vendor []",
		"licence vendor/LICENSE [GPL-2.0-only]",
		"licence LICENSE [Apache-2.0]",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("chain of vendor/foo/bar.go:\n got %v\nwant %v", got, want)
	}
	if eff := bar.Effective(); len(eff) != 1 || !slices.Equal(eff[0].LicenseIDs, []string{"MIT"}) {
		t.Errorf("effective of vendor/foo/bar.go = %+v, want the file's own MIT", eff)
	}

	// A folder with no licence file takes its README.
	docs := tree.Under("docs/guide.go")
	if links := docs.Links(); len(links) != 3 ||
		links[0].Path != "docs/guide.go" || links[0].Kind != processor.LinkFile ||
		links[1].Path != "docs/README.md" || links[1].Kind != processor.LinkReadme ||
		links[2].Path != "LICENSE" || links[2].Kind != processor.LinkLicence {
		t.Errorf("chain of docs/guide.go = %+v", links)
	}
	if eff := docs.Effective(); len(eff) != 1 || !slices.Equal(eff[0].LicenseIDs, []string{"GPL-3.0-only"}) {
		t.Errorf("effective of docs/guide.go = %+v, want its own GPL-3.0-only", eff)
	}

	// A file the tree never saw: no link for the file itself, the
	// chain starts at its folder, and Links still shows everything.
	// But vendor/foo holds an unseen file and no identified licence of
	// its own: the unseen file might have been vendor/foo/LICENSE, so
	// the answer stops at that gap and is unknown, not vendor/LICENSE
	// further up (Effective's gap rule).
	missing := tree.Under("vendor/foo/never/added.go")
	links := missing.Links()
	if len(links) == 0 || links[0].Path != "vendor/foo" || links[0].Kind != processor.LinkGap {
		t.Errorf("chain of the missing file = %+v, want it to start at the gap in vendor/foo", links)
	}
	if eff := missing.Effective(); len(eff) != 0 {
		t.Errorf("effective of the missing file = %+v, want empty (unknown): the unseen vendor/foo/big.min.js might be a closer licence", eff)
	}

	// A tree with nothing in it: empty means unknown, never
	// unlicensed. (In the tree above every path is under the root
	// LICENSE; there is no unknown left there.)
	empty := processor.NewTree()
	empty.Freeze()
	unknown := empty.Under("elsewhere/x.go")
	if links := unknown.Links(); len(links) != 0 {
		t.Errorf("chain of elsewhere/x.go = %+v, want empty", links)
	}
	if eff := unknown.Effective(); len(eff) != 0 {
		t.Errorf("effective of elsewhere/x.go = %+v, want empty (unknown)", eff)
	}
}

// TestPublicKindOf is the table of the kind KindOf gives, over the
// public surface only (plan 4.7): the kinds searchcode asks for to decide
// what to store and what to mark unseen.
func TestPublicKindOf(t *testing.T) {
	tests := []struct {
		name string
		want processor.FileKind
	}{
		// Named after a licence, plain text or no extension.
		{name: "LICENSE", want: processor.KindLicence},
		{name: "COPYING.txt", want: processor.KindLicence},
		{name: "LICENSE.MIT", want: processor.KindLicence},
		{name: "COPYINGv2", want: processor.KindLicence},
		// Named after a licence, but code: SPDX lines only.
		{name: "license.go", want: processor.KindLicenceSource},
		{name: "bsd_socket.c", want: processor.KindLicenceSource},
		// READMEs.
		{name: "README", want: processor.KindReadme},
		{name: "readme.md", want: processor.KindReadme},
		{name: "README-linux", want: processor.KindReadme},
		// Nothing licence-like.
		{name: "main.go", want: processor.KindOther},
		// Holds "mit" inside another word, so not a licence name.
		{name: "permits.txt", want: processor.KindOther},
		{name: "", want: processor.KindOther},
		// Only the last path element decides.
		{name: "vendor/foo/LICENSE", want: processor.KindLicence},
		{name: "docs/readme/README.rst", want: processor.KindReadme},
		{name: "docs/permits.txt", want: processor.KindOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := processor.KindOf(tt.name); got != tt.want {
				t.Errorf("KindOf(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

// TestSpdxDocumentNameDefault checks that a library caller with no
// options still gets a named SPDX document (plan 4.7, TO-FIX fuzz2).
func TestSpdxDocumentNameDefault(t *testing.T) {
	f, err := processor.NewFormatter("spdx", processor.FormatOptions{})
	if err != nil {
		t.Fatalf("NewFormatter: %v", err)
	}
	report := processor.NewReport([]processor.FileResult{{
		Path:      "a.go",
		SHA1:      "da39a3ee5e6b4b0d3255bfef95601890afd80709",
		Detection: processor.Detection{Matches: []processor.Match{{LicenseIDs: []string{"MIT"}}}},
	}})
	var b bytes.Buffer
	if err := f.Format(&b, report); err != nil {
		t.Fatalf("Format: %v", err)
	}
	if !strings.Contains(b.String(), "DocumentName: lc\n") {
		t.Errorf("spdx output has no default DocumentName:\n%s", b.String())
	}
}

// Example shows the library's shape: detect each file of a walk, add
// it to a Tree, then walk back from any file to the licences it is
// under, nearest first.
func Example() {
	d := processor.NewDetector()
	tree := processor.NewTree()
	add := func(path, content string) {
		tree.Add(path, d.Detect(path, []byte(content)))
	}
	add("LICENSE", "SPDX-License-Identifier: Apache-2.0\n")
	add("vendor/LICENSE", "SPDX-License-Identifier: MIT\n")
	add("vendor/foo/bar.go", "// SPDX-License-Identifier: GPL-3.0-only\npackage foo\n")
	tree.Freeze()

	chain := tree.Under("vendor/foo/bar.go")
	for _, link := range chain.Links() {
		fmt.Println(link.Kind, link.Path)
	}
	for _, m := range chain.Effective() {
		fmt.Println("under:", m.LicenseIDs)
	}
	// Output:
	// file vendor/foo/bar.go
	// licence vendor/LICENSE
	// licence LICENSE
	// under: [GPL-3.0-only]
}
