// SPDX-License-Identifier: AGPL-3.0-only

package processor

// Finding where a licence's words sit inside a file's words, and the
// alignment the runs are measured on. Plan 2.5.

import (
	"slices"
	"sort"
)

// trigramIndex maps every 3-word sequence of words to its positions.
func trigramIndex(words []string) map[string][]int {
	idx := make(map[string][]int, len(words))
	for i := 0; i+2 < len(words); i++ {
		k := words[i] + " " + words[i+1] + " " + words[i+2]
		idx[k] = append(idx[k], i)
	}
	return idx
}

// align finds where lic's words appear in file in the same order and
// returns the best span [start, end) around them, with overlap counting
// the licence words present in the span as a multiset. Words line up on
// diagonals of (file position - licence position); real files drift
// against the database text where placeholders were filled in or lines
// added, which splits one placement into several diagonals, so nearby
// diagonals are merged into chains and the chain is offered alongside the
// single best diagonal. It reports false when the trigrams share too
// little to be a real placement.
func align(idx map[string][]int, file, lic []string) (start, end, overlap int, ok bool) {
	if len(lic) < ngMinSize+2 || len(file) < ngMinSize+2 {
		return 0, 0, 0, false
	}
	// One diagonal per (file position - licence position). Support is
	// the number of DISTINCT licence trigram positions on it: a burst
	// of one repeated phrase against many copies of itself in the file
	// would otherwise outscore the whole text on one diagonal.
	hist := map[int]int{}
	var ds []int
	for q := 0; q+2 < len(lic); q++ {
		k := lic[q] + " " + lic[q+1] + " " + lic[q+2]
		ps := idx[k]
		if len(ps) == 0 {
			continue
		}
		if len(ps) > diagMax {
			ps = ps[:diagMax]
		}
		ds = ds[:0]
		for _, p := range ps {
			ds = append(ds, p-q)
		}
		sort.Ints(ds)
		last := 0
		for i := 1; i <= len(ds); i++ {
			if i == len(ds) || ds[i] != ds[last] {
				hist[ds[last]]++
				last = i
			}
		}
	}
	// Diagonals by support, most first, ties by position.
	type diag struct{ d, n int }
	diags := make([]diag, 0, len(hist))
	for d, n := range hist {
		diags = append(diags, diag{d, n})
	}
	sort.Slice(diags, func(a, b int) bool {
		if diags[a].n != diags[b].n {
			return diags[a].n > diags[b].n
		}
		return diags[a].d < diags[b].d
	})
	if len(diags) == 0 || diags[0].n < 3 {
		return 0, 0, 0, false
	}
	// The file range each near diagonal covers. A drifted placement
	// splits into segments with far less support than the best, so the
	// cut is a small floor, not a share of the best: the span metrics,
	// not the support, decide what is real.
	cut := diagCut
	type chain struct{ d, lo, hi int }
	var chains []chain
	limited := diags
	if len(limited) > 20 {
		limited = limited[:20]
	}
	for _, dg := range limited {
		if dg.n < cut {
			break
		}
		lo, hi := -1, -1
		for q := 0; q+2 < len(lic); q++ {
			k := lic[q] + " " + lic[q+1] + " " + lic[q+2]
			for _, p := range idx[k] {
				if p-dg.d != q {
					continue
				}
				if lo < 0 || p < lo {
					lo = p
				}
				if p+2 > hi {
					hi = p + 2
				}
			}
		}
		if lo < 0 {
			continue
		}
		chains = append(chains, chain{dg.d, lo, hi})
	}
	if len(chains) == 0 {
		return 0, 0, 0, false
	}
	// Merge chains that touch or nearly touch into placements.
	sort.Slice(chains, func(a, b int) bool {
		if chains[a].lo != chains[b].lo {
			return chains[a].lo < chains[b].lo
		}
		return chains[a].hi < chains[b].hi
	})
	const gap = 20
	type place struct{ lo, hi int }
	var places []place
	cur := place{chains[0].lo, chains[0].hi}
	for _, c := range chains[1:] {
		if c.lo <= cur.hi+gap {
			if c.hi > cur.hi {
				cur.hi = c.hi
			}
			continue
		}
		places = append(places, cur)
		cur = place{c.lo, c.hi}
	}
	places = append(places, cur)

	bestOK := false
	bStart, bEnd, bOv, bShare := 0, 0, 0, 0.0
	// win counts the words of the window being considered. It is one map
	// for every window align looks at, cleared before each, rather than a
	// map per window: the counts it holds are the same either way and the
	// corpus asks for this thousands of times a second.
	win := map[string]int{}
	consider := func(lo, hi int) {
		const slack = 3
		start := max(0, lo-slack)
		end := min(len(file), hi+slack)
		if end <= start {
			return
		}
		// The overlap counts words as a multiset: order is carried by
		// the diagonals that chose the span, and a greedy walk in
		// order collapses on wording drift, where one absent word
		// sends the walk far ahead and loses the rest.
		clear(win)
		for _, w := range file[start:end] {
			win[w]++
		}
		ov := 0
		for _, w := range lic {
			if win[w] > 0 {
				win[w]--
				ov++
			}
		}
		// The best placement is the one that leaves least missing and
		// least unexplained.
		share := (1 - float64(ov)/float64(len(lic))) + (1 - float64(ov)/float64(end-start))
		if !bestOK || share < bShare || (share == bShare && ov > bOv) {
			bestOK, bStart, bEnd, bOv, bShare = true, start, end, ov, share
		}
	}
	for _, c := range chains {
		consider(c.lo, c.hi)
	}
	for _, pl := range places {
		consider(pl.lo, pl.hi)
	}

	start, end, overlap = bStart, bEnd, bOv
	ok = bestOK
	return start, end, overlap, ok
}

