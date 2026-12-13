// SPDX-License-Identifier: AGPL-3.0-only

package detect

// The functions in this file expose rules of the detection package to
// the processor package, which is the small public API (plan 4.7).
// Nothing outside this module can import an internal package, so the
// exports here are not part of the public API.

// ComputeInherited is computeInherited: it fills in the Inherited field
// of every result, applying the rule a file is under the licence of the
// nearest folder holding a licence file. Tree.Effective uses it so the
// library and the command line cannot drift apart.
func ComputeInherited(results []FileResult) {
	computeInherited(results)
}

// ParentDir is parentDir: the parent directory of p, and whether p has
// one at all. The public Tree climbs folders with it, so the chain stops
// where the inheritance climb stops.
func ParentDir(p string) (string, bool) {
	return parentDir(p)
}

// IsReadmeName is isReadmeName: whether path names a README in one of
// its plain-text forms.
func IsReadmeName(path string) bool {
	return isReadmeName(path)
}
