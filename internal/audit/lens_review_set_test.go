package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampledReviewFixture(t *testing.T) (string, map[string]any, map[string]any, []string) {
	t.Helper()
	review := []string{"src/a.go", "src/b.go"}
	digest, err := reviewSetDigest(review, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	provider := "reasoning.correctness"
	plan := map[string]any{"nativePlan": map[string]any{"plan": map[string]any{"providers": []any{
		map[string]any{"id": provider, "configuration": map[string]any{"coverage": map[string]any{
			"mode": "risk-sampled", "reviewSet": []any{"src/a.go", "src/b.go"}, "reviewSetDigest": digest,
			"strata": []any{map[string]any{"name": "mandatory", "paths": []any{"src/a.go"}}},
		}},
		}}}}}
	packet := map[string]any{"excerptCoverage": map[string]any{"coverageMode": "risk-sampled", "reviewSetDigest": digest, "reviewSetCount": 2}}
	return t.TempDir(), plan, packet, []string{"src/a.go", "src/b.go", "src/c.go"}
}

func TestVerifyLensReviewSetAcceptsFrozenSet(t *testing.T) {
	run, plan, packet, denominator := sampledReviewFixture(t)
	if err := verifyLensReviewSet(run, "reasoning.correctness", plan, packet, denominator); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyLensReviewSetRejectsMandatoryDisplacement(t *testing.T) {
	run, plan, packet, denominator := sampledReviewFixture(t)
	carried := packet["excerptCoverage"].(map[string]any)
	carried["promotionRef"] = "promotion.reasoning.correctness.json"
	carried["promotionDigest"] = "pending"
	carried["displacedCount"] = 1
	digest, err := promotionDigest([]string{}, []string{"src/a.go"}, []string{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	carried["promotionDigest"] = digest
	raw := []byte(`{"promoted":[],"displaced":["src/a.go"],"unpromoted":[],"findings":null,"digest":"` + digest + `"}`)
	if err := os.WriteFile(filepath.Join(run, "promotion.reasoning.correctness.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyLensReviewSet(run, "reasoning.correctness", plan, packet, denominator); err == nil || !strings.Contains(err.Error(), "mandatory path") {
		t.Fatalf("mandatory displacement not detected: %v", err)
	}
}
