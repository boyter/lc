// SPDX-License-Identifier: AGPL-3.0-only

package processor

import "testing"

// TestKindOf is the table of what kind each file name is. It covers every
// name in the "Faults today" list of plan 2.4 plus the cases around it.
// kindTests is the KindOf table, shared by the tests below.
var kindTests = []struct {
	name string
	want FileKind
}{
	// Licence-named, plain-text extension or none: matched as text.
	{name: "LICENSE", want: KindLicence},
	{name: "license", want: KindLicence},
	{name: "Licence", want: KindLicence},
	{name: "LICENSE.txt", want: KindLicence},
	{name: "LICENSE.md", want: KindLicence},
	{name: "LICENSE.markdown", want: KindLicence},
	{name: "license.rst", want: KindLicence},
	{name: "LICENSE.text", want: KindLicence},
	{name: "COPYING.html", want: KindLicence},
	{name: "COPYING.htm", want: KindLicence},
	{name: "LICENSE.adoc", want: KindLicence},
	{name: "COPYING", want: KindLicence},
	{name: "COPYLEFT", want: KindLicence},
	{name: "COPYRIGHT", want: KindLicence},
	{name: "copyright.txt", want: KindLicence},
	{name: "LICENSES", want: KindLicence},
	{name: "LICENCES.md", want: KindLicence},
	{name: "UNLICENSE", want: KindLicence},
	{name: "LEGAL", want: KindLicence},
	{name: "LEGAL.md", want: KindLicence},
	{name: "mit.txt", want: KindLicence},
	{name: "bsd", want: KindLicence},
	{name: "MIT-LICENSE", want: KindLicence},
	{name: "hppc-LICENSE-ASL.txt", want: KindLicence},
	{name: "apache-2.0.txt", want: KindLicence},

	// Extension that is itself a licence name, or digits: these were
	// the ones plan 2.4 says must count.
	{name: "LICENSE.MIT", want: KindLicence},
	{name: "LICENSE-APACHE", want: KindLicence},
	{name: "COPYING.LESSER", want: KindLicence},
	{name: "LICENSE.BSD-3-Clause", want: KindLicence},
	{name: "LICENSE.LGPL-2.1", want: KindLicence},
	{name: "LICENSE.MPL-2.0", want: KindLicence},
	{name: "GPL-3.0", want: KindLicence},
	{name: "AGPL-3.0", want: KindLicence},
	{name: "AGPL-3.0.txt", want: KindLicence},
	{name: "GNU-AGPL-3.0.txt", want: KindLicence},
	{name: "agpl.txt", want: KindLicence},
	{name: "algpl.txt", want: KindOther},
	{name: "LICENSE-2.0", want: KindLicence},
	{name: "LICENSE-2.0.1.txt", want: KindLicence},
	{name: "LICENSE-2.0.1", want: KindLicence},
	{name: "LICENSE.old", want: KindLicence},
	{name: "LICENSE.orig", want: KindLicence},
	{name: "vendor/foo/LICENSE", want: KindLicence},
	{name: "com.mit.thing.txt", want: KindOther},

	// A licence word with a version glued straight onto it, no dash or
	// dot between, and the NOTICE file an Apache project ships. Both
	// were never matched before, so the glibc COPYINGv2 and a NOTICE
	// holding an Apache notice were never text matched.
	{name: "COPYINGv2", want: KindLicence},
	{name: "COPYINGv3", want: KindLicence},
	{name: "copyingv2.txt", want: KindLicence},
	{name: "LICENSEv3", want: KindLicence},
	{name: "LICENCE2", want: KindLicence},
	{name: "COPYING2", want: KindLicence},
	{name: "LICENSE-MIT", want: KindLicence},
	{name: "LICENCE_APACHE", want: KindLicence},
	{name: "NOTICE", want: KindLicence},
	{name: "NOTICE.txt", want: KindLicence},
	{name: "NOTICE.md", want: KindLicence},
	{name: "NOTICES", want: KindLicence},
	{name: "NOTICES.txt", want: KindLicence},
	{name: "vendor/pkg/NOTICE", want: KindLicence},
	{name: "NOTICE.go", want: KindLicenceSource},
	{name: "NOTICE.java", want: KindLicenceSource},

	// Licence-named source code: SPDX lines only.
	{name: "license.go", want: KindLicenceSource},
	{name: "legal.go", want: KindLicenceSource},
	{name: "bsd_socket.c", want: KindLicenceSource},
	{name: "COPYING.py", want: KindLicenceSource},
	{name: "LICENSE.java", want: KindLicenceSource},
	{name: "mit.c", want: KindLicenceSource},
	{name: "LICENSE.tar.gz", want: KindLicenceSource},
	{name: "license.tcl", want: KindLicenceSource},
	{name: "license.vim", want: KindLicenceSource},
	{name: "license.doc", want: KindLicenceSource},
	{name: "internal/copyright/copyright_test.go", want: KindLicenceSource},
	{name: "syscall/flock_bsd.go", want: KindLicenceSource},
	{name: "net/interface_bsd_test.go", want: KindLicenceSource},

	// READMEs.
	{name: "README", want: KindReadme},
	{name: "readme", want: KindReadme},
	{name: "README.md", want: KindReadme},
	{name: "readme.txt", want: KindReadme},
	{name: "README.rst", want: KindReadme},
	{name: "README.markdown", want: KindReadme},
	{name: "Readme.html", want: KindReadme},
	{name: "README-linux", want: KindReadme},
	{name: "docs/README.md", want: KindReadme},

	// Everything else, including the Java names the two-dot rule was
	// made for, and README.go.
	{name: "org.apache.commons.lang.txt", want: KindOther},
	{name: "org.apache.lucene.codecs.Codec", want: KindOther},
	{name: "org.apache.lucene.analysis.TokenFilterFactory", want: KindOther},
	{name: "README.go", want: KindOther},
	{name: "readme.md.txt.go", want: KindOther},
	{name: "main.go", want: KindOther},
	{name: "plain.txt", want: KindOther},
	{name: "notes.md", want: KindOther},
	{name: "", want: KindOther},

	// Licence names seen in the wild whose extension is no one's: the
	// word before the first dot is a licence name, so these are licence
	// texts, unless the extension is a known code, data or binary one.
	{name: "LICENSE.docs", want: KindLicence},
	{name: "LICENSE.POSTGRESQL", want: KindLicence},
	{name: "LICENSE.libyaml", want: KindLicence},
	{name: "LICENSE.google", want: KindLicence},
	{name: "LICENSE.golden", want: KindLicence},
	{name: "license.yml", want: KindLicenceSource},
	{name: "license.json", want: KindLicenceSource},
	{name: "LICENSE.pdf", want: KindLicenceSource},
	{name: "copying.go", want: KindLicenceSource},
	{name: "license.key", want: KindLicenceSource},
	{name: "foo_bsd.xyz", want: KindLicenceSource},

	// Words that hold a licence word inside another word are not licence
	// files, glued suffix or not: the glued rule needs a version after
	// the licence word, at the start of the name.
	{name: "permits.txt", want: KindOther},
	{name: "mitochondria.txt", want: KindOther},
	{name: "licencehandler.txt", want: KindOther},
	{name: "noticehandler.txt.go", want: KindOther},
	{name: "submission.go", want: KindOther},
}

