package audit

import "testing"

func TestReconstructedFindingProjectsEvidenceAndLensFields(t *testing.T) {
	got, err := reconstructedFinding("native", map[string]any{"id": "f1", "severity": "warning"}, map[string]any{
		"details": map[string]any{
			"findingEvidence":  map[string]any{"f1": map[string]any{"ruleId": "R1", "message": "evidence message", "raw": 7}},
			"findingLocations": map[string]any{"f1": []any{"a.go:3", 9}},
			"lensFindings":     []any{map[string]any{"id": "f1", "reviewAxis": "correctness", "sourceQuote": "quoted", "ignored": true}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"id": "f1", "severity": "warning", "title": "R1", "message": "evidence message", "provider": "native", "locations": []string{"a.go:3"}, "evidence": map[string]any{"ruleId": "R1", "message": "evidence message", "raw": 7, "reviewAxis": "correctness", "sourceQuote": "quoted"}}
	if !sameJSON(got, want) {
		t.Fatalf("finding = %#v, want %#v", got, want)
	}
}

func TestReconstructedFindingUsesFallbacks(t *testing.T) {
	got, err := reconstructedFinding("provider", map[string]any{"id": "f2", "severity": "error"}, map[string]any{"details": map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if got["title"] != "Audit finding" || got["message"] != "Provider reported a finding" || !sameJSON(got["locations"], []string{}) || !sameJSON(got["evidence"], map[string]any{}) {
		t.Fatalf("fallback finding = %#v", got)
	}
}

func TestReconstructedFindingRequiresIdentity(t *testing.T) {
	if _, err := reconstructedFinding("p", map[string]any{"severity": "error"}, nil); err == nil {
		t.Fatal("missing id accepted")
	}
	if _, err := reconstructedFinding("p", map[string]any{"id": "f"}, nil); err == nil {
		t.Fatal("missing severity accepted")
	}
}
