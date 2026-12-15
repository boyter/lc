// SPDX-License-Identifier: AGPL-3.0-only

package detect

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"
)

// TestIsLicenceFile is the table of licence file names, held here beside
// the tests of the rest of common.go. It follows KindOf (filekind.go):
// a name is a licence file when a licence stem is one of its words, or
// NOTICE or NOTICES is its first word (or it is third-party notices), or
// its first word is a licence word, optionally after "gnu". Plan 5.2
// item 2 is what tightened it. The kind column checks KindOf agrees:
// the licence names in code are KindLicenceSource, not licence files and
// not "other".
func TestIsLicenceFile(t *testing.T) {
	tests := []struct {
		name     string
		val      string
		want     bool
		wantKind FileKind
	}{
		{name: "mit.txt", val: "mit.txt", want: true, wantKind: KindLicence},
		{name: "hppc-LICENSE-ASL.txt", val: "hppc-LICENSE-ASL.txt", want: true, wantKind: KindLicence},
		{name: "java codec", val: "org.apache.lucene.codecs.Codec", want: false, wantKind: KindOther},
		{name: "java token filter", val: "org.apache.lucene.analysis.TokenFilterFactory", want: false, wantKind: KindOther},

		// A licence stem as one of the words of the name.
		{name: "LICENSE", val: "LICENSE", want: true, wantKind: KindLicence},
		{name: "LICENSE.txt", val: "LICENSE.txt", want: true, wantKind: KindLicence},
		{name: "LICENSE-MIT", val: "LICENSE-MIT", want: true, wantKind: KindLicence},
		{name: "LICENSE-2.0.txt", val: "LICENSE-2.0.txt", want: true, wantKind: KindLicence},
		{name: "COPYING.LESSER", val: "COPYING.LESSER", want: true, wantKind: KindLicence},
		{name: "COPYINGv2", val: "COPYINGv2", want: true, wantKind: KindLicence},
		{name: "LICENSE2", val: "LICENSE2", want: true, wantKind: KindLicence},
		{name: "UNLICENSE", val: "UNLICENSE", want: true, wantKind: KindLicence},
		{name: "LEGAL", val: "LEGAL", want: true, wantKind: KindLicence},
		{name: "LICENSE.apache", val: "LICENSE.apache", want: true, wantKind: KindLicence},
		{name: "vendor/pkg/NOTICE", val: "vendor/pkg/NOTICE", want: true, wantKind: KindLicence},
		{name: "LOGO_LICENSE.md", val: "LOGO_LICENSE.md", want: true, wantKind: KindLicence},
		{name: "COMM-LICENSE", val: "COMM-LICENSE", want: true, wantKind: KindLicence},
		{name: "CC-LICENSE", val: "CC-LICENSE", want: true, wantKind: KindLicence},
		{name: "MIT-LICENSE", val: "MIT-LICENSE", want: true, wantKind: KindLicence},
		{name: "APACHE-LICENSE", val: "APACHE-LICENSE", want: true, wantKind: KindLicence},
		{name: "gpl-license.txt", val: "gpl-license.txt", want: true, wantKind: KindLicence},
		{name: "BSD_LICENSE", val: "BSD_LICENSE", want: true, wantKind: KindLicence},
		{name: "mit.license", val: "mit.license", want: true, wantKind: KindLicence},
		{name: "MIT and GPL2 licenses.md", val: "MIT and GPL2 licenses.md", want: true, wantKind: KindLicence},

		// NOTICE or NOTICES as the first word, and third-party notices
		// in any of its spellings.
		{name: "NOTICE", val: "NOTICE", want: true, wantKind: KindLicence},
		{name: "NOTICE.md", val: "NOTICE.md", want: true, wantKind: KindLicence},
		{name: "NOTICES.md", val: "NOTICES.md", want: true, wantKind: KindLicence},
		{name: "third-party-notices.txt", val: "third-party-notices.txt", want: true, wantKind: KindLicence},
		{name: "thirdpartynotices", val: "thirdpartynotices", want: true, wantKind: KindLicence},
		{name: "THIRD-PARTY-NOTICES.md", val: "THIRD-PARTY-NOTICES.md", want: true, wantKind: KindLicence},
		{name: "third_party_notices.txt", val: "third_party_notices.txt", want: true, wantKind: KindLicence},
		{name: "NOTICE.go", val: "NOTICE.go", want: false, wantKind: KindLicenceSource},

		// The first word a licence word or id, optionally after "gnu".
		{name: "gpl-3.0.txt", val: "gpl-3.0.txt", want: true, wantKind: KindLicence},
		{name: "LGPL-2.1.txt", val: "LGPL-2.1.txt", want: true, wantKind: KindLicence},
		{name: "apache-2.0.txt", val: "apache-2.0.txt", want: true, wantKind: KindLicence},
		{name: "agpl-3.0.md", val: "agpl-3.0.md", want: true, wantKind: KindLicence},
		{name: "GNU-AGPL-3.0.txt", val: "GNU-AGPL-3.0.txt", want: true, wantKind: KindLicence},
		{name: "GPL.txt", val: "GPL.txt", want: true, wantKind: KindLicence},
		{name: "MIT.txt", val: "MIT.txt", want: true, wantKind: KindLicence},
		{name: "BSD-grpc.txt", val: "BSD-grpc.txt", want: true, wantKind: KindLicence},
		{name: "MIT-jsontestsuite.txt", val: "MIT-jsontestsuite.txt", want: true, wantKind: KindLicence},

		// Not licence files: a licence word under none of the rules, or
		// one that holds it inside another word. The first two are the
		// faults searchcode reported.
		{name: "Dockerfile.apache", val: "Dockerfile.apache", want: false, wantKind: KindOther},
		{name: "important-notices.txt", val: "important-notices.txt", want: false, wantKind: KindOther},
		{name: "org.apache.commons.lang.txt", val: "org.apache.commons.lang.txt", want: false, wantKind: KindOther},
		{name: "permits.txt", val: "permits.txt", want: false, wantKind: KindOther},
		{name: "foo-mit-bar.txt", val: "foo-mit-bar.txt", want: false, wantKind: KindOther},
		{name: "flock_bsd.go", val: "flock_bsd.go", want: false, wantKind: KindOther},
		{name: "interface_bsd_test.go", val: "interface_bsd_test.go", want: false, wantKind: KindOther},

		// Named after a licence, but the extension holds code or data:
		// licence names, yet not licence files.
		{name: "apache-config.php", val: "apache-config.php", want: false, wantKind: KindLicenceSource},
		{name: "bsd-compat.h", val: "bsd-compat.h", want: false, wantKind: KindLicenceSource},
		{name: "bsd_socket.c", val: "bsd_socket.c", want: false, wantKind: KindLicenceSource},
		{name: "mit-scheme.el", val: "mit-scheme.el", want: false, wantKind: KindLicenceSource},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsLicenceFile(tt.val); got != tt.want {
				t.Errorf("IsLicenceFile(%q) = %v, want %v", tt.val, got, tt.want)
			}
			// The kind decides as well: a licence file is KindLicence.
			if got := KindOf(tt.val); got != tt.wantKind {
				t.Errorf("KindOf(%q) = %v, want %v", tt.val, got, tt.wantKind)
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
