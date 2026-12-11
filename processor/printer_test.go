// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// TestPrintText checks the text printer against the exact output the old
// StartProcess produced for every kind of file.
func TestPrintText(t *testing.T) {
	spdxMatch := Match{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx}

	tests := []struct {
		name   string
		result FileResult
		want   string
	}{
		{
			name:   "spdx file",
			result: FileResult{Path: "a.go", Detection: Detection{Matches: []Match{spdxMatch}}},
			want:   "a.go\n Licence: MIT (100%)\n",
		},
		{
			name: "two spdx ids",
			result: FileResult{Path: "b.go", Detection: Detection{Matches: []Match{
				{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeSpdx},
				{LicenseIDs: []string{"Apache-2.0"}, Score: 100, Method: MatchTypeSpdx},
			}}},
			want: "b.go\n Licence: MIT (100%)\n Licence: Apache-2.0 (100%)\n",
		},
		{
			name: "licence file with a guess",
			result: FileResult{Path: "sub/LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
				{LicenseIDs: []string{"MIT"}, Score: 100, Method: MatchTypeKeyword},
				{LicenseIDs: []string{"JSON"}, Score: 94, Method: MatchTypeVector},
			}}},
			want: "sub/LICENSE\n Licence: MIT (100.0%)\n Licence: JSON (94.0%)\n",
		},
		{
			name:   "licence file with no match prints the path anyway",
			result: FileResult{Path: "COPYING", Detection: Detection{LicenceFile: true}},
			want:   "COPYING\n possible licence file but unable to identify\n",
		},
		{
			name:   "plain file with no match prints nothing",
			result: FileResult{Path: "plain.txt", Detection: Detection{}},
			want:   "",
		},
		{
			name:   "binary file prints nothing",
			result: FileResult{Path: "bin.dat", Binary: true},
			want:   "",
		},
		{
			name:   "unreadable file prints nothing",
			result: FileResult{Path: "unreadable.go", Err: errors.New("permission denied")},
			want:   "",
		},
		{
			name: "unknown when no id and one decimal place",
			result: FileResult{Path: "LICENSE", Detection: Detection{LicenceFile: true, Matches: []Match{
				{LicenseIDs: []string{}, Score: 93.45, Method: MatchTypeBlended},
			}}},
			want: "LICENSE\n Licence: Unknown (93.5%)\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := PrintText(&buf, tc.result); err != nil {
				t.Fatal(err)
			}
			if buf.String() != tc.want {
				t.Errorf("PrintText =\n%q\nwant\n%q", buf.String(), tc.want)
			}
		})
	}
}

// TestPrintTextWriteError checks a failing writer is reported.
func TestPrintTextWriteError(t *testing.T) {
	err := PrintText(failWriter{}, FileResult{Path: "LICENSE", Detection: Detection{LicenceFile: true}})
	if err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Errorf("PrintText error = %v, want the write failure", err)
	}
}

type failWriter struct{}

func (failWriter) Write(p []byte) (int, error) { return 0, errors.New("write failed") }
