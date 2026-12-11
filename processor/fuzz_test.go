// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"bytes"
	"math"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// Fuzz targets for the code that reads other people's files.
//
// Memory note: Go starts one fuzzing process per CPU and the licence
// database takes about 1.5 GB. Always run fuzzing with -parallel=2 and use
// fuzz.sh, which does this. The guesser targets truncate their input to
// 4 KB and share one loaded database: fuzzBaseGuesser loads it once per
// process via sync.OnceValue and the full-database guesser is a copy of
// that struct value, so both guesses share the loaded data.

var fuzzKnownSpdxIds = sync.OnceValue(func() map[string]bool {
	ids := make(map[string]bool, len(spdxLicenseIds))
	for _, id := range spdxLicenseIds {
		ids[id] = true
	}
	return ids
})

// fuzzBaseGuesser builds the guesser (and loads the ~1.5 GB database) at
// most once per process. Both guesser targets derive from this one value.
var fuzzBaseGuesser = sync.OnceValue(func() *LicenceGuesser {
	lg := NewLicenceGuesser(true, true)
	return &lg
})

// fuzzCommonGuesser is the shared guesser over the common database, which
// is what NewLicenceGuesser leaves UseFullDatabase as.
var fuzzCommonGuesser = sync.OnceValue(func() *LicenceGuesser {
	return fuzzBaseGuesser()
})

// fuzzFullGuesser is a copy of the shared guesser struct with
// UseFullDatabase set on the copy. The copy shares the Database and
// CommonDatabase slices with fuzzBaseGuesser, so the loaded data is used
// once, not loaded twice.
var fuzzFullGuesser = sync.OnceValue(func() *LicenceGuesser {
	lg := *fuzzBaseGuesser()
	lg.UseFullDatabase = true
	return &lg
})

// fuzzMaxGuessInput keeps guesser target inputs small, as each run over 4 KB
// is expensive and the plan limits fuzz input for guesser targets to about 4 KB.
const fuzzMaxGuessInput = 4096

// cleanedTextRe is the only thing LcCleanText output may contain: runs of
// a-z and 0-9 separated by single spaces, nothing at either end.
var cleanedTextRe = regexp.MustCompile(`^[a-z0-9]+( [a-z0-9]+)*$`)

func FuzzLcCleanText(f *testing.F) {
	f.Add("")
	f.Add("SPDX-License-Identifier: MIT\r\n")
	f.Add("   \t\n ")
	f.Add("GNU GENERAL PUBLIC LICENSE\r\nVersion 2, June 1991")
	f.Add("\x80\x81\xff\xfe invalid utf8")
	f.Add(string([]byte{0, 1, 2}) + "MIT")
	f.Add(strings.Repeat("a", 3000))
	f.Add("MiX   CaSe\tWITH\tsymbols!@# $%^&*()_+")

	f.Fuzz(func(t *testing.T, in string) {
		once := LcCleanText(in)

		if once != "" && !cleanedTextRe.MatchString(once) {
			t.Fatalf("LcCleanText(%q) = %q which is not only a-z, 0-9 and single inner spaces", in, once)
		}
		if once != strings.TrimSpace(once) {
			t.Fatalf("LcCleanText(%q) = %q has whitespace at the ends", in, once)
		}

		twice := LcCleanText(once)
		if twice != once {
			t.Fatalf("LcCleanText is not idempotent: once = %q, twice = %q", once, twice)
		}
	})
}

