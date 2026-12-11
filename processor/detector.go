// SPDX-License-Identifier: AGPL-3.0-only

package processor

import "slices"

// Match is a single licence match found in a file.
type Match struct {
	// LicenseIDs holds the SPDX ids of the licence. There are several when
	// their texts are considered identical, for example "GPL-3.0" and
	// "GPL-3.0-or-later".
	LicenseIDs []string
	// Score is the confidence of the match in percent, 0 to 100.
	Score float64
	// Method is how the match was made, one of the MatchType constants.
	Method string
}

// Detection is everything detected in a single file.
type Detection struct {
	// LicenceFile is true when the file name looks like a licence file.
	LicenceFile bool
	// Matches holds what was found, empty when nothing matched.
	Matches []Match
}

// Detector runs licence detection on file contents. One Detector loads the
// licence database once and is safe to use from many goroutines at once.
type Detector struct {
	common LicenceGuesser
	full   LicenceGuesser
}

// NewDetector loads the licence data once and returns a Detector ready for
// use. Both the common and full guessers share the one loaded database.
func NewDetector() (*Detector, error) {
	common := LicenceGuesser{keyword: true, vectorspace: true, cutoffPercentage: 60}
	if err := common.loadDatabase(); err != nil {
		return nil, err
	}
	// The full guesser is a copy of the struct value with the full database
	// switched on, so the data above is loaded once and shared.
	full := common
	full.UseFullDatabase = true
	return &Detector{common: common, full: full}, nil
}

// Detect runs all detection for one file and never touches the disk. It is
// safe to call from many goroutines at once. It does not truncate content:
// callers such as Scanner decide how much to hand in.
func (d *Detector) Detect(filename string, content []byte) Detection {
	licenceFile := IsLicenceFile(filename)

	if !licenceFile {
		// not a licence file, so look for SPDX markers only
		var matches []Match
		for _, id := range (&SpdxDetector{}).SpdxDetect(string(content)) {
			matches = append(matches, Match{
				LicenseIDs: []string{id},
				Score:      100,
				Method:     MatchTypeSpdx,
			})
		}
		return Detection{Matches: matches}
	}

	// Guess against the common database first, and only use the full one
	// when nothing was found
	license := d.common.GuessLicense(content)
	if len(license) == 0 {
		license = d.full.GuessLicense(content)
	}

	matches := make([]Match, 0, len(license))
	for _, x := range license {
		matches = append(matches, Match{
			// Clone so a caller editing a result cannot corrupt the shared
			// licence database for everyone else.
			LicenseIDs: slices.Clone(x.LicenseIds),
			Score:      x.ScorePercentage,
			Method:     x.MatchType,
		})
	}
	return Detection{LicenceFile: true, Matches: matches}
}
