package audit

import "testing"

// An incomplete data projection, never a producer receipt.
func shellObservationFixture(version int) map[string]any {
	analysis := map[string]any{
		"denominator":     map[string]any{"expected": 2, "examined": 1},
		"coverageGaps":    []any{map[string]any{"kind": "scanner-input-unexamined", "path": "a.sh"}},
		"selectionLedger": []any{}, "lossLedger": []any{}, "candidates": []any{},
	}
	result := map[string]any{
		"schema_version": 1, "provider": shellPlanProviderID, "applicable": true, "required": true,
		"status": "partial", "complete": false, "coverage_gaps": []string{"partial"}, "degradation": []string{}, "findings": []any{},
		"coverage": map[string]any{"denominator_digest": "sha256:denom", "expected": 2, "examined": 1, "gaps": []string{"partial"}},
		"details":  map[string]any{"analysis": analysis, "candidates": []any{}},
	}
	return map[string]any{
		"schema_version": version, "targets": []string{"repo"},
		"claims":          map[string]any{"planDigest": "sha256:plan", "planSignature": nil, "inventoryDigest": "sha256:inv", "inventoryGeneration": "gen"},
		"providerResults": []any{map[string]any{"provider": shellPlanProviderID, "result": result, "skipped": false}},
	}
}

func TestShellObservationReportVersions(t *testing.T) {
	for _, v := range []int{1, 2} {
		root := shellObservationFixture(v)
		plan := ShellPlan{ProviderID: shellPlanProviderID, RepositoryID: "repo", PlanDigest: "sha256:plan", InventoryGeneration: "gen", InventoryDigest: "sha256:inv", DenominatorDigest: "sha256:denom"}
		if v == 2 {
			plan.PlanSignature = "sig"
			root["claims"].(map[string]any)["planSignature"] = "sig"
		}
		o, err := ParseShellObservation(mustJSON(t, root))
		if err != nil || !o.BoundTo(plan) || o.ProviderComplete || o.Coverage.Expected != 2 || o.Coverage.Examined != 1 || len(o.CoverageGaps) != 1 || o.ProviderGaps != 1 {
			t.Fatalf("version %d: %+v, %v", v, o, err)
		}
		plan.InventoryGeneration = "stale"
		if o.BoundTo(plan) {
			t.Fatal("bound to stale generation")
		}
	}
}

func TestShellObservationMalformed(t *testing.T) {
	for _, key := range []string{"planDigest", "planSignature", "inventoryDigest", "inventoryGeneration", "targets", "skipped", "duplicate", "conflict", "coverage", "analysis", "ledger", "schema", "wrapped"} {
		root := shellObservationFixture(2)
		row := root["providerResults"].([]any)[0].(map[string]any)
		result := row["result"].(map[string]any)
		details := result["details"].(map[string]any)
		switch key {
		case "targets":
			delete(root, key)
		case "skipped":
			row[key] = true
		case "duplicate":
			root["providerResults"] = []any{row, row}
		case "conflict":
			result["provider"] = "other"
		case "coverage":
			result[key] = nil
		case "analysis":
			details[key] = nil
		case "ledger":
			details["analysis"].(map[string]any)["lossLedger"] = nil
		case "schema":
			root["schema_version"] = 4
		case "wrapped":
			root["extensions"] = map[string]any{"providerResults": root["providerResults"]}
			delete(root, "providerResults")
		default:
			delete(root["claims"].(map[string]any), key)
		}
		if _, err := ParseShellObservation(mustJSON(t, root)); err == nil {
			t.Fatalf("accepted malformed %s", key)
		}
	}
}
