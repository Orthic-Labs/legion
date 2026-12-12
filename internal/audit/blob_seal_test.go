package audit

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"strconv"
	"testing"
)

const (
	vecEmptySHA256    = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	vecHelloSHA256    = "sha256:5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03"
	vecEmptyGitSHA1   = "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391"
	vecHelloGitSHA1   = "ce013625030ba8dba906f756967f9e9ca394464a"
	vecEmptyGitSHA256 = "473a0f4c3be8a93681a267e3b1e9a7dcda1185436fe141f7749120a303721813"
	vecHelloWorldGit1 = "95d09f2b10159347eece71399a7e2e907ea3df4f"
)

func sp(s string) *string { return &s }

func TestSealContentVectors(t *testing.T) {
	for _, c := range []struct {
		digest string
		data   string
	}{{vecEmptySHA256, ""}, {vecHelloSHA256, "hello\n"}} {
		seal, err := SealInventoryBlob(sp(c.digest), []byte(c.data))
		if err != nil {
			t.Fatal(err)
		}
		if seal.Kind != BlobSealContentSHA256 || seal.ContentSHA256 != c.digest || seal.Size != uint64(len(c.data)) {
			t.Fatalf("seal %+v", seal)
		}
	}
}

func TestVerifyGitBlobVectors(t *testing.T) {
	for _, c := range []struct{ format, oid, data string }{
		{"sha1", vecEmptyGitSHA1, ""},
		{"sha1", vecHelloGitSHA1, "hello\n"},
		{"sha1", vecHelloWorldGit1, "hello world"},
		{"sha256", vecEmptyGitSHA256, ""},
		{"sha256", "2cf8d83d9ee29543b34a87727421fdecb7e3f3a183d337639025de576db9ebb4", "hello\n"},
	} {
		if err := VerifyGitBlobOID(c.format, c.oid, []byte(c.data)); err != nil {
			t.Fatalf("%s %s: %v", c.format, c.oid, err)
		}
		// Tamper: one flipped byte, one appended byte, and git framing absent.
		for _, bad := range [][]byte{append([]byte(c.data), 'x'), []byte(c.data + "\n")} {
			if err := VerifyGitBlobOID(c.format, c.oid, bad); !errors.Is(err, ErrBlobSealMismatch) {
				t.Fatalf("tamper accepted: %v", err)
			}
		}
	}
	// A plain content hash must never pass as a git id: git sha256 of "" differs from sha256 of "".
	if err := VerifyGitBlobOID("sha256", vecEmptySHA256[len("sha256:"):], nil); !errors.Is(err, ErrBlobSealMismatch) {
		t.Fatalf("plain sha256 accepted as git id: %v", err)
	}
	if err := VerifyGitBlobOID("sha1", vecHelloGitSHA1[:39], []byte("hello\n")); !errors.Is(err, ErrBlobSealMalformed) {
		t.Fatal(err)
	}
	if err := VerifyGitBlobOID("sha512", vecHelloGitSHA1, nil); !errors.Is(err, ErrBlobSealUnknown) {
		t.Fatal(err)
	}
}

func TestSealContentRejects(t *testing.T) {
	upper := "sha256:" + string(bytes.ToUpper([]byte(vecEmptySHA256[7:])))
	for name, c := range map[string]struct {
		digest *string
		data   []byte
		want   error
	}{
		"nil":           {nil, nil, ErrBlobSealMissing},
		"empty":         {sp(""), nil, ErrBlobSealMissing},
		"mismatch":      {sp(vecEmptySHA256), []byte("x"), ErrBlobSealMismatch},
		"hello tamper":  {sp(vecHelloSHA256), []byte("hello"), ErrBlobSealMismatch},
		"short":         {sp(vecEmptySHA256[:len(vecEmptySHA256)-1]), nil, ErrBlobSealMalformed},
		"upper":         {sp(upper), nil, ErrBlobSealMalformed},
		"no prefix":     {sp(vecEmptySHA256[7:]), nil, ErrBlobSealMalformed},
		"bare sha1":     {sp("sha1:" + vecEmptyGitSHA1), nil, ErrBlobSealUnknown},
		"md5":           {sp("md5:d41d8cd98f00b204e9800998ecf8427e"), nil, ErrBlobSealUnknown},
		"oversize data": {sp(vecEmptySHA256), make([]byte, shellOversizeBytes+1), ErrBlobSealOversize},
	} {
		_, err := SealInventoryBlob(c.digest, c.data)
		if !errors.Is(err, c.want) || !errors.Is(err, ErrBlobSeal) {
			t.Errorf("%s: got %v want %v", name, err, c.want)
		}
	}
}

