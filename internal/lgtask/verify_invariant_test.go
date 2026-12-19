package lgtask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const lightGate = `"verify": {"commands": [{"name": "lint", "cmd": "exit 0", "rung": 0, "compiles": false}]}`

func docsTask(t *testing.T, te *testEnv, config, accept string) {
	t.Helper()
	te.repo(t)
	te.write(t, ".legion/config.json", config)
	te.write(t, "README.md", "one line of documentation\n")
	te.mustRun(t, RunTask, "new", "docs", "--accept", accept)
}

func lifecycleOf(t *testing.T, te *testEnv) string {
	t.Helper()
	for _, line := range strings.Split(te.mustRun(t, RunTask, "show"), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "state: "); ok {
			return strings.Fields(rest)[0]
		}
	}
	t.Fatal("lg-task show printed no state")
	return ""
}

func TestAFalseAcceptanceCommandNeverCompletesAnR0OnlyTask(t *testing.T) {
	te := newTestEnv(t)
	docsTask(t, te, `{"ladder": {"mode": "local"}, `+lightGate+`}`, "the page is right :: exit 1")
	code, out, errOut := te.run(RunVerify)
	if !strings.Contains(out, "depth: L0") || !strings.Contains(out, "R0 pass") || !strings.Contains(out, "R2 not-run   not-required") {
		t.Fatalf("the case needs a task whose depth requires only R0, and a green R0: %q %q", out, errOut)
	}
	if code != 1 || !strings.Contains(out, "ac1: not-run -> fail") || !strings.Contains(out, "not proven: ac1 (fail: exit 1)") {
		t.Fatalf("the criterion's own command ran and failed: exit %d out %q", code, out)
	}
	if got := lifecycleOf(t, te); got == "complete" || got == "verified" || got == "pending-acceptance" {
		t.Fatalf("a green R0 completed a task whose acceptance command is false: %s", got)
	}
	if rows := te.entries(t, "phase = 'verify' AND kind = 'criterion'"); len(rows) != 1 || rows[0] != "criterion ac1 verify fail by legion exit=1 under-evidence" {
		t.Fatalf("rows %v", rows)
	}
	if code, _, errOut := te.run(RunTask, "close"); code == 0 || !strings.Contains(errOut, "not complete") {
		t.Fatalf("close accepted it: exit %d %q", code, errOut)
	}
}

func TestACriterionThatCannotStartHereLeavesTheTaskOpen(t *testing.T) {
	for name, config := range map[string]string{
		"legacy configuration": `{` + lightGate + `}`,
		"managed repository":   `{"ladder": {"mode": "managed", "R0": {"source": "commands"}}, ` + lightGate + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			te := newTestEnv(t)
			docsTask(t, te, config, "the page is right :: exit 1")
			code, out, errOut := te.run(RunVerify)
			if code == 0 || !strings.Contains(out, "ac1: not-run -> blocked") || !strings.Contains(out, "not proven: ac1 (blocked: ") {
				t.Fatalf("exit %d out %q err %q", code, out, errOut)
			}
			if got := lifecycleOf(t, te); got == "complete" || got == "verified" || got == "pending-acceptance" {
				t.Fatalf("the task completed with a criterion that never ran: %s", got)
			}
		})
	}
}

func TestAnR0OnlyTaskCompletesOnItsOwnCriterionPass(t *testing.T) {
	te := newTestEnv(t)
	docsTask(t, te, `{"ladder": {"mode": "local"}, `+lightGate+`}`, "the page is right :: git grep --no-index -q documentation README.md")
	out := te.mustRun(t, RunVerify)
	if !strings.Contains(out, "depth: L0") || !strings.Contains(out, "ac1: not-run -> pass") || strings.Contains(out, "not proven") {
		t.Fatalf("out %q", out)
	}
	if got := lifecycleOf(t, te); got != "complete" {
		t.Fatalf("lifecycle %s, want complete", got)
	}
	te.mustRun(t, RunTask, "close")
}

func TestACriterionThatChangesTheTreeIsNotProof(t *testing.T) {
	te := newTestEnv(t)
	docsTask(t, te, `{"ladder": {"mode": "local"}, `+lightGate+`}`, "the page is right :: git grep --no-index -q documentation README.md && echo changed > notes.txt")
	code, out, _ := te.run(RunVerify)
	if code == 0 || !strings.Contains(out, "not proven: ac1 (not-run: the tree changed while the command ran)") {
		t.Fatalf("exit %d out %q", code, out)
	}
	if got := lifecycleOf(t, te); got == "complete" || got == "verified" {
		t.Fatalf("lifecycle %s", got)
	}
	if rows := te.entries(t, "phase = 'verify' AND kind = 'criterion'"); len(rows) != 1 || rows[0] != "criterion ac1 verify not-run by legion exit=0 under-evidence" {
		t.Fatalf("rows %v", rows)
	}
}

