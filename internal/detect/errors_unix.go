// SPDX-License-Identifier: AGPL-3.0-only

//go:build unix

package detect

import (
	"errors"
	"syscall"
)

// isLoopError reports whether err is the symlink loop error.
func isLoopError(err error) bool {
	return errors.Is(err, syscall.ELOOP)
}
