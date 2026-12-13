package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProviderSettlementRequiresMatchingJournalAndReceipt(t *testing.T) {
	in := verdictFixture()
	run := t.TempDir()
	planDigest := "sha256:" + strings.Repeat("a", 64)
	in.Plan["seal"].(map[string]any)["digest"] = planDigest
	key := []byte("unit-test-only")
	row := anySlice(in.Execution["results"])[0]
	body := map[string]any{"provider": "native", "format": "audit-provider-receipt/v1", "planDigest": planDigest, "execution": row, "attempts": 1, "outcome": "finished"}
	digest, err := canonicalResultDigest(marshalRuntimeJSON(body))
	if err != nil {
		t.Fatal(err)
	}
	signed, err := canonicalResultJSON(marshalRuntimeJSON(map[string]any{"digest": digest, "planDigest": planDigest, "provider": "native"}))
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("legion-audit-provider-receipt-v1\x00"))
	mac.Write(signed)
	receipt := map[string]any{"body": body, "digest": digest, "signature": "hmac-sha256:" + hex.EncodeToString(mac.Sum(nil))}
	dir := filepath.Join(run, "provider-receipts")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func() {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "native.json"), marshalRuntimeJSON(receipt), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	kinds := map[string]string{"native": "provider_finished"}
	journal := map[string]any{"status": "verified", "finalized": true, "effectivePlanDigest": planDigest, "providerSettlements": map[string]string{"native": digest}, "providerOutcomes": kinds}
	verify := func(want bool, supplied []byte) map[string]map[string]any {
		t.Helper()
		bodies, gaps := VerifyProviderSettlements(run, in.Plan, journal, supplied)
		if (bodies["native"] != nil) != want || (len(gaps) == 0) != want {
			t.Fatalf("want verified=%v, got %v %v", want, bodies, gaps)
		}
		return bodies
	}
	bodies := verify(true, key)
	parsed, err := parseReceiptExecution("native", bodies["native"])
	if err != nil || parsed.expected != 1 || parsed.examined != 1 || parsed.denominator != planDigest {
		t.Fatalf("coverage lost: %v %v", parsed, err)
	}
	verify(false, []byte("different-key"))
	journal["finalized"] = false
	verify(false, key)
	journal["finalized"] = true
	kinds["native"] = "provider_failed"
	verify(false, key)
	kinds["native"] = "provider_finished"
	body["attempts"] = 2
	write()
	verify(false, key)
}

func TestAssuranceRejectsUnsignedOrIncompleteClaims(t *testing.T) {
	in := verdictFixture()
	legacy, err := RebuildAuditAssurance(in.Plan, in.StoredReport, nil, "release")
	if err != nil || legacy["status"] != "incomplete" || !contains(legacy["gaps"].([]string), "assurance-extension-absent") {
		t.Fatalf("legacy verdict: %v %v", legacy, err)
	}
	if _, err := RebuildAuditAssurance(in.Plan, in.StoredReport, nil, "unknown"); err == nil {
		t.Fatal("unknown profile accepted")
	}
	for _, tc := range []struct{ status, completion, eligibility string }{
		{"satisfied", "complete", "eligible"}, {"findings", "complete", "not-eligible"}, {"waived", "not-examined", "not-eligible"}, {"unmet", "not-examined", "not-eligible"},
	} {
		got, err := summarizeObligations("release", []any{map[string]any{"status": tc.status}})
		if err != nil || got["completion"] != tc.completion || got["releaseEligibility"] != tc.eligibility {
			t.Fatalf("%s: %v %v", tc.status, got, err)
		}
	}
	in.Receipts = map[string]map[string]any{"native": {"provider": "native", "planDigest": "d", "execution": map[string]any{"provider": "native", "skipped": true}}}
	if _, err := ReconstructVerdict(in); err == nil || !strings.Contains(err.Error(), "execution differs from authenticated receipt") {
		t.Fatalf("modified execution accepted: %v", err)
	}
}

func TestAssuranceUsesFlattenedReportAndFrozenObligations(t *testing.T) {
	in := verdictFixture()
	body, _ := nestedMap(in.Plan, "nativePlan", "plan")
	scope := map[string]any{"schemaVersion": json.Number("1"), "scopeType": "repo", "scopeMode": "whole-repo", "only": []any{}, "skip": []any{}, "selectedProviderIds": []any{"native"}, "universeProviderIds": []any{"native"}}
	body["bounds"] = map[string]any{"auditAssuranceV1": validAssuranceDocument(), "auditSelectionScopeV1": scope}
	report := validAssuranceDocument()
	in.StoredReport["auditAssuranceV1"] = report
	check := func() []string {
		t.Helper()
		got, err := RebuildAuditAssurance(in.Plan, in.StoredReport, nil, "pre-pr")
		if err != nil || got["fullScope"] != true || got["status"] != "incomplete" {
			t.Fatalf("rebuild: %v %v", got, err)
		}
		return got["gaps"].([]string)
	}
	if gaps := check(); contains(gaps, "assurance-extension-absent") || !contains(gaps, "assurance-incomplete") {
		t.Fatalf("invalid report projection: %v", gaps)
	}
	obligation := anySlice(report["obligations"])[0].(map[string]any)
	obligation["requiredDenominatorDigest"] = "sha256:" + strings.Repeat("b", 64)
	if gaps := check(); !contains(gaps, "assurance-obligation-weakened:0:requiredDenominatorDigest") {
		t.Fatalf("denominator drift ignored: %v", gaps)
	}
	delete(in.StoredReport, "auditAssuranceV1")
	in.StoredReport["extensions"] = map[string]any{"auditAssuranceV1": report}
	if !contains(check(), "assurance-extension-absent") {
		t.Fatal("untrusted nested extension accepted")
	}
}

func TestAssurancePreservesUnknownScope(t *testing.T) {
	in := verdictFixture()
	body, _ := nestedMap(in.Plan, "nativePlan", "plan")
	body["bounds"] = map[string]any{"auditAssuranceV1": validAssuranceDocument()}
	got, err := RebuildAuditAssurance(in.Plan, in.StoredReport, nil, "pre-pr")
	if err != nil || got["fullScope"] != nil {
		t.Fatalf("missing scope marked as filtered: %v %v", got, err)
	}
}