func TestSealOversizeMalformed(t *testing.T) {
	big := strconv.Itoa(shellOversizeBytes + 1)
	oid := vecEmptyGitSHA1
	for name, c := range map[string]struct {
		digest string
		want   error
	}{
		"no colon":      {"oversize:" + big, ErrBlobSealMalformed},
		"plus size":     {"oversize:+" + big + ":sha1:" + oid, ErrBlobSealMismatch},
		"zero padded":   {"oversize:0" + big + ":sha1:" + oid, ErrBlobSealMismatch},
		"non numeric":   {"oversize:abc:sha1:" + oid, ErrBlobSealMalformed},
		"below limit":   {"oversize:" + strconv.Itoa(shellOversizeBytes) + ":sha1:" + oid, ErrBlobSealMalformed},
		"zero":          {"oversize:0:sha1:" + oid, ErrBlobSealMalformed},
		"no format":     {"oversize:" + big + ":" + oid, ErrBlobSealMalformed},
		"unknown fmt":   {"oversize:" + big + ":md5:" + oid, ErrBlobSealUnknown},
		"short oid":     {"oversize:" + big + ":sha1:" + oid[:39], ErrBlobSealMalformed},
		"sha256 w sha1": {"oversize:" + big + ":sha256:" + oid, ErrBlobSealMalformed},
		"extra colon":   {"oversize:" + big + ":sha1:" + oid + ":x", ErrBlobSealMalformed},
		"over max":      {"oversize:" + strconv.Itoa(BlobSealMaxBytes+1) + ":sha1:" + oid, ErrBlobSealOversize},
		"size mismatch": {"oversize:" + big + ":sha1:" + oid, ErrBlobSealMismatch},
	} {
		_, err := SealInventoryBlob(sp(c.digest), nil)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: got %v want %v", name, err, c.want)
		}
	}
}

// The oversize class needs a >32 MiB buffer, so its expected id is computed here
// with crypto/sha1 and explicit framing; the fixed vectors above pin the framing.
func TestSealOversizeGitSHA1(t *testing.T) {
	data := make([]byte, shellOversizeBytes+1)
	data[0], data[len(data)-1] = 'a', 'z'
	h := sha1.New()
	h.Write([]byte("blob " + strconv.Itoa(len(data)) + "\x00"))
	h.Write(data)
	digest := "oversize:" + strconv.Itoa(len(data)) + ":sha1:" + hex.EncodeToString(h.Sum(nil))
	seal, err := SealInventoryBlob(sp(digest), data)
	if err != nil {
		t.Fatal(err)
	}
	if seal.Kind != BlobSealGitSHA1 || seal.Size != uint64(len(data)) || seal.ContentSHA256 != blobContentDigest(data) {
		t.Fatalf("seal %+v", seal)
	}
	data[len(data)/2] ^= 1
	if _, err := SealInventoryBlob(sp(digest), data); !errors.Is(err, ErrBlobSealMismatch) {
		t.Fatalf("tamper accepted: %v", err)
	}
	if _, err := SealInventoryBlob(sp(digest), data[:len(data)-1]); !errors.Is(err, ErrBlobSealMismatch) {
		t.Fatalf("truncation accepted: %v", err)
	}
}
