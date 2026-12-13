// SPDX-License-Identifier: AGPL-3.0-only

package processor

// The licence database, embedded rather than written out as base64 in a
// generated source file (plan 3.1): the data goes into the binary as it
// is, no decoding of 9 MB of text, and the repository carries the JSON
// once as data instead of once as source.
//
// licence_database.json is built by assets/database and copied here by
// scripts/include.go, which "go generate" runs. Never edit it by hand.

import _ "embed"

// licenceDatabase is the licence database as assets/database built it.
// Read only: it is decoded into a new matcher by newLicenceMatcher, and
// several matchers may be built from it at once.
//
//go:embed licence_database.json
var licenceDatabase []byte
