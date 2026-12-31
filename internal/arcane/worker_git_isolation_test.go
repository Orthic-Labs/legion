package arcane

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitHelpersIgnoreInheritedOwnerEnvironment(t *testing.T) {
	owner := t.TempDir()
	scratch := t.TempDir()
	makeIsolationRepo(t, owner, "owner")
	makeIsolationRepo(t, scratch, "scratch")
	want, err := git(scratch, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	ownerDir := filepath.Join(owner, ".git")
	t.Setenv("GIT_DIR", ownerDir)
	t.Setenv("GIT_WORK_TREE", owner)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(owner, ".git", "index"))
	got, err := git(scratch, "rev-parse", "HEAD")
	if err != nil || got != want {
		t.Fatalf("git escaped owner repo: got %q want %q err=%v", got, want, err)
	}
	bytes, err := gitBytes(scratch, "rev-parse", "HEAD")
	if err != nil || strings.TrimSpace(string(bytes)) != want {
		t.Fatalf("gitBytes escaped owner repo: got %q want %q err=%v", bytes, want, err)
	}
	if err := runFixed(context.Background(), scratch, "git", "rev-parse", "HEAD"); err != nil {
		t.Fatalf("runFixed escaped owner repo: %v", err)
	}
	if _, err := runFixedInput(context.Background(), scratch, "offline\n", "git", "cat-file", "-e", want+"^{commit}"); err != nil {
		t.Fatalf("runFixedInput escaped owner repo: %v", err)
	}
}

func makeIsolationRepo(t *testing.T, dir, label string) {
	t.Helper()
	runGit(t, dir, "init")
	if err := os.WriteFile(filepath.Join(dir, "value.txt"), []byte(label), 0600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-m", label)
}
