// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"bytes"
	"strings"
	"testing"
)

const wantSummarySample = `Licence     Files
MIT         4
Apache-2.0  1
GPL-3.0     1
JSON        1
Unknown     1

10 files checked, 3 files with no licence found, 2 cut short
`

const wantSummaryEmpty = `Licence  Files
0 files checked, 0 files with no licence found
`

// TestSummaryFormat checks the summary format against the exact output the
// shared sample results must produce.
func TestSummaryFormat(t *testing.T) {
	f, err := NewFormatter("summary", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(sampleResults())); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantSummarySample {
		t.Errorf("summary format =\n%q\nwant\n%q", buf.String(), wantSummarySample)
	}
}

// TestSummaryFormatEmpty checks the summary format for an empty report, the
// empty directory case.
func TestSummaryFormatEmpty(t *testing.T) {
	f, err := NewFormatter("summary", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, emptyReport()); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantSummaryEmpty {
		t.Errorf("summary format for an empty report = %q, want %q", buf.String(), wantSummaryEmpty)
	}
}

// TestSummaryFormatWriteError checks a failing writer is reported.
func TestSummaryFormatWriteError(t *testing.T) {
	f, err := NewFormatter("summary", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	err = f.Format(failWriter{}, NewReport(sampleResults()))
	if err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Errorf("summary format error = %v, want the write failure", err)
	}
}
