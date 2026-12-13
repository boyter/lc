// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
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
