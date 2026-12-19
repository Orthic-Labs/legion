package hooks

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
	_ "modernc.org/sqlite"
)

const (
	ciLogA = "setup ok\nerror: expected 200 got 500 at /home/runner/work/app/app/internal/x/y.go:42 sha 3f2a9c1d7e\ntrailer"
	ciLogB = "other prelude\nerror: expected 200 got 503 at /home/runner/work/app2/app2/internal/x/y.go:77 sha aa11bb22cc"
	ciLogC = "error: connection refused by registry"
)

func ciRepeatTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err = state.PrepareRepoSchema(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return db
}

// ciFail records one hosted failure of check on target with the given log.
func ciFail(t *testing.T, db *sql.DB, task, target, check, log, run, tree string) string {
	t.Helper()
	sig := ciRepeatSignature(check, log)
	d := ciRepeatData{Target: target, Signature: sig, Check: check, Run: run, Tree: tree}
	if err := ciRepeatRecord(context.Background(), db, ciRepeatFailureKind, task, "s", "h", d); err != nil {
		t.Fatal(err)
	}
	return sig
}

func ciReason(t *testing.T, db *sql.DB, task, tree, command string) string {
	t.Helper()
	got, err := ciRepeatReason(context.Background(), db, task, tree, command)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestCIRepeatOneFailureAllowsRetry(t *testing.T) {
	db := ciRepeatTestDB(t)
	ciFail(t, db, "", "build", "build / test", ciLogA, "1", "T1")
	if got := ciReason(t, db, "", "T1", "gh run rerun 1"); got != "" {
		t.Fatalf("one failure stopped a retry: %s", got)
	}
}

func TestCIRepeatTwoMatchingFailuresStopRetryAndSayWhy(t *testing.T) {
	db := ciRepeatTestDB(t)
	first := ciFail(t, db, "", "build", "build / test", ciLogA, "1", "T1")
	second := ciFail(t, db, "", "build", "build / test", ciLogB, "2", "T2")
	if first != second {
		t.Fatalf("numbers, hashes and paths must not change the signature: %s vs %s", first, second)
	}
	got := ciReason(t, db, "", "T3", "gh workflow run ci.yml")
	for _, want := range []string{"CI is stopped", `"build"`, "2 times", first, ciRepeatLocalKind, ciRepeatHostOnlyKind, "approval"} {
		if !strings.Contains(got, want) {
			t.Fatalf("refusal lacks %q: %s", want, got)
		}
	}
}

func TestCIRepeatOneRunRecordedTwiceCountsOnce(t *testing.T) {
	db := ciRepeatTestDB(t)
	ciFail(t, db, "", "build", "build / test", ciLogA, "7", "T1")
	ciFail(t, db, "", "build", "build / test", ciLogA, "7", "T1")
	if got := ciReason(t, db, "", "T1", "gh run rerun 7"); got != "" {
		t.Fatalf("the same run recorded twice is one failure: %s", got)
	}
}

func TestCIRepeatDifferentSignaturesDoNotStop(t *testing.T) {
	db := ciRepeatTestDB(t)
	a := ciFail(t, db, "", "build", "build / test", ciLogA, "1", "T1")
	b := ciFail(t, db, "", "build", "build / test", ciLogC, "2", "T1")
	if a == b {
		t.Fatal("different errors must have different signatures")
	}
	if got := ciReason(t, db, "", "T1", "gh run rerun 2"); got != "" {
		t.Fatalf("two different signatures stopped a retry: %s", got)
	}
	// The same message on a different target is another key too.
	ciFail(t, db, "", "lint", "lint / run", ciLogA, "3", "T1")
	if got := ciReason(t, db, "", "T1", "gh run rerun 3"); got != "" {
		t.Fatalf("a different target stopped a retry: %s", got)
	}
}

func TestCISignatureNormalisation(t *testing.T) {
	if ciRepeatSignature("build / test", ciLogA) != ciRepeatSignature("build / test", ciLogB) {
		t.Fatal("the same failure at other numbers, hashes and paths must match")
	}
	if ciRepeatSignature("build / test", ciLogA) == ciRepeatSignature("lint / test", ciLogA) {
		t.Fatal("the check name is part of the signature")
	}
	if ciRepeatSignature("test (py3.11)", ciLogA) == ciRepeatSignature("test (py3.12)", ciLogA) {
		t.Fatal("a matrix job for another version is another check")
	}
	if ciRepeatSignature("build", "info\nerror: disk full\n") != ciRepeatSignature("build", "\x1b[31merror: disk full\x1b[0m") {
		t.Fatal("colour codes and leading info lines must not change the signature")
	}
}

func TestCIRepeatKeysAcrossTasks(t *testing.T) {
	db := ciRepeatTestDB(t)
	ciFail(t, db, "A", "build", "build / test", ciLogA, "1", "T1")
	ciFail(t, db, "A", "build", "build / test", ciLogB, "2", "T2")
	if got := ciReason(t, db, "A", "T3", "gh run rerun 2"); got == "" {
		t.Fatal("task A should be stopped")
	}
	if got := ciReason(t, db, "B", "T3", "gh run rerun 2"); got != "" {
		t.Fatalf("another task's failures stopped task B: %s", got)
	}
}

func TestCIRepeatMatchingLocalEvidenceUnlocks(t *testing.T) {
	db := ciRepeatTestDB(t)
	ctx := context.Background()
	green := func(tree string) {
		t.Helper()
		if err := ciRepeatRecord(ctx, db, ciRepeatLocalKind, "", "s", "h", ciRepeatData{Target: "build", Tree: tree}); err != nil {
			t.Fatal(err)
		}
	}
	green("T9") // before the failures: it does not answer them
	ciFail(t, db, "", "build", "build / test", ciLogA, "1", "T1")
	ciFail(t, db, "", "build", "build / test", ciLogB, "2", "T2")
	if ciReason(t, db, "", "T9", "gh run rerun 2") == "" {
		t.Fatal("evidence recorded before the failures must not unlock")
	}
	green("T-other")
	if ciReason(t, db, "", "T3", "gh run rerun 2") == "" {
		t.Fatal("local evidence for another tree must not unlock")
	}
	if err := ciRepeatRecord(ctx, db, ciRepeatLocalKind, "", "s", "h", ciRepeatData{Target: "other-target", Tree: "T3"}); err != nil {
		t.Fatal(err)
	}
	if ciReason(t, db, "", "T3", "gh run rerun 2") == "" {
		t.Fatal("local evidence for another target must not unlock")
	}
	green("T3")
	if got := ciReason(t, db, "", "T3", "gh run rerun 2"); got != "" {
		t.Fatalf("matching local evidence on the current tree must unlock: %s", got)
	}
	ciFail(t, db, "", "build", "build / test", ciLogA, "3", "T3")
	if ciReason(t, db, "", "T3", "gh run rerun 3") == "" {
		t.Fatal("a further matching failure must stop retries again until new evidence")
	}
}

func TestCIRepeatChangedEvidenceUnlocksOnlyWithAnExplanation(t *testing.T) {
	db := ciRepeatTestDB(t)
	ctx := context.Background()
	sig := ciFail(t, db, "", "build", "build / test", ciLogA, "1", "T1")
	ciFail(t, db, "", "build", "build / test", ciLogB, "2", "T1")
	if err := ciRepeatRecord(ctx, db, ciRepeatHostOnlyKind, "", "s", "h", ciRepeatData{Target: "build", Signature: sig, Explanation: "  "}); err == nil {
		t.Fatal("an explanation is required")
	}
	explain := func(d ciRepeatData) {
		t.Helper()
		d.Target, d.Signature, d.Explanation = "build", sig, "the hosted runner lacks the fixture directory"
		if err := ciRepeatRecord(ctx, db, ciRepeatHostOnlyKind, "", "s", "h", d); err != nil {
			t.Fatal(err)
		}
	}
	explain(ciRepeatData{})
	if ciReason(t, db, "", "T1", "gh run rerun 2") == "" {
		t.Fatal("an explanation with the same tree and the same signature is not changed evidence")
	}
	explain(ciRepeatData{NewSignature: sig})
	if ciReason(t, db, "", "T1", "gh run rerun 2") == "" {
		t.Fatal("a new signature equal to the old one is not a change")
	}
	if got := ciReason(t, db, "", "T2", "gh run rerun 2"); got != "" {
		t.Fatalf("an explanation with a changed tree must unlock: %s", got)
	}
	explain(ciRepeatData{NewSignature: "feedfacefeedface"})
	if got := ciReason(t, db, "", "T1", "gh run rerun 2"); got != "" {
		t.Fatalf("an explanation with a different signature must unlock: %s", got)
	}
}

func TestCIRepeatRunHintNarrowsOnlyWhenItMapsToATarget(t *testing.T) {
	db := ciRepeatTestDB(t)
	ciFail(t, db, "", "build", "build / test", ciLogA, "1", "T1")
	ciFail(t, db, "", "build", "build / test", ciLogB, "2", "T1")
	ciFail(t, db, "", "lint", "lint / run", ciLogC, "3", "T1")
	if got := ciReason(t, db, "", "T1", "gh run rerun 3"); got != "" {
		t.Fatalf("a rerun of the lint run is not stopped by the build failures: %s", got)
	}
	if ciReason(t, db, "", "T1", "gh run rerun 2") == "" {
		t.Fatal("a rerun of a stopped run must be refused")
	}
	if ciReason(t, db, "", "T1", "gh run rerun 99") == "" {
		t.Fatal("a command that maps to no recorded target must not narrow the stop")
	}
}

const ciLGCIOutput = `lg-ci: run RUN: 2 failed job/step(s)

## j1 [unclassified] build (linux) / Run tests
log: /tmp/ci-RUN-1.log
failing: TestFoo
FAIL TestFoo took 12s
error: expected 200 got 500 at internal/x/y.go:42

## j2 [unclassified] lint / golangci
log: /tmp/ci-RUN-2.log
error: unused variable at pkg/a.go:7
`

func TestCIRepeatParsesLGCIOutput(t *testing.T) {
	got := ciRepeatParseOutput(strings.ReplaceAll(ciLGCIOutput, "RUN", "101"))
	if len(got) != 2 {
		t.Fatalf("parsed %+v", got)
	}
	if got[0].run != "101" || got[0].target != "build (linux)" || got[0].check != "build (linux) / Run tests" || got[1].target != "lint" {
		t.Fatalf("parsed %+v", got)
	}
	again := ciRepeatParseOutput(strings.ReplaceAll(strings.ReplaceAll(ciLGCIOutput, "RUN", "102"), "12s", "15s"))
	if again[0].signature != got[0].signature || again[1].signature != got[1].signature || got[0].signature == got[1].signature {
		t.Fatalf("signatures %+v vs %+v", got, again)
	}
	if ciRepeatParseOutput("lg-ci: no failed runs on main\n") != nil {
		t.Fatal("no failure to parse")
	}
}

func TestLiveRunHaltRecordsCIFailuresFromLGCIAndStops(t *testing.T) {
	db := ciRepeatTestDB(t)
	project, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES ('TASK-1', 't', 1, 'd', 1)"); err != nil {
		t.Fatal(err)
	}
	for _, run := range []string{"101", "102"} {
		command, output := "lg-ci --run "+run, strings.ReplaceAll(ciLGCIOutput, "RUN", run)
		env := Envelope{Event: "post_tool", ProjectRoot: project, Session: "s", Tool: &Tool{Kind: "shell", Command: &command, Output: &output}}
		if _, err := liveRunHalt(context.Background(), db, env); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'ci_failure' AND task_id = 'TASK-1'").Scan(&n); err != nil || n != 4 {
		t.Fatalf("recorded %d ci_failure events for the task (%v)", n, err)
	}
	other := "go test ./..."
	otherOut := strings.ReplaceAll(ciLGCIOutput, "RUN", "103")
	env := Envelope{Event: "post_tool", ProjectRoot: project, Session: "s", Tool: &Tool{Kind: "shell", Command: &other, Output: &otherOut}}
	if _, err := liveRunHalt(context.Background(), db, env); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'ci_failure'").Scan(&n); err != nil || n != 4 {
		t.Fatalf("a command that is not lg-ci recorded failures: %d (%v)", n, err)
	}
	rerun := "gh run rerun 102"
	got, err := liveRunHalt(context.Background(), db, Envelope{ProjectRoot: project, Session: "s", Tool: &Tool{Kind: "shell", Command: &rerun}})
	if err != nil || got.Decision != "deny" || got.Code != "run_halt" || !strings.Contains(got.Reason, "CI is stopped") {
		t.Fatalf("rerun after two matching failures = %+v, %v", got, err)
	}
}

