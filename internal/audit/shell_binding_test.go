package audit

import (
	"encoding/json"
	"errors"
	"testing"
)

const shellBindingDigest = shellEmptyConfig

func shellBindingInventory(path, repository, generation, digest string) []byte {
	return []byte(`{"schemaVersion":1,"repositoryId":"` + repository + `","generation":"` + generation + `","entries":[{"path":"` + path + `","digest":"` + shellBindingDigest + `"}],"digest":"` + digest + `"}`)
}

func shellBindingPlan(t *testing.T, sum string) []byte {
	sourceSides := map[string]any{"gone.sh": "base"}
	t.Helper()
	// Independent Rust inventory.rs canonical tuple: (inventory digest,
	// normalized selector, selected InventoryEntry list). Keep bytes literal so
	// this fixture cannot derive its expected denominator from Go production.
	denominator := digestOf(`["` + sum + `",{"extensions":["sh","bash","ksh","dash"],"op":"anyExtension"},[{"dependencies":[],"digest":"` + shellBindingDigest + `","packageScripts":[],"path":"gone.sh","sourceFile":false,"symbols":[]}]]`)
	data := shellPlanFixture(t, nil, sourceSides)
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	native := doc["nativePlan"].(map[string]any)
	plan := native["plan"].(map[string]any)
	provider := plan["providers"].([]any)[0].(map[string]any)
	cfg := provider["configuration"].(map[string]any)
	cfg["denominatorDigest"] = denominator
	plan["inventoryDigest"] = sum
	doc["binding"].(map[string]any)["inventoryDigest"] = sum
	return mustJSON(t, doc)
}

func shellDeletedObservation() ShellObservation {
	return ShellObservation{
		RepositoryID: "repo", PlanDigest: "sha256:plan", InventoryDigest: "sha256:inv", InventoryGeneration: "gen",
		Coverage:        ResultCoverage{DenominatorDigest: "sha256:den"},
		SelectionLedger: []json.RawMessage{json.RawMessage(`{"path":"gone.sh","sourceSide":"base","sourceDigest":"` + shellBindingDigest + `","disposition":"not-applicable","reason":"deleted-source-has-no-selected-tool-input"}`)},
	}
}

func TestShellBindingRejectsUntrustedSelectionInputs(t *testing.T) {
	sum := digestOf(`[1,"repo","gen",[{"dependencies":[],"digest":"` + shellBindingDigest + `","packageScripts":[],"path":"gone.sh","sourceFile":false,"symbols":[]}]]`)
	validInventory := shellBindingInventory("gone.sh", "repo", "gen", sum)
	validPlan := shellBindingPlan(t, sum)

	bound, err := ParseShellPlanWithInventory(validPlan, validInventory)
	if err != nil || len(bound.Selected) != 1 || bound.Selected[0] != "gone.sh" {
		t.Fatalf("valid binding: %+v %v", bound, err)
	}
	obs := shellDeletedObservation()
	obs.Coverage.DenominatorDigest = bound.DenominatorDigest
	obs.InventoryDigest = sum
	if got, err := CompareShellSelection(bound, obs); err != nil || len(got) != 1 || got[0] != "gone.sh" {
		t.Fatalf("valid deleted-source selection: %v %v", got, err)
	}

	cases := map[string]func() ([]byte, []byte){
		"mismatched identity": func() ([]byte, []byte) {
			var doc map[string]any
			if err := json.Unmarshal(validPlan, &doc); err != nil {
				t.Fatal(err)
			}
			doc["repository"] = "other"
			doc["nativePlan"].(map[string]any)["plan"].(map[string]any)["repositoryId"] = "other"
			return mustJSON(t, doc), validInventory
		},
		"wrong sourceSides": func() ([]byte, []byte) {
			var doc map[string]any
			if err := json.Unmarshal(validPlan, &doc); err != nil {
				t.Fatal(err)
			}
			cfg := doc["nativePlan"].(map[string]any)["plan"].(map[string]any)["providers"].([]any)[0].(map[string]any)["configuration"].(map[string]any)
			cfg["sourceSides"] = map[string]string{"gone.sh": "working"}
			return mustJSON(t, doc), validInventory
		},
		"wrong denominator": func() ([]byte, []byte) {
			var doc map[string]any
			if err := json.Unmarshal(validPlan, &doc); err != nil {
				t.Fatal(err)
			}
			cfg := doc["nativePlan"].(map[string]any)["plan"].(map[string]any)["providers"].([]any)[0].(map[string]any)["configuration"].(map[string]any)
			cfg["denominatorCount"] = 2
			return mustJSON(t, doc), validInventory
		},
	}
	for name, makeCase := range cases {
		t.Run(name, func(t *testing.T) {
			plan, inventory := makeCase()
			if _, err := ParseShellPlanWithInventory(plan, inventory); !errors.Is(err, ErrShellPlan) {
				t.Fatalf("err=%v", err)
			}
		})
	}

	t.Run("duplicate selection", func(t *testing.T) {
		duplicate := obs
		duplicate.Coverage.DenominatorDigest = bound.DenominatorDigest
		duplicate.SelectionLedger = append(duplicate.SelectionLedger, duplicate.SelectionLedger[0])
		if _, err := CompareShellSelection(bound, duplicate); !errors.Is(err, ErrShellSelection) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("missing selection record", func(t *testing.T) {
		missing := obs
		missing.Coverage.DenominatorDigest = bound.DenominatorDigest
		missing.SelectionLedger = nil
		if _, err := CompareShellSelection(bound, missing); !errors.Is(err, ErrShellSelection) {
			t.Fatalf("err=%v", err)
		}
	})
}