func FuzzSpdxDetect(f *testing.F) {
	f.Add("")
	f.Add("SPDX-License-Identifier: MIT\n")
	f.Add("SPDX-License-Identifier: Apache-2.0\r\n")
	f.Add("// SPDX-License-Identifier: GPL-3.0-or-later\n")
	f.Add("SPDX-License-Identifier: (MIT OR Apache-2.0)\n")
	f.Add("SPDX-License-Identifier: MIT\nSPDX-License-Identifier: MIT\n")
	f.Add("SPDX-License-Identifier: \xff\xfe\n")
	f.Add("SPDX-License-Identifier: " + strings.Repeat("a", 3000) + "\n")
	f.Add(string([]byte{0}) + "SPDX-License-Identifier: Zlib\n")

	detector := &SpdxDetector{}

	f.Fuzz(func(t *testing.T, in string) {
		results := detector.SpdxDetect(in)

		known := fuzzKnownSpdxIds()
		seen := map[string]bool{}
		for _, id := range results {
			if !known[id] {
				t.Fatalf("SpdxDetect(%q) returned unknown id %q", in, id)
			}
			if seen[id] {
				t.Fatalf("SpdxDetect(%q) returned duplicate id %q", in, id)
			}
			seen[id] = true
		}
	})
}

func FuzzSpdxDetectBuiltLine(f *testing.F) {
	f.Add("")
	f.Add("Copyright 2026 Someone\n")
	f.Add("/* some code */\r\n")
	f.Add("\x80\x81\xff invalid utf8 before the marker\n")
	f.Add(string([]byte{0, 1}))
	f.Add(strings.Repeat("x", 3000))
	// A prefix that ends exactly on the marker. SpdxDetect has a known bug
	// (covered by plan 2.3): the \s+ after the marker also matches line
	// breaks, so an empty marker takes its id from the NEXT line. The target
	// appends "x\n" so the marker inside the prefix can never swallow the
	// well-formed line below it. This guard should go when the bug is fixed.
	f.Add("SPDX-License-Identifier:")

	detector := &SpdxDetector{}

	f.Fuzz(func(t *testing.T, prefix string) {
		if len(prefix) > 3000 {
			prefix = prefix[:3000]
		}

		idIndex := 0
		if len(prefix) > 0 {
			idIndex = int(prefix[0]) % len(spdxLicenseIds)
		}
		id := spdxLicenseIds[idIndex]

		content := prefix + "x\nSPDX-License-Identifier: " + id + "\n"
		results := detector.SpdxDetect(content)

		for _, got := range results {
			if got == id {
				return
			}
		}
		t.Fatalf("id %q on a well-formed SPDX line was not found (prefix %q), got %v", id, prefix, results)
	})
}

func FuzzIsLicenceFile(f *testing.F) {
	f.Add("")
	f.Add("LICENSE")
	f.Add("license.md")
	f.Add("COPYRIGHT.txt")
	f.Add("NOTICE")
	f.Add("License-1.0.txt")
	f.Add("com/example/Something.java")
	f.Add("\x80\x81\xff")

	f.Fuzz(func(t *testing.T, in string) {
		// Go's Unicode upper and lower case do not round-trip: for some
		// characters ToLower(ToUpper(x)) != x (the dotless i "ı" U+0131 and
		// the long s "ſ" U+017F are examples), which makes comparing the
		// lower and upper forms flaky. Skip any input holding a non-ASCII
		// byte.
		for i := 0; i < len(in); i++ {
			if in[i] >= utf8.RuneSelf {
				t.Skip("non-ASCII input: Go case folding does not round-trip")
			}
		}

		lower := IsLicenceFile(strings.ToLower(in))
		upper := IsLicenceFile(strings.ToUpper(in))
		if lower != upper {
			t.Fatalf("IsLicenceFile differs by case: lower(%q) = %v, upper(%q) = %v", in, lower, in, upper)
		}
	})
}

func FuzzIsBinary(f *testing.F) {
	f.Add([]byte(""))
	f.Add([]byte("MIT License\n"))
	f.Add([]byte{0})
	f.Add([]byte{0x4d, 0x49, 0x54, 0, 0x0a})
	f.Add([]byte{0x80, 0x81, 0xff, 0xfe})
	f.Add([]byte(string([]byte{0xff, 0xfe, 0x00, 0x00}) + strings.Repeat("a", 1000)))

	process := &Process{}

	f.Fuzz(func(t *testing.T, in []byte) {
		want := bytes.IndexByte(in, 0) != -1
		got := process.isBinary(in)
		if got != want {
			t.Fatalf("isBinary(%q) = %v, want %v", in, got, want)
		}
	})
}

