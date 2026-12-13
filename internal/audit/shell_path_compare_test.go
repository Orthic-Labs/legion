package audit

import (
	"encoding/json"
	"testing"
)

func shellPathComparisonFixture() (ShellPlan, ShellObservation) {
	plan := ShellPlan{RepositoryID: "r", PlanDigest: "p", InventoryGeneration: "g", InventoryDigest: "i", ProviderID: shellPlanProviderID, DenominatorDigest: "d", DenominatorCount: 2, Selected: []string{"deleted.sh", "current.sh"}, sourceDigests: map[string]string{"current.sh": "current"}, baseDigests: map[string]string{"deleted.sh": "base"}}
	obs := ShellObservation{RepositoryID: "r", PlanDigest: "p", InventoryGeneration: "g", InventoryDigest: "i", Coverage: ResultCoverage{DenominatorDigest: "d", Examined: 2}, AnalysisExamined: 2}
	return plan, obs
}

func TestShellPathComparisonSeparatesMissingAndContradictoryEvidence(t *testing.T) {
	plan := ShellPlan{RepositoryID: "r", PlanDigest: "p", InventoryGeneration: "g", InventoryDigest: "i", ProviderID: shellPlanProviderID, DenominatorDigest: "d", DenominatorCount: 2, Selected: []string{"a.sh", "b.sh"}, sourceDigests: map[string]string{"a.sh": "a", "b.sh": "b"}, baseDigests: map[string]string{}}
	obs := ShellObservation{RepositoryID: "r", PlanDigest: "p", InventoryGeneration: "g", InventoryDigest: "i", AnalysisExamined: 1, Coverage: ResultCoverage{DenominatorDigest: "d", Examined: 1}}
	paths := ShellPathEvidence{Applicable: []string{"a.sh"}, Examined: []string{"a.sh"}, SourceDigests: map[string]string{"a.sh": "a"}}
	c, err := CompareShellPaths(plan, obs, paths)
	if err != nil || c.Differs() || len(c.MissingExamined) != 1 || len(c.MissingApplicable) != 1 || len(c.MissingDigests) != 1 {
		t.Fatalf("incomplete: %+v %v", c, err)
	}
	paths.Examined = []string{"unexpected.sh"}
	paths.SourceDigests["a.sh"] = "changed"
	paths.SourceDigests["extra.sh"] = "other"
	c, err = CompareShellPaths(plan, obs, paths)
	if err != nil || !c.Differs() || len(c.UnexpectedExamined) != 1 || len(c.ChangedDigests) != 1 || len(c.UnexpectedDigests) != 1 {
		t.Fatalf("contradiction: %+v %v", c, err)
	}
	obs.InventoryDigest = "different"
	if _, err := CompareShellPaths(plan, obs, paths); err == nil {
		t.Fatal("accepted unbound observation")
	}
}

func TestShellPathComparisonBaseOnlyDeletionNeedsNoToolDigest(t *testing.T) {
	plan, obs := shellPathComparisonFixture()
	obs.SelectionLedger = []json.RawMessage{mustJSON(t, map[string]string{"path": "deleted.sh", "sourceSide": "base", "sourceDigest": "base", "disposition": "not-applicable", "reason": "deleted-source-has-no-selected-tool-input"})}
	paths := ShellPathEvidence{Examined: []string{"deleted.sh", "current.sh"}, Applicable: []string{"current.sh"}, SourceDigests: map[string]string{"current.sh": "current"}}
	if got, err := CompareShellPaths(plan, obs, paths); err != nil || got.Differs() || len(got.MissingDigests) != 0 {
		t.Fatalf("base-only deletion: %+v %v", got, err)
	}
}

func TestShellPathComparisonRejectsUnexpectedExcludedPath(t *testing.T) {
	plan, obs := shellPathComparisonFixture()
	obs.SelectionLedger = []json.RawMessage{mustJSON(t, map[string]string{"path": "deleted.sh", "sourceSide": "base", "sourceDigest": "base", "disposition": "not-applicable", "reason": "deleted-source-has-no-selected-tool-input"})}
	paths := ShellPathEvidence{Examined: []string{"deleted.sh", "current.sh"}, Applicable: []string{"deleted.sh", "current.sh"}, SourceDigests: map[string]string{"current.sh": "current"}}
	got, err := CompareShellPaths(plan, obs, paths)
	if err != nil || len(got.UnexpectedApplicable) != 1 || got.UnexpectedApplicable[0] != "deleted.sh" {
		t.Fatalf("excluded path applied: %+v %v", got, err)
	}
}

func TestShellPathComparisonReportsCountMismatch(t *testing.T) {
	plan, obs := shellPathComparisonFixture()
	obs.SelectionLedger = []json.RawMessage{mustJSON(t, map[string]string{"path": "deleted.sh", "sourceSide": "base", "sourceDigest": "base", "disposition": "not-applicable", "reason": "deleted-source-has-no-selected-tool-input"})}
	obs.AnalysisExamined = 1
	paths := ShellPathEvidence{Examined: []string{"deleted.sh", "current.sh"}, Applicable: []string{"current.sh"}, SourceDigests: map[string]string{"current.sh": "current"}}
	got, err := CompareShellPaths(plan, obs, paths)
	if err != nil || !got.CountMismatch || !got.Differs() {
		t.Fatalf("count mismatch: %+v %v", got, err)
	}
}

func TestShellPathComparisonReportsMissingCurrentDigest(t *testing.T) {
	plan, obs := shellPathComparisonFixture()
	obs.SelectionLedger = []json.RawMessage{mustJSON(t, map[string]string{"path": "deleted.sh", "sourceSide": "base", "sourceDigest": "base", "disposition": "not-applicable", "reason": "deleted-source-has-no-selected-tool-input"})}
	paths := ShellPathEvidence{Examined: []string{"deleted.sh", "current.sh"}, Applicable: []string{"current.sh"}, SourceDigests: map[string]string{}}
	got, err := CompareShellPaths(plan, obs, paths)
	if err != nil || len(got.MissingDigests) != 1 || got.MissingDigests[0] != "current.sh" {
		t.Fatalf("missing digest: %+v %v", got, err)
	}
}
