// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"fmt"
	"io"
)

// PrintText writes one FileResult to w in the default text format. Files
// that were skipped as binary or could not be read are not reported here;
// reporting them is plan 1.4.
func PrintText(w io.Writer, result FileResult) error {
	if result.Err != nil || result.Binary {
		return nil
	}

	if result.LicenceFile {
		if _, err := fmt.Fprintln(w, result.Path); err != nil {
			return err
		}
		// should we boost the guesses here because we are fairly sure there is a licence in there?
		if len(result.Matches) == 0 {
			if _, err := fmt.Fprintln(w, " possible licence file but unable to identify"); err != nil {
				return err
			}
		}
		for _, x := range result.Matches {
			if _, err := fmt.Fprintf(w, " Licence: %s (%.1f%%)\n", firstLicenseID(x), x.Score); err != nil {
				return err
			}
		}
		return nil
	}

	if len(result.Matches) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(w, result.Path); err != nil {
		return err
	}
	for _, x := range result.Matches {
		if x.Method == MatchTypeSpdx {
			if _, err := fmt.Fprintf(w, " Licence: %s (100%%)\n", firstLicenseID(x)); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintf(w, " Licence: %s (%.1f%%)\n", firstLicenseID(x), x.Score); err != nil {
				return err
			}
		}
	}
	return nil
}

// firstLicenseID returns the first id of a match, "Unknown" when there is
// none, matching what has always been printed.
func firstLicenseID(x Match) string {
	if len(x.LicenseIDs) > 0 {
		return x.LicenseIDs[0]
	}
	return "Unknown"
}