// fuzzWordSets splits an input into two word sets to compare.
func fuzzWordSets(in string) (map[string]struct{}, map[string]struct{}) {
	words := strings.Fields(LcCleanText(in))
	if len(words) > 1000 {
		words = words[:1000]
	}
	half := len(words) / 2
	return wordSet(strings.Join(words[:half], " ")), wordSet(strings.Join(words[half:], " "))
}

func checkJaccard(t *testing.T, a, b map[string]struct{}) float64 {
	t.Helper()
	j := jaccardSimilarity(a, b)
	if math.IsNaN(j) || j < 0 || j > 1 {
		t.Fatalf("jaccardSimilarity = %v which is not between 0 and 1", j)
	}
	return j
}

func FuzzJaccardSimilarity(f *testing.F) {
	f.Add("")
	f.Add("the quick brown fox jumps over the lazy dog")
	f.Add("MIT License Permission is hereby granted")
	f.Add(strings.Repeat("word ", 500))
	f.Add("\x80\x81\xff")

	f.Fuzz(func(t *testing.T, in string) {
		a, b := fuzzWordSets(in)

		j := checkJaccard(t, a, b)
		reversed := checkJaccard(t, b, a)
		if math.Abs(j-reversed) > 1e-9 {
			t.Fatalf("jaccardSimilarity not symmetric: %v vs %v", j, reversed)
		}

		// A set against itself is perfectly similar, and empty is zero.
		if len(a) > 0 && checkJaccard(t, a, a) != 1 {
			t.Fatalf("jaccardSimilarity(a, a) != 1")
		}
		if checkJaccard(t, map[string]struct{}{}, b) != 0 {
			t.Fatalf("jaccardSimilarity(empty, b) != 0")
		}
	})
}

func FuzzRelation(f *testing.F) {
	f.Add("")
	f.Add("the quick brown fox jumps over the lazy dog")
	f.Add("Apache License Version 2.0 Apache License Version 2.0")
	f.Add(strings.Repeat("word ", 500))
	f.Add("\x80\x81\xff")

	f.Fuzz(func(t *testing.T, in string) {
		words := strings.Fields(LcCleanText(in))
		if len(words) > 1000 {
			words = words[:1000]
		}
		half := len(words) / 2
		con1 := BuildConcordance(words[:half])
		con2 := BuildConcordance(words[half:])

		// The plan allows tiny rounding for this target. Fuzzing found that
		// Relation can return 1.0000000000000002 (sqrt(x)*sqrt(x) rounding in
		// vectorspace.go), so the 0..1 bounds carry the same 1e-9 epsilon.
		const eps = 1e-9
		r := Relation(con1, con2)
		if math.IsNaN(r) || r < -eps || r > 1+eps {
			t.Fatalf("Relation = %v which is not between 0 and 1", r)
		}
		reversed := Relation(con2, con1)
		if math.IsNaN(reversed) || reversed < -eps || reversed > 1+eps {
			t.Fatalf("Relation = %v which is not between 0 and 1", reversed)
		}
		if math.Abs(r-reversed) > 1e-9 {
			t.Fatalf("Relation not symmetric: %v vs %v", r, reversed)
		}

		// Self similarity of a non-empty concordance is exactly 1.
		if len(con1) > 0 && math.Abs(Relation(con1, con1)-1) > 1e-9 {
			t.Fatalf("Relation(con, con) != 1")
		}
	})
}