func TestCloseNeedsEachCriterionProvenOnTheCompletingTree(t *testing.T) {
	te := newTestEnv(t)
	docsTask(t, te, `{"ladder": {"mode": "local"}, `+lightGate+`}`, "the page is right :: git grep --no-index -q documentation README.md")
	te.mustRun(t, RunVerify)
	st, err := te.Env.openRepo(te.proj, "lg-verify")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.S.DB.Exec("DELETE FROM evidence_entries"); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if code, _, errOut := te.run(RunTask, "close"); code != 1 || !strings.Contains(errOut, "no pass of its own is recorded for ac1 (not-run)") {
		t.Fatalf("a complete state with no criterion proof was closed: exit %d %q", code, errOut)
	}
}

func TestASliceCommandThatChangesWhatItCheckedIsNotProof(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	activatePlan(t, te, chainPlan("git grep --no-index -q ok a.txt && echo bad > a.txt", "exit 0"))
	te.write(t, "a.txt", "ok\n")
	code, out, errOut := te.run(RunVerify, "--slice", "S1")
	if code != 1 || !strings.Contains(out, "slice S1: not-run") || !strings.Contains(out, "changed while the command ran") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	if raw, _ := os.ReadFile(filepath.Join(te.proj, "a.txt")); strings.TrimSpace(string(raw)) != "bad" {
		t.Fatalf("the command did not run to its end: %q", raw)
	}
	if rows := te.entries(t, "kind = 'slice'"); len(rows) != 1 || rows[0] != "slice S1 verify not-run by legion exit=0" {
		t.Fatalf("rows %v", rows)
	}
	if status := te.mustRun(t, RunGuard, "plan", "status"); !strings.Contains(status, "S1 ready") || strings.Contains(status, "S1 proven") {
		t.Fatalf("status %q", status)
	}
	if code, _, errOut := te.run(RunVerify, "--slice", "S2"); code != 1 || !strings.Contains(errOut, "S1 has no current pass") {
		t.Fatalf("the dependent was verified on it: exit %d %q", code, errOut)
	}
}

func TestASliceInputOutsideTheTreeIsComparedToo(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	te.write(t, ".gitignore", ".legion/\ngen.txt\n")
	te.write(t, "gen.txt", "ok\n")
	activatePlan(t, te, planOf(
		"| S1 | generated | gen.txt | - | - | no | `git grep --no-index -q ok gen.txt && echo bad > gen.txt` | ac1 | no |"))
	code, out, errOut := te.run(RunVerify, "--slice", "S1")
	if code != 1 || !strings.Contains(out, "slice S1: not-run (the inputs of S1 changed while the command ran)") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestASharedCommandThatChangesAMemberProvesNeither(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	te.write(t, ".legion/config.json", `{"ladder": {"mode": "local"}, "budget": {"expensive": ["^sh build\\.sh"]}}`)
	te.write(t, "build.sh", "echo changed > a.txt\n")
	activatePlan(t, te, planOf(
		"| S1 | types | a.txt | - | - | no | `sh build.sh` | ac1 | no |",
		"| S2 | handlers | b.txt | - | S1 | no | `sh build.sh` | - | no |"))
	code, out, errOut := te.run(RunVerify, "--slice", "S2")
	if code != 1 || !strings.Contains(out, "slice S2: not-run") || strings.Contains(out, "also proves") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	if rows := te.entries(t, "kind = 'slice' AND result = 'pass'"); len(rows) != 0 {
		t.Fatalf("a pass was stored for content that changed: %v", rows)
	}
}

func TestASliceProofIsBoundToTheInputsCheckedBeforeTheRun(t *testing.T) {
	te := newTestEnv(t)
	te.repo(t)
	activatePlan(t, te, chainPlan("exit 0", "exit 0"))
	te.mustRun(t, RunVerify, "--slice", "S1")
	if status := te.mustRun(t, RunGuard, "plan", "status"); !strings.Contains(status, "S1 proven") {
		t.Fatalf("status %q", status)
	}
	te.write(t, "a.txt", "edited after the proof\n")
	if status := te.mustRun(t, RunGuard, "plan", "status"); strings.Contains(status, "S1 proven") {
		t.Fatalf("a proof outlived its inputs: %q", status)
	}
}
