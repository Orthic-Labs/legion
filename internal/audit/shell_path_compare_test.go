package audit

import "testing"

func TestShellPathComparisonSeparatesMissingAndContradictoryEvidence(t *testing.T) {
	plan := ShellPlan{RepositoryID: "r", ProviderID: shellPlanProviderID, DenominatorDigest: "d", DenominatorCount: 2, Selected: []string{"a.sh", "b.sh"}, sourceDigests: map[string]string{"a.sh": "a", "b.sh": "b"}, baseDigests: map[string]string{}}
	obs := ShellObservation{RepositoryID: "r", AnalysisExamined: 1, Coverage: ResultCoverage{DenominatorDigest: "d", Examined: 1}}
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
