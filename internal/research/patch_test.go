package research

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestApplyUnifiedRejectsMultiFileAndBadCounts(t *testing.T) {
	if _, _, err := applyUnified("a\nb\n", "diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1,1 +1,2 @@\n-a\n+b\n"); err == nil {
		t.Fatal("expected hunk count rejection")
	}
	if _, _, err := applyUnified("a\nb\n", "diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1,1 +1,1 @@\n-a\n+a\ndiff --git a/b b/b\n"); err == nil {
		t.Fatal("expected multifile rejection")
	}
}

func TestReceiptValidRejectsScopeAndTamper(t *testing.T) {
	source := []byte("draft\n")
	key := []byte("01234567890123456789012345678901")
	h := sha256.Sum256(source)
	hash := hex.EncodeToString(h[:])
	r := map[string]any{"receipt_version": float64(3), "issued_by": issuer, "assurance": assurance, "issued_at": "now", "run_id": "r", "stage": "patch", "allowed_tools": []string{"Read", "Edit"}, "sourced_draft_path": "draft", "sourced_draft_sha256": hash, "max_hunks": float64(8), "max_hunk_bytes": float64(4096)}
	r["signature"] = sign(r, key)
	if err := receiptValid(r, "r", "other", source, key); err == nil {
		t.Fatal("expected path binding rejection")
	}
	r["sourced_draft_path"] = "draft"
	r["max_hunks"] = float64(9)
	r["signature"] = sign(r, key)
	if err := receiptValid(r, "r", "draft", source, key); err == nil {
		t.Fatal("expected hunk bound rejection")
	}
}

func TestUnifiedHunkCoordinates(t *testing.T) {
	const header = "--- a/draft\n+++ b/draft\n"
	for _, tc := range []struct {
		src, diff, want string
		hunks           int
	}{
		{"", "@@ -0,0 +1 @@\n+first\n", "first\n", 1},
		{"a\nb\nc\n", "@@ -1 +1,2 @@\n-a\n+A\n+x\n@@ -3 +4,0 @@\n-c\n", "", 0},
		{"a\nb\nc\n", "@@ -1 +1,2 @@\n-a\n+A\n+x\n@@ -3 +3,0 @@\n-c\n", "A\nx\nb\n", 2},
		{"a\nb\nc\n", "@@ -1 +0,0 @@\n-a\n@@ -3 +2,2 @@\n-c\n+C\n+d\n", "b\nC\nd\n", 2},
		{"a\n", "@@ -1 +1 @@\n-a\n+A\n@@ -1 +1 @@\n-a\n+B\n", "", 0},
		{"a\n", "@@ -18446744073709551617 +1 @@\n-a\n+A\n", "", 0},
		{"a\n", "--- a/other\n+++ b/other\n@@ -1 +1 @@\n-a\n+A\n", "", 0},
		{"-- x\n", "@@ -1 +1 @@\n--- x\n+++ x\n", "++ x\n", 1},
	} {
		got, n, err := applyUnified(tc.src, header+tc.diff)
		if (err == nil) != (tc.hunks != 0) || n != tc.hunks || got != tc.want {
			t.Errorf("diff %q: got %q (%d hunks), err=%v", tc.diff, got, n, err)
		}
	}
}