// lcsDiff aligns two word lists in order and returns the words of each
// that stay matched, as indexes into them. It is the longest common
// subsequence: the words both hold, in order, and nothing else.
func lcsDiff(a, b []string) (am, bm []int) {
	la, lb := len(a), len(b)
	// The length of the longest common subsequence of the prefixes, and
	// the way it was reached, so the walk back can be followed.
	l := make([]int16, (la+1)*(lb+1))
	dir := make([]uint8, (la+1)*(lb+1))
	at := func(m, n int) int16 { return l[m*(lb+1)+n] }
	set := func(m, n int, length int16, d uint8) {
		l[m*(lb+1)+n] = length
		dir[m*(lb+1)+n] = d
	}
	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			switch {
			case a[i-1] == b[j-1]:
				set(i, j, at(i-1, j-1)+1, 2)
			case at(i-1, j) >= at(i, j-1):
				set(i, j, at(i-1, j), 1)
			default:
				set(i, j, at(i, j-1), 0)
			}
		}
	}
	i, j := la, lb
	for i > 0 && j > 0 {
		switch dir[i*(lb+1)+j] {
		case 2:
			am = append(am, i-1)
			bm = append(bm, j-1)
			i--
			j--
		case 1:
			i--
		default:
			j--
		}
	}
	slices.Reverse(am)
	slices.Reverse(bm)
	return am, bm
}

// allBut marks every index in [0, n) that keep does not hold: the words
// of one side the alignment left unmatched.
func allBut(keep []int, n int) map[int]bool {
	have := make(map[int]bool, len(keep))
	for _, i := range keep {
		have[i] = true
	}
	out := make(map[int]bool, n)
	for i := 0; i < n; i++ {
		if !have[i] {
			out[i] = true
		}
	}
	return out
}

// shift moves a set of indexes by off, into a new set: the alignment works
// on the middles of the two texts and the runs are measured over the whole
// span.
func shift(set map[int]bool, off int) map[int]bool {
	out := make(map[int]bool, len(set))
	for i := range set {
		out[i+off] = true
	}
	return out
}