func TestKindOf(t *testing.T) {
	for _, tt := range kindTests {
		t.Run(tt.name, func(t *testing.T) {
			if got := KindOf(tt.name); got != tt.want {
				t.Errorf("KindOf(%q) = %v, want %v", tt.name, got, tt.want)
			}
			// IsLicenceFile must agree with the kind.
			if got := IsLicenceFile(tt.name); got != (tt.want == KindLicence) {
				t.Errorf("IsLicenceFile(%q) = %v, want kind %v", tt.name, got, tt.want)
			}
		})
	}
}

// TestKindOfNamesCount checks the table is big enough to be worth its
// keep.
func TestKindOfNamesCount(t *testing.T) {
	const min = 40
	if len(kindTests) < min {
		t.Fatalf("kind table has %d names, want at least %d", len(kindTests), min)
	}
}

// TestFileKindString checks the kind names.
func TestFileKindString(t *testing.T) {
	tests := []struct {
		kind FileKind
		want string
	}{
		{KindOther, "other"},
		{KindLicence, "licence"},
		{KindLicenceSource, "licence-source"},
		{KindReadme, "readme"},
	}
	for _, tt := range tests {
		if got := tt.kind.String(); got != tt.want {
			t.Errorf("FileKind(%d).String() = %q, want %q", tt.kind, got, tt.want)
		}
	}
}