// fuzzCheckGuessLicense is the shared body of both guesser fuzz targets.
func fuzzCheckGuessLicense(t *testing.T, lg *LicenceGuesser, in string) {
	t.Helper()

	if len(in) > fuzzMaxGuessInput {
		in = in[:fuzzMaxGuessInput]
	}
	data := []byte(in)

	results := lg.GuessLicense(data)
	again := lg.GuessLicense(data)

	if len(results) != len(again) {
		t.Fatalf("GuessLicense is not deterministic: %d results then %d", len(results), len(again))
	}

	known := fuzzKnownSpdxIds()
	// Scores are ratios multiplied by 100, so a perfect match on real licence
	// text can come back as 100.00000000000001 from float rounding; fuzzing
	// found this on the BSD-3-Clause and JSON database texts. The bounds
	// carry the same 1e-9 epsilon the Relation target uses.
	const scoreEps = 1e-9
	for i, lic := range results {
		if math.IsNaN(lic.ScorePercentage) || lic.ScorePercentage < 60-scoreEps || lic.ScorePercentage > 100+scoreEps {
			t.Fatalf("GuessLicense score %v outside 60..100 (or NaN)", lic.ScorePercentage)
		}
		if math.Abs(lic.ScorePercentage-again[i].ScorePercentage) > 1e-6 {
			t.Fatalf("GuessLicense score not deterministic: %v then %v", lic.ScorePercentage, again[i].ScorePercentage)
		}
		if len(lic.LicenseIds) == 0 {
			t.Fatalf("GuessLicense returned a licence with no ids")
		}
		if len(lic.LicenseIds) != len(again[i].LicenseIds) {
			t.Fatalf("GuessLicense is not deterministic on ids")
		}
		for j, id := range lic.LicenseIds {
			if !known[id] {
				t.Fatalf("GuessLicense returned unknown id %q", id)
			}
			if again[i].LicenseIds[j] != id {
				t.Fatalf("GuessLicense is not deterministic on ids: %v then %v", lic.LicenseIds, again[i].LicenseIds)
			}
		}
	}
}

func FuzzGuessLicenseCommon(f *testing.F) {
	lg := fuzzCommonGuesser()
	addFuzzGuessSeeds(f)
	f.Fuzz(func(t *testing.T, in string) { fuzzCheckGuessLicense(t, lg, in) })
}

func FuzzGuessLicenseFull(f *testing.F) {
	lg := fuzzFullGuesser()
	addFuzzGuessSeeds(f)
	f.Fuzz(func(t *testing.T, in string) { fuzzCheckGuessLicense(t, lg, in) })
}

// addFuzzGuessSeeds seeds the guesser targets with real licence text. Random
// text almost never gets past the first filter, so most seeds come from the
// guesser's own database (cut to 4 KB as now) to give the fuzzer inputs that
// reach the rest of the guesser, plus the repository licence and the usual
// awkward inputs.
func addFuzzGuessSeeds(f *testing.F) {
	f.Add("")
	f.Add("SPDX-License-Identifier: MIT\n")
	f.Add(strings.Repeat("a", 3000))
	f.Add(string([]byte{0, 1, 2, 3}))
	f.Add("\x80\x81\xff\xfe")

	// The repository licence: one long real text.
	if data, err := readFirstBytes("../LICENSE", fuzzMaxGuessInput); err == nil {
		f.Add(string(data))
	}

	// Licence texts straight from the guesser's database.
	for _, id := range []string{
		"MIT", "ISC", "BSD-2-Clause", "BSD-3-Clause",
		"Zlib", "0BSD", "Unlicense", "JSON",
	} {
		if text, ok := fuzzDatabaseText(id); ok {
			f.Add(fuzzTruncate(text))
		}
	}
}

// fuzzDatabaseText returns the first stored text of the licence carrying the
// given id, found in the shared guesser's Database.
func fuzzDatabaseText(id string) (string, bool) {
	for _, lic := range fuzzBaseGuesser().Database {
		for _, lid := range lic.LicenseIds {
			if lid == id && len(lic.LicenseTexts) > 0 {
				return lic.LicenseTexts[0], true
			}
		}
	}
	return "", false
}

func fuzzTruncate(s string) string {
	if len(s) > fuzzMaxGuessInput {
		return s[:fuzzMaxGuessInput]
	}
	return s
}

func readFirstBytes(path string, max int) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) > max {
		data = data[:max]
	}
	return data, nil
}
