// SPDX-License-Identifier: AGPL-3.0-only

// Package processor is the public API of lc, the licence checker: it
// detects the licence of a file, walks a directory, answers which
// licences a file is under by climbing its folders, and writes results
// in the output formats. See Tree for the folder chains and Detector
// for single files.
//
// Everything here is safe to call from many goroutines at once. The
// licence database loads once, lazily, when the first file needs it:
// a file that states no valid SPDX-License-Identifier line, or one
// whose ids are all names of one and the same licence text, which
// only the file's text can decide. Files whose SPDX ids name different
// texts never pay for the load.
//
// The surface is deliberately small (plan 4.7): the detection engine
// itself lives in internal/detect, which nothing outside this
// module can import, so the engine can change without breaking callers.
package processor

import (
	"runtime/debug"

	"github.com/boyter/lc/v2/internal/detect"
)

// The result types and the scanner, formatter and detector, as the
// detection package defines them. They are aliases, not copies: the
// Scanner and the Formatter fill in the very types a caller holds.
type (
	// Detection is everything detected in a single file.
	Detection = detect.Detection
	// Match is a single licence match found in a file.
	Match = detect.Match
	// Expression is one SPDX-License-Identifier expression.
	Expression = detect.Expression
	// ExpressionID is one licence or exception id read from an SPDX
	// expression.
	ExpressionID = detect.ExpressionID
	// FileResult is what happened to one file.
	FileResult = detect.FileResult
	// Inherited is one licence a file inherits from a licence file in
	// its directory or the nearest parent that holds one.
	Inherited = detect.Inherited
	// Report is the set of results of one run, which a Formatter
	// writes.
	Report = detect.Report
	// Options holds everything the scanner was configured with.
	Options = detect.Options
	// Scanner walks a directory, reads files and detects licences in
	// them.
	Scanner = detect.Scanner
	// Formatter writes a Report to an io.Writer in one output format.
	Formatter = detect.Formatter
	// FormatOptions holds the options a Formatter is built with.
	FormatOptions = detect.FormatOptions
	// Detector runs licence detection on file contents.
	Detector = detect.Detector
)

// DefaultMaxSize is how many bytes of each file are checked when
// Options.MaxSize is not set.
const DefaultMaxSize = detect.DefaultMaxSize

// FileKind is the kind lc gives a file from its name: it decides which
// detection steps run on a file, and is what a caller asks for to tell a
// licence file or a README from an ordinary file. See KindOf.
type FileKind = detect.FileKind

// The file kinds, as detect names them.
const (
	// KindOther is a file not named after a licence or a README: its
	// SPDX lines are read, and its first comment block is checked for
	// short notices and, when big enough, whole licence texts.
	KindOther = detect.KindOther
	// KindLicence is a file named after a licence whose extension can
	// hold plain text, or has none: LICENSE, COPYING.txt, LICENSE.MIT,
	// GPL-3.0. Its whole content is matched against the licence texts
	// and the short notices.
	KindLicence = detect.KindLicence
	// KindLicenceSource is a file named after a licence that holds code
	// or other non-text: license.go, bsd_socket.c. It is read like
	// KindOther: SPDX lines and its first comment block.
	KindLicenceSource = detect.KindLicenceSource
	// KindReadme is a README file: it is read whole, for licence texts,
	// short notices and licences named in prose ("License: MIT").
	KindReadme = detect.KindReadme
)

// KindOf returns the kind of a file from its NAME ALONE: the last
// element of the path, with the letter case ignored, so directories in
// the path do not matter. It reads nothing, so it answers before or
// without opening the file.
//
// This is the name rule only, not the content-aware answer: Detection.LicenceFile
// is that, and it is stricter, because an empty or whitespace-only file
// named LICENSE is KindLicence but is not a licence file. A caller
// deciding what to store (every licence file and every README, whether
// or not something was found) or what to mark unseen with Tree.MarkUnseen
// asks KindOf.
func KindOf(filename string) FileKind {
	return detect.KindOf(filename)
}

// The methods a Match can be made by, one of the MatchType constants a
// Match.Method holds.
const (
	MatchTypeSpdx         = detect.MatchTypeSpdx
	MatchTypeVector       = detect.MatchTypeVector
	MatchTypeText         = detect.MatchTypeText
	MatchTypeAmbiguous    = detect.MatchTypeAmbiguous
	MatchTypeNotice       = detect.MatchTypeNotice
	MatchTypeReadmeNotice = detect.MatchTypeReadmeNotice
	MatchTypeReadmeName   = detect.MatchTypeReadmeName
	MatchTypeNamed        = detect.MatchTypeNamed
)

// ErrInternal marks a failure caused by a bug in lc itself, never by
// the file being scanned. A result or error wrapping it should be
// reported as lc's fault.
var ErrInternal = detect.ErrInternal

// Version is the version of lc, as detect.Version names it: the string
// "lc --version" shows and the SPDX documents name. Nothing sets it at
// run or build time; the release build sets the commit, VersionString
// shows both.
const Version = detect.Version

// Commit holds the commit the release binary was built from, set by the
// release build with ldflags. It is empty in a source tree and in a
// plain go build.
var Commit string

// VersionString is what the command line shows for --version: the
// version, the commit it was built from and the version of the licence
// data.
func VersionString() string {
	return detect.Version + " (commit " + commitID() + ", SPDX data " + SpdxDataVersion() + ")"
}

// SpdxDataVersion returns the version of the SPDX license-list-data
// release the licence data embedded in the binary was built from.
// Callers cache detection results per repository: stamp this into the
// cache and re-detect when it moves.
func SpdxDataVersion() string {
	return detect.SpdxDataVersion()
}

// commitID returns the commit the binary was built from: the Commit the
// release build set, else the revision go recorded from the git checkout
// into the binary, else "unknown".
func commitID() string {
	if Commit != "" {
		return Commit
	}
	info, _ := debug.ReadBuildInfo()
	return vcsRevision(info)
}

// vcsRevision returns the vcs.revision recorded in the build info, or
// "unknown" when the build info does not have one.
func vcsRevision(info *debug.BuildInfo) string {
	if info == nil {
		return "unknown"
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return setting.Value
		}
	}
	return "unknown"
}

// NewDetector returns a Detector ready for use. It loads nothing: see
// Detector.Err for the load's outcome, which is only known once a file
// has needed the licence texts.
func NewDetector() *Detector {
	return detect.NewDetector()
}

// NewScanner checks the options. The licence data is not loaded until
// the first file that needs it.
func NewScanner(options Options) (*Scanner, error) {
	return detect.NewScanner(options)
}

// NewFormatter returns a Formatter for the named format with the given
// options.
func NewFormatter(name string, options FormatOptions) (Formatter, error) {
	return detect.NewFormatter(name, options)
}

// FormatNames returns the names of the known output formats, in the
// order they are offered.
func FormatNames() []string {
	return detect.FormatNames()
}

// NewReport returns a Report over results, copying the slice, sorting
// it by Path and working out which licences each file inherits.
func NewReport(results []FileResult) Report {
	return detect.NewReport(results)
}
