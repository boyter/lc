// SPDX-License-Identifier: AGPL-3.0-only

package detect

// Version is the version of the tool. It names the SPDX documents lc
// writes and what the command line shows. The release build overrides
// the copy the command line shows through ldflags (processor.Commit);
// the version itself is edited in the source tree, never at build time.
var Version = "2.0.0 (beta)"

// SpdxDataVersion returns the version of the SPDX license-list-data
// release the licence data embedded in the binary was built from. The
// builder writes it out with the data itself, in spdx_ids.go.
func SpdxDataVersion() string {
	return spdxLicenceDataVersion
}
