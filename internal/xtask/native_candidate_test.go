package xtask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRejectLinkedCandidateManifest(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "elsewhere.json")
	if err := os.WriteFile(target, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b", "c"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(target, filepath.Join(dir, "candidate.json")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := VerifyNativeCandidate(dir, CandidateExpectation{}); err == nil || !strings.Contains(err.Error(), "unsafe candidate entry") {
		t.Fatalf("expected symlink rejection, got %v", err)
	}
}
