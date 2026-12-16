package audit

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func TestAuditRuntimeVisualAlwaysNeedsReview(t *testing.T) {
	result := auditRuntimeVisual(&RuntimeVisualCapture{SourceProviderID: runtimeVisualProviderID, RuntimeInputs: map[string]any{}})
	if result["complete"] != false || result["reviewRequired"] != true {
		t.Fatalf("unexpected runtime visual result: %#v", result)
	}
	coverage, _ := nestedMap(result, "coverage")
	if coverage["expectedCount"] != 1 || coverage["capturedCount"] != 0 {
		t.Fatalf("unexpected coverage: %#v", coverage)
	}
}

func TestAuditRuntimeVisualRejectsUnboundAndUnsafeCapture(t *testing.T) {
	root := realTempDir(t)
	result := auditRuntimeVisual(&RuntimeVisualCapture{PlanDigest: "sha256:plan", InventoryDigest: "sha256:inventory", SourceProviderID: runtimeVisualProviderID, ArtifactDir: root, RuntimeInputs: map[string]any{"surfaces": []any{map[string]any{"label": "home", "url": "/"}}}, PriorExecution: map[string]any{"provider": runtimeVisualProviderID, "result": map[string]any{"provider": runtimeVisualProviderID, "complete": false, "details": map[string]any{"runtime": map[string]any{"surfaces": []any{map[string]any{"index": 1, "label": "home", "url": "/", "status": "captured", "viewport": map[string]any{"width": 1280, "height": 800}, "receiptId": "r"}}}, "executionReceipts": []any{map[string]any{"receiptId": "r", "providerId": runtimeVisualProviderID, "planId": "sha256:plan", "requestId": "audit:legacy.runtime.app:sha256:plan:sha256:inventory:surface-1", "processTree": map[string]any{"started": true, "reaped": true}}}}}}})
	row := anySlice(result["captures"])[1].(map[string]any)
	if row["reason"] != "runtime-capture-unproven" {
		t.Fatalf("unsafe/unavailable capture was not unproven: %#v", row)
	}
}

func TestVisualRuntimeBindsCapturedScreenshotToReceipt(t *testing.T) {
	dir := realTempDir(t)
	data := visualPNG(t, color.RGBA{R: 10, A: 255})
	path := filepath.Join(dir, "runtime-shot-0.png")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	plan, inventory := bytesDigest([]byte("plan")), bytesDigest([]byte("inventory"))
	shot := map[string]any{"path": path, "bytes": len(data), "sha256": visualDigest(data)}
	surface := map[string]any{"index": 0, "label": "entry", "status": "captured", "viewport": map[string]any{"width": 1, "height": 1}, "receiptId": "receipt", "screenshot": shot}
	receipt := map[string]any{"receiptId": "receipt", "providerId": runtimeVisualProviderID, "planId": plan, "requestId": "audit:legacy.runtime.app:" + plan + ":" + inventory + ":surface-0", "processTree": map[string]any{"started": true, "reaped": true}}
	details := map[string]any{"runtime": map[string]any{"surfaces": []any{surface}}, "executionReceipts": []any{receipt}}
	prior := map[string]any{"provider": runtimeVisualProviderID, "result": map[string]any{"provider": runtimeVisualProviderID, "complete": false, "details": details}}
	capture := &RuntimeVisualCapture{PlanDigest: plan, InventoryDigest: inventory, SourceProviderID: runtimeVisualProviderID, ArtifactDir: dir, RuntimeInputs: map[string]any{"width": 1, "height": 1}, PriorExecution: prior}
	check := func(want int) {
		result := auditRuntimeVisual(capture)
		coverage, _ := nestedMap(result, "coverage")
		if coverage["capturedCount"] != want || result["complete"] != false || result["reviewRequired"] != true {
			t.Fatal(result)
		}
	}
	check(1)
	shot["path"] = filepath.Base(path)
	check(0)
	shot["path"] = path
	delete(surface, "index")
	check(0)
	surface["index"] = 0
	capture.ArtifactDir = ""
	capture.ScratchTmpDir = dir
	check(0)
	shots := filepath.Join(dir, "runtime-123", "shots")
	if err := os.MkdirAll(shots, 0700); err != nil {
		t.Fatal(err)
	}
	shot["path"] = filepath.Join(shots, filepath.Base(path))
	if err := os.WriteFile(shot["path"].(string), data, 0600); err != nil {
		t.Fatal(err)
	}
	check(1)
	receipt["planId"] = inventory
	check(0)
}

func TestConfinedPathAcceptsARootReachedThroughALink(t *testing.T) {
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "inside.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("this system does not allow a link here: %v", err)
	}
	got, err := confinedPath(link, "inside.txt")
	if err != nil || got != filepath.Join(real, "inside.txt") {
		t.Fatalf("a file inside a linked root was refused: %q %v", got, err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := confinedPath(link, outside); err == nil {
		t.Fatal("a file outside the root was accepted")
	}
}
