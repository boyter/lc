// SPDX-License-Identifier: AGPL-3.0-only

package detect

// SpdxExceptionIds returns the SPDX exception ids lc knows, generated
// with the rest of spdx_ids.go and never edited by hand. scripts/spdxcheck
// writes them to a file at run time, so the list checks.py rejects an
// id with can never go stale against a refreshed licence list.
func SpdxExceptionIds() []string {
	out := make([]string, len(spdxExceptionIds))
	copy(out, spdxExceptionIds)
	return out
}
