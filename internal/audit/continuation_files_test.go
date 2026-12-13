package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestContinuationFileHashesAndCompleteCheck(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "plan.json"), []byte("plan"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ignored.txt"), []byte("ignored"), 0600); err != nil {
		t.Fatal(err)
	}
	hashes, err := ContinuationFileHashes(root, true)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("plan"))
	if hashes["plan.json"] != hex.EncodeToString(sum[:]) || len(hashes) != 1 {
		t.Fatalf("unexpected hashes: %#v", hashes)
	}
	want := map[string]any{"plan.json": hashes["plan.json"]}
	if err := checkContinuationFiles(root, true, want); err != nil {
		t.Fatal(err)
	}
	want["missing"] = hashes["plan.json"]
	if err := checkContinuationFiles(root, true, want); err == nil {
		t.Fatal("expected complete-map mismatch")
	}
}

func TestContinuationFileHashesRejectsSelectedSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	link := filepath.Join(root, "plan.json")
	if err := os.WriteFile(target, []byte("target"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := ContinuationFileHashes(root, true); err == nil {
		t.Fatal("expected symlink rejection")
	}
}
