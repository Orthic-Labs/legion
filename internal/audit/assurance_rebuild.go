package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// rebuildObligations reconstructs frozen obligation outcomes from verified
// receipt bodies. Receipt envelopes, report claims and unplanned providers are
// never evidence.
func rebuildObligations(frozen map[string]any, providers []any, receipts map[string]map[string]any, now string) ([]any, error) {
	_ = now // waivers are deliberately not accepted by receipt rebuild.
	if frozen == nil {
		return nil, errors.New("frozen assurance is missing")
	}
	rawObligations, ok := frozen["obligations"].([]any)
	if !ok {
		return nil, errors.New("frozen obligations must be an array")
	}
	planned := make(map[string]bool, len(providers))
	for i, raw := range providers {
		p, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("nativePlan.plan.providers[%d] must be an object", i)
		}
		id, ok := p["id"].(string)
		if !ok || strings.TrimSpace(id) == "" || planned[id] {
			return nil, fmt.Errorf("nativePlan.plan.providers[%d].id is invalid", i)
		}
		planned[id] = true
	}

	valid := make(map[string]receiptExecution, len(receipts))
	for key, body := range receipts {
		if !planned[key] {
			return nil, fmt.Errorf("receipt for unplanned provider %q", key)
		}
		re, err := parseReceiptExecution(key, body)
		if err != nil {
			return nil, err
		}
		valid[key] = re
	}

	out := make([]any, 0, len(rawObligations))
	for i, raw := range rawObligations {
		base, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("obligations[%d] must be an object", i)
		}
		obligation := cloneObject(base)
		if _, ok := base["id"].(map[string]any); !ok {
			return nil, fmt.Errorf("obligations[%d].id must be an object", i)
		}
		if status, _ := base["status"].(string); status == "inapplicable" {
			out = append(out, obligation)
			continue
		}
		var ids []string
		var err error
		if rawIDs, exists := base["providerIds"]; exists {
			ids, err = stringArray(rawIDs, fmt.Sprintf("obligations[%d].providerIds", i))
			if err != nil {
				return nil, err
			}
		}
		kind, _ := baseIDKind(base)
		if kind != "provider-execution" || len(ids) == 0 {
			obligation["status"] = "unmet"
			obligation["reason"] = "not-examined: no evidence for frozen obligation"
			obligation["evidenceRefs"] = []any{}
			out = append(out, obligation)
			continue
		}
		rebuilt, ok := rebuildProviderObligation(obligation, ids, valid)
		if !ok {
			obligation["status"] = "unmet"
			obligation["reason"] = "not-examined: no evidence for frozen obligation"
			obligation["evidenceRefs"] = []any{}
		} else {
			obligation["status"] = rebuilt.status
			obligation["reason"] = nil
			obligation["evidenceRefs"] = []any{rebuilt.ref}
			if len(rebuilt.findings) > 0 {
				obligation["status"] = "findings"
			}
		}
		out = append(out, obligation)
	}
	return out, nil
}

type receiptExecution struct {
	provider, planDigest          string
	complete, applicable, skipped bool
	expected, examined            uint64
	denominator                   string
	gaps, findings                []string
}

