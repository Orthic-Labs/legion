package audit

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// verifyPythonDependencyObservation accepts a completed, authenticated
// python-dependencies result only when its receipt and requirements binding
// agree with the signed provider denominator and current inventory.
func verifyPythonDependencyObservation(root string, slot, result map[string]any, inventory []byte, digest string) error {
	if slot == nil || result == nil || slot["id"] != "legacy.security.python-dependencies" || result["provider"] != slot["id"] {
		return fmt.Errorf("python provider identity mismatch")
	}
	config, ok := nestedMap(slot, "configuration")
	if !ok {
		return fmt.Errorf("python provider configuration missing")
	}
	selected, err := frozenProviderPaths(inventory, digest, config)
	if err != nil {
		return fmt.Errorf("python denominator: %w", err)
	}
	var doc inventoryDoc
	if err := json.Unmarshal(inventory, &doc); err != nil {
		return fmt.Errorf("python inventory: %w", err)
	}
	details, ok := nestedMap(result, "details")
	if !ok {
		return fmt.Errorf("python result details missing")
	}
	claimed := details["pythonRequirements"]

	claimedMap, ok := claimed.(map[string]any)
	if !ok {
		return fmt.Errorf("python binding evidence missing")
	}
	if !sameJSON(claimedMap["schemaVersion"], 1) || claimedMap["scope"] != "exact-listed-pins-only; transitive dependencies not resolved" {
		return fmt.Errorf("python binding scope invalid")
	}
	files, typed := claimedMap["files"].([]any)
	if !typed || len(files) != len(selected) {
		return fmt.Errorf("python file selection incomplete")
	}
	identity, err := canonicalResultDigest(marshalRuntimeJSON(files))
	if err != nil {
		return err
	}
	selection := PythonRequirementsSelection{InventoryDigest: digest, SnapshotIdentity: identity}
	for _, entry := range doc.Entries {
		if !selected[entry.Path] {
			continue
		}
		name := filepath.Base(filepath.FromSlash(entry.Path))
		if !strings.HasPrefix(name, "requirements") || !strings.HasSuffix(name, ".txt") || entry.Digest == nil {
			return fmt.Errorf("python denominator contains non-requirements input: %s", entry.Path)
		}
		data, err := readSealedInput(root, entry, inventoryReadLimit)
		if err != nil {
			return fmt.Errorf("python input %s: %w", entry.Path, err)
		}
		if len(selection.Files) >= len(files) {
			return fmt.Errorf("duplicate requirements inventory entry")
		}
		row, _ := files[len(selection.Files)].(map[string]any)
		snapshot, _ := row["snapshot"].(string)
		if row["path"] != entry.Path || row["digest"] != *entry.Digest || row["snapshotDigest"] != *entry.Digest {
			return fmt.Errorf("python snapshot binding mismatch")
		}
		selection.Files = append(selection.Files, PythonRequirementFile{Path: entry.Path, Digest: *entry.Digest, Bytes: data, Snapshot: snapshot, SnapshotDigest: *entry.Digest})
	}
	selection.DenominatorDigest, _ = config["denominatorDigest"].(string)
	if len(selection.Files) != len(files) {
		return fmt.Errorf("missing selected requirements file")
	}
	binding, err := PreparePythonRequirementsBinding(selection)
	if err != nil {
		return fmt.Errorf("python binding: %w", err)
	}
	receipt, ok := nestedMap(details, "executionReceipt")
	count, valid := numberAny(details["findingsCount"])
	exit, typed := numberAny(receipt["exitCode"])
	if !ok || !typed || !valid || receipt["state"] != "completed" || receipt["complete"] != true || (count == 0 && exit != 0) || (count > 0 && exit != 1) {
		return fmt.Errorf("python execution receipt is not completed")
	}
	parser, ok := nestedMap(receipt, "parser")
	if !ok || parser["attempted"] != true || parser["succeeded"] != true {
		return fmt.Errorf("python parser receipt missing")
	}
	process, ok := nestedMap(receipt, "processTree")
	if !ok || process["started"] != true || process["terminated"] != true || process["reaped"] != true || process["hardKilled"] == true {
		return fmt.Errorf("python process receipt missing")
	}
	if claimedMap["inventoryDigest"] != binding.InventoryDigest || claimedMap["denominatorDigest"] != binding.DenominatorDigest {
		return fmt.Errorf("python binding evidence missing or mismatched")
	}
	args := []string{"--format", "json", "--disable-pip", "--no-deps", "--strict"}
	for _, file := range binding.Files {
		args = append(args, "-r", file.Snapshot)
	}
	if !sameJSON(receipt["requestArgs"], args) {
		return fmt.Errorf("python snapshot command mismatch")
	}
	if raw, present := details["toolOutput"]; present {
		observed, ok := ReconcilePythonRequirements(binding, marshalRuntimeJSON(raw))
		if !ok || observed != count {
			return fmt.Errorf("python package observation mismatch")
		}
	}
	if !samePythonPackages(claimedMap["expectedPackages"], binding.ExpectedPackages) {
		return fmt.Errorf("python package denominator mismatched")
	}
	return nil
}

func samePythonPackages(raw any, expected map[string]string) bool {
	got, ok := raw.(map[string]any)
	if !ok || len(got) != len(expected) {
		return false
	}
	for name, version := range expected {
		if got[name] != version {
			return false
		}
	}
	return true
}
