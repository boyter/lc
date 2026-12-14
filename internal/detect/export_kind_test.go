// SPDX-License-Identifier: AGPL-3.0-only

// This file is in the external test package on purpose: it checks that
// processor.KindOf, the public kind rule (plan 4.7), is the engine's own
// rule and not a copy. package detect cannot import processor (the
// processor package imports this one), so the check lives here.
package detect_test

import (
	"testing"

	"github.com/boyter/lc/v2/internal/detect"
	"github.com/boyter/lc/v2/processor"
)

// kindNames are the names kindTests in filekind_test.go covers. They are
// listed again rather than imported because that table is unexported and
// this file is in another package; only the names are repeated, no
// expectations, so the check is agreement with the engine, not a second
// opinion about the rule.
var kindNames = []string{
	"LICENSE", "license", "Licence", "LICENSE.txt", "LICENSE.md",
	"LICENSE.markdown", "license.rst", "LICENSE.text", "COPYING.html",
	"COPYING.htm", "LICENSE.adoc", "COPYING", "COPYLEFT", "COPYRIGHT",
	"copyright.txt", "LICENSES", "LICENCES.md", "UNLICENSE", "LEGAL",
	"LEGAL.md", "mit.txt", "bsd", "MIT-LICENSE", "hppc-LICENSE-ASL.txt",
	"apache-2.0.txt", "LICENSE.MIT", "LICENSE-APACHE", "COPYING.LESSER",
	"LICENSE.BSD-3-Clause", "LICENSE.LGPL-2.1", "LICENSE.MPL-2.0",
	"GPL-3.0", "AGPL-3.0", "AGPL-3.0.txt", "GNU-AGPL-3.0.txt",
	"agpl.txt", "algpl.txt", "LICENSE-2.0", "LICENSE-2.0.1.txt",
	"LICENSE-2.0.1", "LICENSE.old", "LICENSE.orig", "vendor/foo/LICENSE",
	"com.mit.thing.txt", "COPYINGv2", "COPYINGv3", "copyingv2.txt",
	"LICENSEv3", "LICENCE2", "COPYING2", "LICENSE-MIT", "LICENCE_APACHE",
	"NOTICE", "NOTICE.txt", "NOTICE.md", "NOTICES", "NOTICES.txt",
	"vendor/pkg/NOTICE", "NOTICE.go", "NOTICE.java", "license.go",
	"legal.go", "bsd_socket.c", "COPYING.py", "LICENSE.java", "mit.c",
	"LICENSE.tar.gz", "license.tcl", "license.vim", "license.doc",
	"internal/copyright/copyright_test.go", "syscall/flock_bsd.go",
	"net/interface_bsd_test.go", "README", "readme", "README.md",
	"readme.txt", "README.rst", "README.markdown", "Readme.html",
	"README-linux", "docs/README.md", "org.apache.commons.lang.txt",
	"org.apache.lucene.codecs.Codec",
	"org.apache.lucene.analysis.TokenFilterFactory", "README.go",
	"readme.md.txt.go", "main.go", "plain.txt", "notes.md", "",
	"LICENSE.docs", "LICENSE.POSTGRESQL", "LICENSE.libyaml",
	"LICENSE.google", "LICENSE.golden", "license.yml", "license.json",
	"LICENSE.pdf", "copying.go", "license.key", "foo_bsd.xyz",
	"permits.txt", "mitochondria.txt", "licencehandler.txt",
	"noticehandler.txt.go", "submission.go",
}

// TestPublicKindOfAgreesWithDetect checks every name has the same kind
// through the public package and in the engine, so a caller deciding
// what to store or mark unseen gets the rule lc detects by.
func TestPublicKindOfAgreesWithDetect(t *testing.T) {
	if len(kindNames) < 100 {
		t.Fatalf("name list has %d names, want at least 100: it is meant to cover kindTests", len(kindNames))
	}
	for _, name := range kindNames {
		if got, want := processor.KindOf(name), detect.KindOf(name); got != want {
			t.Errorf("KindOf(%q) = %v, detect.KindOf = %v", name, got, want)
		}
	}
}
