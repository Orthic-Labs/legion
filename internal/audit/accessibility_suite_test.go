package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRunAccessibilitySuiteMatchesLegacyRules(t *testing.T) {
	root := t.TempDir()
	text := `<img src="x"><button></button><div onclick="go()"></div><a onmouseover="go()"></a><div tabindex="2"></div>`
	if err := os.WriteFile(filepath.Join(root, "view.jsx"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := inventoryDoc{RepositoryID: "repo", Generation: "g", Entries: []inventoryEntryDoc{snapshotEntry("view.jsx", []byte(text), blobContentDigest([]byte(text)))}}
	doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
	inventory, err := json.Marshal(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	if err != nil {
		t.Fatal(err)
	}
	result, err := RunAccessibilitySuite(root, inventory, doc.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if result["status"] != "fail" || result["complete"] != true {
		t.Fatalf("unexpected result: %#v", result)
	}
	if got := len(anySlice(result["candidates"])); got != 5 {
		t.Fatalf("candidate count = %d, want 5", got)
	}
	coverage, ok := result["coverage"].(map[string]any)
	if !ok || coverage["pathCount"] != 1 || coverage["examined"] != 1 {
		t.Fatalf("unexpected coverage: %#v", result["coverage"])
	}
}

func TestRunAccessibilitySuiteSkipsRemotionAndReportsEmptyDenominator(t *testing.T) {
	root := t.TempDir()
	text := `import {Composition} from "remotion"; <img src="x">`
	if err := os.WriteFile(filepath.Join(root, "scene.tsx"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := inventoryDoc{RepositoryID: "repo", Generation: "g", Entries: []inventoryEntryDoc{snapshotEntry("scene.tsx", []byte(text), blobContentDigest([]byte(text)))}}
	doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
	inventory, _ := json.Marshal(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	result, err := RunAccessibilitySuite(root, inventory, doc.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if len(anySlice(result["candidates"])) != 0 || result["applicable"] != false || len(anySlice(result["coverageGaps"])) != 0 {
		t.Fatalf("unexpected remotion result: %#v", result)
	}
}
