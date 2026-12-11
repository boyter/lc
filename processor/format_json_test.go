// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const wantJsonSample = `[
  {
    "path": "COPYING",
    "license_file": true,
    "matches": [],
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
            "method": "Keyword"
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
            "method": "Keyword"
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
            "method": "Blended"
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
        "method": "Keyword"
      }
    ],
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
        "method": "Keyword"
      },
      {
        "license_ids": [
          "JSON"
        ],
        "score": 94.3513,
        "method": "Vector"
      }
    ],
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
            "method": "Keyword"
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
            "method": "Keyword"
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
            "method": "Blended"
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
        "method": "Blended"
      }
    ],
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
        "method": "Blended"
      }
    ],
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

	keys := []string{"path", "license_file", "matches", "inherited", "truncated", "binary", "not_regular", "error"}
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
        "method": "Keyword"
      }
    ],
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
    "inherited": [
      {
        "path": "LICENSE",
        "matches": [
          {
            "license_ids": [
              "MIT"
            ],
            "score": 96.7,
            "method": "Keyword"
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
    "inherited": [
      {
        "path": "LICENSE",
        "matches": [
          {
            "license_ids": [
              "MIT"
            ],
            "score": 96.7,
            "method": "Keyword"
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
