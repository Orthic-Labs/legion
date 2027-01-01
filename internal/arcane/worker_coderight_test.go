package arcane

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptureCandidateChecksCommittedAndDirtyPaths(t *testing.T) {
	d := t.TempDir()
	makeIsolationRepo(t, d, "base")
	base, err := git(d, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"owned.txt", "outside.txt"} {
		if err := os.WriteFile(filepath.Join(d, name), []byte("candidate"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, d, "add", "outside.txt")
	runGit(t, d, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-m", "candidate")
	if _, err := CaptureCandidate(d, base, []string{"owned.txt"}); err == nil || !strings.Contains(err.Error(), "outside declared scope") {
		t.Fatalf("committed out-of-scope change admitted: %v", err)
	}
	c, err := CaptureCandidate(d, base, []string{"owned.txt", "outside.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.Files, ",") != "outside.txt,owned.txt" {
		t.Fatalf("scope %v", c.Files)
	}
}
