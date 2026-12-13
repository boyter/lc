// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"runtime/debug"
)

// Version is the version of the tool, shown by the command line. The
// release build overrides it through ldflags; this is the version of the
// source tree.
var Version = "2.0.0-rc.1"

// Commit holds the commit the release binary was built from, set by the
// release build with ldflags. It is empty in a source tree and in a plain
// go build.
var Commit string

// CommitID returns the commit the binary was built from: the Commit the
// release build set, else the revision go recorded from the git checkout
// into the binary, else "unknown".
func CommitID() string {
	if Commit != "" {
		return Commit
	}
	info, _ := debug.ReadBuildInfo()
	return vcsRevision(info)
}

// vcsRevision returns the vcs.revision recorded in the build info, or
// "unknown" when the build info does not have one.
func vcsRevision(info *debug.BuildInfo) string {
	if info == nil {
		return "unknown"
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return setting.Value
		}
	}
	return "unknown"
}

// SpdxDataVersion returns the version of the SPDX licence data embedded in
// the binary.
//
// TODO(4.1): plan 4.1 adds the SPDX data version to the embedded data;
// read it there and return it then. Until the data carries a version this
// stays unknown.
func SpdxDataVersion() string {
	return "unknown"
}

// VersionString is what the command line shows for --version: the version,
// the commit it was built from and the version of the licence data.
func VersionString() string {
	return Version + " (commit " + CommitID() + ", SPDX data " + SpdxDataVersion() + ")"
}
