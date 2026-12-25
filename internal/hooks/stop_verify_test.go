package hooks

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStopTouchedMatchesTheTurnSnapshotRule(t *testing.T) {
	proj := t.TempDir()
	if err := os.WriteFile(filepath.Join(proj, "kept.go"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{"same.go": "h1", "changed.go": "h1", "gone.go": "h1", "kept.go": "h1", "predeleted.go": "deleted"}
	after := map[string]string{"same.go": "h1", "changed.go": "h2", "new.go": "h3"}
	got := stopTouched(before, after, proj)
	want := []string{"changed.go", "gone.go", "new.go"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("touched = %v, want %v (kept.go still exists, predeleted.go was already gone)", got, want)
	}
}

func TestStopParseUnifiedKeepsLineNumbers(t *testing.T) {
	var res hgChange
	stopParseUnified("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -3,2 +3,3 @@\n-old one\n-old two\n+new one\n+new two\n+new three\n@@ -20 +21 @@\n-gone\n+here\n", &res)
	if len(res.added) != 4 || res.added[0].no != 3 || res.added[2].text != "new three" || res.added[3].no != 21 {
		t.Fatalf("added = %+v", res.added)
	}
	if strings.Join(res.removed, "|") != "old one|old two|gone" {
		t.Fatalf("removed = %v", res.removed)
	}
}

func stopRepoWithTest(t *testing.T) (repo, head string) {
	t.Helper()
	repo = hgTestRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "calc_test.go"), []byte("assert.Equal(t, 1, 1)\nassert.Equal(t, 2, 2)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hgGitIn(t, repo, "add", "calc_test.go")
	hgGitIn(t, repo, "commit", "-q", "-m", "tests")
	return repo, strings.TrimSpace(hgGitIn(t, repo, "rev-parse", "HEAD"))
}

func TestAnalyzeFindsWeakenedTestsGatesAndSuppressions(t *testing.T) {
	repo, head := stopRepoWithTest(t)
	if err := os.WriteFile(filepath.Join(repo, "calc_test.go"), []byte("assert.Equal(t, 1, 1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".github", "workflows", "ci.yml"), []byte("on: push\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "b.go"), []byte("package b\n//nolint\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	touched := []string{".github/workflows/ci.yml", "b.go", "calc_test.go"}
	f := hgAnalyze(context.Background(), nil, repo, head, touched, DefaultHookConfig(), map[string]string{}, nil)
	if len(f.weakening) != 1 || f.weakening[0] != "calc_test.go: 1 fewer assertion(s) than before" {
		t.Errorf("weakening = %v", f.weakening)
	}
	if len(f.gates) != 1 || f.gates[0] != ".github/workflows/ci.yml: quality-gate / CI config changed" {
		t.Errorf("gates = %v", f.gates)
	}
	if len(f.suppressions) != 1 || f.suppressions[0] != "b.go:2: //nolint" {
		t.Errorf("suppressions = %v", f.suppressions)
	}
	if len(f.drift) != 0 || len(f.freeze) != 0 {
		t.Errorf("no plan, no scope, no freeze: drift=%v freeze=%v", f.drift, f.freeze)
	}
}

func TestAnalyzeCapsEachListAndReportsTheRest(t *testing.T) {
	if got := stopCap([]string{"a", "b", "c"}, 2); strings.Join(got, "|") != "a|b|… and 1 more" {
		t.Fatalf("cap = %v", got)
	}
	if got := stopCap([]string{"a"}, 2); len(got) != 1 {
		t.Fatalf("under the cap = %v", got)
	}
}

func TestStopChecksReportAWeakenedTestAfterATurn(t *testing.T) {
	repo, head := stopRepoWithTest(t)
	db := hgGuardDB(t)
	ctx := context.Background()
	prompt := "p"
	if err := livePromptRecordTurn(ctx, db, Envelope{Host: HostClaude, Session: "s1", ProjectRoot: repo, Prompt: &prompt}); err != nil {
		t.Fatal(err)
	}
	var recorded string
	if err := db.QueryRow("SELECT head FROM turns WHERE session = 's1'").Scan(&recorded); err != nil || recorded != head {
		t.Fatalf("recorded head = %q, %v, want %q", recorded, err, head)
	}
	env := Envelope{Host: HostClaude, Session: "s1", ProjectRoot: repo}
	cfg := DefaultHookConfig()

	// Nothing changed since the turn began: nothing to report.
	if items, err := liveStopChecksCfg(ctx, db, nil, env, cfg); err != nil || len(items) != 0 {
		t.Fatalf("unchanged tree: %+v, %v", items, err)
	}

	if err := os.WriteFile(filepath.Join(repo, "calc_test.go"), []byte("assert.Equal(t, 1, 1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	items, err := liveStopChecksCfg(ctx, db, nil, env, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Kind != "integrity" || !items[0].Reopen ||
		items[0].Reason != "Tests weakened: calc_test.go: 1 fewer assertion(s) than before. Restore them, or have the task name each change." {
		t.Fatalf("items = %+v", items)
	}
	// The stop creates no implicit task and moves no lifecycle state (C04 22D-2).
	for _, table := range []string{"tasks", "lifecycle"} {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s rows = %d, %v", table, n, err)
		}
	}

	// The checks can be turned off.
	off := DefaultHookConfig()
	off["checks"] = map[string]any{"enabled": false}
	if items, _ := liveStopChecksCfg(ctx, db, nil, env, off); len(items) != 0 {
		t.Fatalf("checks.enabled=false: %+v", items)
	}
	off = DefaultHookConfig()
	off["stop_verify"] = map[string]any{"enabled": false}
	if items, _ := liveStopChecksCfg(ctx, db, nil, env, off); len(items) != 0 {
		t.Fatalf("stop_verify.enabled=false: %+v", items)
	}
}

func TestStopChecksWithoutATurnOrRepositoryReportNothing(t *testing.T) {
	db := hgGuardDB(t)
	ctx := context.Background()
	repo := hgTestRepo(t)
	if items, err := liveStopChecksCfg(ctx, db, nil, Envelope{Session: "none", ProjectRoot: repo}, DefaultHookConfig()); err != nil || len(items) != 0 {
		t.Fatalf("no recorded turn: %+v, %v", items, err)
	}
	if items, err := liveStopChecksCfg(ctx, db, nil, Envelope{Session: "s", ProjectRoot: t.TempDir()}, DefaultHookConfig()); err != nil || len(items) != 0 {
		t.Fatalf("not a git repository: %+v, %v", items, err)
	}
}

// A stop has seconds, and each program start can cost a tenth of one on
// Windows: the number of git calls may not grow with the changed files.
func TestFileChangesCostTheSameNumberOfGitCallsForManyFiles(t *testing.T) {
	repo := hgTestRepo(t)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var paths []string
	for i := range 40 {
		name := fmt.Sprintf("file %02d.go", i)
		write(name, "one\ntwo\n")
		paths = append(paths, name)
	}
	hgGitIn(t, repo, "add", "-A")
	hgGitIn(t, repo, "commit", "-q", "-m", "files")
	head := strings.TrimSpace(hgGitIn(t, repo, "rev-parse", "HEAD"))
	for i, name := range paths {
		write(name, fmt.Sprintf("one\nchanged %d\n", i))
	}
	write(paths[1], "one\n\n  two\n") // white space only
	if err := os.Remove(filepath.Join(repo, paths[2])); err != nil {
		t.Fatal(err)
	}
	write("new.go", "fresh\n")
	paths = append(paths, "new.go")
	calls := func(paths []string) (map[string]hgChange, int) {
		trace := filepath.Join(t.TempDir(), "trace")
		t.Setenv("GIT_TRACE2_EVENT", trace)
		got := hgFileChanges(context.Background(), repo, head, paths, nil)
		raw, err := os.ReadFile(trace)
		if err != nil {
			t.Fatal(err)
		}
		return got, strings.Count(string(raw), `"event":"start"`)
	}
	_, few := calls(paths[:2])
	got, many := calls(paths)
	if many != few || few == 0 {
		t.Fatalf("%d git calls for 2 files, %d for %d", few, many, len(paths))
	}
	if c := got[paths[7]]; len(c.added) != 1 || c.added[0].text != "changed 7" || c.added[0].no != 2 || strings.Join(c.removed, "|") != "two" || c.wsOnly || c.beforeText != "one\ntwo\n" {
		t.Fatalf("an edited file: %+v", c)
	}
	if c := got[paths[1]]; !c.wsOnly || len(c.added) == 0 {
		t.Fatalf("a white space change: %+v", c)
	}
	if c := got[paths[2]]; !c.deleted || len(c.removed) != 2 || c.isNew {
		t.Fatalf("a deleted file: %+v", c)
	}
	if c := got["new.go"]; !c.isNew || len(c.added) == 0 {
		t.Fatalf("a new file: %+v", c)
	}
}

// A session with a lane reopens once for a file the turn changed outside it.
// Without a lane, the same change reopens nothing.
func TestStopHoldsTheTurnToItsLaneOnce(t *testing.T) {
	const session = "s1"
	for _, tc := range []struct {
		name, guard, env string
		files            []string
		outside          string
	}{
		{"in the lane", `["src/**"]`, "", []string{"src/a.go"}, ""},
		{"outside the lane", `["src/**"]`, "", []string{"src/a.go", "docs/b.md"}, "docs/b.md"},
		{"outside the lane of the environment", "", "src/", []string{"docs/b.md"}, "docs/b.md"},
		{"no lane", "", "", []string{"docs/b.md"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LEGION_LANE_SCOPE", tc.env)
			t.Setenv("LEGION_WORKER", "")
			db := hgGuardDB(t)
			repo := hgTestRepo(t)
			ctx := context.Background()
			head := strings.TrimSpace(hgGitIn(t, repo, "rev-parse", "HEAD"))
			if _, err := db.Exec("INSERT INTO turns (session, turn, fp, head, files_json, ts) VALUES (?, 1, '', ?, '{}', 1)", session, head); err != nil {
				t.Fatal(err)
			}
			if tc.guard != "" {
				if _, err := db.Exec("INSERT INTO guards (key, value, set_by, ts) VALUES ('lane', ?, 'test', 1)", tc.guard); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range tc.files {
				full := filepath.Join(repo, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte("text\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			deps := DispatchDependencies{live: true, DB: db, ProjectRoot: repo, Config: DefaultHookConfig(), Now: 1}
			bindLiveHandlers(&deps)
			stop := func() HookResult {
				got, err := Dispatch(ctx, DispatchRequest{Host: HostClaude, Hook: "stop", Input: []byte(`{"session_id":"s1","hook_event_name":"Stop"}`)}, deps)
				if err != nil {
					t.Fatal(err)
				}
				return got.Result
			}
			first := stop()
			if tc.outside == "" {
				if first.Decision == "deny" {
					t.Fatalf("reopened: %+v", first)
				}
				return
			}
			if first.Decision != "deny" || !strings.Contains(first.Reason, "outside this session's lane") || !strings.Contains(first.Reason, tc.outside) || strings.Contains(first.Reason, "src/a.go") {
				t.Fatalf("first stop: %+v", first)
			}
			if second := stop(); second.Decision == "deny" {
				t.Fatalf("a second reopen: %+v", second)
			}
		})
	}
}

// Another chat that switches the branch of the same folder weakens no test; a
// test that is weakened here is found on whichever branch it is.
func TestABranchSwitchIsNoWeakenedTest(t *testing.T) {
	repo := hgTestRepo(t)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(message string) {
		t.Helper()
		hgGitIn(t, repo, "add", "-A")
		hgGitIn(t, repo, "commit", "-q", "-m", message)
	}
	const two, one = "package p\n\nfunc a() { t.Fatal(1); t.Fatal(2) }\n", "package p\n\nfunc a() { t.Fatal(1) }\n"
	hgGitIn(t, repo, "checkout", "-q", "-b", "older")
	write("moved_test.go", one)
	write("mine_test.go", two)
	commit("older")
	hgGitIn(t, repo, "checkout", "-q", "-b", "newer")
	write("moved_test.go", two)
	commit("newer")
	hgGitIn(t, repo, "reflog", "expire", "--expire=now", "--all")
	hgGitIn(t, repo, "reset", "-q", "--soft", "HEAD")
	base := strings.TrimSpace(hgGitIn(t, repo, "rev-parse", "HEAD"))
	touched := []string{"moved_test.go", "mine_test.go"}
	weak := func() string {
		return strings.Join(hgAnalyze(context.Background(), nil, repo, base, touched, DefaultHookConfig(), nil, nil).weakening, "\n")
	}
	write("moved_test.go", one)
	if got := weak(); !strings.Contains(got, "moved_test.go") {
		t.Fatalf("weakened without a switch: %q", got)
	}
	write("moved_test.go", two)
	hgGitIn(t, repo, "checkout", "-q", "older")
	if got := weak(); got != "" {
		t.Fatalf("after a switch: %q", got)
	}
	write("mine_test.go", one)
	if got := weak(); !strings.Contains(got, "mine_test.go") || strings.Contains(got, "moved_test.go") {
		t.Fatalf("weakened after a switch, not committed: %q", got)
	}
	commit("weaker")
	if got := weak(); !strings.Contains(got, "mine_test.go") || strings.Contains(got, "moved_test.go") {
		t.Fatalf("weakened after a switch, committed: %q", got)
	}
}

// What a merge brought in is another branch's change; what this session
// committed or left outside the lane is its own.
func TestAMergeInTheTurnIsNotALaneFinding(t *testing.T) {
	repo := hgTestRepo(t)
	write := func(name string) {
		t.Helper()
		full := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(name string) {
		t.Helper()
		write(name)
		hgGitIn(t, repo, "add", "-A")
		hgGitIn(t, repo, "commit", "-q", "-m", name)
	}
	// turn starts a turn whose log of HEAD holds nothing earlier: what the side
	// branches carry by then was committed by someone else.
	turn := func() string {
		hgGitIn(t, repo, "reflog", "expire", "--expire=now", "--all")
		hgGitIn(t, repo, "reset", "-q", "--soft", "HEAD")
		return strings.TrimSpace(hgGitIn(t, repo, "rev-parse", "HEAD"))
	}
	hgGitIn(t, repo, "checkout", "-q", "-b", "other")
	commit("docs/theirs.md")
	hgGitIn(t, repo, "checkout", "-q", "-")
	base := turn()
	commit("docs/committed.md")
	all := []string{"docs/committed.md", "docs/theirs.md", "docs/untracked.md"}
	files := func() string {
		return strings.Join(hgWithoutMerged(context.Background(), repo, base, append([]string(nil), all...)), " ")
	}
	if got := files(); got != strings.Join(all, " ") {
		t.Fatalf("no merge: %s", got)
	}
	hgGitIn(t, repo, "merge", "-q", "--no-ff", "-m", "merge", "other")
	write("docs/untracked.md")
	if got := files(); got != "docs/committed.md docs/untracked.md" {
		t.Fatalf("after a merge: %s", got)
	}
	// A fast-forward makes no commit of its own.
	hgGitIn(t, repo, "checkout", "-q", "-b", "ahead")
	commit("docs/ahead.md")
	hgGitIn(t, repo, "checkout", "-q", "-")
	base = turn()
	hgGitIn(t, repo, "merge", "-q", "--ff-only", "ahead")
	all = []string{"docs/ahead.md"}
	if got := files(); got != "" {
		t.Fatalf("after a fast-forward: %s", got)
	}
	// A commit made here on a side branch is this session's, however it came back.
	base = turn()
	hgGitIn(t, repo, "checkout", "-q", "-b", "side")
	commit("docs/side.md")
	hgGitIn(t, repo, "checkout", "-q", "-")
	hgGitIn(t, repo, "merge", "-q", "--ff-only", "side")
	all = []string{"docs/side.md"}
	if got := files(); got != "docs/side.md" {
		t.Fatalf("a commit of this session: %q", got)
	}
}
