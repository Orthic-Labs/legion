package audit

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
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
	var manifests []inventoryEntryDoc
	for _, entry := range doc.Entries {
		if paths[entry.Path] {
			selected = append(selected, entry)
		} else if id == "legacy.framework.major-suite" && len(entry.Dependencies) > 0 {
			manifests = append(manifests, entry)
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
	case "legacy.framework.major-suite":
		run = func(root string, raw []byte, hash string) (map[string]any, error) {
			return frameworkSuite(root, raw, hash, manifests)
		}
	case "legacy.accessibility.internal-suite":
		run = RunAccessibilitySuite
	case "legacy.data.internal-suite":
		run = RunDataSuite
	default:
		return nil, fmt.Errorf("unknown candidate suite")
	}
	result, err := run(root, subset, doc.Digest)
	if err != nil {
		return nil, err
	}
	label, _, _ := strings.Cut(strings.TrimPrefix(id, "legacy."), ".")
	gaps, _ := result["coverageGaps"].([]string)
	coverage, _ := nestedMap(result, "coverage")
	inspected, _ := numberAny(coverage["pathCount"])
	examined, _ := numberAny(coverage["examined"])
	if len(paths) == 0 {
		gaps = append(gaps, label+"-denominator-zero")
	} else if inspected == 0 && (label == "data" || label == "infrastructure") {
		gaps = append(gaps, label+"-no-inspectable-files")
	}
	complete := len(gaps) == 0 && examined == uint64(len(paths))
	status := result["status"]
	findings := []any{}
	candidates := result["candidates"]
	if label == "framework" {
		status = "pass"
	}
	if label == "accessibility" {
		findings = append(findings, anySlice(candidates)...)
		sort.SliceStable(findings, func(i, j int) bool {
			a, _ := findings[i].(map[string]any)
			b, _ := findings[j].(map[string]any)
			return stringValue(a["id"]) < stringValue(b["id"])
		})
		candidates = []any{}
	}
	if !complete {
		status = "unproven"
	}
	return map[string]any{"provider": id, "status": status, "complete": complete, "coverageGaps": gaps, "degradation": gaps, "analysis": result, "inspectedFiles": inspected, "candidates": candidates, "findings": findings, "coverage": map[string]any{"expected": len(paths), "examined": examined, "denominatorDigest": config["denominatorDigest"]}}, nil
}
