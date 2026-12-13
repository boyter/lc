// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const wantJsonSample = `[
  {
    "path": "COPYING",
    "license_file": true,
    "matches": [],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "a,b.txt",
    "license_file": false,
    "matches": [
      {
        "license_ids": [
          "Apache-2.0"
        ],
        "score": 100,
        "method": "SPDX"
      }
    ],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "bin.dat",
    "license_file": false,
    "matches": [],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": true,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "cut.go",
    "license_file": false,
    "matches": [
      {
        "license_ids": [
          "MIT"
        ],
        "score": 100,
        "method": "SPDX"
      }
    ],
    "expressions": [],
    "inherited": [],
    "truncated": true,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "cutlong.txt",
    "license_file": false,
    "matches": [],
    "expressions": [],
    "inherited": [
      {
        "path": "gpl.txt",
        "matches": [
          {
            "license_ids": [
              "GPL-3.0",
              "GPL-3.0-or-later"
            ],
            "score": 100,
            "method": "Text"
          }
        ]
      },
      {
        "path": "multi.txt",
        "matches": [
          {
            "license_ids": [
              "MIT"
            ],
            "score": 96.7,
            "method": "Text"
          },
          {
            "license_ids": [
              "JSON"
            ],
            "score": 94.3513,
            "method": "Vector"
          }
        ]
      },
      {
        "path": "weird\nname.go",
        "matches": [
          {
            "license_ids": [
              "MIT"
            ],
            "score": 80,
            "method": "Ambiguous"
          }
        ]
      }
    ],
    "truncated": true,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "gpl.txt",
    "license_file": true,
    "matches": [
      {
        "license_ids": [
          "GPL-3.0",
          "GPL-3.0-or-later"
        ],
        "score": 100,
        "method": "Text"
      }
    ],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "multi.txt",
    "license_file": true,
    "matches": [
      {
        "license_ids": [
          "MIT"
        ],
        "score": 96.7,
        "method": "Text"
      },
      {
        "license_ids": [
          "JSON"
        ],
        "score": 94.3513,
        "method": "Vector"
      }
    ],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "pipe",
    "license_file": false,
    "matches": [],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": false,
    "not_regular": true,
    "error": ""
  },
  {
    "path": "plain.txt",
    "license_file": false,
    "matches": [],
    "expressions": [],
    "inherited": [
      {
        "path": "gpl.txt",
        "matches": [
          {
            "license_ids": [
              "GPL-3.0",
              "GPL-3.0-or-later"
            ],
            "score": 100,
            "method": "Text"
          }
        ]
      },
      {
        "path": "multi.txt",
        "matches": [
          {
            "license_ids": [
              "MIT"
            ],
            "score": 96.7,
            "method": "Text"
          },
          {
            "license_ids": [
              "JSON"
            ],
            "score": 94.3513,
            "method": "Vector"
          }
        ]
      },
      {
        "path": "weird\nname.go",
        "matches": [
          {
            "license_ids": [
              "MIT"
            ],
            "score": 80,
            "method": "Ambiguous"
          }
        ]
      }
    ],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "quote\"x.txt",
    "license_file": false,
    "matches": [
      {
        "license_ids": [],
        "score": 93.45,
        "method": "Ambiguous"
      }
    ],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "spdx.go",
    "license_file": false,
    "matches": [
      {
        "license_ids": [
          "MIT"
        ],
        "score": 100,
        "method": "SPDX"
      }
    ],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "unreadable.go",
    "license_file": false,
    "matches": [],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": "permission denied"
  },
  {
    "path": "weird\nname.go",
    "license_file": true,
    "matches": [
      {
        "license_ids": [
          "MIT"
        ],
        "score": 80,
        "method": "Ambiguous"
      }
    ],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  }
]
`

const wantJsonEmpty = `[]
`

// TestJsonFormat checks the json format against the exact output the
// shared sample results must produce.
func TestJsonFormat(t *testing.T) {
	f, err := NewFormatter("json", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(sampleResults())); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantJsonSample {
		t.Errorf("json format =\n%q\nwant\n%q", buf.String(), wantJsonSample)
	}
}

// TestJsonFormatEmpty checks the json format for an empty report, the
// empty directory case.
func TestJsonFormatEmpty(t *testing.T) {
	f, err := NewFormatter("json", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, emptyReport()); err != nil {
		t.Fatal(err)
	}
	if buf.String() != wantJsonEmpty {
		t.Errorf("json format for an empty report = %q, want %q", buf.String(), wantJsonEmpty)
	}
}

// TestJsonFormatWriteError checks a failing writer is reported.
func TestJsonFormatWriteError(t *testing.T) {
	f, err := NewFormatter("json", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	err = f.Format(failWriter{}, NewReport(sampleResults()))
	if err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Errorf("json format error = %v, want the write failure", err)
	}
}

// TestJSONFormatReadBack reads the JSON output back and checks it against
// the shared sample: every promised key present in every entry, the
// values of a few entries, and no null anywhere: empty lists are [].
func TestJSONFormatReadBack(t *testing.T) {
	f, err := NewFormatter("json", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(sampleResults())); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "null") {
		t.Errorf("JSON output contains null, want [] for empty lists")
	}

	var files []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &files); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if len(files) != len(sampleResults()) {
		t.Fatalf("JSON has %d entries, want %d", len(files), len(sampleResults()))
	}

	byPath := make(map[string]map[string]any, len(files))
	for _, file := range files {
		path, _ := file["path"].(string)
		byPath[path] = file
	}

	keys := []string{"path", "license_file", "matches", "expressions", "inherited", "truncated", "binary", "not_regular", "error"}
	for path, file := range byPath {
		for _, key := range keys {
			if _, ok := file[key]; !ok {
				t.Errorf("entry %q has no %q key", path, key)
			}
		}
	}

	spdx := byPath["spdx.go"]
	if spdx["license_file"] != false || spdx["error"] != "" || spdx["truncated"] != false {
		t.Errorf("spdx.go flags = %v, want plain, not truncated, no error", spdx)
	}
	matches, ok := spdx["matches"].([]any)
	if !ok || len(matches) != 1 {
		t.Fatalf("spdx.go matches = %v, want one", spdx["matches"])
	}
	m := matches[0].(map[string]any)
	ids, _ := m["license_ids"].([]any)
	if len(ids) != 1 || ids[0] != "MIT" || m["score"] != float64(100) || m["method"] != "SPDX" {
		t.Errorf("spdx.go match = %v, want MIT 100 SPDX", m)
	}

	gpl := byPath["gpl.txt"]
	gplMatches := gpl["matches"].([]any)
	gplIDs, _ := gplMatches[0].(map[string]any)["license_ids"].([]any)
	if len(gplIDs) != 2 || gplIDs[0] != "GPL-3.0" || gplIDs[1] != "GPL-3.0-or-later" {
		t.Errorf("gpl.txt ids = %v, want both ids", gplIDs)
	}

	multi := byPath["multi.txt"]
	multiMatches := multi["matches"].([]any)
	if score := multiMatches[1].(map[string]any)["score"]; score != 94.3513 {
		t.Errorf("multi.txt second score = %v, want 94.3513, rounded to four decimals", score)
	}

	plain := byPath["plain.txt"]
	if empty, ok := plain["matches"].([]any); !ok || len(empty) != 0 {
		t.Errorf("plain.txt matches = %v, want an empty list", plain["matches"])
	}

	if e := byPath["unreadable.go"]["error"]; e != "permission denied" {
		t.Errorf("unreadable.go error = %v, want the read error", e)
	}
}

// TestJsonFormatInherited checks the "inherited" key of the JSON
// format: one entry per licence file the file inherits from, always
// present and [] when there is none, and the same bytes with or without
// the Inherit option.
func TestJsonFormatInherited(t *testing.T) {
	results := []FileResult{
		inheritLicence("LICENSE", "MIT"),
		inheritPlain("a.go"),
		inheritPlain("plain.txt"),
	}
	report := NewReport(results)

	var buf bytes.Buffer
	f, err := NewFormatter("json", FormatOptions{Inherit: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Format(&buf, report); err != nil {
		t.Fatal(err)
	}
	withOption := buf.String()

	buf.Reset()
	f, err = NewFormatter("json", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Format(&buf, report); err != nil {
		t.Fatal(err)
	}
	if buf.String() != withOption {
		t.Errorf("json differs with and without the Inherit option:\n%q\n%q", withOption, buf.String())
	}

	want := `[
  {
    "path": "LICENSE",
    "license_file": true,
    "matches": [
      {
        "license_ids": [
          "MIT"
        ],
        "score": 96.7,
        "method": "Text"
      }
    ],
    "expressions": [],
    "inherited": [],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "a.go",
    "license_file": false,
    "matches": [],
    "expressions": [],
    "inherited": [
      {
        "path": "LICENSE",
        "matches": [
          {
            "license_ids": [
              "MIT"
            ],
            "score": 96.7,
            "method": "Text"
          }
        ]
      }
    ],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  },
  {
    "path": "plain.txt",
    "license_file": false,
    "matches": [],
    "expressions": [],
    "inherited": [
      {
        "path": "LICENSE",
        "matches": [
          {
            "license_ids": [
              "MIT"
            ],
            "score": 96.7,
            "method": "Text"
          }
        ]
      }
    ],
    "truncated": false,
    "binary": false,
    "not_regular": false,
    "error": ""
  }
]
`
	if withOption != want {
		t.Errorf("json format =\n%s\nwant\n%s", withOption, want)
	}
}

// TestJsonFormatExpressions checks the "expressions" key of the JSON
// format for the shared expression sample: always present, [] when the
// file has none, one entry per SPDX line in order, each with the text,
// the licence and exception ids with whether lc knows them, and the
// malformed flag.
func TestJsonFormatExpressions(t *testing.T) {
	f, err := NewFormatter("json", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Format(&buf, NewReport(spdxExpressionResults())); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "null") {
		t.Errorf("JSON output contains null, want [] for empty lists")
	}

	var files []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &files); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	byPath := make(map[string]map[string]any, len(files))
	for _, file := range files {
		path, _ := file["path"].(string)
		byPath[path] = file
	}
	// expressionsOf returns the decoded "expressions" list of one file
	// and its first entry, failing the test when the list is not there.
	expressionsOf := func(path string) []any {
		t.Helper()
		exprs, ok := byPath[path]["expressions"].([]any)
		if !ok {
			t.Fatalf("%s has no expressions list: %v", path, byPath[path]["expressions"])
		}
		return exprs
	}
	// idsOf renders one decoded id list as "MIT=true" strings, id and
	// known flag, for comparison.
	idsOf := func(list any) []string {
		t.Helper()
		ids, ok := list.([]any)
		if !ok {
			t.Fatalf("id list is %v, want a list", list)
		}
		var out []string
		for _, id := range ids {
			m, ok := id.(map[string]any)
			if !ok {
				t.Fatalf("id entry is %v, want an object", id)
			}
			out = append(out, fmt.Sprint(m["id"], "=", m["known"]))
		}
		return out
	}
	first := func(path string) map[string]any {
		t.Helper()
		exprs := expressionsOf(path)
		if len(exprs) == 0 {
			t.Fatalf("%s has no expressions", path)
		}
		return exprs[0].(map[string]any)
	}

	// A file with no expressions has the key, empty.
	if exprs := expressionsOf("plain.txt"); !slices.Equal(exprs, []any{}) {
		t.Errorf("plain.txt expressions = %v, want []", exprs)
	}

	// "MIT OR Apache-2.0": both ids known, [] exceptions, not malformed.
	e := first("both.go")
	if e["text"] != "MIT OR Apache-2.0" || e["malformed"] != false {
		t.Errorf("both.go expression = %v, want the text, not malformed", e)
	}
	if got, want := idsOf(e["licenses"]), []string{"MIT=true", "Apache-2.0=true"}; !slices.Equal(got, want) {
		t.Errorf("both.go licenses = %v, want %v", got, want)
	}
	if got := idsOf(e["exceptions"]); len(got) != 0 {
		t.Errorf("both.go exceptions = %v, want []", got)
	}
	if exprs := expressionsOf("both.go"); len(exprs) != 1 {
		t.Errorf("both.go has %d expressions, want 1", len(exprs))
	}

	// An unknown id alone: shown, marked unknown, [] exceptions.
	e = first("unknown.go")
	if e["text"] != "FooBar-9" {
		t.Errorf("unknown.go text = %v, want FooBar-9", e["text"])
	}
	if got, want := idsOf(e["licenses"]), []string{"FooBar-9=false"}; !slices.Equal(got, want) {
		t.Errorf("unknown.go licenses = %v, want %v", got, want)
	}
	if got := idsOf(e["exceptions"]); len(got) != 0 {
		t.Errorf("unknown.go exceptions = %v, want []", got)
	}

	// A known and an unknown together: both listed, marked their way.
	e = first("mixed.go")
	if got, want := idsOf(e["licenses"]), []string{"MIT=true", "FooBar-9=false"}; !slices.Equal(got, want) {
		t.Errorf("mixed.go licenses = %v, want %v", got, want)
	}

	// A malformed line: the flag set, the ids that could be read listed.
	e = first("broken.go")
	if e["text"] != "mit unlicense gpl-2.0" || e["malformed"] != true {
		t.Errorf("broken.go expression = %v, want the collapsed text, malformed", e)
	}
	if got, want := idsOf(e["licenses"]), []string{"MIT=true", "Unlicense=true", "GPL-2.0=true"}; !slices.Equal(got, want) {
		t.Errorf("broken.go licenses = %v, want %v", got, want)
	}

	// The same expression twice: two entries in order.
	if exprs := expressionsOf("dup.go"); len(exprs) != 2 ||
		exprs[0].(map[string]any)["text"] != "MIT" || exprs[1].(map[string]any)["text"] != "MIT" {
		t.Errorf("dup.go expressions = %v, want the line twice", exprs)
	}

	// An unknown exception is listed as one.
	e = first("with.go")
	if got, want := idsOf(e["exceptions"]), []string{"FooException-1.0=false"}; !slices.Equal(got, want) {
		t.Errorf("with.go exceptions = %v, want %v", got, want)
	}
}

// TestJsonFormatWithException checks the TO-FIX case of the JSON: the
// expression is carried as written, "Apache-2.0 WITH LLVM-exception",
// with its licence and exception ids and whether lc knows them.
func TestJsonFormatWithException(t *testing.T) {
	f, err := NewFormatter("json", FormatOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	results := []FileResult{
		spdxLineResult("a.c", "// SPDX-License-Identifier: Apache-2.0 WITH LLVM-exception\n"),
	}
	if err := f.Format(&buf, NewReport(results)); err != nil {
		t.Fatal(err)
	}
	var files []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &files); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("got %d files, want 1", len(files))
	}
	exprs, ok := files[0]["expressions"].([]any)
	if !ok || len(exprs) != 1 {
		t.Fatalf("a.c expressions = %v, want one entry", files[0]["expressions"])
	}
	e := exprs[0].(map[string]any)
	if e["text"] != "Apache-2.0 WITH LLVM-exception" {
		t.Errorf("a.c expression text = %v, want the exception as written", e["text"])
	}
	idsOf := func(list any) []string {
		t.Helper()
		ids, ok := list.([]any)
		if !ok {
			t.Fatalf("id list is %v, want a list", list)
		}
		var out []string
		for _, id := range ids {
			m := id.(map[string]any)
			out = append(out, fmt.Sprint(m["id"], "=", m["known"]))
		}
		return out
	}
	if got, want := idsOf(e["licenses"]), []string{"Apache-2.0=true"}; !slices.Equal(got, want) {
		t.Errorf("a.c licenses = %v, want %v", got, want)
	}
	if got, want := idsOf(e["exceptions"]), []string{"LLVM-exception=true"}; !slices.Equal(got, want) {
		t.Errorf("a.c exceptions = %v, want %v", got, want)
	}
}
