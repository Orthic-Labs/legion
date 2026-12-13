package audit

import (
	"encoding/json"
	"testing"
)

func TestShellSelectionChecksFrozenDigestAndSide(t *testing.T) {
	plan := ShellPlan{RepositoryID: "repo", ProviderID: shellPlanProviderID, PlanDigest: "plan", InventoryDigest: "inv", InventoryGeneration: "gen", DenominatorDigest: "den", baseDigests: map[string]string{"gone.sh": "source"}}
	obs := ShellObservation{RepositoryID: "repo", PlanDigest: "plan", InventoryDigest: "inv", InventoryGeneration: "gen", Coverage: ResultCoverage{DenominatorDigest: "den"}}
	if _, err := CompareShellSelection(plan, obs); err == nil {
		t.Fatal("accepted missing deletion")
	}
	row := map[string]string{"path": "gone.sh", "sourceSide": "base", "sourceDigest": "source", "disposition": "not-applicable", "reason": "deleted-source-has-no-selected-tool-input"}
	obs.SelectionLedger = []json.RawMessage{mustJSON(t, row)}
	if got, err := CompareShellSelection(plan, obs); err != nil || len(got) != 1 || got[0] != "gone.sh" {
		t.Fatalf("%v %v", got, err)
	}
	for k, v := range row {
		row[k] = "incorrect"
		obs.SelectionLedger[0] = mustJSON(t, row)
		if _, err := CompareShellSelection(plan, obs); err == nil {
			t.Fatalf("accepted wrong %s", k)
		}
		row[k] = v
	}
	plan.baseDigests["other.sh"] = "other"
	obs.SelectionLedger = []json.RawMessage{mustJSON(t, row), mustJSON(t, row)}
	if _, err := CompareShellSelection(plan, obs); err == nil {
		t.Fatal("accepted duplicate")
	}
}
