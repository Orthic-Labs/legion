package audit

import "fmt"

// mergeLensDetails reconciles per-part semantic review and change-risk records.
// Other detail fields remain untouched; absent records therefore preserve their
// existing writers.
func mergeLensDetails(details map[string]any, ordered []lensPart, pending bool) error {
	if details == nil {
		return fmt.Errorf("lens detail merge: details required")
	}

	reviews := make([]lensDetailRecord, 0, len(ordered))
	risks := make([]lensDetailRecord, 0, len(ordered))
	for _, part := range ordered {
		partDetails := lensResultMap(part.result, "details")
		if review, ok := partDetails["semanticReview"].(map[string]any); ok {
			reviews = append(reviews, lensDetailRecord{number: part.number, value: review})
		}
		if risk, ok := partDetails["changeRisk"].(map[string]any); ok {
			risks = append(risks, lensDetailRecord{number: part.number, value: risk})
		}
	}
	if len(reviews) > 0 {
		details["semanticReview"] = mergeSemanticReviewDetails(reviews, pending)
	}
	if len(risks) > 0 {
		details["changeRisk"] = mergeChangeRiskDetails(risks)
	}
	return nil
}

type lensDetailRecord struct {
	number uint64
	value  map[string]any
}

func mergeSemanticReviewDetails(records []lensDetailRecord, pending bool) map[string]any {
	axis := ""
	statuses := map[string]bool{}
	reasons := make([]string, 0, len(records)+1)
	sources := make([]any, 0)
	for _, record := range records {
		if axis == "" {
			axis, _ = record.value["axis"].(string)
		}
		if status, ok := record.value["status"].(string); ok {
			statuses[status] = true
		}
		reason, _ := record.value["reason"].(string)
		reasons = append(reasons, fmt.Sprintf("part %d: %s", record.number, reason))
		if items, ok := record.value["sources"].([]any); ok {
			sources = append(sources, items...)
		}
	}
	status := "not-applicable"
	if pending || statuses["unproven"] {
		status = "unproven"
	} else if statuses["findings"] {
		status = "findings"
	} else if statuses["pass"] {
		status = "pass"
	}
	if pending {
		reasons = append(reasons, "some packet parts are not yet reviewed")
	}
	return map[string]any{"axis": axis, "status": status, "reason": joinLensDetails(reasons), "sources": sources}
}

func mergeChangeRiskDetails(records []lensDetailRecord) map[string]any {
	reversibility := "reversible"
	reasons, blastRadius := []string{}, []string{}
	before, after := []any{}, []any{}
	for _, record := range records {
		switch record.value["reversibility"] {
		case "one-way":
			reversibility = "one-way"
		case "unknown":
			if reversibility != "one-way" {
				reversibility = "unknown"
			}
		}
		if value, ok := record.value["blastRadius"].(string); ok {
			blastRadius = appendUniqueLensString(blastRadius, value)
		}
		if value, ok := record.value["reason"].(string); ok {
			reasons = appendUniqueLensString(reasons, value)
		}
		before = appendUniqueLensValues(before, record.value["beforeEvidence"])
		after = appendUniqueLensValues(after, record.value["afterEvidence"])
	}
	return map[string]any{
		"reversibility":  reversibility,
		"blastRadius":    joinLensDetails(blastRadius),
		"reason":         joinLensDetails(reasons),
		"beforeEvidence": before,
		"afterEvidence":  after,
	}
}

func joinLensDetails(values []string) string {
	result := ""
	for _, value := range values {
		if result != "" {
			result += "; "
		}
		result += value
	}
	return result
}

func appendUniqueLensString(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func appendUniqueLensValues(values []any, raw any) []any {
	items, ok := raw.([]any)
	if !ok {
		return values
	}
	for _, item := range items {
		duplicate := false
		for _, existing := range values {
			if sameJSON(existing, item) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			values = append(values, item)
		}
	}
	return values
}
