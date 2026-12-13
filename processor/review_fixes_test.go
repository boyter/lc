// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"testing"
	"time"
)

// Tests for the REVIEW.md findings fixed after that review. Run by hand
// with -race for the first two: go test -race ./processor/ -run 'Review'.

// TestReviewDetectorErrConcurrentWithDetect (REVIEW finding 1) checks
// Err does not race with the load Detect starts: Err reads loadErr while
// another goroutine triggers the licence data load inside Detect. Run it
// with -race: without the mutex on loadErr the race detector reports
// "WARNING: DATA RACE" between detector.go's prepare and Err.
func TestReviewDetectorErrConcurrentWithDetect(t *testing.T) {
	d := NewDetector()

	// A licence file: Detect must load the licence data, so loadErr is
	// written while the readers below are running.
	licence := []byte(mitLicenceText)

	var readers, writers sync.WaitGroup
	stop := make(chan struct{})
	for range 4 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				// The only check: Err must not observe a half-written
				// state, and must not block on the load.
				_ = d.Err()
			}
		}()
	}
	for range 4 {
		writers.Add(1)
		go func() {
			defer writers.Done()
			for range 20 {
				d.Detect("LICENSE", licence)
			}
		}()
	}

	writers.Wait()
	close(stop)
	readers.Wait()

	// The load finished without error: Err says so, and says it every
	// time.
	if err := d.Err(); err != nil {
		t.Fatalf("Detector.Err after concurrent Detects = %v, want nil", err)
	}
}

// TestReviewSpdxLicenseRefMapperManyUnknownIDs (REVIEW finding 2) checks
// the unknown-id dedup in newSpdxLicenseRefMapper is linear: 20k distinct
// ids under a time bound. Measured for this test: about 17 ms with the
// set (about 62 ms under -race), and about 420 ms with the old
// slices.Contains per id, which grows quadratically, so the bound of 500
// ms catches the regression with room for a slow machine. It also checks
// the dedup is still correct: every id gets exactly one reference and
// repeats collapse.
func TestReviewSpdxLicenseRefMapperManyUnknownIDs(t *testing.T) {
	const n = 20_000
	// 400 files of 50 expressions each, so most ids are seen twice and
	// the ids arrive out of order.
	files := make([]FileResult, 0, 400)
	for f := range 400 {
		var r FileResult
		for i := range 50 {
			id := fmt.Sprintf("Custom-Id-%05d", (f*50+i)%n)
			r.Expressions = append(r.Expressions, Expression{Licenses: []ExpressionID{{ID: id}}})
		}
		files = append(files, r)
	}

	start := time.Now()
	m := newSpdxLicenseRefMapper(files)
	elapsed := time.Since(start)

	if elapsed > 500*time.Millisecond {
		t.Errorf("newSpdxLicenseRefMapper with %d ids took %v, want under 500 ms (quadratic dedup regression?)", n, elapsed)
	}
	if len(m.refs) != n {
		t.Errorf("mapped %d ids to %d references, want one for each", n, len(m.refs))
	}
	// No two ids may share a reference: the document must never mix up
	// two licences.
	seenRefs := map[string]string{}
	for id, ref := range m.refs {
		if owner, ok := seenRefs[ref]; ok {
			t.Errorf("references %s collide: %q and %q", ref, owner, id)
		}
		seenRefs[ref] = id
	}
}

// TestReviewScanCancelledDropsQueuedJobs (REVIEW finding 4) checks a
// cancelled context stops detection promptly: a file already waiting in
// the queue is dropped, not detected in full, and no goroutine is left
// behind. Run it with -race.
//
// The cancellation is deterministic, as in TestScanCancelledPartway:
// detectHook runs on a worker just before it detects a file and cancels
// there. The scan runs with one worker, so the hook fires once and the
// 99 files still queued must never reach it.
func TestReviewScanCancelledDropsQueuedJobs(t *testing.T) {
	dir := t.TempDir()
	for i := range 100 {
		scanFile(t, dir, fmt.Sprintf("COPYING-%04d.txt", i), []byte(mitLicenceText))
	}

	old := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(old)
	runtime.GOMAXPROCS(1)

	before := runtime.NumGoroutine()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hooked := 0
	emitCount := 0
	scanner := newTestScanner(t, dir)
	scanner.detectHook = func(string) {
		hooked++
		cancel()
	}

	err := scanner.Scan(ctx, func(FileResult) {
		emitCount++
	})
	if err != context.Canceled {
		t.Errorf("Scan error = %v, want context.Canceled", err)
	}
	if emitCount != 0 {
		t.Errorf("emit called %d times after cancellation, want 0", emitCount)
	}
	if hooked != 1 {
		t.Errorf("detection ran for %d files after cancellation began, want 1 (the one in hand)", hooked)
	}

	// Nothing leaked: the walk, the workers and the collector are all
	// gone when Scan returns.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if after := runtime.NumGoroutine(); after <= before {
			break
		} else if time.Now().After(deadline) {
			t.Errorf("goroutines leaked: %d before, %d after", before, after)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
}
