package audit

import (
	"encoding/json"
	"testing"
)

func shellPlanFixture(t *testing.T, providers []any, source map[string]any) []byte {
	t.Helper()
	plan := map[string]any{"schemaVersion": 2, "repositoryId": "repo", "inventoryGeneration": "gen", "inventoryDigest": "sha256:inv", "providers": providers}
	provider := map[string]any{"id": shellPlanProviderID, "version": "1.0.0", "configuration": map[string]any{"selector": json.RawMessage(ShellDefaultSelector), "denominatorKind": "selected-scope", "denominatorDigest": "sha256:den", "denominatorCount": len(source), "runner": map[string]any{"module": shellPlanProviderID}, "sourceSides": source}}
	if len(providers) == 0 {
		plan["providers"] = []any{provider}
	}
	native := map[string]any{"schemaVersion": 1, "plan": plan, "digest": "sha256:plan", "signature": nil}
	return mustJSON(t, map[string]any{"schemaVersion": 1, "kind": "audit-provider-plan", "repository": "repo", "planDigest": "sha256:plan", "planSignature": nil, "binding": map[string]any{"repositoryRevision": "gen", "inventoryDigest": "sha256:inv"}, "nativePlan": native})
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseShellPlanDoesNotInventSelection(t *testing.T) {
	got, err := ParseShellPlan(shellPlanFixture(t, nil, map[string]any{"z.sh": nil, "a.BASH": nil}))
	if err != nil || got.ProviderID != shellPlanProviderID || got.Selected != nil {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

func TestParseShellPlanRejectsDuplicateProvider(t *testing.T) {
	data := shellPlanFixture(t, nil, map[string]any{"a.sh": nil})
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var native map[string]any = doc["nativePlan"].(map[string]any)
	plan := native["plan"].(map[string]any)
	provider := plan["providers"].([]any)[0]
	plan["providers"] = []any{provider, provider}
	data = mustJSON(t, doc)
	if _, err := ParseShellPlan(data); err == nil {
		t.Fatal("duplicate provider accepted")
	}
}

func TestParseShellPlanFailsClosedOnMissingDenominatorIdentity(t *testing.T) {
	data := shellPlanFixture(t, nil, nil)
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	native := doc["nativePlan"].(map[string]any)
	plan := native["plan"].(map[string]any)
	provider := plan["providers"].([]any)[0].(map[string]any)
	cfg := provider["configuration"].(map[string]any)
	delete(cfg, "denominatorDigest")
	if _, err := ParseShellPlan(mustJSON(t, doc)); err == nil {
		t.Fatal("missing denominator accepted")
	}
}

func TestShellDenominatorCanonicalizesObjectOrder(t *testing.T) {
	a, err := shellSortedJSON([]byte(`{"z":1,"a":{"y":2,"x":3}}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := shellSortedJSON([]byte(`{"a":{"x":3,"y":2},"z":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatalf("canonical order differs: %s vs %s", a, b)
	}
}

func TestShellNormalizedEntryPreservesOversizeIdentity(t *testing.T) {
	got, err := shellNormalizedEntry([]byte(`{"digest":"oversize:33554433:sha1:` + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + `","path":"a.sh"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"dependencies":[],"digest":"oversize:33554433:sha1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","packageScripts":[],"path":"a.sh","sourceFile":false,"symbols":[]}` {
		t.Fatalf("normalized entry = %s", got)
	}
}

func TestShellDenominatorDigestsIncludeOnlySealedSelectedEntries(t *testing.T) {
	sealed := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	base := "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	inventory := mustJSON(t, map[string]any{
		"digest": "sha256:inventory", "entries": []any{
			map[string]any{"path": "a.sh", "digest": sealed},
			map[string]any{"path": "b.sh", "digest": nil},
			map[string]any{"path": "c.sh", "digest": "sha1:unsealed"},
			map[string]any{"path": "gone.sh", "digest": base},
		},
	})
	baseDigests := map[string]string{}
	sourceDigests := map[string]string{}
	if _, err := shellDenominatorDigest(inventory, ShellDefaultSelector, []string{"a.sh", "b.sh", "c.sh", "gone.sh"}, map[string]any{"gone.sh": "base"}, baseDigests, sourceDigests); err != nil {
		t.Fatal(err)
	}
	if sourceDigests["a.sh"] != sealed || sourceDigests["gone.sh"] != base || len(sourceDigests) != 2 {
		t.Fatalf("source digests = %#v", sourceDigests)
	}
	if baseDigests["gone.sh"] != base {
		t.Fatalf("base digests = %#v", baseDigests)
	}
}
