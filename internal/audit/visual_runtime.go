package audit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const runtimeVisualProviderID = "legacy.runtime.app"

// RuntimeVisualCapture is supplemental, same-plan evidence supplied by runtime.
// Receipt paths must belong to the frozen artifact directory or run scratch.
type RuntimeVisualCapture struct {
	PlanDigest       string
	InventoryDigest  string
	SourceProviderID string
	RuntimeInputs    map[string]any
	PriorExecution   map[string]any
	ArtifactDir      string
	ScratchTmpDir    string
}

type runtimeVisualCase struct {
	Index  int
	Label  string
	URL    any
	Width  int
	Height int
	Bad    bool
}

func runtimeVisualCases(inputs map[string]any) []runtimeVisualCase {
	w, hasWidth := numberAny(inputs["width"])
	h, hasHeight := numberAny(inputs["height"])
	if !hasWidth {
		w = 1280
	}
	if !hasHeight {
		h = 800
	}
	cases := []runtimeVisualCase{{Index: 0, Label: "entry", URL: runtimeURL(inputs["url"]), Width: int(w), Height: int(h)}}
	for i, raw := range anySlice(inputs["surfaces"]) {
		m, _ := raw.(map[string]any)
		cases = append(cases, runtimeVisualCase{Index: i + 1, Label: nonEmpty(stringValue(m["label"]), "unknown"), URL: runtimeURL(m["url"]), Width: int(w), Height: int(h)})
	}
	first := len(cases)
	for i, raw := range anySlice(inputs["unsupportedSurfaces"]) {
		cases = append(cases, runtimeVisualCase{Index: first + i, Label: nonEmpty(stringValue(raw), "unknown"), Width: int(w), Height: int(h), Bad: true})
	}
	return cases
}

func runtimeURL(v any) any {
	if url, ok := v.(string); ok {
		return url
	}
	return nil
}

