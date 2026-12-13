package audit

import (
	"fmt"
	"strings"
	"time"
)

// RunGovernanceSuite reports host artifact availability against the sealed selector.
func RunGovernanceSuite(root, id string, plan, inventory []byte, digest string) (map[string]any, error) {
	return RunGovernanceSuiteWithArtifacts(id, plan, inventory, digest, nil, time.Time{})
}

// RunGovernanceSuiteWithArtifacts accepts the host's observed records and
// independent clock. Neither can be derived from repository configuration.
func RunGovernanceSuiteWithArtifacts(id string, plan, inventory []byte, digest string, artifacts map[string]any, now time.Time) (map[string]any, error) {
	envelope, err := decodeVerifyDocument(plan)
	if err != nil {
		return nil, err
	}
	body, _ := nestedMap(envelope, "nativePlan", "plan")
	if body["inventoryDigest"] != digest {
		return nil, fmt.Errorf("unbound governance inventory")
	}
	var config map[string]any
	for _, raw := range anySlice(body["providers"]) {
		slot, _ := raw.(map[string]any)
		if slot["id"] == id {
			config, _ = nestedMap(slot, "configuration")
			break
		}
	}
	if config == nil {
		return nil, fmt.Errorf("governance provider %q is not frozen", id)
	}
	paths, err := frozenProviderPaths(inventory, digest, config)
	if err != nil {
		return nil, err
	}
	coverage := map[string]any{"expected": len(paths), "examined": len(paths), "pathCount": len(paths), "denominatorDigest": config["denominatorDigest"]}
	if id == "governance.capability-ownership" {
		gap := "ownership-scan-declaration-missing"
		coverage["examined"] = 0
		coverage["pathCount"] = 0
		analysis := map[string]any{"status": "unproven", "complete": false, "coverageGaps": []string{gap}}
		return map[string]any{
			"schemaVersion": 1, "provider": id, "providerVersion": "1.0.0",
			"status": "unproven", "complete": false, "applicable": true, "required": true,
			"coverage": coverage, "inspectedFiles": 0, "findings": []any{}, "candidates": []any{}, "analysis": analysis,
			"coverageGaps": []string{gap}, "degradation": []string{gap},
			"details": map[string]any{"hostDeclared": false, "findingEvidence": map[string]any{}, "findingLocations": map[string]any{}, "findingMessages": map[string]any{}},
		}, nil
	}
	if id != "governance.policy" {
		return nil, fmt.Errorf("unknown governance suite")
	}
	// Ordinary execution has no host policy producer. Provider configuration
	// cannot manufacture either trusted policy records or the evaluation clock.
	return evaluateGovernancePolicies(coverage, artifacts, now), nil
}

func evaluateGovernancePolicies(coverage map[string]any, artifacts map[string]any, clock time.Time) map[string]any {
	raw, present := artifacts["policies"]
	records, _ := raw.([]any)
	findings := []any{}
	normalized := []any{}
	gaps := []string{}
	examined := 0
	for _, item := range records {
		policy, _ := item.(map[string]any)
		if clock.IsZero() || validPolicy(policy, clock) != nil {
			gaps = append(gaps, "policy-evidence-invalid")
			continue
		}
		examined++
		if policy["status"] == "verified" {
			continue
		}
		row := map[string]any{"evidence": []any{}}
		for k, v := range policy {
			row[k] = v
		}
		row["certificationClaim"] = false
		index := len(findings)
		findings = append(findings, map[string]any{"id": fmt.Sprintf("governance:%s:%d", stringValue(policy["policy"]), index), "severity": "warning", "path": "artifacts.policies", "line": index + 1})
		normalized = append(normalized, row)
	}
	if len(records) == 0 {
		gaps = append(gaps, "policy-denominator-zero")
	}
	status := "pass"
	if len(gaps) > 0 {
		status = "unproven"
	}
	analysis := map[string]any{"status": status, "complete": len(gaps) == 0, "scope": "policy-record-shape-expiry-and-evidence-refs", "findings": normalized, "coverageGaps": gaps, "denominator": map[string]any{"kind": "governance-policies", "expected": len(records), "examined": examined}}
	details := map[string]any{"analysis": analysis, "policyFindings": normalized}
	if !present {
		const reason = "artifact-not-produced:governance.policy"
		details["availability"] = map[string]any{"state": "unavailable", "reason": reason}
		gaps = append(gaps, "unavailable:"+reason)
	}
	coverage["gaps"] = gaps
	return map[string]any{"schemaVersion": 1, "provider": "governance.policy", "providerVersion": "1.0.0", "status": status, "complete": len(gaps) == 0, "applicable": true, "required": true, "coverage": coverage, "inspectedFiles": coverage["pathCount"], "findings": findings, "candidates": []any{}, "analysis": analysis, "coverageGaps": gaps, "degradation": gaps, "details": details}
}

func validPolicy(policy map[string]any, now time.Time) error {
	for _, key := range []string{"policy", "owner", "authority", "status", "disposition", "expiresAt"} {
		if value, ok := policy[key].(string); !ok || strings.TrimSpace(value) == "" {
			return fmt.Errorf("policy %s required", key)
		}
	}
	expires, err := time.Parse(time.RFC3339, policy["expiresAt"].(string))
	if err != nil || !expires.After(now) {
		return fmt.Errorf("policy expired")
	}
	if policy["status"] == "verified" {
		evidence, ok := policy["evidence"].([]any)
		if !ok || len(evidence) == 0 {
			return fmt.Errorf("verified policy evidence required")
		}
		for _, ref := range evidence {
			if value, ok := ref.(string); !ok || value == "" {
				return fmt.Errorf("evidence refs invalid")
			}
		}
	}
	return nil
}
