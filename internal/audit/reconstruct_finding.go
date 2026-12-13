package audit

import "fmt"

// reconstructedFinding projects one provider finding into report v1's
// canonical shape. Details are provider-owned evidence, so malformed optional
// detail entries are ignored in the same way as Rust's detail_object helpers.
func reconstructedFinding(provider string, finding, result map[string]any) (map[string]any, error) {
	id, ok := finding["id"].(string)
	if !ok || id == "" {
		return nil, fmt.Errorf("finding id is required")
	}
	severity, ok := finding["severity"].(string)
	if !ok || severity == "" {
		return nil, fmt.Errorf("finding %s severity is required", id)
	}

	details, _ := result["details"].(map[string]any)
	evidence := reconstructedFindingDetailObject(details, "findingEvidence", id)
	if lensFinding := reconstructedLensFinding(details, id); lensFinding != nil {
		for _, field := range []string{"reviewAxis", "sourceQuote", "sourceLocation", "disposition", "changeAttribution"} {
			if value, present := lensFinding[field]; present {
				evidence[field] = value
			}
		}
	}

	titleFallback := "Audit finding"
	if value, ok := evidence["ruleId"].(string); ok {
		titleFallback = value
	} else if value, ok := evidence["rule"].(string); ok {
		titleFallback = value
	}
	messageFallback := "Provider reported a finding"
	if value, ok := evidence["message"].(string); ok {
		messageFallback = value
	}
	title := reconstructedFindingDetailString(details, "findingTitles", id, titleFallback)
	message := reconstructedFindingDetailString(details, "findingMessages", id, messageFallback)

	return map[string]any{
		"id":        id,
		"severity":  severity,
		"title":     title,
		"message":   message,
		"provider":  provider,
		"locations": reconstructedFindingLocations(details, id),
		"evidence":  evidence,
	}, nil
}

func reconstructedFindingDetailObject(details map[string]any, field, id string) map[string]any {
	values, _ := details[field].(map[string]any)
	object, _ := values[id].(map[string]any)
	if object == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(object))
	for key, value := range object {
		out[key] = value
	}
	return out
}

func reconstructedFindingDetailString(details map[string]any, field, id, fallback string) string {
	values, _ := details[field].(map[string]any)
	if value, ok := values[id].(string); ok {
		return value
	}
	return fallback
}

func reconstructedFindingLocations(details map[string]any, id string) []string {
	values, _ := details["findingLocations"].(map[string]any)
	items, _ := values[id].([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if value, ok := item.(string); ok {
			out = append(out, value)
		}
	}
	return out
}

func reconstructedLensFinding(details map[string]any, id string) map[string]any {
	for _, item := range anySlice(details["lensFindings"]) {
		value, _ := item.(map[string]any)
		if value != nil && value["id"] == id {
			return value
		}
	}
	return nil
}
