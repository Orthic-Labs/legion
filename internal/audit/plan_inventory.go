package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
)

// ObserveProviderScope binds selectors and trigger evidence to the same file
// reads used to hash the inventory. This read-only projection never admits
// provider execution or issues a plan signature.
func ObserveProviderScope(ctx context.Context, root string, only, skip []string) ([]byte, map[string]any, error) {
	registry, err := LoadNativeDefaultProviderSpecs()
	if err != nil {
		return nil, nil, err
	}
	specs, err := SelectProviderSpecs(registry, only, skip)
	if err != nil {
		return nil, nil, err
	}
	heads := map[string][]byte{}
	// Exhaustion leaves explicit unavailable paths instead of negative hits.
	remaining := 64 << 20
	raw, err := observeFilesystem(ctx, root, func(path string, data []byte) {
		if !hasTriggerExt(path, ".rs", ".ts", ".tsx", ".js", ".jsx", ".py") {
			return
		}
		n := min(len(data), triggerScanCap+1)
		if n > remaining {
			return
		}
		heads[path] = bytes.Clone(data[:n])
		remaining -= n
	})
	if err != nil {
		return nil, nil, err
	}
	var doc inventoryDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, err
	}
	paths := make([]string, 0, len(doc.Entries))
	for _, e := range doc.Entries {
		paths = append(paths, e.Path)
	}
	candidates := make(map[string]inventoryEntryDoc)
	rows := make([]map[string]any, 0, len(specs))
	joint := []map[string]any{}
	triggers := map[string]any{}
	exclusions := []map[string]any{}
	for _, spec := range specs {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		var selector map[string]any
		dec := json.NewDecoder(bytes.NewReader(spec.Selector))
		dec.UseNumber()
		if err := dec.Decode(&selector); err != nil {
			return nil, nil, err
		}
		if lens, ok := LensIDForProvider(spec.ID); ok {
			if ev := EvaluateTriggerSnapshot(lens, paths, heads); ev != nil {
				if !ev.Fired && len(ev.UnavailablePaths) == 0 {
					exclusions = append(exclusions, map[string]any{"id": spec.ID, "lens": lens, "reason": ev.Reason})
					continue
				}
				snapshot, e := ev.Snapshot(doc.Digest, paths, nil)
				if e != nil {
					return nil, nil, e
				}
				triggers[spec.ID] = snapshot
				witnesses := []any{}
				for _, path := range ev.ApplicablePaths() {
					witnesses = append(witnesses, path)
				}
				if len(witnesses) > 0 {
					selector = map[string]any{"op": "any", "selectors": []any{selector, map[string]any{"op": "paths", "paths": witnesses}}}
				}
			}
		}
		row := map[string]any{"id": spec.ID, "providerVersion": spec.ProviderVersion, "role": spec.Role, "selector": selector}
		rows = append(rows, row)
		if selector["op"] == "securityCandidatesSelected" {
			joint = append(joint, row)
			continue
		}
		normalized, e := denominatorNormalize(selector)
		if e != nil {
			return nil, nil, fmt.Errorf("%s: %w", spec.ID, e)
		}
		entries, e := denominatorEval(doc.Entries, normalized)
		if e != nil {
			return nil, nil, fmt.Errorf("%s: %w", spec.ID, e)
		}
		kept := entries[:0]
		for _, v := range entries {
			if !denominatorOversize(v.Digest) {
				kept = append(kept, v)
			}
		}
		kept = dedupInventoryEntries(kept)
		if spec.Role == "candidate-generator" {
			for _, v := range kept {
				candidates[v.Path] = v
			}
		}
		digest, e := denominatorDigest(doc.Digest, normalized, kept)
		if e != nil {
			return nil, nil, e
		}
		row["selector"], row["denominatorDigest"], row["denominatorCount"] = normalized, digest, len(kept)
	}
	combined := make([]inventoryEntryDoc, 0, len(candidates))
	for _, v := range candidates {
		combined = append(combined, v)
	}
	combined = dedupInventoryEntries(combined)
	for _, row := range joint {
		digest, e := denominatorDigest(doc.Digest, row["selector"], combined)
		if e != nil {
			return nil, nil, e
		}
		row["denominatorDigest"], row["denominatorCount"] = digest, len(combined)
	}
	return raw, map[string]any{"inventoryDigest": doc.Digest, "providers": rows, "triggerEvidence": triggers, "excludedConditionalProviders": exclusions}, nil
}
