package lgtask

import (
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

func (te *testEnv) execSQL(t *testing.T, query string, args ...any) {
	t.Helper()
	st, err := state.OpenRepo(te.Env.ctx(), te.Env.Driver, te.Env.Home, te.proj)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Exec(te.Env.ctx(), "run_halt", query, args...); err != nil {
		t.Fatal(err)
	}
}

func (te *testEnv) oneRow(t *testing.T, query string, args ...any) state.Row {
	t.Helper()
	st, err := state.OpenRepo(te.Env.ctx(), te.Env.Driver, te.Env.Home, te.proj)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	row, err := st.One(te.Env.ctx(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func TestIntentCanNameTheRepoAndShaOfADispatch(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	const sha = "0123456789ABCDEF0123456789abcdef01234567"
	te.mustRun(t, RunTask, "intent", "--for", "package", "--kind", "ci", "--repo", "Acme/Web", "--sha", sha)
	row := te.oneRow(t, "SELECT repo_key, commit_sha FROM run_records WHERE type = 'intent' AND kind = 'ci'")
	if row.Str("repo_key") != state.SlugKey("acme/web") || row.Str("commit_sha") != strings.ToLower(sha) {
		t.Fatalf("intent row = %v", row)
	}
	for _, args := range [][]string{
		{"intent", "--for", "package", "--kind", "ci", "--repo", "acme/web"},
		{"intent", "--for", "package", "--kind", "ci", "--sha", sha},
		{"intent", "--for", "package", "--kind", "ci", "--repo", "nonsense", "--sha", sha},
		{"intent", "--for", "package", "--kind", "ci", "--repo", "acme/web", "--sha", "zz"},
	} {
		if code, _, errOut := te.run(RunTask, args...); code != 2 || !strings.Contains(errOut, "--repo is owner/name") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
}

func TestAfterFailureClosesACancelledSubmittedRun(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	te.mustRun(t, RunTask, "intent", "--for", "package", "--kind", "ci", "--repo", "acme/web", "--sha", "0123456789abcdef")
	insert := "INSERT INTO runs (repo_key, kind, dedupe_key, commit_sha, status, request_digest, source, submitted_at) VALUES (?, 'ci', 'k', 'c', ?, 'd', 'submission', 1)"
	te.execSQL(t, insert, state.SlugKey("acme/web"), "submitted")
	te.execSQL(t, insert, state.SlugKey("acme/web"), "failed")
	te.execSQL(t, insert, state.SlugKey("acme/web"), "succeeded")

	code, out, errOut := te.run(RunTask, "after-failure", "--run", "1", "--cancelled", "--issue", "#12", "--cause", "the run was cancelled by hand")
	if code != 0 || !strings.Contains(out, "run 1 closed as cancelled") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	row := te.oneRow(t, "SELECT status, outcome, reason, result_at FROM runs WHERE id = 1")
	if row.Str("status") != "cancelled" || row.Str("outcome") != "cancelled" || !strings.Contains(row.Str("reason"), "#12") || row.Null("result_at") {
		t.Fatalf("run row = %v", row)
	}
	if n := te.count(t, "run_records WHERE type = 'after_failure'"); n != 0 {
		t.Fatalf("closing a cancelled run wrote %d after-failure records", n)
	}
	if code, _, _ = te.run(RunTask, "after-failure", "--run", "1", "--cancelled", "--issue", "#12", "--cause", "again"); code != 0 {
		t.Fatalf("closing an already cancelled run is not idempotent: %d", code)
	}
	for _, run := range []string{"2", "3"} {
		code, _, errOut = te.run(RunTask, "after-failure", "--run", run, "--cancelled", "--issue", "#12", "--cause", "x")
		if code != 7 || !strings.Contains(errOut, "not a submitted run") {
			t.Errorf("run %s: exit %d, stderr %q", run, code, errOut)
		}
	}
	for _, args := range [][]string{
		{"after-failure", "--run", "1", "--cancelled", "--issue", "#12", "--cause", "x", "--static", "scan"},
		{"after-failure", "--run", "1", "--cancelled", "--issue", "#12", "--cause", "x", "--receipt", "r"},
		{"after-failure", "--run", "1", "--cancelled", "--issue", "bad", "--cause", "x"},
	} {
		if code, _, _ = te.run(RunTask, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}
