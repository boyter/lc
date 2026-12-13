// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"
)

func TestIsLicenceFile(t *testing.T) {
	tests := []struct {
		name string
		val  string
		want bool
	}{
		{
			name: "",
			val:  "mit.txt",
			want: true,
		},
		{
			name: "",
			val:  "hppc-LICENSE-ASL.txt",
			want: true,
		},
		{
			name: "",
			val:  "org.apache.lucene.codecs.Codec",
			want: false,
		},
		{
			name: "",
			val:  "org.apache.lucene.analysis.TokenFilterFactory",
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsLicenceFile(tt.val); got != tt.want {
				t.Errorf("licenseFileRe = %v, want %v for %v", got, tt.want, tt.val)
			}
		})
	}
}

func TestContainsString(t *testing.T) {
	type args struct {
		ids []string
		lst []string
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{
			name: "empty",
			args: args{
				ids: []string{},
				lst: []string{},
			},
			want: false,
		},
		{
			name: "empty lst",
			args: args{
				ids: []string{"a", "b", "c"},
				lst: []string{},
			},
			want: false,
		},
		{
			name: "contains a",
			args: args{
				ids: []string{"a", "b", "c"},
				lst: []string{"a"},
			},
			want: true,
		},
		{
			name: "contains b",
			args: args{
				ids: []string{"a", "b", "c"},
				lst: []string{"b"},
			},
			want: true,
		},
		{
			name: "contains multiple",
			args: args{
				ids: []string{"a", "b", "c"},
				lst: []string{"a", "b", "c"},
			},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ContainsString(tt.args.ids, tt.args.lst); got != tt.want {
				t.Errorf("ContainsString() = %v, want %v", got, tt.want)
			}
		})
	}
}

// regexpCleanText is LcCleanText as it was before the byte loops: the
// two regexps it now does by hand. The test below holds it as the
// standard the loops are checked against.
func regexpCleanText(content string) string {
	content = strings.ToLower(content)
	content = regexp.MustCompile("[^a-zA-Z0-9 ]").ReplaceAllString(content, " ")
	content = regexp.MustCompile(`\s+`).ReplaceAllString(content, " ")
	return strings.TrimSpace(content)
}

// TestLcCleanTextMatchesTheRegexps checks the byte loops against the
// regexps they replaced. The loops treat a non-ASCII rune as the bytes
// it is made of rather than the one rune the first regexp matched, so
// the two agree only because the second step collapses a run of spaces
// to one; the cases here are the ones that could show it: tabs, newlines
// and other whitespace, invalid UTF-8, multi-byte runes next to words,
// runs of punctuation and the fast path of an already clean string.
func TestLcCleanTextMatchesTheRegexps(t *testing.T) {
	cases := []string{
		"",
		" ",
		"   ",
		"mit license",
		"MIT License",
		"Mixed Case 123",
		"a\tb",
		"a\n\nb",
		"a\r\n\t b",
		"  leading and trailing  ",
		"tab\tseparated   words",
		"café latte",
		"naïve\u00a0notice",
		"日本語 の テキスト",
		"emoji \U0001F600 here",
		"\xff\xfe invalid utf8",
		"a\xffb",
		"!!!***,,,",
		"apache-2.0 / gpl-3.0-or-later",
		"vertical\vform\vfeed\f space",
		"a  b   c    d",
		"the\nquick\tbrown\r\nFox",
		strings.Repeat("x ", 40) + "  " + strings.Repeat(" y", 40),
		"\t\n \t",
		"  \t a  \t ",
	}
	// And a spread of random strings over the same alphabet, so the
	// cases above are not the only thing checked.
	rnd := rand.New(rand.NewSource(1))
	alphabet := []byte("aAbB \t\n\r\v\f019-_.é日本\u00a0\xff\x80\xfe")
	for i := 0; i < 2000; i++ {
		n := rnd.Intn(40)
		b := make([]byte, n)
		for j := range b {
			b[j] = alphabet[rnd.Intn(len(alphabet))]
		}
		cases = append(cases, string(b))
	}

	for _, c := range cases {
		if got, want := LcCleanText(c), regexpCleanText(c); got != want {
			t.Errorf("LcCleanText(%q) = %q, the regexps give %q", c, got, want)
		}
	}
}
