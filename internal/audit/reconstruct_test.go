package audit

import "testing"

func verdictFixture() VerdictReconstructionInput {
	ids := []any{"native"}
	hash := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	native := map[string]any{"plan": map[string]any{"providers": []any{map[string]any{"id": "native", "required": true, "configuration": map[string]any{"denominatorDigest": hash, "denominatorCount": 1}}}}}
	row := map[string]any{"schema_version": 1, "coverage": map[string]any{"denominator_digest": hash, "expected": 1, "examined": 1, "gaps": []any{}}, "provider": "native", "applicable": true, "required": true, "complete": true, "status": "complete", "details": map[string]any{}, "degradation": []any{}, "coverage_gaps": []any{}, "findings": []any{}}
	return VerdictReconstructionInput{
		Plan:         map[string]any{"providers": ids, "nativePlan": native, "seal": map[string]any{"signature": "sig", "digest": "d"}},
		Journal:      map[string]any{"status": "verified"},
		Execution:    map[string]any{"pendingHost": []any{}, "coverageNotes": []any{}, "selectedLenses": []any{}, "executionPolicy": nil, "executionPolicyIdentity": nil, "deterministicLensTags": map[string]any{}, "plannedProviders": ids, "selectedReasoningLenses": []any{}, "planDigest": "d", "planSignature": "sig", "generation": "g", "inventoryDigest": "i", "results": []any{map[string]any{"provider": "native", "skipped": false, "result": row}}},
		StoredReport: map[string]any{"status": "clean", "findings": []any{}, "claims": map[string]any{"reasoningLensesPending": []any{}, "reasoningLensesRan": []any{}, "coverageNotes": []any{}, "selectedLenses": []any{}, "executionPolicy": nil, "executionPolicyIdentity": nil, "deterministicLensTagCounts": map[string]any{}, "executedProviderCount": 1, "completeProviderCount": 1, "plannedProviders": ids, "selectedReasoningLenses": []any{}, "lensesRan": []any{}, "planDigest": "d", "planSignature": "sig", "inventoryGeneration": "g", "inventoryDigest": "i"}},
	}
}

func TestReconstructVerdictRejectsUnauthenticatedClaims(t *testing.T) {
	in := verdictFixture()
	got, err := ReconstructVerdict(in)
	if err != nil || got["clean"] != false || !contains(got["gaps"].([]string), "provider-execution-unverified:native") {
		t.Fatalf("false clean verdict: %v %v", got, err)
	}
	for _, change := range []func(*VerdictReconstructionInput){
		func(v *VerdictReconstructionInput) { v.Journal = nil },
		func(v *VerdictReconstructionInput) { v.Execution["results"] = []any{} },
		func(v *VerdictReconstructionInput) {
			v.Replacements = map[string]map[string]any{"native": {"provider": "native"}}
		},
		func(v *VerdictReconstructionInput) {
			v.StoredReport["claims"].(map[string]any)["completeProviderCount"] = 0
		},
		func(v *VerdictReconstructionInput) {
			v.StoredReport["findings"] = []any{map[string]any{"id": "invented", "provider": "native"}}
		},
	} {
		in = verdictFixture()
		change(&in)
		if _, e := ReconstructVerdict(in); e == nil {
			t.Fatal("accepted altered verdict evidence")
		}
	}
}

func TestReconstructVerdictRejectsInflatedCompletion(t *testing.T) {
	for _, field := range []string{"status", "coverage", "coverage_gaps", "skipped", "examined", "denominator_digest"} {
		in := verdictFixture()
		row := anySlice(in.Execution["results"])[0].(map[string]any)
		result, _ := nestedMap(row, "result")
		coverage, _ := nestedMap(result, "coverage")
		switch field {
		case "status":
			result[field] = "partial"
		case "coverage":
			delete(result, field)
		case "coverage_gaps":
			result[field] = []any{"incomplete"}
		case "skipped":
			row[field] = true
		case "examined":
			coverage[field] = 0
		case "denominator_digest":
			coverage[field] = "other"
		}
		if _, err := ReconstructVerdict(in); err == nil {
			t.Fatal("unproven completion accepted", field)
		}
	}
}

func TestVerdictRejectsChangedCoverageClaims(t *testing.T) {
	for _, key := range []string{"selectedLenses", "executionPolicy", "executionPolicyIdentity", "deterministicLensTagCounts", "coverageNotes", "reasoningLensesPending", "reasoningLensesRan"} {
		in := verdictFixture()
		in.StoredReport["claims"].(map[string]any)[key] = []any{"forged"}
		if _, err := ReconstructVerdict(in); err == nil {
			t.Fatal("accepted unbound claim", key)
		}
	}
}

func TestVerdictProviderCannotGrantItselfAuthority(t *testing.T) {
	for _, field := range []string{"required", "applicable", "selfCertifies", "closesFindings", "adjudicated", "receipt"} {
		in := verdictFixture()
		body, _ := nestedMap(in.Plan, "nativePlan", "plan")
		slot := anySlice(body["providers"])[0].(map[string]any)
		row, _ := nestedMap(anySlice(in.Execution["results"])[0].(map[string]any), "result")
		details, _ := nestedMap(row, "details")
		switch field {
		case "required", "applicable":
			row[field] = false
		case "receipt":
			slot["kind"] = "typed-external-project-tool"
		default:
			slot["role"] = "candidate-generator"
			details[field] = true
		}
		if _, err := ReconstructVerdict(in); err == nil {
			t.Fatal("accepted provider escalation", field)
		}
	}
}

func TestDependencyProviderCannotClaimCleanWithoutBoundEvidence(t *testing.T) {
	for _, id := range []string{"legacy.stack.node-outdated", "legacy.stack.rust-outdated", "legacy.security.python-dependencies"} {
		in := verdictFixture()
		slot := anySlice(in.Plan["nativePlan"].(map[string]any)["plan"].(map[string]any)["providers"])[0].(map[string]any)
		row := anySlice(in.Execution["results"])[0].(map[string]any)
		value := row["result"].(map[string]any)
		value["provider"], slot["id"] = id, id
		if err := validateVerdictResult(slot, value, false, nil, "", t.TempDir()); err == nil {
			t.Fatalf("accepted %s with no observations", id)
		}
	}
}
