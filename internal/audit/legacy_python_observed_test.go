package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyPythonDependencyObservationRequiresReceiptAndBinding(t *testing.T) {
	root := t.TempDir()
	data := []byte("requests==2.31.0\n")
	if err := os.WriteFile(filepath.Join(root, "requirements.txt"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	fileDigest := PythonRequirementsDigest(data)
	inv := inventoryDoc{RepositoryID: "repo", Generation: "gen", Entries: []inventoryEntryDoc{{Path: "requirements.txt", Symbols: []string{}, Dependencies: []string{}, PackageScripts: []string{}, Digest: &fileDigest}}}
	inv.Digest = PythonRequirementsDigest(canonicalInventoryTuple(&inv))
	inventory := marshalRuntimeJSON(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &inv})
	config := map[string]any{"selector": "always", "denominatorCount": 1, "denominatorDigest": inv.Digest, "snapshotIdentity": "snap-1"}
	slot := map[string]any{"id": "legacy.security.python-dependencies", "configuration": config}
	binding := map[string]any{"schemaVersion": 1, "scope": "exact-listed-pins-only; transitive dependencies not resolved", "files": []any{map[string]any{"path": "requirements.txt", "digest": fileDigest, "snapshot": "requirements-0.txt", "snapshotDigest": fileDigest}}, "inventoryDigest": inv.Digest, "denominatorDigest": inv.Digest, "expectedPackages": map[string]any{"requests": "2.31.0"}}
	result := map[string]any{"provider": slot["id"], "details": map[string]any{"pythonRequirements": binding, "findingsCount": 0, "executionReceipt": map[string]any{"requestArgs": []string{"--format", "json", "--disable-pip", "--no-deps", "--strict", "-r", "requirements-0.txt"}, "state": "completed", "complete": true, "exitCode": 0, "parser": map[string]any{"attempted": true, "succeeded": true}, "processTree": map[string]any{"started": true, "terminated": true, "reaped": true, "hardKilled": false}}}}
	if err := verifyPythonDependencyObservation(root, slot, result, inventory, inv.Digest); err != nil {
		t.Fatal(err)
	}
	result["details"].(map[string]any)["executionReceipt"].(map[string]any)["exitCode"] = 1
	if err := verifyPythonDependencyObservation(root, slot, result, inventory, inv.Digest); err == nil {
		t.Fatal("accepted nonzero exit")
	}
}
