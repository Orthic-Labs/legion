package hooks

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// A build of another repository's checkout is judged on the records of that
// repository, where `legion task intent` run there writes them, and its result
// is recorded there too. A missing intent or store still refuses it.
func TestLiveRunUsesTheStoreOfTheRepositoryTheCommandRunsIn(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	own, other := filepath.Join(root, "own"), filepath.Join(root, "other")
	for _, dir := range []string{own, other} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "init", "-q", "-b", "main")
		runGit(t, dir, "commit", "-q", "--allow-empty", "-m", "one")
	}
	ownDB, otherDB := loopGuardDB(t), loopGuardDB(t)
	opened := otherDB
	hgTargetOpener = func(_ context.Context, project string) (*sql.DB, map[string]any, func()) {
		if !hgSameDir(project, other) {
			t.Fatalf("opened the store of %q", project)
		}
		return opened, nil, func() {}
	}
	t.Cleanup(func() { hgTargetOpener = nil })
	id, err := readLiveRunIdentity(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	command := "cd " + filepath.ToSlash(other) + " && gate build . --workspace root"
	env := Envelope{Event: "pre_tool", ProjectRoot: own, Cwd: own, Session: "s1", Tool: &Tool{Kind: "shell", Command: &command}}
	run := func() HookResult {
		t.Helper()
		got, err := liveRunHalt(ctx, ownDB, env)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := run(); got.Decision != "deny" || !strings.Contains(got.Reason, "needs an intent record") {
		t.Fatalf("no intent: %+v", got)
	}
	intent := func(db *sql.DB) {
		t.Helper()
		if _, err := db.Exec("INSERT INTO run_records (type, status, repo_key, kind, commit_sha, purpose, created_at) VALUES ('intent', 'open', ?, 'gate:build', ?, 'compile', 1)", id.repoKey, id.commit); err != nil {
			t.Fatal(err)
		}
	}
	intent(otherDB)
	opened = nil
	if got := run(); got.Decision != "deny" || !strings.Contains(got.Reason, "could not be opened") {
		t.Fatalf("no store: %+v", got)
	}
	opened = otherDB
	if got := run(); got.Decision != "" {
		t.Fatalf("intent recorded in the other repository: %+v", got)
	}
	env.Event = "post_tool"
	out := `rustright-result {"requestId":"job-1","exit":0}`
	env.Tool.Output = &out
	run()
	var status string
	if err := otherDB.QueryRow("SELECT status FROM runs WHERE job_id = 'job-1'").Scan(&status); err != nil || status != "succeeded" {
		t.Fatalf("result in the other repository = %q, %v", status, err)
	}
	var rows int
	if err := ownDB.QueryRow("SELECT COUNT(*) FROM runs").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("the session's own store holds %d runs, %v", rows, err)
	}
}
