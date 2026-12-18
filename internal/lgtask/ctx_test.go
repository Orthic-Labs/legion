package lgtask

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ctxRepoEnv is a test Env whose project is a directory named "repo".
func ctxRepoEnv(t *testing.T) *testEnv {
	t.Helper()
	te := newTestEnv(t)
	te.proj = filepath.Join(te.proj, "repo")
	if err := os.MkdirAll(te.proj, 0o755); err != nil {
		t.Fatal(err)
	}
	te.Cwd = te.proj
	return te
}

// ctxFixture builds the repository the Python bin/lg-ctx outputs below were
// captured from: three commits on main, one on feature/x, a dirty tree and
// plan and handoff files. Dates and author are fixed so the hashes are stable.
func ctxFixture(t *testing.T, te *testEnv) {
	t.Helper()
	git := func(date string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = te.proj
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com",
			"GIT_CONFIG_GLOBAL="+os.DevNull)
		if date != "" {
			cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+date+" +0000", "GIT_COMMITTER_DATE="+date+" +0000")
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	commit := func(msg, date string) {
		git(date, "add", "-A")
		git(date, "commit", "-q", "-m", msg)
	}
	git("", "init", "-q", "-b", "main")
	te.write(t, "README.md", "# demo\n")
	te.write(t, ".gitignore", ".legion/\n")
	commit("init readme", "2026-01-01T10:00:00")
	te.write(t, "app.go", "package main\n")
	commit("add app", "2026-01-02T10:00:00")
	te.write(t, "data.txt", "x\n")
	commit("a second commit whose subject runs past sixty characters on purpose ok", "2026-01-03T10:00:00")
	git("", "checkout", "-q", "-b", "feature/x")
	te.write(t, "app.go", "package main\n\nfunc main() {}\n")
	commit("feature work", "2026-01-04T10:00:00")
	te.write(t, "app.go", "package main\n\nfunc main() {}\n\nfunc extra() {}\n")
	te.write(t, "util.py", "print(1)\n")
	te.write(t, "notes.txt", "hello\n")
	te.write(t, ".legion/plans/a-plan.md", "p\n")
	te.write(t, ".legion/plans/b-plan.md", "p\n")
	te.write(t, ".legion/handoff/2026-01-01-a.md", "h\n")
	te.write(t, ".legion/handoff/2026-01-02-b.md", "h\n")
}

const (
	ctxRecentTail = "cf6f017 feature work | 9bf6500 a second commit whose subject runs past sixty charac | 3207ea8 add app | f73f15b init readme"
	ctxRecentJSON = `["cf6f017 feature work", "9bf6500 a second commit whose subject runs past sixty characters on purpose ok", "3207ea8 add app", "f73f15b init readme"]`
)

// TestCtxMatchesPython pins bin/lg-ctx output, captured from the Python tool on
// the same fixture, for the text and --json forms with and without a task,
// configured commands and guards.
func TestCtxMatchesPython(t *testing.T) {
	te := ctxRepoEnv(t)
	ctxFixture(t, te)

	// No task, nothing configured.
	wantA := "repo: repo  branch: feature/x  base: main  ahead 1 / behind 0  upstream: none\n" +
		"dirty: 1 modified, 2 untracked (code: 2)  -> app.go, util.py\n" +
		"lifecycle: none   evidence: unverified   freeze: off\n" +
		"toolchain: managed (autodetect off; set verify.commands)\n" +
		"vs base: 1 file changed, 4 insertions(+)\n" +
		"recent: " + ctxRecentTail + "\n" +
		"plan: .legion/plans/b-plan.md\n" +
		"handoff: .legion/handoff/2026-01-02-b.md\n"
	if got := te.mustRun(t, RunCtx); got != wantA {
		t.Fatalf("text without a task:\n got %q\nwant %q", got, wantA)
	}

	// An active task, as `lg-task new demo --accept "tests pass"` leaves it.
	te.mustRun(t, RunTask, "new", "demo", "--accept", "tests pass")
	wantB := strings.Replace(wantA, "lifecycle: none", "lifecycle: active", 1)
	if got := te.mustRun(t, RunCtx); got != wantB {
		t.Fatalf("text with a task:\n got %q\nwant %q", got, wantB)
	}
	wantBJSON := `{"repo": "repo", "branch": "feature/x", "base": "main", "ahead": "1", "behind": "0", "upstream": "none", ` +
		`"modified": 1, "untracked": 2, "code_dirty": ["app.go", "util.py"], "lifecycle": "active", "evidence": "unverified", ` +
		`"toolchain": "managed (autodetect off; set verify.commands)", "diff_vs_base": "1 file changed, 4 insertions(+)", ` +
		`"recent": ` + ctxRecentJSON + `, "freeze": null, "plan": ".legion/plans/b-plan.md", ` +
		`"handoff": ".legion/handoff/2026-01-02-b.md", "pr": null}` + "\n"
	if got := te.mustRun(t, RunCtx, "--json"); got != wantBJSON {
		t.Fatalf("json with a task:\n got %q\nwant %q", got, wantBJSON)
	}

	// A configured rung-0 command and the freeze and plan guards.
	te.write(t, ".legion/config.json", `{"verify": {"commands": [{"name": "unit", "cmd": "true", "rung": 0}]}}`)
	st, err := te.Env.openRepo(te.proj, "lg-guard")
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{{"freeze", "src/"}, {"plan", ".legion/plans/a-plan.md"}} {
		if _, err := st.S.Exec(te.Env.ctx(), "lg-guard", "INSERT INTO guards (key, value, set_by, ts) VALUES (?, ?, ?, ?)", kv[0], kv[1], "t", 1); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()
	wantC := "repo: repo  branch: feature/x  base: main  ahead 1 / behind 0  upstream: none\n" +
		"dirty: 1 modified, 2 untracked (code: 2)  -> app.go, util.py\n" +
		"lifecycle: active   evidence: unverified, R0 not run   freeze: src/\n" +
		"toolchain: configured\n" +
		"vs base: 1 file changed, 4 insertions(+)\n" +
		"recent: " + ctxRecentTail + "\n" +
		"plan: .legion/plans/a-plan.md\n" +
		"handoff: .legion/handoff/2026-01-02-b.md\n"
	if got := te.mustRun(t, RunCtx); got != wantC {
		t.Fatalf("text with config and guards:\n got %q\nwant %q", got, wantC)
	}
	wantCJSON := `{"repo": "repo", "branch": "feature/x", "base": "main", "ahead": "1", "behind": "0", "upstream": "none", ` +
		`"modified": 1, "untracked": 2, "code_dirty": ["app.go", "util.py"], "lifecycle": "active", "evidence": "unverified, R0 not run", ` +
		`"toolchain": "configured", "diff_vs_base": "1 file changed, 4 insertions(+)", ` +
		`"recent": ` + ctxRecentJSON + `, "freeze": "src/", "plan": ".legion/plans/a-plan.md", ` +
		`"handoff": ".legion/handoff/2026-01-02-b.md", "pr": null}` + "\n"
	if got := te.mustRun(t, RunCtx, "--json"); got != wantCJSON {
		t.Fatalf("json with config and guards:\n got %q\nwant %q", got, wantCJSON)
	}
}

func TestCtxNotGit(t *testing.T) {
	te := newTestEnv(t)
	if got := te.mustRun(t, RunCtx); got != "lg-ctx: not a git repository\n" {
		t.Fatalf("got %q", got)
	}
}
