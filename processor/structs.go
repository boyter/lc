// SPDX-License-Identifier: AGPL-3.0-only

package processor

import ahocorasick "github.com/BobuSumisu/aho-corasick"

// Represents a license inside the JSON which allows us to hopefully match against
type License struct {
	LicenseTexts    []string            `json:"licenseTexts"`
	LicenseIds      []string            `json:"licenseIds"`
	Keywords        []string            `json:"keywords"`
	ScorePercentage float64             // this is used so we don't have a new struct
	Trie            *ahocorasick.Trie   // used for faster matching
	Concordance     Concordance         // used for vector matching
	WordSet         map[string]struct{} // precomputed word set for Jaccard similarity
	MatchType       string              // indicates how this license match was made
}

// Represents a record of the JSON database, used by the database builder
type LicenseData struct {
	LicenseTexts []string `json:"licenseTexts"` // examples of text that we have for these licences
	LicenseIds   []string `json:"licenseIds"`   // SPDX ids where licences are considered identical
	Keywords     []string `json:"keywords"`     // keywords that are unique and can be used to identify this group of licences
}
