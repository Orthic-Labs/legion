package hooks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// A run request made from a linked worktree is judged on that worktree's
// commit, not on the session checkout's.
func TestLiveRunProjectFollowsACdIntoALinkedWorktree(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	main := filepath.Join(root, "main")
	wt := filepath.Join(root, "wt")
	if err := os.Mkdir(main, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, main, "init", "-q", "-b", "main")
	runGit(t, main, "commit", "-q", "--allow-empty", "-m", "one")
	runGit(t, main, "worktree", "add", "-q", "-b", "feat", wt)
	runGit(t, wt, "commit", "-q", "--allow-empty", "-m", "two")

	same := func(a, b string) bool { return hgSameDir(a, b) }
	cmdIn := func(command string) string {
		env := Envelope{ProjectRoot: main, Cwd: main}
		return liveRunProject(ctx, env, ParseShellEntries(command))
	}
	if got := cmdIn("gate build . --workspace root"); !same(got, main) {
		t.Fatalf("no cd: project = %q, want %q", got, main)
	}
	got := cmdIn("cd " + wt + " && gate build . --workspace root")
	if !same(got, wt) {
		t.Fatalf("cd into the worktree: project = %q, want %q", got, wt)
	}
	mainID, err := readLiveRunIdentity(ctx, main)
	if err != nil {
		t.Fatal(err)
	}
	wtID, err := readLiveRunIdentity(ctx, got)
	if err != nil {
		t.Fatal(err)
	}
	if mainID.commit == wtID.commit {
		t.Fatal("the worktree and main checkout must have different commits")
	}
	if mainID.repoKey != wtID.repoKey {
		t.Fatalf("worktree and main must share one repo key: %q vs %q", mainID.repoKey, wtID.repoKey)
	}
}

func TestDriveCDKeepsWindowsSeparatorsWithoutChangingShellEscapes(t *testing.T) {
	for command, want := range map[string]string{
		`cd D:\scratch\linked && gate build . --workspace root`:       `D:\scratch\linked`,
		`cd d:\ && gate build . --workspace root`:                     `d:\`,
		`cd "D:\my checkout\linked" && gate build . --workspace root`: `D:\my checkout\linked`,
		`cd my\ checkout && gate build . --workspace root`:            `my checkout`,
		`cd /tmp/a\ b && gate build . --workspace root`:               `/tmp/a b`,
	} {
		got := ParseShellEntries(command)
		if len(got) != 2 || got[0].Exe != "cd" || len(got[0].Argv) != 1 || got[0].Argv[0] != want || got[1].Exe != "gate" {
			t.Errorf("%q: %+v", command, got)
		}
	}
}
