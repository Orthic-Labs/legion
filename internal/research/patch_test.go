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
