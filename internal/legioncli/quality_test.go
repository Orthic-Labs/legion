package legioncli

import (
	"encoding/json"
	"testing"
)

func TestQualityDigestAndPathValidation(t *testing.T) {
	if !validDigest("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef") {
		t.Fatal("expected digest")
	}
	if validDigest("ABC") || safeQualityPath("../x") || safeQualityPath("a\\b") {
		t.Fatal("accepted unsafe quality input")
	}
}

func TestQualityMutationDenominatorRejectsMismatch(t *testing.T) {
	in := map[string]any{"subject": map[string]any{"sourceDigest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "paths": []any{"a.go"}}, "mutation": map[string]any{"kind": "measured", "declaredDenominator": 0.0, "outcomes": []any{map[string]any{"category": "survived", "path": "a.go"}}}}
	report := map[string]any{"sourceDigest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	if validateQuality(in, report) == nil {
		t.Fatal("accepted denominator mismatch")
	}
}

func TestQualityRequiresMeasurementAndEvaluableThresholds(t *testing.T) {
	in := map[string]any{"coverage": map[string]any{"kind": "notRequested"}, "mutation": map[string]any{"kind": "notRequested"}, "duplicationCandidates": []any{}}
	rep := map[string]any{"executionStatus": "succeeded", "completeness": "complete"}
	if qualitySummary(in, rep)["state"] != "unavailable" {
		t.Fatal("empty report is not a measurement")
	}
	in["thresholds"] = map[string]any{"minMutationDetectionPercent": json.Number("90")}
	if qualitySummary(in, rep)["state"] != "policyAttention" {
		t.Fatal("missing mutation data ignored")
	}
	in["mutation"] = map[string]any{"kind": "measured", "baselineStatus": "succeeded", "declaredDenominator": json.Number("1"), "outcomes": []any{map[string]any{"category": "assertionDetected"}, map[string]any{"category": "timeout"}}}
	if qualitySummary(in, rep)["state"] != "partial" {
		t.Fatal("excluded outcomes should degrade measurement")
	}
	rep["executionStatus"] = "failed"
	if qualitySummary(in, rep)["state"] != "policyAttention" {
		t.Fatal("failed execution met threshold")
	}
}
