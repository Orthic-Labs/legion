package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const visualProviderID = "legacy.visual.core"

func visualDigest(b []byte) string {
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

func visualRelative(name string) bool {
	if !filepath.IsLocal(name) || strings.ContainsRune(name, 0) {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

func visualRead(root, name string) ([]byte, error) {
	if !visualRelative(name) {
		return nil, fmt.Errorf("invalid visual artifact path")
	}
	base, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	cur := base
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("visual artifact missing or symlinked")
		}
	}
	return readConfined(base, cur, maxVisualPNGBytes)
}

// An authenticated listing must cover every baseline read. Keep this
// provider confined to the selected repository when loading artifact bytes.
func visualBaselines(root string, visual map[string]any) (string, map[string]string, error) {
	raw, present := visual["baselines"]
	if !present {
		return root, nil, nil
	}
	b, ok := raw.(map[string]any)
	dir := stringValue(b["path"])
	files, valid := b["files"].([]any)
	if !ok || !valid || !filepath.IsAbs(dir) {
		return "", nil, fmt.Errorf("invalid frozen baseline directory")
	}
	base, err := filepath.Abs(root)
	if err != nil {
		return "", nil, err
	}
	if filepath.Separator == '\\' {
		base = windowsHistoryRoot(base)
		dir = windowsHistoryRoot(dir)
	}
	rel, err := filepath.Rel(base, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return "", nil, fmt.Errorf("baseline directory outside repository")
	}
	current := base
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", nil, fmt.Errorf("baseline directory unavailable")
		}
	}
	var listing strings.Builder
	out := map[string]string{}
	previous := ""
	for _, raw := range files {
		file, _ := raw.(map[string]any)
		path, hash := stringValue(file["path"]), stringValue(file["sha256"])
		if path <= previous || !visualRelative(path) || !canonicalDigest(hash) {
			return "", nil, fmt.Errorf("invalid frozen baseline listing")
		}
		previous = path
		fmt.Fprintf(&listing, "%s\x00%s\n", path, hash)
		out[path] = hash
	}
	if visualDigest([]byte(listing.String())) != b["digest"] {
		return "", nil, fmt.Errorf("baseline listing digest mismatch")
	}
	return current, out, nil
}

func validateVisualSpec(spec map[string]any) error {
	if spec == nil {
		return fmt.Errorf("visual spec missing")
	}
	validateEntry := func(raw any, capture bool) error {
		row, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("visual case must be an object")
		}
		for _, key := range []string{"route", "state", "viewport", "theme", "locale", "platform"} {
			if field, present := row[key]; present {
				if _, ok := field.(string); !ok {
					return fmt.Errorf("invalid visual %s", key)
				}
			}
		}
		if !capture {
			return nil
		}
		if _, ok := row["id"].(string); !ok || !visualRelative(stringValue(row["path"])) {
			return fmt.Errorf("invalid capture identity")
		}
		if v, ok := row["baseline"]; ok && !visualRelative(stringValue(v)) {
			return fmt.Errorf("invalid baseline name")
		}
		_, _, _, err := visualDiffPolicy(spec, row)
		return err
	}
	if value, present := spec["expected"]; present {
		expected, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("invalid visual expectations")
		}
		for _, key := range []string{"cases", "routes", "states", "viewports", "themes", "locales", "platforms"} {
			value, present := expected[key]
			if !present {
				continue
			}
			rows, ok := value.([]any)
			if !ok {
				return fmt.Errorf("expected.%s must be an array", key)
			}
			for _, row := range rows {
				if key == "cases" {
					if err := validateEntry(row, false); err != nil {
						return err
					}
				} else if _, ok := row.(string); !ok {
					return fmt.Errorf("invalid expected.%s", key)
				}
			}
		}
	}
	if v, ok := spec["diff"]; ok && v == nil {
		return fmt.Errorf("invalid spec diff")
	}
	if _, _, _, err := visualDiffPolicy(spec, nil); err != nil {
		return err
	}
	if raw, present := spec["captures"]; present {
		captures, ok := raw.([]any)
		if !ok {
			return fmt.Errorf("invalid captures")
		}
		for _, entry := range captures {
			if err := validateEntry(entry, true); err != nil {
				return err
			}
		}
	}
	return nil
}

