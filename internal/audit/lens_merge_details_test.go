package audit

import "testing"

func TestMergeLensDetailsSemanticReviewMatchesRustPrecedence(t *testing.T) {
	details := map[string]any{"keep": "writer"}
	parts := []lensPart{
		{number: 1, result: map[string]any{"details": map[string]any{"semanticReview": map[string]any{"axis": "spec", "status": "pass", "reason": "ok", "sources": []any{"a:1"}}}}},
		{number: 2, result: map[string]any{"details": map[string]any{"semanticReview": map[string]any{"axis": "spec", "status": "findings", "reason": "bad", "sources": []any{"b:2"}}}}},
	}
	if err := mergeLensDetails(details, parts, true); err != nil {
		t.Fatal(err)
	}
	review := details["semanticReview"].(map[string]any)
	if review["status"] != "unproven" || review["reason"] != "part 1: ok; part 2: bad; some packet parts are not yet reviewed" {
		t.Fatalf("unexpected review: %#v", review)
	}
	if len(review["sources"].([]any)) != 2 || details["keep"] != "writer" {
		t.Fatalf("review sources or unrelated writer changed: %#v", details)
	}
}

func TestMergeLensDetailsChangeRiskDeduplicatesEvidence(t *testing.T) {
	details := map[string]any{}
	parts := []lensPart{
		{number: 1, result: map[string]any{"details": map[string]any{"changeRisk": map[string]any{"reversibility": "reversible", "blastRadius": "service", "reason": "migration", "beforeEvidence": []any{"a.go:1"}, "afterEvidence": []any{"b.go:2"}}}}},
		{number: 2, result: map[string]any{"details": map[string]any{"changeRisk": map[string]any{"reversibility": "one-way", "blastRadius": "service", "reason": "migration", "beforeEvidence": []any{"a.go:1"}, "afterEvidence": []any{"c.go:3"}}}}},
	}
	if err := mergeLensDetails(details, parts, false); err != nil {
		t.Fatal(err)
	}
	risk := details["changeRisk"].(map[string]any)
	if risk["reversibility"] != "one-way" || risk["blastRadius"] != "service" || risk["reason"] != "migration" || len(risk["beforeEvidence"].([]any)) != 1 || len(risk["afterEvidence"].([]any)) != 2 {
		t.Fatalf("unexpected risk: %#v", risk)
	}
}

func TestMergeLensDetailsPreservesAbsentRecords(t *testing.T) {
	details := map[string]any{"semanticReview": "existing", "changeRisk": "existing"}
	if err := mergeLensDetails(details, nil, false); err != nil {
		t.Fatal(err)
	}
	if details["semanticReview"] != "existing" || details["changeRisk"] != "existing" {
		t.Fatalf("absent records were overwritten: %#v", details)
	}
}
