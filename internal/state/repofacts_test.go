package state

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRepoFactsAreWhatGitPrints(t *testing.T) {
	base := t.TempDir()
	git := func(dir string, args ...string) (string, bool) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.Output()
		return string(out), err == nil
	}
	repo := filepath.Join(base, "a repo")
	tree := filepath.Join(base, "tree")
	bare := filepath.Join(base, "bare")
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"commit", "-q", "--allow-empty", "-m", "start"}, {"worktree", "add", "-q", tree}, {"init", "-q", "--bare", bare}} {
		if _, ok := git(repo, args...); !ok {
			t.Fatalf("git %v failed", args)
		}
	}
	questions := [][]string{
		{"--show-toplevel"}, {"--absolute-git-dir"}, {"--is-inside-work-tree"}, {"--path-format=absolute", "--git-common-dir"},
		{"--path-format=absolute", "--git-path", "index"}, {"--path-format=absolute", "--show-toplevel", "--git-common-dir"},
	}
	check := func(dir string, inRepo bool) {
		t.Helper()
		for _, q := range questions {
			args := append([]string{"rev-parse"}, q...)
			want, _ := git(dir, args...)
			got, known := RepoFact(context.Background(), dir, args)
			if known != inRepo || (known && got != want) {
				t.Errorf("%s %v: got %q %v, git prints %q", dir, q, got, known, want)
			}
		}
	}
	for range 2 { // asked, then remembered
		check(repo, true)
		check(filepath.Join(repo, "sub"), true)
		check(tree, true)
		check(bare, false)
		check(filepath.Join(repo, ".git"), false)
	}
	if _, known := RepoFact(context.Background(), repo, []string{"rev-parse", "HEAD"}); known {
		t.Error("a commit is not a fact that stays")
	}
	// A repository that is gone, or replaced, is asked about again.
	if err := os.RemoveAll(filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}
	check(repo, false)
}