func visualCases(spec map[string]any) []map[string]string {
	if expected, ok := spec["expected"].(map[string]any); ok {
		if rows, ok := expected["cases"].([]any); ok {
			out := []map[string]string{}
			for _, raw := range rows {
				m, _ := raw.(map[string]any)
				row := map[string]string{}
				for _, k := range []string{"route", "state", "viewport", "theme", "locale", "platform"} {
					if s, ok := m[k].(string); ok {
						row[k] = s
					}
				}
				out = append(out, row)
			}
			return out
		}
		dims := []struct{ plural, singular, fallback string }{{"routes", "route", "/"}, {"states", "state", "default"}, {"viewports", "viewport", "default"}, {"themes", "theme", "default"}, {"locales", "locale", "default"}, {"platforms", "platform", "default"}}
		out := []map[string]string{{}}
		for _, d := range dims {
			vals, _ := expected[d.plural].([]any)
			if len(vals) == 0 {
				vals = []any{d.fallback}
			}
			next := []map[string]string{}
			for _, row := range out {
				for _, v := range vals {
					s, ok := v.(string)
					if !ok {
						continue
					}
					cp := map[string]string{}
					for k, x := range row {
						cp[k] = x
					}
					cp[d.singular] = s
					next = append(next, cp)
					if len(next) > 10000 {
						return next
					}
				}
			}
			out = next
		}
		return out
	}
	return []map[string]string{{"route": "/", "state": "default", "viewport": "default", "theme": "default", "locale": "default", "platform": "default"}}
}

func visualKey(m map[string]any) string {
	parts := make([]string, 0, 6)
	for _, k := range []string{"route", "state", "viewport", "theme", "locale", "platform"} {
		v, present := m[k].(string)
		if !present {
			if k == "route" {
				v = "/"
			} else {
				v = "default"
			}
		}
		parts = append(parts, v)
	}
	return string(marshalRuntimeJSON(parts))
}
func visualCaseKey(m map[string]string) string {
	x := map[string]any{}
	for k, v := range m {
		x[k] = v
	}
	return visualKey(x)
}

// RunVisualCore evaluates only frozen visual inputs and bounded files beneath root.
// Missing/invalid topology remains unproven; it never becomes a passing result.
func RunVisualCore(root string, plan, inventory []byte, digest string) (map[string]any, error) {
	return RunVisualCoreWithRuntime(root, plan, inventory, digest, nil)
}

