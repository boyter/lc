// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"runtime/debug"
	"strings"
	"testing"

	"github.com/boyter/lc/v2/internal/detect"
)

func TestVersionString(t *testing.T) {
	commit := Commit
	Commit = "0123456789abcdef0123456789abcdef01234567"
	defer func() { Commit = commit }()

	got := VersionString()
	for _, want := range []string{detect.Version, "0123456789abcdef0123456789abcdef01234567", SpdxDataVersion()} {
		if !strings.Contains(got, want) {
			t.Errorf("VersionString() = %q, want it to contain %q", got, want)
		}
	}
}

func TestCommitID(t *testing.T) {
	commit := Commit
	defer func() { Commit = commit }()

	Commit = "abc123"
	if got := commitID(); got != "abc123" {
		t.Errorf("commitID() = %q, want abc123", got)
	}

	Commit = ""
	if got := commitID(); got == "" {
		t.Error("commitID() = \"\", want the recorded revision or unknown")
	}
}

func TestVcsRevision(t *testing.T) {
	tests := []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{"no build info", nil, "unknown"},
		{"no settings", &debug.BuildInfo{}, "unknown"},
		{"no vcs revision", &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "CGO_ENABLED", Value: "0"}}}, "unknown"},
		{"with vcs revision", &debug.BuildInfo{Settings: []debug.BuildSetting{
			{Key: "vcs", Value: "git"},
			{Key: "vcs.revision", Value: "deadbeef"},
		}}, "deadbeef"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := vcsRevision(test.info); got != test.want {
				t.Errorf("vcsRevision() = %q, want %q", got, test.want)
			}
		})
	}
}
