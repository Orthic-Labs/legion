package audit

import "testing"

func TestArchitectureFindingParity(t *testing.T) {
	_, err := ArchitectureFinding(map[string]any{"dependencyPath": []any{"a", "b"}, "scenario": "request", "affectedConsumers": []any{"cli"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ArchitectureFinding(map[string]any{"scenario": "request"}); err == nil {
		t.Fatal("missing dependency path accepted")
	}
	a, err := AnalyzeArchitecture(map[string]any{"projection": map[string]any{"auditFacts": map[string]any{"dependencyEdges": []any{"edge"}}}})
	if err != nil || a.Status != "pass" || !a.Complete || a.Examined != 1 {
		t.Fatalf("analysis = %#v, %v", a, err)
	}
}

func TestArchitectureDocumentAndCompatibilityParity(t *testing.T) {
	r, err := CompatibilityFinding(map[string]any{"producerVersion": "1", "consumerVersion": "1", "platform": "linux", "contract": "c", "expected": true, "observed": true, "evidenceRefs": []any{"e"}})
	if err != nil || r["status"] != "compatible" {
		t.Fatalf("compatibility = %#v, %v", r, err)
	}
	r, err = DocClaim(map[string]any{"claim": "x", "authority": "spec", "status": "verified", "evidence": []any{"ref"}})
	if err != nil || r["implementationInferred"] != false {
		t.Fatalf("doc claim = %#v, %v", r, err)
	}
}

func TestAnalyzeDocsRejectsUnverifiedEvidenceRefs(t *testing.T) {
	a, err := AnalyzeDocs(map[string]any{"artifacts": map[string]any{
		"docClaims":     []any{map[string]any{"claim": "x", "authority": "spec", "status": "verified", "evidence": []any{"missing"}}},
		"evidenceIndex": map[string]any{},
	}})
	if err != nil || a.Examined != 0 || len(a.Gaps) != 1 {
		t.Fatalf("analysis = %#v, %v", a, err)
	}
}

func TestTestQualityParity(t *testing.T) {
	if got := ClassifyTestGap("fake"); got != "fake-completion" {
		t.Fatal(got)
	}
	r, err := TestQualityFinding(map[string]any{"evidencePath": "tests/x", "contract": "c", "kind": "weak", "subjective": true})
	if err != nil || r["kind"] != "weak-oracle" || r["adjudicationRequired"] != true {
		t.Fatalf("finding = %#v, %v", r, err)
	}
	a, err := AnalyzeTestQuality(map[string]any{"artifacts": map[string]any{"testQuality": []any{map[string]any{"evidencePath": "x", "contract": "c"}}}})
	if err != nil || a.Status != "fail" || a.Examined != 1 {
		t.Fatalf("analysis = %#v, %v", a, err)
	}
}
