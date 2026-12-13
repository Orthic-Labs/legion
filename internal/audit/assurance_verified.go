package audit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// VerifyProviderSettlements accepts only journal-settled receipts from the
// authenticated plan. Caller retains the bodies for exact row comparisons.
func VerifyProviderSettlements(run string, plan, journal map[string]any, key []byte) (map[string]map[string]any, []string) {
	bodies := map[string]map[string]any{}
	digest, _ := nestedString(plan, "seal", "digest")
	settled, ok := journal["providerSettlements"].(map[string]string)
	kinds, hasKinds := journal["providerOutcomes"].(map[string]string)
	if !ok || !hasKinds || journal["status"] != "verified" || journal["finalized"] != true || digest == "" || journal["effectivePlanDigest"] != digest || len(key) == 0 {
		return bodies, []string{"provider-settlements-unverified"}
	}
	gaps := []string{}
	planned := providerIDs(plan["providers"])
	if len(planned) == 0 || len(planned) != len(anySlice(plan["providers"])) || !canonicalDigest(digest) {
		return bodies, []string{"provider-plan-invalid"}
	}
	names := map[string]bool{}
	for _, id := range planned {
		names[id] = true
	}
	for id := range settled {
		if !names[id] {
			gaps = append(gaps, "provider-settlement-unplanned:"+id)
		}
	}
	root, err := regularStoredDir(run)
	if err != nil {
		return bodies, []string{"provider-run-invalid"}
	}
	dir := filepath.Join(root, storedReceiptDir)
	if regularStoredDirNoAbs(dir) != nil {
		return bodies, []string{"provider-receipts-unavailable"}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return bodies, []string{"provider-receipts-unavailable"}
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		id, ok := strings.CutSuffix(name, ".json")
		if !ok || !names[id] || !entry.Type().IsRegular() || settled[id] == "" {
			gaps = append(gaps, "provider-receipt-unexpected:"+name)
		}
	}
	for _, id := range planned {
		if !canonicalDigest(settled[id]) {
			gaps = append(gaps, "provider-settlement-missing:"+id)
			continue
		}
		body, err := verifyStoredReceipt(run, id, digest, settled[id], key)
		if err != nil {
			gaps = append(gaps, "provider-receipt-unverified:"+id)
			continue
		}
		outcome, _ := body["outcome"].(string)
		expected := map[string]string{"finished": "provider_finished", "not-applicable": "provider_finished", "skipped": "provider_skipped", "failed": "provider_failed"}
		if expected[outcome] == "" || kinds[id] != expected[outcome] {
			gaps = append(gaps, "provider-outcome-mismatch:"+id)
			continue
		}
		bodies[id] = body
	}
	sort.Strings(gaps)
	return bodies, unique(gaps)
}