// RunVisualCoreWithRuntime consumes only prior same-plan runtime evidence.
// Runtime observations cannot replace a supplied visual specification.
func RunVisualCoreWithRuntime(root string, plan, inventory []byte, digest string, capture *RuntimeVisualCapture) (map[string]any, error) {
	envelope, err := decodeVerifyDocument(plan)
	if err != nil {
		return nil, err
	}
	body, ok := nestedMap(envelope, "nativePlan", "plan")
	if !ok {
		return nil, fmt.Errorf("native plan is missing")
	}
	if body["inventoryDigest"] != digest {
		return nil, fmt.Errorf("unbound visual inventory")
	}
	var visual, config map[string]any
	for _, raw := range anySlice(body["providers"]) {
		slot, _ := raw.(map[string]any)
		if slot["id"] == visualProviderID {
			config, _ = nestedMap(slot, "configuration")
			visual, _ = nestedMap(config, "runner", "visual")
			break
		}
	}
	if _, err := frozenProviderPaths(inventory, digest, config); err != nil {
		return nil, err
	}
	if _, supplied := visual["spec"]; !supplied {
		if _, present := visual["captureSource"]; present {
			native, _ := nestedMap(envelope, "nativePlan")
			source, _ := nestedMap(visual, "captureSource")
			if source["kind"] != "runtime-provider" || source["providerId"] != runtimeVisualProviderID {
				return nil, fmt.Errorf("invalid visual capture source")
			}
			var inputs map[string]any
			for _, raw := range anySlice(body["providers"]) {
				provider, _ := raw.(map[string]any)
				if provider["id"] == runtimeVisualProviderID {
					inputs, _ = nestedMap(provider, "configuration", "runner", "runtime")
					break
				}
			}
			planDigest := stringValue(native["digest"])
			if !canonicalDigest(planDigest) || inputs == nil {
				return nil, fmt.Errorf("runtime capture provider is absent from frozen plan")
			}
			bound := RuntimeVisualCapture{PlanDigest: planDigest, InventoryDigest: digest, SourceProviderID: runtimeVisualProviderID, RuntimeInputs: inputs, ArtifactDir: stringValue(inputs["artifactDir"])}
			if capture != nil {
				if capture.InventoryDigest != digest || capture.PlanDigest != planDigest || capture.SourceProviderID != runtimeVisualProviderID || !sameJSON(capture.RuntimeInputs, inputs) || capture.ArtifactDir != bound.ArtifactDir {
					return nil, fmt.Errorf("visual runtime capture binding mismatch")
				}
				bound.PriorExecution = capture.PriorExecution
				bound.ScratchTmpDir = capture.ScratchTmpDir
			}
			capture = &bound
			analysis := auditRuntimeVisual(capture)
			var names []string
			var gaps []map[string]any
			if err := json.Unmarshal(marshalRuntimeJSON(analysis["coverageGaps"]), &gaps); err != nil {
				return nil, fmt.Errorf("runtime visual gaps: %w", err)
			}
			for _, gap := range gaps {
				if kind := stringValue(gap["kind"]); kind != "" {
					names = append(names, kind)
				}
			}
			if len(names) == 0 {
				names = []string{"visual-review-or-baseline-required"}
			}
			return map[string]any{"provider": visualProviderID, "status": "unproven", "complete": false, "inventoryDigest": digest, "coverageGaps": names, "degradation": names, "details": map[string]any{"analysis": analysis}}, nil
		}
		return map[string]any{"provider": visualProviderID, "status": "unproven", "complete": false, "coverageGaps": []string{"visual-spec-not-supplied"}, "degradation": []string{"visual-spec-not-supplied"}}, nil
	}
	spec, valid := visual["spec"].(map[string]any)
	if !valid {
		return map[string]any{"provider": visualProviderID, "status": "unproven", "complete": false, "coverageGaps": []string{"visual-spec-invalid"}, "degradation": []string{"visual-spec-invalid"}}, nil
	}
	if !canonicalDigest(stringValue(visual["specDigest"])) {
		return nil, fmt.Errorf("visual spec digest missing")
	}
	if err := validateVisualSpec(spec); err != nil {
		return nil, err
	}
	baseRoot, listing, err := visualBaselines(root, visual)
	if err != nil {
		return nil, err
	}
	captures, _ := spec["captures"].([]any)
	gaps := []string{}
	rows := []any{}
	findings := []any{}
	if len(captures) == 0 {
		gaps = append(gaps, "visual-captures-not-available")
	}
	seen := map[string]bool{}
	for _, raw := range captures {
		c, _ := raw.(map[string]any)
		id, _ := c["id"].(string)
		path, _ := c["path"].(string)
		row := map[string]any{"id": id, "path": path}
		seen[visualKey(c)] = true
		actual, e := visualRead(root, path)
		if e != nil {
			row["status"] = "unproven"
			row["reason"] = "capture-missing"
			gaps = append(gaps, "capture-missing")
			rows = append(rows, row)
			continue
		}
		baselineName, _ := c["baseline"].(string)
		if baselineName == "" {
			img, decodeErr := decodeVisualPNG(actual)
			if decodeErr != nil {
				row["status"], row["reason"] = "unproven", "capture-decode-failed"
				row["detail"] = decodeErr.Error()
				gaps = append(gaps, "capture-decode-failed")
				rows = append(rows, row)
				continue
			}
			row["width"], row["height"] = img.Bounds().Dx(), img.Bounds().Dy()
			row["digest"], row["bytes"] = visualDigest(actual), len(actual)
			row["status"] = "captured-no-baseline"
			gaps = append(gaps, "visual-review-or-baseline-required")
			rows = append(rows, row)
			continue
		}
		row["baseline"] = baselineName
		if listing != nil && listing[baselineName] == "" {
			row["status"], row["reason"] = "unproven", "baseline-missing"
			gaps = append(gaps, "baseline-missing")
			rows = append(rows, row)
			continue
		}
		baseline, e := visualRead(baseRoot, baselineName)
		if e != nil {
			row["status"] = "unproven"
			row["reason"] = "baseline-missing"
			gaps = append(gaps, "baseline-missing")
			rows = append(rows, row)
			continue
		}
		if listing != nil && listing[baselineName] != visualDigest(baseline) {
			row["status"], row["reason"] = "unproven", "baseline-changed-since-freeze"
			gaps = append(gaps, "baseline-changed-since-freeze")
			rows = append(rows, row)
			continue
		}
		diff, e := compareVisualWithPolicy(baseline, actual, spec, c)
		if e != nil {
			row["status"] = "unproven"
			row["reason"] = "pixel-comparison-unproven"
			row["detail"], row["baseline"] = e.Error(), baselineName
			gaps = append(gaps, "pixel-comparison-unproven")
			rows = append(rows, row)
			continue
		}
		row["status"] = diff["status"]
		row["baseline"] = baselineName
		row["diff"] = diff
		rows = append(rows, row)
		if diff["status"] == "different" {
			severity, title, detail := "medium", "Visual regression in "+id, "Rendered pixels differ from the baseline."
			if diff["reason"] == "dimensions-differ" {
				severity, title, detail = "high", "Visual dimensions changed in "+id, "Rendered image dimensions differ from the baseline."
				row["reason"], row["actualDimensions"], row["baselineDimensions"] = diff["reason"], diff["actual"], diff["baseline"]
				delete(row, "diff")
				delete(diff, "status")
			}
			evidence := map[string]any{"kind": "visual-artifact-difference", "captureId": id, "actual": map[string]any{"path": path, "digest": visualDigest(actual), "bytes": len(actual)}, "baseline": map[string]any{"path": baselineName, "digest": visualDigest(baseline), "bytes": len(baseline)}, "diff": diff}
			findings = append(findings, map[string]any{"id": visualDigest([]byte("visual-regression\x00" + id)), "ruleId": "visual.regression", "severity": severity, "title": title, "detail": detail, "evidence": evidence})
		}
	}
	expected := visualCases(spec)
	if len(expected) == 0 {
		gaps = append(gaps, "visual-cases-missing")
	}
	if len(expected) > 10000 {
		gaps = append(gaps, "visual-case-limit")
	}
	cases := []map[string]any{}
	covered, examined := 0, 0
	review := false
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		if row["status"] != "unproven" {
			examined++
		}
		review = review || row["status"] == "captured-no-baseline"
	}
	for _, c := range expected {
		matched := seen[visualCaseKey(c)]
		if matched {
			covered++
		} else {
			gaps = append(gaps, "missing-visual-case")
		}
		item := map[string]any{"route": "/", "state": "default", "viewport": "default", "theme": "default", "locale": "default", "platform": "default", "covered": matched}
		for k, v := range c {
			item[k] = v
		}
		cases = append(cases, item)
	}
	sort.Strings(gaps)
	complete := len(gaps) == 0
	status := "unproven"
	if complete {
		status = "pass"
	}
	if len(findings) > 0 {
		status = "fail"
	}
	coverage := map[string]any{"expectedCount": len(expected), "coveredCount": covered, "missingCount": len(expected) - covered, "complete": covered == len(expected) && len(expected) <= 10000, "cases": cases}
	denominator := map[string]any{"kind": "visual-artifacts", "expected": len(expected), "examined": examined}
	return map[string]any{"schemaVersion": 1, "kind": "audit-visual-result", "provider": visualProviderID, "status": status, "complete": complete, "reviewRequired": review, "inventoryDigest": digest, "coverage": coverage, "denominator": denominator, "captures": rows, "findings": findings, "coverageGaps": gaps, "degradation": gaps}, nil
}
