package dependencyprogram

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func qualifiedProgram(t *testing.T) (Program, string) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"PLAN-REWRITE.md", "PLAN.md", "BASELINE.md", "LOAD.md", "declare_once.py"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("receipt\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p := Program{
		Schema: ProgramSchema, PlanRef: "PLAN-REWRITE.md",
		Evidence: []Evidence{
			{ID: "plan-rewrite", Path: "PLAN-REWRITE.md", Kind: "locked-plan"},
			{ID: "detail-plan", Path: "PLAN.md", Kind: "source-plan"},
			{ID: "baseline", Path: "BASELINE.md", Kind: "inventory"},
			{ID: "load", Path: "LOAD.md", Kind: "measurement"},
			{ID: "declare-once", Path: "declare_once.py", Kind: "script"},
		},
	}
	for i, c := range contracts {
		s := Stage{Number: i, Name: c.Name, Depends: append([]int(nil), c.Depends...), Evidence: append([]string(nil), c.Evidence...), Status: "qualified", Proof: Proof{Checks: map[string]bool{}}}
		for _, check := range c.Checks {
			s.Proof.Checks[check] = true
		}
		if c.WorkLimit {
			s.Proof.WorkSeconds = 100
		}
		for _, metric := range c.Metrics {
			s.Proof.Metrics = append(s.Proof.Metrics, Metric{Name: metric, Baseline: 100, Observed: 100, Unit: "unit", Measured: true})
		}
		p.Stages = append(p.Stages, s)
	}
	return p, root
}

func TestLockedStageContracts(t *testing.T) {
	want := []string{"Gate and CI first", "Prepare", "Declare once", "Cumulative features", "Up to date", "Fewer external libraries", "Off Tauri", "Windows generation"}
	got := Contracts()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("stages = %v, want %v", got, want)
	}
	if !sameInts(contracts[1].Depends, nil) || !sameInts(contracts[2].Depends, []int{0, 1}) || !sameInts(contracts[7].Depends, []int{6}) {
		t.Fatalf("locked prerequisites changed: stage1=%v stage2=%v stage7=%v", contracts[1].Depends, contracts[2].Depends, contracts[7].Depends)
	}
}

func TestQualifiedStageRequiresQualifiedPrerequisites(t *testing.T) {
	p, root := qualifiedProgram(t)
	p.Stages[0].Status = "blocked"
	report, err := Evaluate(p, root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Stages[0].Qualified {
		t.Fatal("blocked stage qualified")
	}
	if !report.Stages[1].Qualified {
		t.Fatal("stage 1 may qualify beside stage 0 when its own proof is complete")
	}
	if report.Stages[2].Qualified {
		t.Fatal("stage 2 advanced without both stage 0 and stage 1")
	}
	if !contains(report.Stages[2].Missing, "stage 0 is not qualified") {
		t.Fatalf("stage 2 missing = %v", report.Stages[2].Missing)
	}
}

func TestReported110PercentBreachDoesNotAdvance(t *testing.T) {
	p, root := qualifiedProgram(t)
	p.Stages[6].Proof.Metrics[1].Observed = 111
	report, err := Evaluate(p, root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Stages[6].Qualified {
		t.Fatal("stage 6 qualified despite memory breach")
	}
	if report.Stages[7].Qualified {
		t.Fatal("stage 7 advanced after stage 6 breach")
	}
	if !contains(report.Stages[6].Failures, "memory 111.000 exceeds 110% of 100.000") {
		t.Fatalf("failures = %v", report.Stages[6].Failures)
	}
}

func TestClaimedQualificationWithoutProofIsBlocked(t *testing.T) {
	p, root := qualifiedProgram(t)
	p.Stages[3].Proof.Checks["behavior_check"] = false
	report, err := Evaluate(p, root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Stages[3].Qualified {
		t.Fatal("stage 3 qualified with failed proof")
	}
	if !contains(report.Stages[3].Failures, "missing or failed check: behavior_check") {
		t.Fatalf("failures = %v", report.Stages[3].Failures)
	}
}

func TestRunCLIIsReadOnlyAndReportsBlocker(t *testing.T) {
	p, root := qualifiedProgram(t)
	p.Stages[7].Proof.Metrics[0].Observed = 111
	programPath := filepath.Join(root, "program.json")
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(programPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(programPath)
	if err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	code := RunCLI([]string{"evaluate", "--program", programPath, "--root", root, "--stage", "7"}, &out, &diag)
	if code != 1 || diag.Len() != 0 {
		t.Fatalf("code=%d diag=%q output=%s", code, diag.String(), out.String())
	}
	after, err := os.ReadFile(programPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("evaluator modified program")
	}
}

func TestMalformedEvidenceIsInvalidInput(t *testing.T) {
	p, root := qualifiedProgram(t)
	p.Stages[0].Evidence = nil
	if _, err := Evaluate(p, root, nil); err == nil || !strings.Contains(err.Error(), "missing evidence") {
		t.Fatalf("error = %v", err)
	}
}
