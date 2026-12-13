package audit

import (
	"encoding/json"
	"fmt"
)

// RunCandidateSuite restricts legacy heuristics to the signed provider's
// denominator. The inner suite receives only that verified subset.
func RunCandidateSuite(root, id string, plan, inventory []byte, digest string) (map[string]any, error) {
	envelope, err := decodeVerifyDocument(plan)
	if err != nil {
		return nil, err
	}
	body, _ := nestedMap(envelope, "nativePlan", "plan")
	if body["inventoryDigest"] != digest {
		return nil, fmt.Errorf("unbound candidate inventory")
	}
	var config map[string]any
	for _, raw := range anySlice(body["providers"]) {
		slot, _ := raw.(map[string]any)
		if slot["id"] == id {
			config, _ = nestedMap(slot, "configuration")
			break
		}
	}
	paths, err := frozenProviderPaths(inventory, digest, config)
	if err != nil {
		return nil, err
	}
	var doc inventoryDoc
	if err := json.Unmarshal(inventory, &doc); err != nil {
		return nil, err
	}
	selected := make([]inventoryEntryDoc, 0, len(paths))
	for _, entry := range doc.Entries {
		if paths[entry.Path] {
			selected = append(selected, entry)
		}
	}
	doc.Entries = selected
	doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
	subset := marshalRuntimeJSON(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	var run func(string, []byte, string) (map[string]any, error)
	switch id {
	case "legacy.infrastructure.internal-suite":
		run = RunInfrastructureSuite
	case "legacy.data.internal-suite":
		run = RunDataSuite
	default:
		return nil, fmt.Errorf("unknown candidate suite")
	}
	result, err := run(root, subset, doc.Digest)
	if err != nil {
		return nil, err
	}
	label := "data"
	if id == "legacy.infrastructure.internal-suite" {
		label = "infrastructure"
	}
	gaps, _ := result["coverageGaps"].([]string)
	coverage, _ := nestedMap(result, "coverage")
	inspected, _ := numberAny(coverage["pathCount"])
	examined, _ := numberAny(coverage["examined"])
	if len(paths) == 0 {
		gaps = append(gaps, label+"-denominator-zero")
	} else if inspected == 0 {
		gaps = append(gaps, label+"-no-inspectable-files")
	}
	complete := len(gaps) == 0 && examined == uint64(len(paths))
	status := result["status"]
	if !complete {
		status = "unproven"
	}
	return map[string]any{"provider": id, "status": status, "complete": complete, "coverageGaps": gaps, "degradation": gaps, "analysis": result, "inspectedFiles": inspected, "candidates": result["candidates"], "findings": []any{}, "coverage": map[string]any{"expected": len(paths), "examined": examined, "denominatorDigest": config["denominatorDigest"]}}, nil
}
