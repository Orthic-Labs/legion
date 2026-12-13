package audit

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// RunArtifactProvider retains the CLI analysis alongside a separately
// validated native ProviderResult. Only the latter goes to receipt consumers.
func RunArtifactProvider(root, id string, plan, inventory []byte, digest string) (map[string]any, error) {
	envelope, err := decodeVerifyDocument(plan)
	if err != nil {
		return nil, err
	}
	body, _ := nestedMap(envelope, "nativePlan", "plan")
	var slot map[string]any
	for _, raw := range anySlice(body["providers"]) {
		item, _ := raw.(map[string]any)
		if item["id"] == id {
			if slot != nil {
				return nil, fmt.Errorf("duplicate artifact provider")
			}
			slot = item
		}
	}
	required, ok := slot["required"].(bool)
	if !ok {
		return nil, fmt.Errorf("artifact provider requirement missing")
	}
	config, _ := nestedMap(slot, "configuration")
	var observed map[string]any
	switch id {
	case visualProviderID:
		observed, err = RunVisualCore(root, plan, inventory, digest)
	case "governance.policy", "governance.capability-ownership":
		observed, err = RunGovernanceSuite(root, id, plan, inventory, digest)
	default:
		return nil, fmt.Errorf("unknown artifact provider")
	}
	if err != nil {
		return nil, err
	}
	result, err := projectArtifactResult(id, required, config, observed)
	if err != nil {
		return nil, err
	}
	observed["result"] = result
	observed["required"], observed["applicable"] = required, true
	observed["coverageGaps"] = result["coverage_gaps"]
	observed["complete"] = result["complete"]
	if result["complete"] != true && observed["status"] == "pass" {
		observed["status"] = "unproven"
	}
	return observed, nil
}

func projectArtifactResult(id string, required bool, config, observed map[string]any) (map[string]any, error) {
	expected, ok := numberAny(config["denominatorCount"])
	digest := stringValue(config["denominatorDigest"])
	if !ok || !canonicalDigest(digest) {
		return nil, fmt.Errorf("invalid artifact denominator")
	}
	examined := expected
	gaps := []string{}
	degraded := []string{}
	details := map[string]any{"selector": config["selector"]}
	if original, ok := nestedMap(observed, "details"); ok {
		for key, value := range original {
			details[key] = value
		}
	}
	evidence, locations := map[string]any{}, map[string]any{}
	details["findingEvidence"], details["findingLocations"] = evidence, locations
	findings := []any{}
	reasons, _ := observed["coverageGaps"].([]string)
	for _, reason := range reasons {
		if reason == "visual-spec-not-supplied" || reason == "visual-captures-not-available" {
			examined = 0
			details["availability"] = map[string]any{"state": "unavailable", "reason": reason}
			gaps = append(gaps, "unavailable:"+reason)
			continue
		}
		if reason == "ownership-scan-declaration-missing" || reason == "visual-spec-invalid" {
			examined = 0
		}
		gaps = append(gaps, reason)
		if !strings.HasPrefix(reason, "unavailable:") {
			degraded = append(degraded, reason)
		}
	}
	if expected == 0 && len(gaps) == 0 {
		gaps = append(gaps, "artifact-denominator-zero")
	}
	if id == visualProviderID && observed["kind"] == "audit-visual-result" && len(anySlice(observed["captures"])) > 0 {
		analysis := map[string]any{}
		for _, key := range []string{"schemaVersion", "kind", "status", "complete", "reviewRequired", "coverage", "denominator", "captures", "findings"} {
			analysis[key] = observed[key]
		}
		analysis["coverageGaps"] = visualAnalysisGaps(observed)
		details["analysis"] = analysis
		titles, messages := map[string]any{}, map[string]any{}
		details["findingTitles"], details["findingMessages"] = titles, messages
		visual, _ := nestedMap(config, "runner", "visual")
		for i, raw := range anySlice(observed["findings"]) {
			item, _ := raw.(map[string]any)
			title := stringValue(item["title"])
			fid := bytesDigest([]byte(fmt.Sprintf("visual.regression\x00%s\x00%d", title, i+1)))
			proof, _ := nestedMap(item, "evidence")
			bound := map[string]any{"specDigest": visual["specDigest"]}
			for k, v := range proof {
				bound[k] = v
			}
			if !validVerdictVisual(config, bound) {
				return nil, fmt.Errorf("visual artifact finding has no frozen capture")
			}
			findings = append(findings, map[string]any{"id": fid, "severity": item["severity"]})
			evidence[fid], locations[fid], titles[fid], messages[fid] = bound, []string{}, title, item["detail"]
		}
	} else if len(anySlice(observed["findings"])) != 0 {
		return nil, fmt.Errorf("unprojected artifact findings")
	}
	gaps = artifactReasons(gaps)
	degraded = artifactReasons(degraded)
	complete := observed["complete"] == true && len(gaps) == 0 && expected > 0 && examined == expected
	status := "partial"
	if complete {
		status = "complete"
	}
	coverage := map[string]any{"denominator_digest": digest, "expected": expected, "examined": examined, "gaps": gaps}
	result := map[string]any{"schema_version": 1, "provider": id, "required": required, "applicable": true, "status": status, "complete": complete, "coverage": coverage, "coverage_gaps": gaps, "degradation": degraded, "findings": findings, "details": details}
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	wire, err := DecodeProviderResultWire(raw)
	if err != nil {
		return nil, err
	}
	if err := ValidateResultCoverage(wire.Coverage, wire.Complete, wire.Status, wire.Gaps, CoverageExpectation{DenominatorDigest: digest, Expected: expected}); err != nil {
		return nil, err
	}
	return result, nil
}

