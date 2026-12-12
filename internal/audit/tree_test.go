package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
)

const (
	sha1OID     = "1111111111111111111111111111111111111111"
	sha1Letters = "abcdef0123456789abcdef0123456789abcdef01"
	sha256OID   = "2222222222222222222222222222222222222222222222222222222222222222"
)

func rec(mode, kind, oid, path string) string {
	return mode + " " + kind + " " + oid + "\t" + path + "\x00"
}

func TestParseTreeAccepts(t *testing.T) {
	data := rec("100644", "blob", sha1OID, "README.md") +
		rec("100755", "blob", sha1OID, "bin/run\tx\ny") +
		rec("120000", "blob", sha1OID, "link") +
		rec("160000", "commit", sha1OID, "vendor/sub")
	got, err := ParseTree([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Paths, []string{"README.md", "bin/run\tx\ny"}) || !slices.Equal(got.Links, []string{"link"}) || !slices.Equal(got.Submodules, []string{"vendor/sub"}) {
		t.Fatalf("got %+v", got)
	}
	sum := sha256.Sum256([]byte(data))
	if got.Digest != hex.EncodeToString(sum[:]) {
		t.Fatalf("digest %s", got.Digest)
	}
	if got.OIDWidth != 40 {
		t.Fatalf("OIDWidth = %d, want 40", got.OIDWidth)
	}
	wide, err := ParseTree([]byte(rec("100644", "blob", sha256OID, "a")))
	if err != nil {
		t.Fatal(err)
	}
	if wide.OIDWidth != 64 {
		t.Fatalf("OIDWidth = %d, want 64", wide.OIDWidth)
	}
	if _, err := ParseTree([]byte(rec("100644", "blob", sha1Letters, "a"))); err != nil {
		t.Fatal(err)
	}
}

func TestParseTreeEmpty(t *testing.T) {
	got, err := ParseTree(nil)
	empty := sha256.Sum256(nil)
	if err != nil || got.OIDWidth != 0 || len(got.Paths)+len(got.Links)+len(got.Submodules) != 0 || got.Digest != hex.EncodeToString(empty[:]) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseTreeRejects(t *testing.T) {
	cases := map[string]string{
		"truncated":      strings.TrimSuffix(rec("100644", "blob", sha1OID, "a"), "\x00"),
		"missing tab":    "100644 blob " + sha1OID + " a\x00",
		"short header":   "100644 blob\ta\x00",
		"bad mode":       rec("100664", "blob", sha1OID, "a"),
		"tree mode":      rec("040000", "tree", sha1OID, "d"),
		"kind mismatch":  rec("100644", "commit", sha1OID, "a"),
		"submodule blob": rec("160000", "blob", sha1OID, "s"),
		"uppercase oid":  rec("100644", "blob", strings.ToUpper(sha1Letters), "a"),
		"short oid":      rec("100644", "blob", sha1OID[:39], "a"),
		"mixed schemes":  rec("100644", "blob", sha1OID, "a") + rec("100644", "blob", sha256OID, "b"),
		"invalid utf8":   rec("100644", "blob", sha1OID, "\xff"),
		"empty path":     rec("100644", "blob", sha1OID, ""),
		"double slash":   rec("100644", "blob", sha1OID, "a//b"),
		"leading slash":  rec("100644", "blob", sha1OID, "/a"),
		"trailing slash": rec("100644", "blob", sha1OID, "a/"),
		"dot part":       rec("100644", "blob", sha1OID, "./a"),
		"dotdot part":    rec("100644", "blob", sha1OID, "a/../b"),
		"duplicate":      rec("100644", "blob", sha1OID, "a") + rec("100644", "blob", sha1OID, "a"),
		"cross list dup": rec("120000", "blob", sha1OID, "x") + rec("100644", "blob", sha1OID, "x"),
		"file dir clash": rec("100644", "blob", sha1OID, "a") + rec("100644", "blob", sha1OID, "a/b"),
	}
	for name, data := range cases {
		if _, err := ParseTree([]byte(data)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
