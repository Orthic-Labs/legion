package audit

import "testing"

func TestLensPlanProviderCoverage(t *testing.T) {
	providers := []string{
		"reasoning.doc-drift", "reasoning.architecture", "reasoning.correctness", "reasoning.ai-slop",
		"reasoning.naming", "reasoning.dead-file", "reasoning.schema", "reasoning.security",
		"reasoning.minimize", "reasoning.performance", "reasoning.a11y", "reasoning.data-safety",
		"reasoning.resilience", "reasoning.platform-parity", "reasoning.release-readiness",
		"legacy.security.variant-analysis",
	}
	for _, provider := range providers {
		packet, ok := LensPlanPacketValue(provider)
		if !ok {
			t.Fatalf("missing plan for %s", provider)
		}
		if err := ValidateLensPlanPacket(provider, packet); err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
	}
	if _, ok := LensPlanPacketValue("legacy.security.adjudication"); ok {
		t.Fatal("adjudication must remain outside lens planner")
	}
}

func TestLensPlanConditionalAndBundles(t *testing.T) {
	for _, provider := range []string{"reasoning.a11y", "reasoning.data-safety", "reasoning.resilience", "reasoning.platform-parity", "reasoning.release-readiness", "legacy.security.variant-analysis"} {
		if !IsConditionalLensProvider(provider) {
			t.Fatalf("%s should be conditional", provider)
		}
	}
	if IsConditionalLensProvider("reasoning.security") {
		t.Fatal("security is always applicable")
	}
	if !IsCoveragePlannedProvider("reasoning.security") || IsCoveragePlannedProvider("legacy.security.variant-analysis") {
		t.Fatal("coverage provider classification mismatch")
	}
	if got, ok := BundleForProvider("legacy.security.adjudication"); !ok || got.ID != "ADJ" {
		t.Fatalf("adjudication bundle: %#v %v", got, ok)
	}
}

func TestLensPlanSemanticContracts(t *testing.T) {
	for _, lens := range []string{"correctness", "ai-slop"} {
		contract, ok := SemanticReviewContract(lens)
		if !ok || contract["axis"] == "" {
			t.Fatalf("missing semantic contract for %s", lens)
		}
	}
	if _, ok := ChangeRiskContract("architecture"); !ok {
		t.Fatal("missing architecture risk contract")
	}
	if _, ok := ChangeRiskContract("security"); ok {
		t.Fatal("unexpected security risk contract")
	}
}
