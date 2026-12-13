package audit

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// verifyLensSchema mirrors reconciliation-path lens_schemas validation. It is
// deliberately called after authenticated result comparison: schema validity
// alone never proves result identity or provenance.
func verifyLensSchema(provider string, packet, result map[string]any) error {
	if _, present := result["coverageGaps"]; present {
		return fmt.Errorf("lens schema: coverage_gaps must use snake_case")
	}
	if gaps, present := result["coverage_gaps"]; present {
		items, ok := gaps.([]any)
		if !ok {
			return fmt.Errorf("lens schema: coverage_gaps must be an array")
		}
		for _, item := range items {
			if _, ok := item.(string); !ok {
				return fmt.Errorf("lens schema: coverage_gaps entries must be strings")
			}
		}
	}
	lens, ok := LensIDForProvider(provider)
	if !ok {
		return nil
	}
	details, ok := result["details"].(map[string]any)
	if !ok {
		return fmt.Errorf("lens schema: details must be an object")
	}
	if raw, present := details["lensFindings"]; present {
		findings, ok := raw.([]any)
		if !ok {
			return fmt.Errorf("lens schema: details.lensFindings must be an array")
		}
		for i, finding := range findings {
			m, ok := finding.(map[string]any)
			if !ok {
				return fmt.Errorf("lens schema: findings[%d] must be an object", i)
			}
			if err := validateLensFinding(lens, m); err != nil {
				return fmt.Errorf("lens schema: findings[%d]: %w", i, err)
			}
		}
		ids := map[string]bool{}
		for _, finding := range anySlice(result["findings"]) {
			if m, ok := finding.(map[string]any); ok {
				if id, ok := m["id"].(string); ok && id != "" {
					ids[id] = true
				}
			}
		}
		for i, finding := range findings {
			id, ok := finding.(map[string]any)["id"].(string)
			if !ok || id == "" || !ids[id] {
				return fmt.Errorf("lens schema: detail finding %d is absent from top-level findings", i)
			}
		}
	}
	if err := verifySemanticReview(lens, packet, details); err != nil {
		return err
	}
	if err := verifyChangeRisk(lens, details); err != nil {
		return err
	}
	return nil
}

func validateLensFinding(lens string, finding map[string]any) error {
	for _, field := range []string{"id", "lens", "failureScenario", "action"} {
		if nonemptyString(finding[field]) == "" {
			return fmt.Errorf("%s must be nonempty", field)
		}
	}
	if finding["lens"] != lens {
		return fmt.Errorf("lens does not match invoking lens")
	}
	anchor, ok := finding["anchor"].(map[string]any)
	if !ok || nonemptyString(anchor["path"]) == "" || !schemaPositiveNumber(anchor["line"]) || nonemptyString(anchor["text"]) == "" {
		return fmt.Errorf("anchor must contain path, positive line, and text")
	}
	if !oneOfString(finding["severity"], "critical", "high", "medium", "low", "info") ||
		!oneOfString(finding["confidence"], "confirmed", "likely", "speculative") {
		return fmt.Errorf("invalid severity or confidence")
	}
	evidence, ok := finding["evidence"].([]any)
	if !ok || len(evidence) == 0 {
		return fmt.Errorf("evidence must be a nonempty array")
	}
	for _, item := range evidence {
		if s, ok := item.(string); !ok || !schemaEvidenceLocation(s) {
			return fmt.Errorf("evidence entries must be file:line or file:start-end")
		}
	}
	allowed := []string{"verified", "unverified", "not-applicable"}
	if lens == "correctness" {
		allowed = []string{"verified", "unverified"}
	}
	if !oneOfString(finding["verifyStatus"], allowed...) {
		return fmt.Errorf("invalid verifyStatus")
	}
	if lens == "correctness" && (finding["verifyStatus"] == "verified" || finding["verificationMethod"] != nil) &&
		!oneOfString(finding["verificationMethod"], "deterministic-reproduction", "adversarial-skeptic-pass") {
		return fmt.Errorf("correctness finding requires valid verificationMethod")
	}
	if lens == "minimize" && !oneOfString(finding["ponytailTag"], "delete", "stdlib", "native", "yagni", "shrink") {
		return fmt.Errorf("invalid ponytailTag")
	}
	if lens == "variant-analysis" && nonemptyString(finding["parentFindingId"]) == "" {
		return fmt.Errorf("parentFindingId must be nonempty")
	}
	if finding["reviewAxis"] != nil {
		if finding["changeAttribution"] == nil {
			return fmt.Errorf("changeAttribution required when reviewAxis is present")
		}
		if err := validateChangeAttribution(finding["changeAttribution"]); err != nil {
			return err
		}
	} else if finding["changeAttribution"] != nil {
		if err := validateChangeAttribution(finding["changeAttribution"]); err != nil {
			return err
		}
	}
	return nil
}