// RebuildAuditAssurance keeps report claims separate from evidence. A
// positive eligibility decision also requires host finding-history custody.
func RebuildAuditAssurance(plan, report map[string]any, receipts map[string]map[string]any, required string) (map[string]any, error) {
	ranks := map[string]int{"pre-pr": 1, "repository": 2, "release": 3}
	if ranks[required] == 0 {
		return nil, errors.New("unknown audit profile")
	}
	body, _ := nestedMap(plan, "nativePlan", "plan")
	bounds, _ := nestedMap(body, "bounds")
	result := map[string]any{"requiredProfile": required, "status": "incomplete", "fullScope": nil, "frozenProfile": nil, "verifiedProviders": []string{}}
	verified := []string{}
	for _, provider := range providerIDs(plan["providers"]) {
		if receipts[provider] != nil {
			verified = append(verified, provider)
		}
	}
	result["verifiedProviders"] = verified
	if _, ok := bounds["auditAssuranceV1"]; !ok {
		result["gaps"] = []string{"assurance-extension-absent"}
		return result, nil
	}
	frozen, _ := nestedMap(bounds, "auditAssuranceV1")
	now := time.Now().UTC()
	if err := validateAssuranceDocument(frozen, now); err != nil {
		return nil, fmt.Errorf("invalid frozen assurance: %w", err)
	}
	profile, _ := nestedString(frozen, "profile", "profile")
	obligations := anySlice(frozen["obligations"])
	seen := map[string]bool{}
	for _, raw := range obligations {
		row, _ := raw.(map[string]any)
		hash, err := canonicalResultDigest(marshalRuntimeJSON(row["id"]))
		if err != nil {
			return nil, err
		}
		seen[hash] = true
	}
	planDigest, _ := nestedString(plan, "seal", "digest")
	for _, receipt := range receipts {
		if receipt["planDigest"] != planDigest || !canonicalDigest(planDigest) {
			return nil, errors.New("assurance receipt belongs to another plan")
		}
	}
	full, gaps, err := auditScopeGaps(body, frozen, required)
	if err != nil {
		return nil, err
	}
	result["frozenProfile"] = profile
	if _, present := bounds[selectionScopeBound]; present {
		result["fullScope"] = full
	}
	if ranks[profile] < ranks[required] {
		gaps = append(gaps, "profile-too-weak:"+profile)
	}
	rebuilt, err := rebuildObligations(frozen, anySlice(body["providers"]), receipts, now.Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	summary, err := summarizeObligations(profile, rebuilt)
	if err != nil {
		return nil, err
	}
	result["summary"] = summary
	if len(rebuilt) != len(obligations) {
		return nil, errors.New("reconstructed obligation count mismatch")
	}
	reported, present := nestedMap(report, "auditAssuranceV1")
	if !present {
		gaps = append(gaps, "assurance-extension-absent")
	} else {
		if err := validateAssuranceDocument(reported, now); err != nil {
			return nil, fmt.Errorf("invalid reported assurance: %w", err)
		}
		for _, field := range []string{"schemaVersion", "profile", "runtimeConstraint", "productTarget"} {
			if !sameJSON(reported[field], frozen[field]) {
				gaps = append(gaps, "assurance-binding-mismatch:"+field)
			}
		}
		if !sameJSON(reported["summary"], summary) {
			gaps = append(gaps, "assurance-summary-mismatch")
		}
		rows := anySlice(reported["obligations"])
		if len(rows) != len(rebuilt) {
			gaps = append(gaps, "assurance-count-mismatch")
		} else {
			claimsByID := map[string]map[string]any{}
			for _, raw := range rows {
				row, _ := raw.(map[string]any)
				hash, err := canonicalResultDigest(marshalRuntimeJSON(row["id"]))
				if err != nil || claimsByID[hash] != nil {
					return nil, errors.New("invalid reported obligation identity")
				}
				if !seen[hash] {
					gaps = append(gaps, "assurance-obligation-added:"+hash)
				}
				claimsByID[hash] = row
			}
			for i, r := range rebuilt {
				actual, _ := r.(map[string]any)
				hash, err := canonicalResultDigest(marshalRuntimeJSON(actual["id"]))
				if err != nil {
					return nil, err
				}
				claimed, exists := claimsByID[hash]
				if !exists {
					gaps = append(gaps, "assurance-obligation-dropped:"+hash)
					continue
				}
				for _, key := range []string{"requiredIn", "requiredDenominatorDigest", "providerIds"} {
					if !sameJSON(claimed[key], actual[key]) {
						gaps = append(gaps, fmt.Sprintf("assurance-obligation-weakened:%d:%s", i, key))
					}
				}
				if (claimed["status"] == "inapplicable") != (actual["status"] == "inapplicable") {
					gaps = append(gaps, fmt.Sprintf("assurance-applicability-mismatch:%d", i))
				}
				if !sameJSON(claimed["id"], actual["id"]) || !sameJSON(claimed["status"], actual["status"]) || !sameJSON(claimed["providerIds"], actual["providerIds"]) {
					gaps = append(gaps, fmt.Sprintf("assurance-claim-mismatch:%d", i))
					continue
				}
				if claimed["status"] != "satisfied" && claimed["status"] != "findings" {
					continue
				}
				ids := stringSlice(actual["providerIds"])
				allowed := map[string]bool{}
				backed := len(ids) > 0
				for _, id := range ids {
					if receipts[id] == nil {
						backed = false
						continue
					}
					hash, err := canonicalResultDigest(marshalRuntimeJSON(receipts[id]))
					if err != nil {
						return nil, err
					}
					allowed[hash] = true
				}
				allowed["execution:"+planDigest+":"+strings.Join(ids, "+")] = true
				for _, ref := range stringSlice(claimed["evidenceRefs"]) {
					if !backed || !allowed[ref] {
						gaps = append(gaps, fmt.Sprintf("assurance-reference-unverified:%d", i))
					}
				}
			}
		}
	}
	if summary["completion"] != "complete" {
		gaps = append(gaps, "assurance-incomplete")
	}
	if !sameJSON(summary["waived"], 0) {
		gaps = append(gaps, "assurance-waivers-present")
	}
	if required == "release" && summary["releaseEligibility"] != "eligible" {
		gaps = append(gaps, "release-eligibility-unproven")
	}
	if n, ok := numberAny(summary["findings"]); ok && n > 0 {
		result["status"] = "blocked-findings"
	}
	gaps = append(gaps, "finding-history-custody-unverified")
	result["gaps"] = unique(gaps)
	return result, nil
}
