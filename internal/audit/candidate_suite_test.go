package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCandidateSuiteChecksFrozenScopeAndSealedContents(t *testing.T) {
	root := t.TempDir()
	for id, name := range map[string]string{"legacy.infrastructure.internal-suite": "ops/deploy.yaml", "legacy.data.internal-suite": "db/step.sql"} {
		input := []byte("privileged: true\nDROP TABLE users;\n")
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, input, 0600); err != nil {
			t.Fatal(err)
		}
		doc := inventoryDoc{RepositoryID: "repo", Generation: "g", Entries: []inventoryEntryDoc{snapshotEntry(name, input, blobContentDigest(input))}}
		doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
		inventory := marshalRuntimeJSON(struct {
			SchemaVersion int `json:"schemaVersion"`
			*inventoryDoc
		}{1, &doc})
		config := map[string]any{"selector": "always", "denominatorCount": 1, "denominatorDigest": doc.Digest}
		plan := func() []byte {
			return marshalRuntimeJSON(map[string]any{"nativePlan": map[string]any{"plan": map[string]any{"inventoryDigest": doc.Digest, "providers": []any{map[string]any{"id": id, "configuration": config}}}}})
		}
		res, err := RunCandidateSuite(root, id, plan(), inventory, doc.Digest)
		if err != nil || res["status"] != "candidates" || res["provider"] != id || len(anySlice(res["findings"])) != 0 {
			t.Fatalf("%s: %v %v", id, err, res)
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if missing, err := RunCandidateSuite(root, id, plan(), inventory, doc.Digest); err != nil || missing["complete"] != false {
			t.Fatal(missing, err)
		}
		if err := os.WriteFile(file, []byte("changed"), 0600); err != nil {
			t.Fatal(err)
		}
		res, err = RunCandidateSuite(root, id, plan(), inventory, doc.Digest)
		if err != nil || res["complete"] != false || res["status"] != "unproven" {
			t.Fatalf("accepted stale source: %v %v", res, err)
		}
		config["denominatorCount"] = 2
		if _, err := RunCandidateSuite(root, id, plan(), inventory, doc.Digest); err == nil {
			t.Fatal("wrong scope accepted")
		}
	}
}

func TestCandidateSuiteEmptyAndInvalidUTF8(t *testing.T) {
	root := t.TempDir()
	doc := inventoryDoc{RepositoryID: "repo", Generation: "g", Entries: []inventoryEntryDoc{}}
	for _, empty := range []bool{true, false} {
		if !empty {
			data := []byte{0xff}
			if err := os.WriteFile(filepath.Join(root, "file.yaml"), data, 0600); err != nil {
				t.Fatal(err)
			}
			doc.Entries = append(doc.Entries, snapshotEntry("file.yaml", data, blobContentDigest(data)))
		}
		doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
		raw := marshalRuntimeJSON(struct {
			SchemaVersion int `json:"schemaVersion"`
			*inventoryDoc
		}{1, &doc})
		inner, err := RunInfrastructureSuite(root, raw, doc.Digest)
		if err != nil || inner["complete"] != empty || inner["applicable"] != true {
			t.Fatal(inner, err)
		}
		id := "legacy.infrastructure.internal-suite"
		config := map[string]any{"selector": "always", "denominatorCount": len(doc.Entries), "denominatorDigest": doc.Digest}
		plan := marshalRuntimeJSON(map[string]any{"nativePlan": map[string]any{"plan": map[string]any{"inventoryDigest": doc.Digest, "providers": []any{map[string]any{"id": id, "configuration": config}}}}})
		result, err := RunCandidateSuite(root, id, plan, raw, doc.Digest)
		if err != nil || result["complete"] != false || result["status"] != "unproven" {
			t.Fatal(result, err)
		}
	}
}
