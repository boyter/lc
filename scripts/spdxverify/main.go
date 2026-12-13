// SPDX-License-Identifier: AGPL-3.0-only

// Command spdxverify checks a copy of the SPDX license-list-data before
// anything in the repository is replaced with it. It is called by
// scripts/fetch_spdx.sh on the staged extraction, and reads only:
//
//	go run ./scripts/spdxverify DIR 3.29.0
//	go run ./scripts/spdxverify --record DIR 3.29.0
//
// With --record it writes what the fetch script records, one key=value
// per line, instead of the human summary.
//
// DIR is the license-list-data root (the directory holding json/). The
// checks are the ones that matter to lc: every file parses, every licence
// has the fields the database is built from, the ids are unique, the file
// names match the ids, the two list files (json/licenses.json and
// json/exceptions.json) agree with the detail files, and the version in
// the lists is the one asked for. Anything else, it warns about.
//
// It exits 1 and names the first problem it finds, so a bad download can
// never reach assets/database.

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// minimums guard against a tarball that is not the whole list: the real
// release holds hundreds of each, so anything near these is wrong.
const (
	minLicences   = 400
	minExceptions = 50
)

// licence is one json/details file, as far as lc cares.
type licence struct {
	LicenseId               string `json:"licenseId"`
	LicenseText             string `json:"licenseText"`
	StandardLicenseTemplate string `json:"standardLicenseTemplate"`
	IsDeprecatedLicenseId   bool   `json:"isDeprecatedLicenseId"`
}

// exception is one json/exceptions file.
type exception struct {
	LicenseExceptionId   string `json:"licenseExceptionId"`
	LicenseExceptionText string `json:"licenseExceptionText"`
}

// listEntry is one entry of json/licenses.json or json/exceptions.json.
type listEntry struct {
	LicenseId          string `json:"licenseId"`
	LicenseExceptionId string `json:"licenseExceptionId"`
}

// listFile is json/licenses.json or json/exceptions.json.
type listFile struct {
	LicenseListVersion string      `json:"licenseListVersion"`
	ReleaseDate        string      `json:"releaseDate"`
	Licenses           []listEntry `json:"licenses"`
	Exceptions         []listEntry `json:"exceptions"`
}

// problems collects what is wrong; the caller stops at the first.
type problems struct {
	found []string
}

func (p *problems) addf(format string, args ...any) {
	p.found = append(p.found, fmt.Sprintf(format, args...))
}

func (p *problems) err() error {
	if len(p.found) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(p.found, "\n"))
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "spdxverify:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	record := false
	if len(args) > 0 && args[0] == "--record" {
		record = true
		args = args[1:]
	}
	if len(args) != 2 {
		return fmt.Errorf("usage: spdxverify [--record] DIR VERSION")
	}
	dir, version := args[0], args[1]
	p := &problems{}
	summary, err := check(dir, version, p)
	if err != nil {
		return err
	}
	if len(p.found) > 0 {
		return p.err()
	}
	if record {
		fmt.Printf("version=%s\nreleaseDate=%s\nlicences=%d\nexceptions=%d\n",
			summary.version, summary.releaseDate, summary.licences, summary.exceptions)
		return nil
	}
	fmt.Printf("spdxverify: %s is a usable copy of license-list-data %s (%s, released %s)\n",
		dir, summary.version, version, summary.releaseDate)
	return nil
}

// summary is what the fetch script records about the data it verified.
type summary struct {
	version     string
	releaseDate string
	licences    int
	exceptions  int
}

// check verifies the tree in dir against version and returns what the
// fetch script records about it.
func check(dir, version string, p *problems) (summary, error) {
	licDir := filepath.Join(dir, "json", "details")
	excDir := filepath.Join(dir, "json", "exceptions")
	licList := filepath.Join(dir, "json", "licenses.json")
	excList := filepath.Join(dir, "json", "exceptions.json")
	for _, f := range []string{licList, excList, licDir, excDir} {
		if _, err := os.Stat(f); err != nil {
			return summary{}, fmt.Errorf("%s is not there: %w", f, err)
		}
	}

	// The versions the two lists claim, and the release date.
	wantLic, releaseDate, err := readVersion(licList)
	if err != nil {
		return summary{}, err
	}
	if wantLic != version {
		p.addf("json/licenses.json says version %q, asked for %q", wantLic, version)
	}
	wantExc, _, err := readVersion(excList)
	if err != nil {
		return summary{}, err
	}
	if wantExc != version {
		p.addf("json/exceptions.json says version %q, asked for %q", wantExc, version)
	}

	licIDs, err := checkDetails(licDir, p)
	if err != nil {
		return summary{}, err
	}
	excIDs, err := checkExceptions(excDir, p)
	if err != nil {
		return summary{}, err
	}
	if err := checkAgainstList(licList, "licenses", licIDs, p); err != nil {
		return summary{}, err
	}
	if err := checkAgainstList(excList, "exceptions", excIDs, p); err != nil {
		return summary{}, err
	}

	if len(licIDs) < minLicences {
		p.addf("only %d licences, want at least %d", len(licIDs), minLicences)
	}
	if len(excIDs) < minExceptions {
		p.addf("only %d exceptions, want at least %d", len(excIDs), minExceptions)
	}
	return summary{
		version:     wantLic,
		releaseDate: releaseDate,
		licences:    len(licIDs),
		exceptions:  len(excIDs),
	}, p.err()
}