func parseReceiptExecution(provider string, body map[string]any) (receiptExecution, error) {
	if body == nil {
		return receiptExecution{}, fmt.Errorf("receipt for %q is missing", provider)
	}
	exec, ok := body["execution"].(map[string]any)
	if !ok {
		return receiptExecution{}, fmt.Errorf("receipt for %q has no execution body", provider)
	}
	actual, ok := exec["provider"].(string)
	if !ok || actual != provider {
		return receiptExecution{}, fmt.Errorf("receipt provider mismatch for %q", provider)
	}
	planDigest, ok := body["planDigest"].(string)
	if !ok || strings.TrimSpace(planDigest) == "" {
		return receiptExecution{}, fmt.Errorf("receipt for %q has no plan digest", provider)
	}
	result, ok := exec["result"].(map[string]any)
	if !ok {
		return receiptExecution{}, fmt.Errorf("receipt for %q has no result", provider)
	}
	complete, ok := result["complete"].(bool)
	if !ok {
		return receiptExecution{}, fmt.Errorf("receipt for %q has invalid complete flag", provider)
	}
	applicable, ok := result["applicable"].(bool)
	if !ok {
		return receiptExecution{}, fmt.Errorf("receipt for %q has invalid applicable flag", provider)
	}
	skipped, typed := exec["skipped"].(bool)
	if !typed || body["provider"] != provider || result["provider"] != provider {
		return receiptExecution{}, fmt.Errorf("receipt execution identity invalid for %q", provider)
	}
	if body["outcome"] != "finished" {
		complete = false
	}
	re := receiptExecution{provider: provider, planDigest: planDigest, complete: complete, applicable: applicable, skipped: skipped}
	if raw, exists := result["coverage"]; exists && raw != nil {
		coverage, ok := raw.(map[string]any)
		if !ok {
			return receiptExecution{}, fmt.Errorf("receipt for %q has invalid coverage", provider)
		}
		var err error
		if re.expected, err = strictUint(coverage["expected"]); err != nil {
			return receiptExecution{}, fmt.Errorf("receipt for %q: coverage expected: %w", provider, err)
		}
		if re.examined, err = strictUint(coverage["examined"]); err != nil {
			return receiptExecution{}, fmt.Errorf("receipt for %q: coverage examined: %w", provider, err)
		}
		if re.denominator, ok = coverage["denominator_digest"].(string); !ok {
			return receiptExecution{}, fmt.Errorf("receipt for %q: coverage denominator is invalid", provider)
		}
		re.gaps, err = stringArray(coverage["gaps"], "coverage.gaps")
		if err != nil {
			return receiptExecution{}, fmt.Errorf("receipt for %q: %w", provider, err)
		}
	}
	if raw, exists := result["findings"]; exists {
		items, ok := raw.([]any)
		if !ok {
			return receiptExecution{}, fmt.Errorf("receipt for %q has invalid findings", provider)
		}
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				return receiptExecution{}, fmt.Errorf("receipt for %q has invalid finding", provider)
			}
			id, ok := m["id"].(string)
			if !ok || id == "" {
				return receiptExecution{}, fmt.Errorf("receipt for %q has invalid finding id", provider)
			}
			re.findings = append(re.findings, id)
		}
	}
	return re, nil
}

type rebuiltEvidence struct {
	status, ref string
	findings    []string
}

func rebuildProviderObligation(obligation map[string]any, ids []string, receipts map[string]receiptExecution) (rebuiltEvidence, bool) {
	var planDigest string
	var denominators, findings []string
	for _, id := range ids {
		re, ok := receipts[id]
		if !ok || re.skipped || !re.complete || !re.applicable || re.expected == 0 || re.examined < re.expected || len(re.gaps) != 0 || re.denominator == "" {
			return rebuiltEvidence{}, false
		}
		if planDigest == "" {
			planDigest = re.planDigest
		} else if planDigest != re.planDigest {
			return rebuiltEvidence{}, false
		}
		denominators = append(denominators, re.denominator)
		findings = append(findings, re.findings...)
	}
	sort.Strings(denominators)
	combinedDenominator := strings.Join(uniqueStrings(denominators), "+")
	if required, ok := obligation["requiredDenominatorDigest"].(string); ok && required != "" {
		if combinedDenominator != required {
			return rebuiltEvidence{}, false
		}
	}
	sort.Strings(findings)
	findings = uniqueStrings(findings)
	return rebuiltEvidence{status: "satisfied", ref: "execution:" + planDigest + ":" + strings.Join(ids, "+"), findings: findings}, true
}

func baseIDKind(o map[string]any) (string, bool) {
	id, ok := o["id"].(map[string]any)
	if !ok {
		return "", false
	}
	k, ok := id["evidenceKind"].(string)
	return k, ok
}
func cloneObject(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
func stringArray(v any, path string) ([]string, error) {
	a, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an array", path)
	}
	out := make([]string, 0, len(a))
	for i, x := range a {
		s, ok := x.(string)
		if !ok {
			return nil, fmt.Errorf("%s[%d] must be a string", path, i)
		}
		out = append(out, s)
	}
	return out, nil
}
func strictUint(v any) (uint64, error) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, errors.New("must be json.Number")
	}
	i, valid := numberAny(n)
	if !valid {
		return 0, errors.New("must be a non-negative integer")
	}
	return i, nil
}
func uniqueStrings(in []string) []string {
	out := in[:0]
	for _, s := range in {
		if len(out) == 0 || out[len(out)-1] != s {
			out = append(out, s)
		}
	}
	return out
}