func nonEmpty(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func runtimeSurface(c *RuntimeVisualCapture, want runtimeVisualCase) (map[string]any, error) {
	if c == nil || c.PriorExecution == nil {
		return nil, fmt.Errorf("runtime provider did not produce a prior result")
	}
	prior := c.PriorExecution
	result, _ := nestedMap(prior, "result")
	if stringValue(prior["provider"]) != c.SourceProviderID || stringValue(result["provider"]) != c.SourceProviderID || result["complete"] != false {
		return nil, fmt.Errorf("runtime provider result identity or completeness is invalid")
	}
	details, _ := nestedMap(result, "details")
	runtime, _ := nestedMap(details, "runtime")
	var found map[string]any
	for _, raw := range anySlice(runtime["surfaces"]) {
		m, _ := raw.(map[string]any)
		n, valid := numberAny(m["index"])
		if valid && n == uint64(want.Index) {
			found = m
			break
		}
	}
	if found == nil {
		return nil, fmt.Errorf("expected runtime surface is missing")
	}
	viewport, _ := nestedMap(found, "viewport")
	if stringValue(found["label"]) != want.Label || runtimeURL(found["url"]) != want.URL || found["status"] != "captured" || intValue(viewport["width"]) != want.Width || intValue(viewport["height"]) != want.Height {
		return nil, fmt.Errorf("runtime surface binding differs from frozen input")
	}
	receiptID := stringValue(found["receiptId"])
	if receiptID == "" {
		return nil, fmt.Errorf("missing runtime receipt id")
	}
	var receipt map[string]any
	for _, raw := range anySlice(details["executionReceipts"]) {
		m, _ := raw.(map[string]any)
		if stringValue(m["receiptId"]) == receiptID {
			receipt = m
			break
		}
	}
	if receipt == nil {
		return nil, fmt.Errorf("runtime surface receipt is missing")
	}
	process, _ := nestedMap(receipt, "processTree")
	expected := fmt.Sprintf("audit:%s:%s:%s:surface-%d", c.SourceProviderID, c.PlanDigest, c.InventoryDigest, want.Index)
	if stringValue(receipt["providerId"]) != c.SourceProviderID || stringValue(receipt["planId"]) != c.PlanDigest || stringValue(receipt["requestId"]) != expected || process["started"] != true || process["reaped"] != true {
		return nil, fmt.Errorf("runtime receipt does not bind this plan and surface")
	}
	return found, nil
}

func intValue(v any) int { n, _ := numberAny(v); return int(n) }

func runtimeScreenshot(c *RuntimeVisualCapture, surface map[string]any, want runtimeVisualCase) ([]byte, string, int, int, error) {
	metadata, _ := nestedMap(surface, "screenshot")
	name := stringValue(metadata["path"])
	filename := fmt.Sprintf("runtime-shot-%d.png", want.Index)
	root := c.ArtifactDir
	if root == "" {
		root = c.ScratchTmpDir
	}
	if !filepath.IsAbs(root) || !filepath.IsAbs(name) || filepath.Clean(name) != name || filepath.Base(name) != filename {
		return nil, "", 0, 0, fmt.Errorf("runtime screenshot path is not receipt-bound")
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, "", 0, 0, fmt.Errorf("runtime screenshot root unavailable")
	}
	relative, err := filepath.Rel(root, name)
	if err != nil || !filepath.IsLocal(relative) {
		return nil, "", 0, 0, fmt.Errorf("runtime screenshot outside frozen root")
	}
	if c.ArtifactDir != "" {
		if name != filepath.Join(root, filename) {
			return nil, "", 0, 0, fmt.Errorf("unexpected runtime artifact location")
		}
	} else {
		parts := strings.Split(filepath.ToSlash(relative), "/")
		if len(parts) < 3 || parts[len(parts)-2] != "shots" {
			return nil, "", 0, 0, fmt.Errorf("unexpected scratch layout")
		}
		suffix, present := strings.CutPrefix(parts[len(parts)-3], "runtime-")
		if !present || suffix == "" || strings.Trim(suffix, "0123456789") != "" {
			return nil, "", 0, 0, fmt.Errorf("invalid runtime scratch owner")
		}
	}
	data, err := visualRead(root, relative)
	if err != nil {
		return nil, "", 0, 0, err
	}
	if n, ok := numberAny(metadata["bytes"]); !ok || int(n) != len(data) || stringValue(metadata["sha256"]) != visualDigest(data) {
		return nil, "", 0, 0, fmt.Errorf("runtime screenshot evidence changed")
	}
	img, err := decodeVisualPNG(data)
	if err != nil {
		return nil, "", 0, 0, err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w != want.Width || h != want.Height {
		return nil, "", 0, 0, fmt.Errorf("runtime screenshot dimensions differ from frozen viewport")
	}
	return data, name, w, h, nil
}

// auditRuntimeVisual preserves runtime's deliberately incomplete review boundary:
// captures never become baseline-backed visual passes.
func auditRuntimeVisual(capture *RuntimeVisualCapture) map[string]any {
	var cases []runtimeVisualCase
	if capture != nil {
		cases = runtimeVisualCases(capture.RuntimeInputs)
	}
	rows, gaps := []any{}, []any{}
	for _, item := range cases {
		id := fmt.Sprintf("runtime-surface-%d", item.Index)
		if item.Bad {
			rows = append(rows, map[string]any{"id": id, "index": item.Index, "label": item.Label, "url": nil, "status": "unproven", "reason": "runtime-surface-unsupported"})
			gaps = append(gaps, map[string]any{"kind": "runtime-surface-unsupported", "case": id})
			continue
		}
		if capture == nil {
			rows = append(rows, map[string]any{"id": id, "index": item.Index, "label": item.Label, "url": item.URL, "status": "unproven", "reason": "runtime-source-missing"})
			gaps = append(gaps, map[string]any{"kind": "runtime-source-missing", "case": id})
			continue
		}
		surface, err := runtimeSurface(capture, item)
		var data []byte
		var path string
		var width, height int
		if err == nil {
			data, path, width, height, err = runtimeScreenshot(capture, surface, item)
		}
		if err != nil {
			rows = append(rows, map[string]any{"id": id, "index": item.Index, "label": item.Label, "url": item.URL, "status": "unproven", "reason": "runtime-capture-unproven", "detail": err.Error()})
			gaps = append(gaps, map[string]any{"kind": "runtime-capture-unproven", "case": id})
			continue
		}
		rows = append(rows, map[string]any{"id": id, "index": item.Index, "label": item.Label, "url": item.URL, "viewport": map[string]any{"width": width, "height": height}, "status": "captured-no-baseline", "path": path, "sha256": visualDigest(data), "bytes": len(data), "dimensions": map[string]any{"width": width, "height": height}})
	}
	captured := 0
	coverageCases := []any{}
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		covered := row["status"] == "captured-no-baseline"
		if covered {
			captured++
			gaps = append(gaps, map[string]any{"kind": "visual-review-or-baseline-required", "case": row["id"]})
		}
		coverageCases = append(coverageCases, map[string]any{"index": row["index"], "label": row["label"], "url": row["url"], "viewport": row["viewport"], "covered": covered})
	}
	if len(cases) == 0 {
		gaps = append(gaps, map[string]any{"kind": "runtime-source-missing", "detail": "no frozen runtime surfaces are available"})
	}
	provider, plan := runtimeVisualProviderID, ""
	if capture != nil {
		provider, plan = capture.SourceProviderID, capture.PlanDigest
	}
	return map[string]any{"schemaVersion": 1, "kind": "audit-visual-result", "status": "unproven", "complete": false, "reviewRequired": true, "captureSource": map[string]any{"providerId": provider, "planDigest": plan}, "coverage": map[string]any{"expectedCount": len(cases), "capturedCount": captured, "missingCount": len(cases) - captured, "complete": false, "cases": coverageCases}, "denominator": map[string]any{"kind": "runtime-surfaces", "expected": len(cases), "examined": captured}, "captures": rows, "findings": []any{}, "coverageGaps": gaps}
}
