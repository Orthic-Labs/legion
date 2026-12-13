package audit

import (
	"encoding/json"
	"fmt"
)

// summarizeObligations recomputes Rust's AssuranceSummary from the decoded
// obligation projection. It deliberately rejects malformed values rather than
// treating them as an unexamined obligation.
func summarizeObligations(profile string, obligations []any) (map[string]any, error) {
	if profile != "pre-pr" && profile != "repository" && profile != "release" {
		return nil, fmt.Errorf("unknown assurance profile %q", profile)
	}

	counts := map[string]int64{
		"satisfied":    0,
		"findings":     0,
		"unmet":        0,
		"deferred":     0,
		"waived":       0,
		"inapplicable": 0,
	}
	allHostProven := true
	for index, raw := range obligations {
		obligation, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("obligations[%d] must be an object", index)
		}
		status, ok := obligation["status"].(string)
		if !ok {
			return nil, fmt.Errorf("obligations[%d].status must be a string", index)
		}
		if _, ok := counts[status]; !ok {
			return nil, fmt.Errorf("obligations[%d].status is unknown: %q", index, status)
		}
		counts[status]++

		reason, present := obligation["reason"]
		if present && reason != nil {
			if _, ok := reason.(string); !ok {
				return nil, fmt.Errorf("obligations[%d].reason must be a string or null", index)
			}
		}
		if status == "inapplicable" {
			reasonText, _ := reason.(string)
			if len(reasonText) < len("host-proven:") && len(reasonText) < len("provider-not-applicable-at-freeze:") {
				allHostProven = false
			} else if !hasHostProofPrefix(reasonText) {
				allHostProven = false
			}
		}
	}

	total := int64(len(obligations))
	applicable := total - counts["inapplicable"]
	examined := counts["satisfied"] + counts["findings"]
	completion := "not-examined"
	if applicable == 0 && total > 0 && allHostProven {
		completion = "complete"
	} else if examined > 0 && counts["unmet"] == 0 && counts["deferred"] == 0 && counts["waived"] == 0 {
		completion = "complete"
	} else if examined > 0 {
		completion = "partial"
	}

	findingOutcome := "unproven"
	if counts["findings"] > 0 {
		findingOutcome = "findings"
	} else if completion == "complete" {
		findingOutcome = "clean"
	}

	releaseEligibility := "not-assessed"
	if profile == "release" {
		releaseEligibility = "not-eligible"
		if completion == "complete" && findingOutcome == "clean" && counts["waived"] == 0 {
			releaseEligibility = "eligible"
		}
	}

	return map[string]any{
		"completion":         completion,
		"findingOutcome":     findingOutcome,
		"releaseEligibility": releaseEligibility,
		"total":              json.Number(fmt.Sprintf("%d", total)),
		"satisfied":          json.Number(fmt.Sprintf("%d", counts["satisfied"])),
		"findings":           json.Number(fmt.Sprintf("%d", counts["findings"])),
		"unmet":              json.Number(fmt.Sprintf("%d", counts["unmet"])),
		"deferred":           json.Number(fmt.Sprintf("%d", counts["deferred"])),
		"waived":             json.Number(fmt.Sprintf("%d", counts["waived"])),
		"inapplicable":       json.Number(fmt.Sprintf("%d", counts["inapplicable"])),
	}, nil
}

func hasHostProofPrefix(reason string) bool {
	return len(reason) >= len("host-proven:") && reason[:len("host-proven:")] == "host-proven:" ||
		len(reason) >= len("provider-not-applicable-at-freeze:") && reason[:len("provider-not-applicable-at-freeze:")] == "provider-not-applicable-at-freeze:"
}
