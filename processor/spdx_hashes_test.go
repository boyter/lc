// SPDX-License-Identifier: AGPL-3.0-only

package processor

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// testHashes returns the MD5, SHA-1 and SHA-256 of content in lower-
// case hex.
func testHashes(content []byte) (string, string, string) {
	m := md5.Sum(content)
	s1 := sha1.Sum(content)
	s2 := sha256.Sum256(content)
	return hex.EncodeToString(m[:]), hex.EncodeToString(s1[:]), hex.EncodeToString(s2[:])
}

// TestScanHashesWholeFile checks the hashes cover the WHOLE file even
// when detection was cut short by MaxSize: the file here is three times
// the limit, so a scanner that only hashed what detection read would
// hash 100 bytes and not the rest.
func TestScanHashesWholeFile(t *testing.T) {
	const maxSize = 100
	content := bytes.Repeat([]byte("x"), maxSize*3+7)
	dir := t.TempDir()
	path := scanFile(t, dir, "big.txt", content)

	scanner := &Scanner{Options: Options{Paths: []string{dir}, MaxSize: maxSize, Hashes: true}, detector: testDetector()}
	got, err := scanResults(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	r := got[path]
	if !r.Truncated {
		t.Errorf("big.txt = %+v, want Truncated", r)
	}
	wantMD5, wantSHA1, wantSHA256 := testHashes(content)
	if r.MD5 != wantMD5 {
		t.Errorf("big.txt MD5 = %q, want the hash of the whole file %q", r.MD5, wantMD5)
	}
	if r.SHA1 != wantSHA1 {
		t.Errorf("big.txt SHA1 = %q, want the hash of the whole file %q", r.SHA1, wantSHA1)
	}
	if r.SHA256 != wantSHA256 {
		t.Errorf("big.txt SHA256 = %q, want the hash of the whole file %q", r.SHA256, wantSHA256)
	}
}

// TestScanHashesBinaryFile checks binary files are hashed too, even
// though detection skips them.
func TestScanHashesBinaryFile(t *testing.T) {
	content := append([]byte{0, 1, 2, 0}, bytes.Repeat([]byte("MIT"), 50)...)
	dir := t.TempDir()
	path := scanFile(t, dir, "bin.dat", content)

	scanner := &Scanner{Options: Options{Paths: []string{dir}, Hashes: true}, detector: testDetector()}
	got, err := scanResults(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	r := got[path]
	if !r.Binary {
		t.Errorf("bin.dat = %+v, want Binary", r)
	}
	wantMD5, wantSHA1, wantSHA256 := testHashes(content)
	if r.MD5 != wantMD5 || r.SHA1 != wantSHA1 || r.SHA256 != wantSHA256 {
		t.Errorf("bin.dat hashes = %q %q %q, want %q %q %q", r.MD5, r.SHA1, r.SHA256, wantMD5, wantSHA1, wantSHA256)
	}
}

// TestScanHashesExactSize checks a file exactly at the limit and a file
// one byte over it both get the hash of the whole file.
func TestScanHashesExactSize(t *testing.T) {
	const maxSize = 50
	dir := t.TempDir()
	exact := scanFile(t, dir, "exact.txt", bytes.Repeat([]byte("a"), maxSize))
	over := scanFile(t, dir, "over.txt", bytes.Repeat([]byte("b"), maxSize+1))

	scanner := &Scanner{Options: Options{Paths: []string{dir}, MaxSize: maxSize, Hashes: true}, detector: testDetector()}
	got, err := scanResults(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	_, wExact, _ := testHashes(bytes.Repeat([]byte("a"), maxSize))
	_, wOver, _ := testHashes(bytes.Repeat([]byte("b"), maxSize+1))
	if r := got[exact]; r.Truncated || r.SHA1 != wExact {
		t.Errorf("exact.txt = %+v, want the whole file hashed %q", r, wExact)
	}
	if r := got[over]; !r.Truncated || r.SHA1 != wOver {
		t.Errorf("over.txt = %+v, want Truncated with the whole file hashed %q", r, wOver)
	}
}

// TestScanHashesOff checks the hashes are empty unless asked for.
func TestScanHashesOff(t *testing.T) {
	dir := t.TempDir()
	path := scanFile(t, dir, "a.txt", []byte("nothing to see"))

	scanner := &Scanner{Options: Options{Paths: []string{dir}}, detector: testDetector()}
	got, err := scanResults(t, scanner)
	if err != nil {
		t.Fatal(err)
	}
	r := got[path]
	if r.MD5 != "" || r.SHA1 != "" || r.SHA256 != "" {
		t.Errorf("a.txt hashes = %q %q %q, want empty with Hashes off", r.MD5, r.SHA1, r.SHA256)
	}
}