func verifySemanticReview(lens string, packet map[string]any, details map[string]any) error {
	axis := map[string]string{"correctness": "spec", "ai-slop": "standards"}[lens]
	if axis == "" {
		return nil
	}
	review, ok := details["semanticReview"].(map[string]any)
	if !ok {
		return fmt.Errorf("semantic review: semanticReview is required")
	}
	if review["axis"] != axis || !oneOfString(review["status"], "pass", "findings", "unproven", "not-applicable") || nonemptyString(review["reason"]) == "" {
		return fmt.Errorf("semantic review: invalid axis, status, or reason")
	}
	if review["status"] == "not-applicable" {
		context, _ := packet["reviewContext"].(map[string]any)
		if context["mode"] != "whole-repo" {
			return fmt.Errorf("semantic review: not-applicable requires whole-repo context")
		}
	}
	sources, ok := review["sources"].([]any)
	if !ok || ((review["status"] == "pass" || review["status"] == "findings") && len(sources) == 0) {
		return fmt.Errorf("semantic review: sources must provide evidence")
	}
	for _, source := range sources {
		m, ok := source.(map[string]any)
		if !ok || !schemaEvidenceLocation(schemaStringValue(m["location"])) || nonemptyString(m["quote"]) == "" {
			return fmt.Errorf("semantic review: invalid source evidence")
		}
	}
	axisCount := 0
	if findings, ok := details["lensFindings"].([]any); ok {
		for _, raw := range findings {
			finding, _ := raw.(map[string]any)
			if finding["reviewAxis"] == nil {
				continue
			}
			axisCount++
			if finding["reviewAxis"] != axis || nonemptyString(finding["sourceQuote"]) == "" || !schemaEvidenceLocation(schemaStringValue(finding["sourceLocation"])) ||
				!oneOfString(finding["disposition"], map[string][]string{"spec": {"missing", "partial", "wrong", "unrequested"}, "standards": {"documented-violation", "design-heuristic"}}[axis]...) {
				return fmt.Errorf("semantic review: invalid axis finding")
			}
			if err := validateChangeAttribution(finding["changeAttribution"]); err != nil {
				return fmt.Errorf("semantic review: %w", err)
			}
		}
	}
	if review["status"] == "findings" && axisCount == 0 {
		return fmt.Errorf("semantic review: findings status requires axis finding")
	}
	if (review["status"] == "pass" || review["status"] == "unproven" || review["status"] == "not-applicable") && axisCount > 0 {
		return fmt.Errorf("semantic review: non-findings status cannot carry axis findings")
	}
	return nil
}

func verifyChangeRisk(lens string, details map[string]any) error {
	if lens != "architecture" {
		return nil
	}
	risk, ok := details["changeRisk"].(map[string]any)
	if !ok || !oneOfString(risk["reversibility"], "reversible", "one-way", "unknown") || nonemptyString(risk["blastRadius"]) == "" || nonemptyString(risk["reason"]) == "" {
		return fmt.Errorf("change risk: invalid changeRisk")
	}
	evidenceCount := 0
	for _, field := range []string{"beforeEvidence", "afterEvidence"} {
		items, ok := risk[field].([]any)
		if !ok {
			return fmt.Errorf("change risk: %s must be an array", field)
		}
		evidenceCount += len(items)
		for _, item := range items {
			if s, ok := item.(string); !ok || !schemaEvidenceLocation(s) {
				return fmt.Errorf("change risk: invalid %s evidence", field)
			}
		}
	}
	if risk["reversibility"] != "unknown" && evidenceCount == 0 {
		return fmt.Errorf("change risk: supporting evidence required")
	}
	return nil
}

func validateChangeAttribution(value any) error {
	m, ok := value.(map[string]any)
	if !ok || !oneOfString(m["status"], "introduced", "pre-existing", "unknown") || nonemptyString(m["reason"]) == "" {
		return fmt.Errorf("invalid changeAttribution")
	}
	items, ok := m["baselineEvidence"].([]any)
	if !ok {
		return fmt.Errorf("changeAttribution baselineEvidence must be an array")
	}
	for _, item := range items {
		if s, ok := item.(string); !ok || !schemaEvidenceLocation(s) {
			return fmt.Errorf("invalid changeAttribution baselineEvidence")
		}
	}
	if m["status"] != "unknown" && len(items) == 0 {
		return fmt.Errorf("changeAttribution baselineEvidence is required")
	}
	return nil
}

func nonemptyString(value any) string {
	s, _ := value.(string)
	return strings.TrimSpace(s)
}

func schemaStringValue(value any) string { s, _ := value.(string); return s }

func schemaPositiveNumber(value any) bool {
	switch n := value.(type) {
	case int:
		return n > 0
	case int64:
		return n > 0
	case uint64:
		return n > 0
	case float64:
		return n >= 1 && n == float64(uint64(n))
	case json.Number:
		parsed, err := strconv.ParseUint(string(n), 10, 64)
		return err == nil && parsed > 0
	default:
		return false
	}
}

func oneOfString(value any, allowed ...string) bool {
	s, ok := value.(string)
	if !ok {
		return false
	}
	for _, item := range allowed {
		if s == item {
			return true
		}
	}
	return false
}

func schemaEvidenceLocation(value string) bool {
	path, line, ok := strings.Cut(value, ":")
	if !ok || path == "" || line == "" {
		return false
	}
	parts := strings.Split(line, "-")
	if len(parts) > 2 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}
