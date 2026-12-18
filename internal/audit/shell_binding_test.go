package audit

import (
	"encoding/json"
	"errors"
	"testing"
)

const shellBindingDigest = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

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

func TestShellBindingRejectsUntrustedSelectionInputs(t *testing.T) {
	sum := digestOf(`[1,"repo","gen",[{"dependencies":[],"digest":"` + shellBindingDigest + `","packageScripts":[],"path":"gone.sh","sourceFile":false,"symbols":[]}]]`)
	validInventory := shellBindingInventory("gone.sh", "repo", "gen", sum)
	validPlan := shellBindingPlan(t, sum)

	bound, err := ParseShellPlanWithInventory(validPlan, validInventory)
	if err != nil || len(bound.Selected) != 1 || bound.Selected[0] != "gone.sh" {
		t.Fatalf("valid binding: %+v %v", bound, err)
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
}
