package research

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const patchKey = "01234567890123456789012345678901"

const twoHunkDiff = "--- a/draft.md\n+++ b/draft.md\n@@ -1 +1 @@\n-a\n+A\n@@ -5 +5 @@\n-e\n+E\n"

// signedReceipt writes a receipt the way issue-patch would, but with the limits the test chooses.
func signedReceipt(t *testing.T, dir, draft, runID string, hunks, hunkBytes float64) string {
	t.Helper()
	dp, err := filepath.EvalSymlinks(draft)
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(draft)
	if err != nil {
		t.Fatal(err)
	}
	r := map[string]any{"receipt_version": float64(3), "issued_by": issuer, "assurance": assurance, "issued_at": "2026-12-22T00:00:00Z", "run_id": runID, "stage": "patch", "allowed_tools": []string{"Read", "Edit"}, "sourced_draft_path": dp, "sourced_draft_sha256": digest(src), "max_hunks": hunks, "max_hunk_bytes": hunkBytes}
	r["signature"] = sign(r, []byte(patchKey))
	return writeJSON(t, dir, "receipt-"+runID+".json", r)
}

func TestApplyPatchUsesTheReceiptsSignedBounds(t *testing.T) {
	dir := t.TempDir()
	draft := writeTemp(t, dir, "draft.md", "a\nb\nc\nd\ne\n")
	key := writeTemp(t, dir, "key.bin", patchKey)
	diff := writeTemp(t, dir, "change.diff", twoHunkDiff)

	tight := signedReceipt(t, dir, draft, "run-1", 1, 4096)
	res, err := Run(Options{Step: "apply-patch", Draft: draft, KeyFile: key, Receipt: tight, Diff: diff, RunID: "run-1"})
	if err == nil || err.Code != 4 || !strings.Contains(err.Message, "hunks") {
		t.Fatalf("a receipt with max_hunks 1 must reject a two-hunk diff: %v %v", res, err)
	}
	if b, _ := os.ReadFile(draft); string(b) != "a\nb\nc\nd\ne\n" {
		t.Fatalf("a rejected patch must not touch the draft: %q", b)
	}

	roomy := signedReceipt(t, dir, draft, "run-2", 2, 4096)
	res, err = Run(Options{Step: "apply-patch", Draft: draft, KeyFile: key, Receipt: roomy, Diff: diff, RunID: "run-2"})
	if err != nil || res["status"] != "ok" || dig(res, "result", "applied_hunks") != 2 {
		t.Fatalf("positive control: max_hunks 2 accepts the same diff: %v %v", res, err)
	}
	if b, _ := os.ReadFile(draft); string(b) != "A\nb\nc\nd\nE\n" {
		t.Fatalf("draft after patch = %q", b)
	}
}

func TestApplyPatchRejectsAWrongRunIDWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	draft := writeTemp(t, dir, "draft.md", "a\nb\nc\nd\ne\n")
	key := writeTemp(t, dir, "key.bin", patchKey)
	diff := writeTemp(t, dir, "change.diff", twoHunkDiff)
	receipt := signedReceipt(t, dir, draft, "run-1", 8, 4096)
	_, err := Run(Options{Step: "apply-patch", Draft: draft, KeyFile: key, Receipt: receipt, Diff: diff, RunID: "run-other"})
	if err == nil || err.Code != 4 {
		t.Fatalf("a receipt for another run must be refused: %v", err)
	}
	if b, _ := os.ReadFile(draft); string(b) != "a\nb\nc\nd\ne\n" {
		t.Fatalf("a refused patch must not touch the draft: %q", b)
	}
}

func TestApplyPatchHonoursTheByteBound(t *testing.T) {
	dir := t.TempDir()
	draft := writeTemp(t, dir, "draft.md", "a\nb\n")
	key := writeTemp(t, dir, "key.bin", patchKey)
	diff := writeTemp(t, dir, "change.diff", "--- a/draft.md\n+++ b/draft.md\n@@ -1 +1 @@\n-a\n+a long replacement line for the draft\n")
	small := signedReceipt(t, dir, draft, "run-1", 8, 10)
	if _, err := Run(Options{Step: "apply-patch", Draft: draft, KeyFile: key, Receipt: small, Diff: diff, RunID: "run-1"}); err == nil || !strings.Contains(err.Message, "too large") {
		t.Fatalf("a receipt with max_hunk_bytes 10 must reject a larger hunk: %v", err)
	}
	big := signedReceipt(t, dir, draft, "run-2", 8, 4096)
	if _, err := Run(Options{Step: "apply-patch", Draft: draft, KeyFile: key, Receipt: big, Diff: diff, RunID: "run-2"}); err != nil {
		t.Fatalf("positive control: the same hunk fits a 4096 byte bound: %v", err)
	}
}

func TestIssuePatchRunIDAndCanonicalDraftPath(t *testing.T) {
	dir := t.TempDir()
	draft := writeTemp(t, dir, "draft.md", "a\nb\nc\nd\ne\n")
	key := writeTemp(t, dir, "key.bin", patchKey)
	for _, bad := range []string{"two words", "tab\tsep", " lead", "trail ", "new\nline"} {
		_, err := Run(Options{Step: "issue-patch", Draft: draft, KeyFile: key, Out: filepath.Join(dir, "r.json"), RunID: bad})
		if err == nil || err.Code != 4 {
			t.Errorf("run id %q must be refused", bad)
		}
	}
	issued, err := Run(Options{Step: "issue-patch", Draft: draft, KeyFile: key, Out: filepath.Join(dir, "receipt.json"), RunID: "run-ok"})
	if err != nil || issued["status"] != "ok" {
		t.Fatalf("positive control: a plain run id must be accepted: %v %v", issued, err)
	}
	diff := writeTemp(t, dir, "change.diff", twoHunkDiff)
	applied, err := Run(Options{Step: "apply-patch", Draft: draft, KeyFile: key, Receipt: filepath.Join(dir, "receipt.json"), Diff: diff, RunID: "run-ok"})
	if err != nil {
		t.Fatal(err)
	}
	if dig(applied, "result", "draft_path") != dig(issued, "result", "draft_path") {
		t.Fatalf("apply-patch must report the canonical draft path issue-patch reported: %v vs %v", dig(applied, "result", "draft_path"), dig(issued, "result", "draft_path"))
	}
}
