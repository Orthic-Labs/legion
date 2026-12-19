package lgtask

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

func (te *testEnv) write(t *testing.T, name, body string) {
	t.Helper()
	full := filepath.Join(te.proj, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (te *testEnv) repo(t *testing.T) {
	t.Helper()
	te.write(t, ".legion/config.json", `{"ladder": {"mode": "local"}}`)
	te.write(t, ".gitignore", ".legion/\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = te.proj
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
}

func (te *testEnv) run(fn func(*Env, []string) int, args ...string) (int, string, string) {
	te.reset()
	code := fn(te.Env, args)
	return code, te.out.String(), te.errOut.String()
}

func (te *testEnv) mustRun(t *testing.T, fn func(*Env, []string) int, args ...string) string {
	t.Helper()
	code, out, errOut := te.run(fn, args...)
	if code != 0 {
		t.Fatalf("%v exit %d out %q err %q", args, code, out, errOut)
	}
	return out
}

func (te *testEnv) entries(t *testing.T, where string) []string {
	t.Helper()
	st, err := state.OpenRepo(te.Env.ctx(), te.Env.Driver, te.Env.Home, te.proj)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rows, err := st.Rows(te.Env.ctx(), "SELECT kind, entry, phase, result, exit_code, expected_fail, evidence_id, issuer, stale_at FROM evidence_entries WHERE "+where+" ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range rows {
		line := r.Str("kind") + " " + r.Str("entry") + " " + r.Str("phase") + " " + r.Str("result") + " by " + r.Str("issuer")
		if !r.Null("exit_code") {
			line += fmt.Sprintf(" exit=%d", r.Int("exit_code"))
		}
		if r.Int("expected_fail") == 1 {
			line += " expected"
		}
		if !r.Null("evidence_id") {
			line += " under-evidence"
		}
		if !r.Null("stale_at") {
			line += " stale"
		}
		out = append(out, line)
	}
	return out
}

func (te *testEnv) count(t *testing.T, table string) int {
	t.Helper()
	st, err := state.OpenRepo(te.Env.ctx(), te.Env.Driver, te.Env.Home, te.proj)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	row, err := st.One(te.Env.ctx(), "SELECT COUNT(*) AS n FROM "+table)
	if err != nil {
		t.Fatal(err)
	}
	return int(row.Int("n"))
}

func chainPlan(verify1, verify2 string) string {
	return planOf(
		"| S1 | first | a.txt | - | - | no | `"+verify1+"` | ac1 | no |",
		"| S2 | second | b.txt | a.txt | S1 | no | `"+verify2+"` | - | no |",
		"| S3 | notes | notes.txt | - | - | yes | `git hash-object notes.txt` | - | no |")
}

func activatePlan(t *testing.T, te *testEnv, body string) {
	t.Helper()
	te.write(t, "plan.md", body)
	for _, name := range []string{"a.txt", "b.txt", "notes.txt"} {
		te.write(t, name, name+" 1")
	}
	if code, _, _ := te.run(RunTask, "show"); code != 0 {
		te.mustRun(t, RunTask, "new", "work", "--accept", "it holds :: exit 0")
	}
	te.mustRun(t, RunGuard, "plan", "plan.md")
}

func TestSliceJourneyFromRefusalToProof(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	if code, _, errOut := te.run(RunVerify, "--slice", "S1"); code != 2 || !strings.Contains(errOut, "no active plan") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	activatePlan(t, te, chainPlan("exit 1", "exit 0"))
	if code, _, errOut := te.run(RunVerify, "--slice", "S9"); code != 2 || !strings.Contains(errOut, "S9") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	if code, _, errOut := te.run(RunVerify, "--slice", "S1", "--rung", "1"); code != 2 || !strings.Contains(errOut, "--slice takes only --confirm and --json") {
		t.Fatalf("exit %d err %q", code, errOut)
	}

	code, _, errOut := te.run(RunVerify, "--slice", "S2")
	if code != 1 || errOut != "lg-verify: slice S2 cannot be verified yet: S1 has no current pass (ready; legion verify --slice S1). Nothing was recorded.\n" {
		t.Fatalf("a waiting slice's entry is not proof: exit %d err %q", code, errOut)
	}
	if rows := te.entries(t, "kind = 'slice'"); len(rows) != 0 {
		t.Fatalf("a refused slice left rows: %v", rows)
	}

	code, out, _ := te.run(RunVerify, "--slice", "S1")
	if code != 1 || !strings.Contains(out, "slice S1: fail (exit 1)") || !strings.Contains(out, "ready now: S1, S3") {
		t.Fatalf("exit %d out %q", code, out)
	}
	if out := te.mustRun(t, RunVerify, "--slice", "S3"); !strings.Contains(out, "slice S3: pass") {
		t.Fatalf("a failed prerequisite holds back only its dependents: %q", out)
	}
	if out := te.mustRun(t, RunGuard, "plan", "status"); out != "S1 ready: its last verify run was fail\nS2 waiting: waits for S1\nS3 proven: its verify entry passed for the current content of its files\nready now: S1\n" {
		t.Fatalf("status %q", out)
	}

	te.write(t, "plan.md", chainPlan("exit 0", "exit 0"))
	code, _, errOut = te.run(RunVerify, "--slice", "S1")
	if code != 1 || errOut != "lg-verify: the plan changed since it was activated; run legion guard plan <file> again\n" {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	te.mustRun(t, RunGuard, "plan", "plan.md")
	if out := te.mustRun(t, RunVerify, "--slice", "S1"); !strings.Contains(out, "slice S1: pass") || !strings.Contains(out, "ready now: S2") {
		t.Fatalf("out %q", out)
	}
	if out := te.mustRun(t, RunVerify, "--slice", "S2"); !strings.Contains(out, "all slices proven") {
		t.Fatalf("out %q", out)
	}
	want := []string{"slice S1 verify fail by legion exit=1", "slice S3 verify pass by legion exit=0", "slice S1 verify pass by legion exit=0", "slice S2 verify pass by legion exit=0"}
	if rows := te.entries(t, "kind = 'slice'"); strings.Join(rows, "; ") != strings.Join(want, "; ") {
		t.Fatalf("rows %v", rows)
	}

	te.write(t, "notes.txt", "an unrelated edit")
	if out := te.mustRun(t, RunGuard, "plan", "status"); !strings.HasPrefix(out, "S1 proven:") || !strings.Contains(out, "S2 proven:") || !strings.Contains(out, "S3 ready: its files, its inputs or its verify command changed since its pass") {
		t.Fatalf("an unrelated edit unproves only its own slice: %q", out)
	}
	te.write(t, "a.txt", "changed")
	out = te.mustRun(t, RunGuard, "plan", "status")
	if !strings.HasPrefix(out, "S1 ready: its files, its inputs or its verify command changed since its pass\nS2 waiting: waits for S1\n") {
		t.Fatalf("a prerequisite's edit unproves it and makes its dependent wait: %q", out)
	}
	te.mustRun(t, RunVerify, "--slice", "S1")
	if out := te.mustRun(t, RunGuard, "plan", "status"); !strings.Contains(out, "S2 ready: its files, its inputs or its verify command changed since its pass") {
		t.Fatalf("the dependent consumed the old content, so its old pass does not return: %q", out)
	}

	te.Terminal = func() bool { return true }
	te.mustRun(t, RunGuard, "plan", "off")
	if code, _, errOut := te.run(RunGuard, "plan", "status"); code != 1 || errOut != "lg-guard: no active plan with slices\n" {
		t.Fatalf("exit %d err %q", code, errOut)
	}
}

func TestSharedCompileCommandIsOneVerificationBoundary(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	te.write(t, ".legion/config.json", `{"ladder": {"mode": "local"}, "budget": {"expensive": ["^sh build\\.sh"]}}`)
	te.write(t, "build.sh", "echo run >> runs.log\n")
	te.write(t, ".gitignore", ".legion/\nruns.log\n")
	activatePlan(t, te, planOf(
		"| S1 | types | a.txt | - | - | no | `sh build.sh` | ac1 | no |",
		"| S2 | handlers | b.txt | - | S1 | no | `sh build.sh` | - | no |",
		"| S3 | other crate | notes.txt | - | S1 | no | `sh build.sh other` | - | no |"))
	if out := te.mustRun(t, RunGuard, "plan", "status"); !strings.Contains(out, "S2 ready: S1 is proven at the shared compile boundary") {
		t.Fatalf("no compile is demanded between dependent coding slices: %q", out)
	}
	if code, _, errOut := te.run(RunVerify, "--slice", "S3"); code != 1 || !strings.Contains(errOut, "S1 has no current pass") {
		t.Fatalf("another command does not prove the prerequisite: exit %d err %q", code, errOut)
	}
	out := te.mustRun(t, RunVerify, "--slice", "S2")
	if !strings.Contains(out, "slice S2: pass") || !strings.Contains(out, "the same run of the same command also proves: S1") {
		t.Fatalf("out %q", out)
	}
	raw, _ := os.ReadFile(filepath.Join(te.proj, "runs.log"))
	if strings.Count(string(raw), "run") != 1 {
		t.Fatalf("the shared command ran %q times, want once", raw)
	}
	if rows := te.entries(t, "kind = 'slice'"); strings.Join(rows, "; ") != "slice S1 verify pass by legion exit=0; slice S2 verify pass by legion exit=0" {
		t.Fatalf("rows %v", rows)
	}
}

func TestAHeavyPrerequisiteThatCannotStartHereHoldsNothingBack(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	te.write(t, ".legion/config.json", `{"budget": {"expensive": ["^sh build\\.sh"]}}`)
	te.write(t, "build.sh", "echo run >> runs.log\n")
	te.write(t, ".gitignore", ".legion/\nruns.log\n")
	activatePlan(t, te, planOf(
		"| S1 | types | a.txt | - | - | no | `sh build.sh` | ac1 | no |",
		"| S2 | docs | b.txt | - | S1 | no | `git hash-object b.txt` | - | no |",
		"| S3 | notes | notes.txt | b.txt | S2 | no | `git hash-object notes.txt` | - | no |"))
	code, out, _ := te.run(RunVerify, "--slice", "S1")
	if rows := te.entries(t, "kind = 'slice'"); code == 0 || strings.Join(rows, "; ") != "slice S1 verify blocked by legion" {
		t.Fatalf("the compile-dependent command is not started here and its exit is unknown: exit %d out %q rows %v", code, out, rows)
	}
	code, out, errOut := te.run(RunVerify, "--slice", "S2")
	if code != 0 || !strings.Contains(errOut, "S1 is not proven here") || !strings.Contains(errOut, "integrated verification boundary") || !strings.Contains(out, "slice S2: pass") {
		t.Fatalf("the dependent slice must still be verifiable: exit %d out %q err %q", code, out, errOut)
	}
	if code, out, _ := te.run(RunVerify, "--slice", "S2", "--json"); code != 0 || !strings.HasPrefix(strings.TrimSpace(out), "{") {
		t.Fatalf("the note must not break the JSON output: exit %d out %q", code, out)
	}
	if _, err := os.Stat(filepath.Join(te.proj, "runs.log")); err == nil {
		t.Fatal("the heavy command ran")
	}
	if out := te.mustRun(t, RunGuard, "plan", "status"); !strings.Contains(out, "S2 proven") || !strings.Contains(out, "S1 is proven at the compile boundary") || !strings.Contains(out, "S3 ready") || strings.Contains(out, "waiting") {
		t.Fatalf("status %q", out)
	}
	if out := te.mustRun(t, RunVerify, "--slice", "S3"); !strings.Contains(out, "slice S3: pass") {
		t.Fatalf("what depends on the dependent is provable too: %q", out)
	}
}

func TestManualSliceNeedsTheOwnerAtATerminal(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	activatePlan(t, te, planOf("| S1 | look | a.txt | - | - | no | manual | ac1 | no |"))
	code, _, errOut := te.run(RunVerify, "--slice", "S1")
	if code != 1 || errOut != "lg-verify: slice S1 is manual: the owner confirms it with legion verify --slice S1 --confirm from a terminal\n" {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	code, _, errOut = te.run(RunVerify, "--slice", "S1", "--confirm")
	if code != 6 || !strings.Contains(errOut, "is the owner's") || !strings.Contains(errOut, "owner's terminal") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	if rows := te.entries(t, "kind = 'slice'"); len(rows) != 0 {
		t.Fatalf("refusals left rows: %v", rows)
	}
	te.Terminal = func() bool { return true }
	if out := te.mustRun(t, RunVerify, "--slice", "S1", "--confirm"); !strings.Contains(out, "slice S1: pass") {
		t.Fatalf("out %q", out)
	}
}

func TestPlanActivationChecksItsInputs(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	te.write(t, "plan.md", chainPlan("true", "true"))
	for _, name := range []string{"a.txt", "b.txt", "notes.txt"} {
		te.write(t, name, "1")
	}
	if code, _, errOut := te.run(RunGuard, "plan", "plan.md"); code != 1 || !strings.Contains(errOut, "needs an active task with at least one acceptance criterion") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	if out := te.mustRun(t, RunGuard, "plan", "check", "plan.md"); !strings.Contains(out, "plan check: 3 slices, ready now: S1, S3") {
		t.Fatalf("the check alone runs without a task: %q", out)
	}
	te.mustRun(t, RunTask, "new", "work", "--accept", "it holds :: true", "--scope", "a.txt", "--scope", "b.txt")
	code, _, errOut := te.run(RunGuard, "plan", "plan.md")
	if code != 1 || !strings.Contains(errOut, "plan: S3: writes notes.txt, which is outside the scope of the active task") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	te.Terminal = func() bool { return true }
	te.mustRun(t, RunTask, "amend", "--scope", "notes.txt")
	te.mustRun(t, RunGuard, "plan", "plan.md")
}

func newCriteriaTask(t *testing.T, te *testEnv, accept ...string) {
	t.Helper()
	te.write(t, "pkg/code.go", "package pkg\n\nfunc F() int { return 1 }\n")
	args := []string{"new", "work"}
	for _, a := range accept {
		args = append(args, "--accept", a)
	}
	te.mustRun(t, RunTask, args...)
}

func TestCriterionJourneyFromBaselineToProof(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	if code, _, errOut := te.run(RunVerify, "--baseline"); code != 1 || !strings.Contains(errOut, "needs an active task") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	// The marker starts unset, so ac1 fails with exit 1 until it holds "x".
	te.write(t, "marker", "unset\n")
	newCriteriaTask(t, te, "marker exists :: git grep --no-index -q -w x marker", "always fine :: exit 0", "someone looks", "the harness exists :: no-such-command-here")
	before := te.mustRun(t, RunTask, "show")
	out := te.mustRun(t, RunVerify, "--baseline", "--expect-fail", "ac1", "--expect-fail", "ac4")
	for _, want := range []string{"ac1: fail (expected)\n", "ac2: pass\n", "ac3: not-run (manual; not confirmed)\n",
		"ac4: blocked (a failure was declared, but exit 127 is the command not running, not the declared failure)\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("baseline lacks %q: %q", want, out)
		}
	}
	if n := te.count(t, "evidence"); n != 0 {
		t.Fatalf("a baseline wrote %d evidence records", n)
	}
	if after := te.mustRun(t, RunTask, "show"); after != before {
		t.Fatalf("a baseline moved the lifecycle:\n%s\n%s", before, after)
	}
	want := []string{"criterion ac1 baseline fail by legion exit=1 expected", "criterion ac2 baseline pass by legion exit=0",
		"criterion ac3 baseline not-run by legion", "criterion ac4 baseline blocked by legion exit=127"}
	if rows := te.entries(t, "phase = 'baseline'"); strings.Join(rows, "; ") != strings.Join(want, "; ") {
		t.Fatalf("baseline rows %v", rows)
	}
	if code, _, errOut := te.run(RunVerify, "--baseline", "--expect-fail", "ac9"); code != 2 || !strings.Contains(errOut, "ac9") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
	if code, _, errOut := te.run(RunVerify, "--baseline", "--json", "--rung", "1"); code != 2 || !strings.Contains(errOut, "--baseline takes only") {
		t.Fatalf("exit %d err %q", code, errOut)
	}

	te.Terminal = func() bool { return true }
	te.mustRun(t, RunTask, "amend", "--drop", "ac4")
	te.write(t, "marker", "x")
	_, out, errOut := te.run(RunVerify)
	if !strings.Contains(out, "ac1: fail -> pass  marker exists") || !strings.Contains(out, "ac2: pass -> pass  always fine") || !strings.Contains(out, "ac3: not-run -> not-run  someone looks") {
		t.Fatalf("the report shows before and after for each criterion: %q %q", out, errOut)
	}
	rows := te.entries(t, "phase = 'verify' AND kind = 'criterion'")
	if len(rows) != 3 || rows[0] != "criterion ac1 verify pass by legion exit=0 under-evidence" || rows[2] != "criterion ac3 verify not-run by legion under-evidence" {
		t.Fatalf("verify rows %v", rows)
	}
	var js map[string]any
	if err := json.Unmarshal([]byte(te.mustRun(t, RunVerify, "--status", "--json")), &js); err != nil {
		t.Fatal(err)
	}
	if crit, _ := js["criteria"].([]any); len(crit) != 3 || crit[0].(map[string]any)["latest"] != "pass" || crit[0].(map[string]any)["baseline"] != "fail" {
		t.Fatalf("criteria %v", js["criteria"])
	}
	te.write(t, "marker2", "changes the tree")
	if _, status, _ := te.run(RunVerify, "--status"); !strings.Contains(status, "ac1: fail -> not-run") {
		t.Fatalf("a pass for another tree is not proof of this one: %q", status)
	}
}

func TestACommandThatRanNoTestProvesNothing(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	newCriteriaTask(t, te, "the parser test passes :: echo 'ok  	example/pkg	0.01s [no tests to run]'", "always fine :: exit 0")
	code, out, _ := te.run(RunVerify)
	if code == 0 || !strings.Contains(out, "ac1: not-run -> not-run") || !strings.Contains(out, "ac2: not-run -> pass") ||
		!strings.Contains(out, "not proven: ac1 (not-run: the command ran no test)") {
		t.Fatalf("an unrelated green command and an empty run prove nothing about ac1: exit %d out %q", code, out)
	}
	if show := te.mustRun(t, RunTask, "show"); strings.Contains(show, "lifecycle: verified") {
		t.Fatalf("the task reached verified on an empty run: %q", show)
	}
	if rows := te.entries(t, "entry = 'ac1'"); len(rows) != 1 || rows[0] != "criterion ac1 verify not-run by legion exit=0 under-evidence" {
		t.Fatalf("rows %v", rows)
	}
}

func TestSupervisedJobForAWaitingSliceIsNotStarted(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("needs /bin/sh")
	}
	te := newTestEnv(t)
	te.repo(t)
	te.mustRun(t, RunTask, "new", "--supervised", "work", "--accept", "first part", "--accept", "second part")
	var shown map[string]any
	if err := json.Unmarshal([]byte(te.mustRun(t, RunTask, "show", "--json")), &shown); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		te.write(t, name, "1")
	}
	te.write(t, "plan.md", planOf(
		"| S1 | first | a.txt | - | - | no | `true` | ac1 | no |",
		"| S2 | second | b.txt | - | S1 | no | `true` | ac2 | no |"))
	te.mustRun(t, RunGuard, "plan", "plan.md")
	job := func(id, artifact string) map[string]any {
		return map[string]any{"id": id, "timeout": 5, "artifact": artifact,
			"workers": []any{[]any{"/bin/sh", "-c", "echo done > " + artifact}}, "verify": []any{"/bin/sh", "-c", "test -f " + artifact}}
	}
	plan, _ := json.Marshal(map[string]any{"task": shown["id"], "deadline": float64(te.Env.now().Unix() + 30), "slots": 2, "interval": 0.25,
		"jobs": []any{job("ac1", "a.out"), job("ac2", "b.out")}})
	te.write(t, "supervise.json", string(plan))
	code, out, errOut := te.run(RunTask, "supervise", filepath.Join(te.proj, "supervise.json"))
	var record map[string]any
	if err := json.Unmarshal([]byte(out), &record); err != nil {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	var seen []string
	for _, ev := range record["events"].([]any) {
		m := ev.(map[string]any)
		id, _ := m["id"].(string)
		reason, _ := m["reason"].(string)
		seen = append(seen, strings.TrimSpace(m["event"].(string)+" "+id+" "+reason))
	}
	got := strings.Join(seen, "; ")
	if code == 0 || !strings.Contains(got, "started ac1") || !strings.Contains(got, "passed ac1") ||
		!strings.Contains(got, "not-started ac2 waiting-slice: S2 waits for S1") || strings.Contains(got, "started ac2 ") && !strings.Contains(got, "not-started ac2") {
		t.Fatalf("exit %d events %s", code, got)
	}
	if _, err := os.Stat(filepath.Join(te.proj, "b.out")); err == nil {
		t.Fatal("the job of a waiting slice ran")
	}
}
