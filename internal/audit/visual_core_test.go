package audit

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestVisualCoreRequiresBoundPlan(t *testing.T) {
	if _, err := RunVisualCore(t.TempDir(), []byte(`{}`), []byte(`{}`), "x"); err == nil {
		t.Fatal("unsigned/unbound plan accepted")
	}
}

func TestVisualCoreBindsListingAndReportsMatrix(t *testing.T) {
	root := realTempDir(t)
	input := visualPNG(t, color.RGBA{R: 1, A: 255})
	write := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("actual.png", input)
	write("base.png", input)
	doc := inventoryDoc{RepositoryID: "repo", Generation: "g", Entries: []inventoryEntryDoc{snapshotEntry("actual.png", input, blobContentDigest(input))}}
	doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
	inventory := marshalRuntimeJSON(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	capture := map[string]any{"id": "home", "path": "actual.png", "baseline": "base.png"}
	spec := map[string]any{"captures": []any{capture}}
	hash := visualDigest(input)
	frozen := map[string]any{"path": root, "digest": visualDigest([]byte("base.png\x00" + hash + "\n")), "files": []any{map[string]any{"path": "base.png", "sha256": hash}}}
	visual := map[string]any{"spec": spec, "baselines": frozen}
	config := map[string]any{"selector": "always", "denominatorCount": 1, "denominatorDigest": doc.Digest, "runner": map[string]any{"visual": visual}}
	run := func() map[string]any {
		visual["specDigest"] = visualDigest(marshalRuntimeJSON(spec))
		plan := marshalRuntimeJSON(map[string]any{"nativePlan": map[string]any{"plan": map[string]any{"inventoryDigest": doc.Digest, "providers": []any{map[string]any{"id": visualProviderID, "required": true, "configuration": config}}}}})
		res, err := RunArtifactProvider(root, visualProviderID, plan, inventory, doc.Digest)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	clean := run()
	slot := map[string]any{"id": visualProviderID, "required": true, "configuration": config}
	sealed, _ := decodeVerifyDocument(marshalRuntimeJSON(clean["result"]))
	if err := validateVerdictResult(slot, sealed, false, inventory, doc.Digest, root); err != nil {
		t.Fatal(err)
	}
	if result := clean; result["status"] != "pass" || result["complete"] != true || result["inventoryDigest"] != doc.Digest {
		t.Fatal(result)
	}
	spec["expected"] = map[string]any{"themes": []any{"default", "dark"}}
	result := run()
	coverage, _ := nestedMap(result, "coverage")
	if result["complete"] != false || coverage["missingCount"] != 1 || coverage["coveredCount"] != 1 {
		t.Fatal(result)
	}
	delete(spec, "expected")
	write("base.png", visualPNG(t, color.RGBA{A: 255}))
	if err := validateVerdictResult(slot, sealed, false, inventory, doc.Digest, root); err == nil {
		t.Fatal("replayed clean verdict despite changed baseline")
	}
	if result := run(); result["status"] != "unproven" || result["complete"] != false {
		t.Fatal(result)
	}
	write("base.png", input)
	var resized bytes.Buffer
	if err := png.Encode(&resized, image.NewNRGBA(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	write("actual.png", resized.Bytes())
	regression := run()
	regressionWire, _ := decodeVerifyDocument(marshalRuntimeJSON(regression["result"]))
	if err := validateVerdictResult(slot, regressionWire, false, inventory, doc.Digest, root); err != nil {
		t.Fatal(err)
	}
	if result := regression; result["status"] != "fail" || result["complete"] != true || len(anySlice(result["findings"])) != 1 {
		t.Fatal(result)
	}
	delete(capture, "baseline")
	if result := run(); result["reviewRequired"] != true || result["complete"] != false {
		t.Fatal(result)
	}
	write("actual.png", []byte("invalid"))
	if result := run(); result["reviewRequired"] != false || result["complete"] != false {
		t.Fatal(result)
	}
}

func TestVisualPathAndCaseValidation(t *testing.T) {
	for _, path := range []string{"", "../outside", "parent/../outside", filepath.Join(t.TempDir(), "file")} {
		if visualRelative(path) {
			t.Errorf("unsafe path %s", path)
		}
	}
	if visualKey(map[string]any{"route": "a|b", "state": "c"}) == visualKey(map[string]any{"route": "a", "state": "b|c"}) {
		t.Fatal("ambiguous case key")
	}
	for _, spec := range []map[string]any{{"captures": []any{nil}}, {"expected": map[string]any{"themes": []any{nil}}}, {"diff": map[string]any{"channelThreshold": 256}}} {
		if validateVisualSpec(spec) == nil {
			t.Fatal(spec)
		}
	}
}

func TestVisualRuntimeUsesFrozenCasesBeforeReceipt(t *testing.T) {
	data := []byte("entry")
	doc := inventoryDoc{RepositoryID: "repo", Generation: "g", Entries: []inventoryEntryDoc{snapshotEntry("index.html", data, blobContentDigest(data))}}
	doc.Digest = blobContentDigest(canonicalInventoryTuple(&doc))
	inventory := marshalRuntimeJSON(struct {
		SchemaVersion int `json:"schemaVersion"`
		*inventoryDoc
	}{1, &doc})
	source := map[string]any{"kind": "runtime-provider", "providerId": runtimeVisualProviderID}
	config := map[string]any{"selector": "always", "denominatorCount": 1, "denominatorDigest": doc.Digest, "runner": map[string]any{"visual": map[string]any{"captureSource": source}}}
	runtimeInputs := map[string]any{"url": "entry", "unsupportedSurfaces": []any{"mobile"}}
	runtimeConfig := map[string]any{"runner": map[string]any{"runtime": runtimeInputs}}
	planDigest := bytesDigest([]byte("plan"))
	plan := marshalRuntimeJSON(map[string]any{"nativePlan": map[string]any{"digest": planDigest, "plan": map[string]any{"inventoryDigest": doc.Digest, "providers": []any{map[string]any{"id": visualProviderID, "required": true, "configuration": config}, map[string]any{"id": runtimeVisualProviderID, "configuration": runtimeConfig}}}}})
	root := realTempDir(t)
	result, err := RunArtifactProvider(root, visualProviderID, plan, inventory, doc.Digest)
	wire, wireErr := DecodeProviderResultWire(marshalRuntimeJSON(result["result"]))
	if wireErr != nil || wire.Complete || !wire.Required || wire.Status != "partial" {
		t.Fatal(wireErr, wire)
	}
	matrix, _ := nestedMap(result, "details", "analysis", "coverage")
	if err != nil || matrix["expectedCount"] != 2 || matrix["capturedCount"] != 0 || result["complete"] != false {
		t.Fatal(result, err)
	}
	decoded, _ := decodeVerifyDocument(plan)
	body, _ := nestedMap(decoded, "nativePlan", "plan")
	visualSlot, _ := anySlice(body["providers"])[0].(map[string]any)
	visualRunner, _ := nestedMap(visualSlot, "configuration", "runner", "visual")
	visualRunner["spec"] = nil
	invalid, err := RunArtifactProvider(root, visualProviderID, marshalRuntimeJSON(decoded), inventory, doc.Digest)
	if err != nil || !sameJSON(invalid["coverageGaps"], []string{"visual-spec-invalid"}) {
		t.Fatal(invalid, err)
	}
	prior := &RuntimeVisualCapture{PlanDigest: planDigest, InventoryDigest: doc.Digest, SourceProviderID: runtimeVisualProviderID, RuntimeInputs: runtimeInputs, ArtifactDir: root}
	if _, err := RunVisualCoreWithRuntime(root, plan, inventory, doc.Digest, prior); err == nil {
		t.Fatal("accepted unbound artifact root")
	}
}

func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
