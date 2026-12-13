package audit

// Imported SARIF is a read-only adapter for reports already present on disk.
// It never starts a scanner and never upgrades parser success to execution proof.

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

// RunImportedSARIF imports inventory-recorded *.sarif or *.sarif.json files.
// inventory must be the exact digest-bound inventory bytes supplied by caller.
func RunImportedSARIF(root string, inventory []byte, digest string) (map[string]any, error) {
	if strings.TrimSpace(root) == "" || len(inventory) == 0 || digest == "" {
		return nil, errors.New("imported sarif: root, inventory and digest are required")
	}
	if err := verifyInventoryDigest(inventory, digest); err != nil {
		return nil, err
	}
	var doc inventoryDoc
	if err := json.Unmarshal(inventory, &doc); err != nil {
		return nil, fmt.Errorf("imported sarif: inventory: %w", err)
	}
	var candidates []inventoryEntryDoc
	for _, entry := range doc.Entries {
		name := strings.ToLower(entry.Path)
		switch path.Dir(entry.Path) {
		case ".", ".sarif", "sarif", "reports":
		default:
			continue
		}
		if strings.HasSuffix(name, ".sarif") || strings.HasSuffix(name, ".sarif.json") {
			candidates = append(candidates, entry)
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Path < candidates[j].Path })
	result := map[string]any{"provider": "imported.sarif", "applicable": len(candidates) > 0,
		"status": "unproven", "executionProvenance": false, "findings": []any{}, "coverageGaps": []string{}}
	var findings []any
	gaps := []string{"imported-sarif-execution-unverified"}
	if len(candidates) > 16 {
		gaps = append(gaps, "sarif-file-limit")
	}
	examined := 0
	for _, entry := range candidates[:min(len(candidates), 16)] {
		data, err := readSealedInput(root, entry, 8<<20)
		if err != nil || ValidateEvidenceJSON(data) != nil {
			gaps = append(gaps, "sarif-input-unverified:"+entry.Path)
			continue
		}
		var report struct {
			Version string `json:"version"`
			Runs    []struct {
				Tool struct {
					Driver struct{ Name, Version, SemanticVersion string }
				}
				Results []any `json:"results"`
			} `json:"runs"`
		}
		if err = json.Unmarshal(data, &report); err != nil || report.Version != "2.1.0" || len(report.Runs) == 0 {
			gaps = append(gaps, "sarif-invalid:"+entry.Path)
			continue
		}
		valid := true
		for _, run := range report.Runs {
			d := run.Tool.Driver
			if d.Name == "" || d.Version == "" && d.SemanticVersion == "" {
				valid = false
				break
			}
		}
		if !valid {
			gaps = append(gaps, "sarif-tool-identity-missing:"+entry.Path)
			continue
		}
		examined++
		for _, run := range report.Runs {
			for _, raw := range run.Results {
				obj, _ := raw.(map[string]any)
				if obj == nil {
					gaps = append(gaps, "sarif-invalid-result:"+entry.Path)
					break
				}
				if len(findings) >= 200 {
					gaps = append(gaps, "sarif-findings-truncated")
					break
				}
				findings = append(findings, map[string]any{"source": entry.Path, "ruleId": obj["ruleId"], "level": obj["level"], "tool": run.Tool.Driver.Name, "authentication": "selfAttestedCandidate"})
			}
		}
	}
	if len(candidates) == 0 {
		gaps = append(gaps, "imported-sarif-not-supplied")
	}
	sort.Strings(gaps)
	result["complete"] = false
	if len(findings) > 0 {
		result["status"] = "candidates"
	}
	result["findings"] = findings
	result["coverageGaps"] = gaps
	result["denominator"] = map[string]any{"expected": len(candidates), "examined": examined}
	return result, nil
}
