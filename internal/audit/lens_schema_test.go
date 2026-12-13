package audit

import "testing"

func schemaFinding(lens string) map[string]any {
	return map[string]any{
		"id": "f1", "lens": lens, "anchor": map[string]any{"path": "a.go", "line": 1, "text": "return 1"},
		"severity": "medium", "confidence": "confirmed", "evidence": []any{"a.go:1"},
		"failureScenario": "fails", "action": "fix", "verifyStatus": "unverified",
	}
}

func TestVerifyLensSchemaAcceptsRegisteredBaseLens(t *testing.T) {
	finding := schemaFinding("naming")
	result := map[string]any{"findings": []any{map[string]any{"id": "f1"}}, "details": map[string]any{"lensFindings": []any{finding}}}
	if err := verifyLensSchema("reasoning.naming", map[string]any{}, result); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyLensSchemaRejectsWireAndDetailIDMismatch(t *testing.T) {
	finding := schemaFinding("naming")
	result := map[string]any{"findings": []any{map[string]any{"id": "other"}}, "details": map[string]any{"lensFindings": []any{finding}}}
	if err := verifyLensSchema("reasoning.naming", nil, result); err == nil {
		t.Fatal("detail finding absent from top-level findings was accepted")
	}
	result["details"].(map[string]any)["lensFindings"] = "camelCase payload"
	if err := verifyLensSchema("reasoning.naming", nil, result); err == nil {
		t.Fatal("non-array lensFindings was accepted")
	}
}

func TestVerifyLensSchemaValidatesSemanticReviewAndChangeRisk(t *testing.T) {
	correctness := schemaFinding("correctness")
	correctness["reviewAxis"] = "spec"
	correctness["sourceQuote"] = "must be true"
	correctness["sourceLocation"] = "spec.md:4"
	correctness["disposition"] = "wrong"
	correctness["changeAttribution"] = map[string]any{"status": "introduced", "reason": "new", "baselineEvidence": []any{"old.go:2"}}
	result := map[string]any{"findings": []any{map[string]any{"id": "f1"}}, "details": map[string]any{
		"lensFindings": []any{correctness}, "semanticReview": map[string]any{"axis": "spec", "status": "findings", "reason": "one issue", "sources": []any{map[string]any{"location": "spec.md:4", "quote": "must be true"}}},
	}}
	if err := verifyLensSchema("reasoning.correctness", map[string]any{"reviewContext": map[string]any{"mode": "whole-repo"}}, result); err != nil {
		t.Fatal(err)
	}
	delete(result["details"].(map[string]any), "semanticReview")
	if err := verifyLensSchema("reasoning.correctness", nil, result); err == nil {
		t.Fatal("missing semantic review was accepted")
	}

	archResult := map[string]any{"findings": []any{}, "details": map[string]any{"lensFindings": []any{}, "changeRisk": map[string]any{"reversibility": "reversible", "blastRadius": "service", "reason": "migration", "beforeEvidence": []any{}, "afterEvidence": []any{}}}}
	if err := verifyLensSchema("reasoning.architecture", nil, archResult); err == nil {
		t.Fatal("unsupported no-evidence reversible change risk was accepted")
	}
}
