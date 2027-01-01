package deliverybench

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func unitFixture() Fixture {
	return Fixture{
		ID:           "unit",
		Requirements: []string{"contract", "caller"},
		Files:        []string{"contract.go", "caller.go"},
		Oracle: Oracle{
			Orders:       []string{"contract", "caller"},
			Edges:        []Edge{{From: "contract", To: "caller"}},
			Ready:        []string{"contract"},
			Requirements: []string{"contract", "caller"},
			Owner:        map[string]string{"contract.go": "contract", "caller.go": "caller"},
		},
	}
}

func passingUnitPlan() Plan {
	return Plan{
		Requirements: []string{"contract", "caller"},
		Orders: []Order{
			{ID: "contract", Requirements: []string{"contract"}, Writes: []string{"contract.go"}, Ready: true},
			{ID: "caller", Requirements: []string{"caller"}, Reads: []string{"contract.go"}, Writes: []string{"caller.go"}, After: []Edge{{From: "contract", To: "caller"}}},
		},
	}
}

func unitMeta(revision string) RunMeta {
	return RunMeta{
		Arm:             "baseline",
		Planner:         "fixture-adapter",
		Model:           "none-offline",
		Host:            "qualification-host",
		Permissions:     "permissions-digest",
		Context:         "context-digest",
		FixtureRevision: revision,
		CacheMode:       "none",
		Attempts:        1,
		Candidate:       "pass",
		Qualified:       "pass",
	}
}

func TestScorePlanRejectsMissedDependency(t *testing.T) {
	plan := passingUnitPlan()
	plan.Orders[1].After = nil
	got := ScorePlan(unitFixture(), plan)
	if got.MissedDependencies != 1 || got.Pass {
		t.Fatalf("missed dependency score = %#v", got)
	}
}

func TestScorePlanRejectsOwnershipAndRequirementLoss(t *testing.T) {
	plan := passingUnitPlan()
	plan.Orders[0].Requirements = nil
	plan.Orders[1].Writes = []string{"contract.go"}
	got := ScorePlan(unitFixture(), plan)
	if got.OwnershipConflicts != 1 || got.WrongOwners != 1 || got.RequirementsCovered != 1 || got.Pass {
		t.Fatalf("ownership/requirements score = %#v", got)
	}
}

func TestCompareWithMetaAcceptsMatchedRun(t *testing.T) {
	got, err := CompareWithMeta([]Fixture{unitFixture()}, map[string]Plan{"unit": passingUnitPlan()}, unitMeta("fixture-revision"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Run.Arm != "baseline" || got.Summary.Passes != 1 || !got.Scores[0].Pass {
		t.Fatalf("matched report = %#v", got)
	}
}

func TestCompareWithMetaRejectsUnmatchedConditions(t *testing.T) {
	meta := unitMeta("fixture-revision")
	meta.Context = ""
	if _, err := CompareWithMeta([]Fixture{unitFixture()}, map[string]Plan{"unit": passingUnitPlan()}, meta); err == nil {
		t.Fatal("expected incomplete matched-run metadata to be rejected")
	}
}

func TestCompareMatchedAcceptsSameConditions(t *testing.T) {
	baseline := unitMeta("fixture-revision")
	variant := unitMeta("fixture-revision")
	variant.Arm = "variant"
	variant.Candidate = "fail"
	variant.Qualified = "fail"
	got, err := CompareMatched(
		[]Fixture{unitFixture()},
		map[string]Plan{"unit": passingUnitPlan()},
		map[string]Plan{"unit": passingUnitPlan()},
		baseline,
		variant,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got.Baseline.Run.Arm != "baseline" || got.Variant.Run.Arm != "variant" {
		t.Fatalf("matched reports = %#v", got)
	}
}

func TestCompareMatchedRejectsDifferentContext(t *testing.T) {
	baseline := unitMeta("fixture-revision")
	variant := unitMeta("fixture-revision")
	variant.Arm = "variant"
	variant.Context = "different-context"
	if _, err := CompareMatched(nil, nil, nil, baseline, variant); err == nil {
		t.Fatal("expected different context to reject matched comparison")
	}
}

func TestRunCLIRejectsFixtureRevisionMismatch(t *testing.T) {
	dir := t.TempDir()
	fixturesPath := filepath.Join(dir, "fixtures.json")
	plansPath := filepath.Join(dir, "plans.json")
	metaPath := filepath.Join(dir, "meta.json")
	writeJSON(t, fixturesPath, struct {
		Schema   string    `json:"schema"`
		Fixtures []Fixture `json:"fixtures"`
	}{Schema: Schema, Fixtures: []Fixture{unitFixture()}})
	writeJSON(t, plansPath, PlanBundle{Schema: Schema, Plans: map[string]Plan{"unit": passingUnitPlan()}})
	writeJSON(t, metaPath, unitMeta("sha256:not-the-fixture"))
	var out, diag bytes.Buffer
	if code := RunCLI([]string{"score", "--fixtures", fixturesPath, "--plans", plansPath, "--meta", metaPath}, &out, &diag); code != 2 {
		t.Fatalf("exit code = %d, want 2; diag=%s", code, diag.String())
	}
	if out.Len() != 0 || !strings.Contains(diag.String(), "does not match") {
		t.Fatalf("out=%q diag=%q", out.String(), diag.String())
	}
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}
