package audit

import (
	"encoding/json"
	"strings"
	"testing"
)

func verifyFixture(t *testing.T) ([]byte, []byte) {
	t.Helper()
	plan := map[string]any{
		"schemaVersion": 1, "kind": "audit-provider-plan",
		"providers": []any{"alpha", "beta"},
		"seal":      map[string]any{"digest": "sha256:" + strings.Repeat("a", 64)},
		"binding":   map[string]any{"repositoryRevision": "rev"},
	}
	facts := map[string]any{
		"kind": "audit-facts", "checks": []any{map[string]any{"check": "alpha", "status": "pass"}, map[string]any{"check": "beta", "status": "pass"}},
		"provider_reconciliation": map[string]any{"providerResults": []any{
			map[string]any{"provider": "alpha", "status": "pass", "complete": true}, map[string]any{"provider": "beta", "status": "pass", "complete": true},
		}},
		"plan": map[string]any{
			"seal":    map[string]any{"digest": "sha256:" + strings.Repeat("a", 64)},
			"binding": map[string]any{"repositoryRevision": "rev"},
		},
	}
	p, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	f, err := json.Marshal(facts)
	if err != nil {
		t.Fatal(err)
	}
	return f, p
}

func TestVerifyProviderFactsExactFrozenSet(t *testing.T) {
	facts, plan := verifyFixture(t)
	if err := VerifyProviderFacts(facts, plan); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyProviderFactsRejectsMissingDuplicateAndUnbound(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"missing", func(r map[string]any) {
			r["providerResults"] = []any{map[string]any{"provider": "alpha", "status": "pass", "complete": true}}
		}},
		{"duplicate", func(r map[string]any) {
			r["providerResults"] = []any{map[string]any{"provider": "alpha", "status": "pass", "complete": true}, map[string]any{"provider": "alpha", "status": "pass", "complete": true}}
		}},
		{"unbound", func(r map[string]any) {
			r["providerResults"] = []any{map[string]any{"provider": "alpha", "status": "pass", "complete": true}, map[string]any{"provider": "other", "status": "pass", "complete": true}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			facts, plan := verifyFixture(t)
			var root map[string]any
			if err := json.Unmarshal(facts, &root); err != nil {
				t.Fatal(err)
			}
			r := root["provider_reconciliation"].(map[string]any)
			tc.mutate(r)
			facts, _ = json.Marshal(root)
			if err := VerifyProviderFacts(facts, plan); err == nil {
				t.Fatal("accepted invalid reconciliation")
			}
		})
	}
}
