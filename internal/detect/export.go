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

// IsReadmeName is isReadmeName: whether path names a README in one of
// its plain-text forms.
func IsReadmeName(path string) bool {
	return isReadmeName(path)
}

// States is states: whether a file states a licence, the rule the
// inheritance uses to decide what a file inherits nothing from. A file
// states a licence when it has a match from any method, or any SPDX
// expression holding a licence id, known or not: an unknown id is the
// file's own answer, even when lc cannot name the licence. Tree.Effective
// uses it so the library and the command line cannot drift apart (Codex
// review finding 7).
func States(d Detection) bool {
	if len(d.Matches) > 0 {
		return true
	}
	for _, e := range d.Expressions {
		if len(e.Licenses) > 0 {
			return true
		}
	}
	return false
}
