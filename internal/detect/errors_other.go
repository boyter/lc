// SPDX-License-Identifier: AGPL-3.0-only

//go:build !unix

package detect

// isLoopError reports whether err is the symlink loop error. Platforms
// without syscall.ELOOP, such as Windows, cannot report it.
func isLoopError(error) bool {
	return false
}
