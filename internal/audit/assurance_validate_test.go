package audit

import (
	"encoding/json"
	"testing"
	"time"
)

func validAssuranceDocument() map[string]any {
	return map[string]any{
		"schemaVersion":     json.Number("1"),
		"runtimeConstraint": "unrestricted",
		"profile": map[string]any{
			"profile": "pre-pr", "revision": "r1", "runtimeConstraint": "unrestricted",
			"mandatoryEvidenceKinds": []any{"provider-execution"},
		},
		"productTarget": map[string]any{
			"product": "app", "target": "desktop", "variant": nil,
			"snapshots": []any{map[string]any{"repositoryId": "repo", "snapshotDigest": "sha256:abc"}},
		},
		"obligations": []any{map[string]any{
			"id": map[string]any{
				"product": "app", "snapshots": []any{map[string]any{"repositoryId": "repo", "snapshotDigest": "sha256:abc"}},
				"target": "desktop", "variant": nil, "concern": "static", "evidenceKind": "provider-execution", "ruleProfileRevision": "r1",
			},
			"requiredIn": []any{"pre-pr"}, "providerIds": []any{}, "status": "unmet", "evidenceRefs": []any{}, "reason": "not-yet-examined", "waiver": nil,
		}},
		"summary": map[string]any{
			"completion": "not-examined", "findingOutcome": "unproven", "releaseEligibility": "not-assessed",
			"total": json.Number("1"), "satisfied": json.Number("0"), "findings": json.Number("0"), "unmet": json.Number("1"),
			"deferred": json.Number("0"), "waived": json.Number("0"), "inapplicable": json.Number("0"),
		},
	}
}

func TestValidateAssuranceDocumentStrictInvariants(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	if err := validateAssuranceDocument(validAssuranceDocument(), now); err != nil {
		t.Fatalf("valid document rejected: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"unknown nested field", func(d map[string]any) { d["profile"].(map[string]any)["extra"] = true }},
		{"duplicate snapshot repository", func(d map[string]any) {
			d["productTarget"].(map[string]any)["snapshots"] = append(d["productTarget"].(map[string]any)["snapshots"].([]any), map[string]any{"repositoryId": "repo", "snapshotDigest": "sha256:def"})
		}},
		{"summary tamper", func(d map[string]any) { d["summary"].(map[string]any)["unmet"] = json.Number("0") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := validAssuranceDocument()
			tc.mutate(d)
			if err := validateAssuranceDocument(d, now); err == nil {
				t.Fatal("tampered document accepted")
			}
		})
	}
}

func TestAssuranceMissingFieldsDifferFromNull(t *testing.T) {
	now := time.Now().UTC()
	for _, key := range []string{"providerIds", "evidenceRefs"} {
		d := validAssuranceDocument()
		row := anySlice(d["obligations"])[0].(map[string]any)
		delete(row, key)
		if err := validateAssuranceDocument(d, now); err != nil {
			t.Fatalf("absent %s must default empty: %v", key, err)
		}
		row[key] = nil
		if validateAssuranceDocument(d, now) == nil {
			t.Fatalf("explicit null %s accepted", key)
		}
	}
	d := validAssuranceDocument()
	d["productTarget"].(map[string]any)["variant"] = true
	if validateAssuranceDocument(d, now) == nil {
		t.Fatal("invalid product variant accepted")
	}
	denominator := map[string]any{"applicableUniverse": json.Number("2"), "required": json.Number("2"), "examined": json.Number("2")}
	if err := validateDenominator(denominator, "denominator"); err != nil {
		t.Fatal(err)
	}
	denominator["gaps"] = nil
	if validateDenominator(denominator, "denominator") == nil {
		t.Fatal("null denominator gaps accepted")
	}
}
