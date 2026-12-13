// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
	"strings"
	"testing"
)

// BenchmarkNewLicenceMatcher keeps the cost of preparing the licence
// database in sight (plan 3.1): the load runs once per Detector, so its
// time and memory are paid by every scan. An empty directory must still
// start in under 0.3 s and under 300 MB, and this is what the budget goes
// on.
func BenchmarkNewLicenceMatcher(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		m, err := newLicenceMatcher()
		if err != nil {
			b.Fatal(err)
		}
		_ = m
	}
}

// BenchmarkNewDetector is the same load through the exported entry point,
// for the cost a caller of the package sees.
func BenchmarkNewDetector(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = NewDetector()
	}
}

// BenchmarkScanEmptyDirectory is the startup plan 3.1 is about: lc over a
// directory with nothing in it. It must stay well under 0.3 s and 300 MB,
// and since no file asks for the licence texts it loads no licence data at
// all, which is why it costs what it does.
func BenchmarkScanEmptyDirectory(b *testing.B) {
	dir := b.TempDir()
	options := Options{Paths: []string{dir}, MaxSize: DefaultMaxSize}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		s, err := NewScanner(options)
		if err != nil {
			b.Fatal(err)
		}
		if err := s.Scan(context.Background(), func(FileResult) {}); err != nil {
			b.Fatal(err)
		}
		if err := s.detector.Err(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkShortlist is the cost of the shortlist over one licence file,
// which the profile of the corpus put at 86% of every allocation before
// the word counts of the licence texts were built once with the data
// (plan 4.7). The file is a whole licence text, the kind that reaches the
// shortlist at all: a source file never gets here. What the benchmark
// holds is that the counts come from the database and not from the file,
// so a run over the corpus does not count the same texts again.
func BenchmarkShortlist(b *testing.B) {
	m := sharedMatcher()
	rec := -1
	for i, r := range m.recs {
		if len(r.texts) > 0 && len(r.texts[0].plain) > 200 {
			rec = i
			break
		}
	}
	if rec < 0 {
		b.Fatal("the data holds no record with a text of over 200 words")
	}
	content := []byte(strings.Join(m.recs[rec].texts[0].plain, "\n"))
	words, _ := m.fileWords(content)
	hits := m.ngramHits(words)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		got := m.shortlist(words, hits)
		if len(got) == 0 {
			b.Fatal("the shortlist is empty for a file holding a whole licence text")
		}
	}
}