func TestLiveRunHaltCIStopKeepsTheApprovalRequirement(t *testing.T) {
	ctx := context.Background()
	project, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	identity, err := readLiveRunIdentity(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	command := "gh run rerun 12"
	env := Envelope{ProjectRoot: project, Session: "s", Tool: &Tool{Kind: "shell", Command: &command}}
	intent := func(db *sql.DB) {
		t.Helper()
		if _, err := db.Exec("INSERT INTO run_records (type, repo_key, kind, commit_sha, purpose, status, created_at) VALUES ('intent', ?, 'ci', ?, 'package', 'open', 1)", identity.repoKey, identity.commit); err != nil {
			t.Fatal(err)
		}
	}
	intentStatus := func(db *sql.DB) string {
		t.Helper()
		var s string
		if err := db.QueryRow("SELECT status FROM run_records WHERE type = 'intent' AND kind = 'ci'").Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// No failures and no intent: the approval requirement still refuses.
	db := ciRepeatTestDB(t)
	got, err := liveRunHalt(ctx, db, env)
	if err != nil || got.Decision != "deny" || !strings.Contains(got.Reason, "needs an intent record") {
		t.Fatalf("without an intent the start is refused: %+v, %v", got, err)
	}

	// Two matching failures: refused for the stop even with an open intent, and
	// the intent is not consumed.
	db = ciRepeatTestDB(t)
	intent(db)
	ciFail(t, db, "", "build", "build / test", ciLogA, "11", "T1")
	ciFail(t, db, "", "build", "build / test", ciLogB, "12", "T2")
	got, err = liveRunHalt(ctx, db, env)
	if err != nil || got.Decision != "deny" || !strings.Contains(got.Reason, "CI is stopped") {
		t.Fatalf("two matching failures must refuse: %+v, %v", got, err)
	}
	if s := intentStatus(db); s != "open" {
		t.Fatalf("the stop consumed the intent: %s", s)
	}

	// Local evidence lifts the stop; the intent is then consumed as before.
	if err := ciRepeatRecord(ctx, db, ciRepeatLocalKind, "", "s", "h", ciRepeatData{Target: "build", Tree: identity.tree}); err != nil {
		t.Fatal(err)
	}
	got, err = liveRunHalt(ctx, db, env)
	if err != nil || got.Decision != "" {
		t.Fatalf("local evidence must lift the stop: %+v, %v", got, err)
	}
	if s := intentStatus(db); s != "consumed" {
		t.Fatalf("the intent is consumed by the start: %s", s)
	}

	// Local evidence lifts the stop but does not stand in for the intent.
	db = ciRepeatTestDB(t)
	ciFail(t, db, "", "build", "build / test", ciLogA, "11", "T1")
	ciFail(t, db, "", "build", "build / test", ciLogB, "12", "T2")
	if err := ciRepeatRecord(ctx, db, ciRepeatLocalKind, "", "s", "h", ciRepeatData{Target: "build", Tree: identity.tree}); err != nil {
		t.Fatal(err)
	}
	got, err = liveRunHalt(ctx, db, env)
	if err != nil || got.Decision != "deny" || !strings.Contains(got.Reason, "needs an intent record") {
		t.Fatalf("an unlocked start still needs its intent: %+v, %v", got, err)
	}
}

// `legion ci` is the old lg-ci: the hook reads its failed jobs the same way,
// whether it prints the run line as legion ci: or as lg-ci:.
func TestCIRepeatParsesLegionCIOutputAndRecordsItsFailures(t *testing.T) {
	output := strings.Replace(ciLGCIOutput, "lg-ci: run", "legion ci: run", 1)
	if got := ciRepeatParseOutput(strings.ReplaceAll(output, "RUN", "201")); len(got) != 2 || got[0].run != "201" {
		t.Fatalf("parsed %+v", got)
	}
	if ciRepeatParseOutput("legion ci: no failed runs on main\n") != nil {
		t.Fatal("no failure to parse")
	}
	db := ciRepeatTestDB(t)
	project, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES ('TASK-1', 't', 1, 'd', 1)"); err != nil {
		t.Fatal(err)
	}
	for i, spelled := range []string{"legion ci --run 301", "/opt/Legion/current/bin/legion ci --run 302"} {
		run := []string{"301", "302"}[i]
		out := strings.ReplaceAll(output, "RUN", run)
		env := Envelope{Event: "post_tool", ProjectRoot: project, Session: "s", Tool: &Tool{Kind: "shell", Command: &spelled, Output: &out}}
		if _, err := liveRunHalt(context.Background(), db, env); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'ci_failure' AND task_id = 'TASK-1'").Scan(&n); err != nil || n != 4 {
		t.Fatalf("recorded %d ci_failure events for the task (%v)", n, err)
	}
	other := "legion cix --run 304"
	otherOut := strings.ReplaceAll(output, "RUN", "304")
	env := Envelope{Event: "post_tool", ProjectRoot: project, Session: "s", Tool: &Tool{Kind: "shell", Command: &other, Output: &otherOut}}
	if _, err := liveRunHalt(context.Background(), db, env); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'ci_failure'").Scan(&n); err != nil || n != 4 {
		t.Fatalf("a command that is not legion ci recorded failures: %d (%v)", n, err)
	}
}