func artifactReasons(values []string) []string {
	sort.Strings(values)
	out := []string{}
	for _, v := range values {
		if len(out) == 0 || out[len(out)-1] != v {
			out = append(out, v)
		}
	}
	return out
}

func visualAnalysisGaps(observed map[string]any) []any {
	result := []any{}
	coverage, _ := nestedMap(observed, "coverage")
	cases, _ := coverage["cases"].([]map[string]any)
	if len(cases) == 0 {
		result = append(result, map[string]any{"kind": "visual-cases-missing", "detail": "visual spec declares no expected cases; nothing is proven"})
	}
	for _, item := range cases {
		if item["covered"] != true {
			result = append(result, map[string]any{"kind": "missing-visual-case", "case": item})
		}
	}
	for _, status := range []string{"unproven", "captured-no-baseline"} {
		for _, raw := range anySlice(observed["captures"]) {
			row, _ := raw.(map[string]any)
			if row["status"] != status {
				continue
			}
			kind := stringValue(row["reason"])
			if status == "captured-no-baseline" {
				kind = "visual-review-or-baseline-required"
			}
			result = append(result, map[string]any{"kind": kind, "captureId": row["id"]})
		}
	}
	return result
}

// Replay explicit visual observations even when no regression was reported.
// A receipt for a prior comparison does not establish current artifact bytes.
func verifyVisualObservation(root string, slot, stored map[string]any, inventory []byte, digest string) error {
	visual, _ := nestedMap(slot, "configuration", "runner", "visual")
	spec, supplied := visual["spec"]
	if !supplied {
		if stored["complete"] == true || len(anySlice(stored["findings"])) != 0 {
			return fmt.Errorf("runtime visual evidence cannot settle comparison")
		}
		return nil
	}
	if _, valid := spec.(map[string]any); !valid {
		return fmt.Errorf("invalid explicit visual specification")
	}
	plan := marshalRuntimeJSON(map[string]any{"nativePlan": map[string]any{"plan": map[string]any{"inventoryDigest": digest, "providers": []any{slot}}}})
	result, err := RunArtifactProvider(root, visualProviderID, plan, inventory, digest)
	if err != nil {
		return err
	}
	expected, _ := nestedMap(result, "result")
	for _, key := range []string{"complete", "status", "findings", "coverage_gaps", "coverage", "degradation"} {
		if !sameVisualValue(expected[key], stored[key]) {
			return fmt.Errorf("stored visual %s differs from artifact replay", key)
		}
	}
	want, _ := nestedMap(expected, "details")
	got, _ := nestedMap(stored, "details")
	for _, field := range []string{"analysis", "findingEvidence", "findingLocations", "findingTitles", "findingMessages", "availability"} {
		if !sameVisualValue(want[field], got[field]) {
			return fmt.Errorf("stored visual %s differs from artifact replay", field)
		}
	}
	return nil
}

// JSON numeric spelling can differ between serde and encoding/json (0.0
// versus 0). Canonicalize only after strict wire validation.
func sameVisualValue(a, b any) bool {
	// Captures are bounded by maxVisualPNGBytes, dimensions and matrix
	// limits, so integer fields fit exactly in float64 here.
	var x, y any
	if json.Unmarshal(marshalRuntimeJSON(a), &x) != nil || json.Unmarshal(marshalRuntimeJSON(b), &y) != nil {
		return false
	}
	return sameJSON(x, y)
}