// readVersion returns the licenseListVersion and releaseDate of one of the
// two list files.
func readVersion(path string) (version, releaseDate string, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	var f listFile
	if err := json.Unmarshal(data, &f); err != nil {
		return "", "", fmt.Errorf("parsing %s: %w", path, err)
	}
	if f.LicenseListVersion == "" {
		return "", "", fmt.Errorf("%s: no licenseListVersion", path)
	}
	return f.LicenseListVersion, f.ReleaseDate, nil
}

// checkDetails checks every file in the licence detail directory and
// returns its ids in order.
func checkDetails(dir string, p *problems) ([]string, error) {
	names, err := jsonNames(dir)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, name := range names {
		var l licence
		if err := readJSON(filepath.Join(dir, name), &l); err != nil {
			return nil, err
		}
		id := strings.TrimSuffix(name, ".json")
		if l.LicenseId == "" {
			p.addf("%s: no licenseId", name)
			continue
		}
		if l.LicenseId != id {
			p.addf("%s: licenseId is %q, not the file name", name, l.LicenseId)
		}
		if l.LicenseText == "" {
			p.addf("%s: no licenseText, the database is built from it", name)
		}
		if l.StandardLicenseTemplate == "" {
			fmt.Printf("spdxverify: note %s has no standardLicenseTemplate\n", name)
		}
		ids = append(ids, l.LicenseId)
	}
	return ids, nil
}

// checkExceptions checks every file in the exception detail directory and
// returns its ids in order.
func checkExceptions(dir string, p *problems) ([]string, error) {
	names, err := jsonNames(dir)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, name := range names {
		var e exception
		if err := readJSON(filepath.Join(dir, name), &e); err != nil {
			return nil, err
		}
		id := strings.TrimSuffix(name, ".json")
		if e.LicenseExceptionId == "" {
			p.addf("%s: no licenseExceptionId", name)
			continue
		}
		if e.LicenseExceptionId != id {
			p.addf("%s: licenseExceptionId is %q, not the file name", name, e.LicenseExceptionId)
		}
		if e.LicenseExceptionText == "" {
			p.addf("%s: no licenseExceptionText", name)
		}
		ids = append(ids, e.LicenseExceptionId)
	}
	return ids, nil
}

// checkAgainstList checks that one of the two list files holds exactly the
// ids of the detail files.
func checkAgainstList(path, key string, fileIDs []string, p *problems) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var f listFile
	if err := json.Unmarshal(data, &f); err != nil {
		return fmt.Errorf("parsing %s: %w", path, err)
	}
	var listed []string
	entries := f.Licenses
	if key == "exceptions" {
		entries = f.Exceptions
	}
	for _, e := range entries {
		id := e.LicenseId
		if key == "exceptions" {
			id = e.LicenseExceptionId
		}
		if id == "" {
			p.addf("%s: an entry has no %s", path, key)
			continue
		}
		listed = append(listed, id)
	}
	missing := absent(listed, fileIDs)
	unlisted := absent(fileIDs, listed)
	for _, id := range missing {
		p.addf("%s: %s is listed but has no detail file", path, id)
	}
	for _, id := range unlisted {
		p.addf("%s: %s has a detail file but is not listed", path, id)
	}
	return p.err()
}

// absent returns what is in a but not in b, in order.
func absent(a, b []string) []string {
	in := make(map[string]bool, len(b))
	for _, s := range b {
		in[s] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, s := range a {
		if in[s] || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// jsonNames returns the .json file names of a directory in order.
func jsonNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out, nil
}

// readJSON reads and parses one file.
func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parsing %s: %w", path, err)
	}
	return nil
}
