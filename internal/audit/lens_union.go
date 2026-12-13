package audit

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const maxLensParts = 4096

// lensPart is one authenticated provider receipt and its packet metadata.
// Authentication is deliberately owned by the caller; this function only
// reconciles already-authenticated parts.
type lensPart struct {
	invocation ReasoningInvocation
	number     uint64
	total      uint64
	packet     map[string]any
	result     map[string]any
}

// mergeLensParts reconstructs provider state from authenticated partitions.
// Missing numbered parts remain pending; repeated ownership or contradictory
// values fail closed.
func mergeLensParts(provider string, parts []lensPart) (map[string]any, error) {
	if strings.TrimSpace(provider) == "" || len(parts) == 0 {
		return nil, fmt.Errorf("lens union: provider & parts required")
	}
	if len(parts) > maxLensParts {
		return nil, fmt.Errorf("lens union for %s: parts exceed %d", provider, maxLensParts)
	}
	ordered := append([]lensPart(nil), parts...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].number < ordered[j].number })
	total := ordered[0].total
	if total == 0 {
		return nil, fmt.Errorf("lens union for %s: total must be positive", provider)
	}
	if total > maxLensParts {
		return nil, fmt.Errorf("lens union for %s: total exceeds %d", provider, maxLensParts)
	}
	seen := map[uint64]bool{}
	var base map[string]any
	for _, part := range ordered {
		if part.number == 0 || part.number > total || part.total != total || part.result == nil || part.packet == nil {
			return nil, fmt.Errorf("lens union for %s: invalid part %d/%d", provider, part.number, part.total)
		}
		if seen[part.number] {
			return nil, fmt.Errorf("lens union for %s: duplicate part %d", provider, part.number)
		}
		seen[part.number] = true
		if got, _ := part.result["provider"].(string); got != "" && got != provider {
			return nil, fmt.Errorf("lens union for %s: part %d belongs to %s", provider, part.number, got)
		}
		if base == nil {
			base = cloneAnyMap(part.result)
		}
		if err := lensPartIdentity(part, provider); err != nil {
			return nil, err
		}
	}

	template := lensResultMap(base, "details")
	details := map[string]any{"reasoningHostState": "ingested"}
	findings := []any{}
	findingIDs := map[string]bool{}
	lensFindings, withdrawn := []any{}, []any{}
	mergedMaps := map[string]map[string]any{"findingTitles": {}, "findingMessages": {}, "findingLocations": {}, "findingEvidence": {}}
	examined, omitted, chunks := map[string]bool{}, map[string]any{}, map[string]any{}
	coverageGaps := map[string]bool{}
	ingestParts, receipts := []any{}, []any{}
	var expected, denominator any
	var lensIDs any
	var sampled any
	var reviewExpected, declaredUnsampled uint64
	var hasSampled bool
	var overCeiling any
	chunkCount := map[string]uint64{}
	chunkSeen := map[string]uint64{}
	aliases := map[string]string{}
	exhaustive := false
	var anchors uint64
	dispositions := []any{}
	for _, part := range ordered {
		result := part.result
		if complete, ok := result["complete"].(bool); ok && !complete && len(lensAnySlice(result["coverage_gaps"])) == 0 && len(lensAnySlice(lensResultMap(result, "coverage")["gaps"])) == 0 {
			coverageGaps[fmt.Sprintf("reasoning-part-incomplete:%s:part %d/%d", provider, part.number, total)] = true
		}
		if c, _ := result["coverage"].(map[string]any); c != nil {
			if expected == nil {
				expected = c["expected"]
			}
			if c["expected"] != nil && expected != nil && !sameJSON(c["expected"], expected) {
				return nil, fmt.Errorf("lens union for %s: parts disagree on expected coverage", provider)
			}
			if denominator == nil {
				denominator = c["denominator_digest"]
			}
			if c["denominator_digest"] != nil && !sameJSON(c["denominator_digest"], denominator) {
				return nil, fmt.Errorf("lens union for %s: parts disagree on denominator", provider)
			}
			for _, raw := range lensAnySlice(c["gaps"]) {
				if gap, ok := raw.(string); ok && gap != fmt.Sprintf("reasoning-part-scope:%s:part %d/%d", provider, part.number, total) {
					coverageGaps[gap] = true
				}
			}
		}
		d := lensResultMap(result, "details")
		if ids, ok := d["lensIds"]; ok {
			if lensIDs == nil {
				lensIDs = ids
			} else if !sameJSON(ids, lensIDs) {
				return nil, fmt.Errorf("lens union for %s: parts disagree on lensIds", provider)
			}
		}
		pc := lensResultMap(d, "packetCoverage")
		if v := pc["overCeiling"]; v != nil && !sameJSON(v, nil) {
			if overCeiling == nil {
				overCeiling = v
			} else if !sameJSON(v, overCeiling) {
				return nil, fmt.Errorf("lens union for %s: parts disagree on ceiling", provider)
			}
		}
		mode, _ := pc["coverageMode"].(string)
		if mode != "risk-sampled" && pc["basis"] != "candidate-context" {
			exhaustive = true
		}
		if mode == "risk-sampled" {
			for _, item := range lensAnySlice(pc["aliasedPaths"]) {
				pair, _ := item.(map[string]any)
				path, _ := pair["path"].(string)
				of, _ := pair["of"].(string)
				if path == "" || of == "" || path == of || aliases[path] != "" {
					return nil, fmt.Errorf("invalid alias in %s", provider)
				}
				aliases[path] = of
			}
			hasSampled = true
			meta := map[string]any{"reviewExpected": pc["reviewExpected"], "declaredUnsampled": pc["declaredUnsampled"], "excluded": pc["excluded"], "reviewSetDigest": pc["reviewSetDigest"], "bundle": pc["bundle"], "unpromotedCount": pc["unpromotedCount"]}
			if sampled == nil {
				sampled = meta
			} else if !sameJSON(sampled, meta) {
				return nil, fmt.Errorf("lens union for %s: parts disagree on sampled review set", provider)
			}
			reviewExpected, _ = numberAny(pc["reviewExpected"])
			declaredUnsampled, _ = numberAny(pc["declaredUnsampled"])
		}
		for _, raw := range lensAnySlice(pc["chunkedPaths"]) {
			m, _ := raw.(map[string]any)
			p, _ := m["path"].(string)
			chunk, ok1 := numberAny(m["chunk"])
			count, ok2 := numberAny(m["chunks"])
			if p == "" || !ok1 || !ok2 || chunk == 0 || count == 0 || chunk > count {
				return nil, fmt.Errorf("lens union for %s: malformed chunk record", provider)
			}
			key := fmt.Sprint(p, "#", chunk)
			if _, exists := chunks[key]; exists {
				return nil, fmt.Errorf("lens union for %s: duplicate chunk %s", provider, key)
			}
			if prior := chunkCount[p]; prior != 0 && prior != count {
				return nil, fmt.Errorf("inconsistent chunk count for %s", p)
			}
			chunkCount[p] = count
			chunkSeen[p]++
			chunks[key] = raw
		}
		for _, raw := range lensAnySlice(result["coverage_gaps"]) {
			if gap, ok := raw.(string); ok && gap != fmt.Sprintf("reasoning-part-scope:%s:part %d/%d", provider, part.number, total) {
				coverageGaps[gap] = true
			}
		}
		for _, raw := range lensAnySlice(result["findings"]) {
			finding, _ := raw.(map[string]any)
			id, _ := finding["id"].(string)
			if id == "" || findingIDs[id] {
				return nil, fmt.Errorf("lens union for %s: duplicate or missing finding id %q", provider, id)
			}
			findingIDs[id] = true
			findings = append(findings, raw)
		}
		lensFindings = appendUniqueObjects(lensFindings, lensAnySlice(d["lensFindings"]))
		withdrawn = appendUniqueObjects(withdrawn, lensAnySlice(d["withdrawnFindings"]))
		for key, target := range mergedMaps {
			for k, v := range lensResultMap(d, key) {
				if _, exists := target[k]; exists {
					return nil, fmt.Errorf("lens union for %s: duplicate %s key %s", provider, key, k)
				}
				target[k] = v
			}
		}
		for _, raw := range lensAnySlice(pc["examinedPaths"]) {
			s, ok := raw.(string)
			if !ok || s == "" {
				return nil, fmt.Errorf("invalid examined path for %s", provider)
			}
			examined[s] = true
		}
		for _, raw := range lensAnySlice(pc["omittedPaths"]) {
			m, _ := raw.(map[string]any)
			p, _ := m["path"].(string)
			if p == "" {
				return nil, fmt.Errorf("invalid omitted path for %s", provider)
			}
			if p != "" {
				if _, exists := omitted[p]; exists {
					return nil, fmt.Errorf("lens union for %s: duplicate omitted path %s", provider, p)
				}
				omitted[p] = raw
			}
		}
		ingest := lensResultMap(d, "ingest")
		n, _ := numberAny(ingest["anchorsVerified"])
		anchors += n
		dispositions = append(dispositions, lensAnySlice(d["candidateDispositions"])...)
		ingestParts = append(ingestParts, map[string]any{"part": part.number, "packetDigest": ingest["packetDigest"]})
		if receipt := lensResultMap(d, "executionReceipt"); len(receipt) > 0 {
			receipts = append(receipts, map[string]any{"part": part.number, "receiptId": receipt["receiptId"], "requestId": receipt["requestId"]})
		}
	}
	pending := []any{}
	ingested := []any{}
	for n := uint64(1); n <= total; n++ {
		if seen[n] {
			ingested = append(ingested, n)
		} else {
			pending = append(pending, n)
		}
	}
	if len(pending) > 0 {
		coverageGaps[fmt.Sprintf("reasoning-parts-pending:%s:%d/%d", provider, len(ingested), total)] = true
	}
	coverage := cloneAnyMap(lensResultMap(base, "coverage"))
	required, ok := numberAny(expected)
	if !ok || (hasSampled && exhaustive) {
		return nil, fmt.Errorf("invalid or mixed lens coverage for %s", provider)
	}
	partial := []string{}
	for path, totalChunks := range chunkCount {
		if chunkSeen[path] == totalChunks {
			examined[path] = true
		} else if !examined[path] {
			partial = append(partial, path)
		}
	}
	for path, of := range aliases {
		if aliases[of] != "" {
			return nil, fmt.Errorf("indirect alias in %s", provider)
		}
		if examined[of] {
			examined[path] = true
		}
	}
	for path := range omitted {
		delete(examined, path)
	}
	if !hasSampled {
		reviewExpected = required
	}
	if reviewExpected > required || declaredUnsampled > required-reviewExpected {
		return nil, fmt.Errorf("invalid sample size for %s", provider)
	}
	reviewed := min(uint64(len(examined)), reviewExpected)
	examinedCount := reviewed + declaredUnsampled
	if len(pending) == 0 && (reviewed < reviewExpected || len(omitted) > 0 || len(partial) > 0 || examinedCount < required) {
		coverageGaps[fmt.Sprintf("reasoning-excerpt-coverage:%s:%d/%d paths examined (%d omitted, %d partially covered)", provider, reviewed, reviewExpected, len(omitted), len(partial))] = true
	}
	if overCeiling != nil {
		obj, _ := overCeiling.(map[string]any)
		requiredParts, _ := numberAny(obj["requiredParts"])
		ceiling, _ := numberAny(obj["ceiling"])
		unscheduled, _ := numberAny(obj["unscheduledPathCount"])
		coverageGaps[fmt.Sprintf("reasoning-denominator-over-ceiling:%s:%d parts required, ceiling %d, %d paths unscheduled", provider, requiredParts, ceiling, unscheduled)] = true
	}
	if meta, ok := sampled.(map[string]any); ok {
		if n, _ := numberAny(meta["unpromotedCount"]); n > 0 {
			coverageGaps[fmt.Sprintf("lens-promotion-capped:%d", n)] = true
		}
	}
	gaps := make([]string, 0, len(coverageGaps))
	for gap := range coverageGaps {
		gaps = append(gaps, gap)
	}
	sort.Strings(gaps)
	coverage["gaps"] = stringSliceAny(gaps)
	coverage["examined"] = examinedCount
	if denominator != nil {
		coverage["denominator_digest"] = denominator
	}
	base["provider"], base["findings"], base["coverage"], base["coverage_gaps"] = provider, findings, coverage, stringSliceAny(gaps)
	base["complete"] = len(pending) == 0 && len(gaps) == 0 && examinedCount >= required
	base["status"] = "partial"
	if base["complete"].(bool) {
		base["status"] = "complete"
	}
	details["lensFindings"], details["withdrawnFindings"] = lensFindings, withdrawn
	for key, values := range mergedMaps {
		details[key] = values
	}
	sort.Strings(partial)
	if meta, ok := sampled.(map[string]any); ok {
		meta["coverageMode"] = "risk-sampled"
		meta["reviewExamined"] = reviewed
		meta["unpromoted"] = meta["unpromotedCount"]
		delete(meta, "unpromotedCount")
	}
	details["packetCoverage"] = map[string]any{"basis": "bounded-excerpts", "examined": examinedCount, "expected": required, "sampled": sampled, "omittedPaths": mapValues(omitted), "partsTotal": total, "partsIngested": ingested, "partsPending": pending, "partiallyCoveredPaths": partial, "overCeiling": overCeiling}
	details["partReceipts"] = receipts
	details["ingest"] = map[string]any{"host": "legion-cli-ingest", "epochDigest": lensResultMap(template, "ingest")["epochDigest"], "parts": ingestParts, "anchorsVerified": anchors}
	details["candidateDispositions"] = dispositions
	if lensIDs == nil {
		lensIDs = []any{}
	}
	details["lensIds"] = lensIDs
	if err := mergeLensDetails(details, ordered, len(pending) > 0); err != nil {
		return nil, err
	}
	base["details"] = details
	return base, nil
}

func lensPartIdentity(part lensPart, provider string) error {
	for _, root := range []map[string]any{part.packet, lensResultMap(lensResultMap(part.result, "details"), "packetCoverage")} {
		p := lensResultMap(root, "part")
		n, _ := numberAny(p["number"])
		t, _ := numberAny(p["total"])
		if n != part.number || t != part.total {
			return fmt.Errorf("lens union for %s: part identity mismatch", provider)
		}
	}
	return nil
}

func numberAny(v any) (uint64, bool) {
	switch n := v.(type) {
	case uint64:
		return n, true
	case int:
		return uint64(n), n >= 0
	case float64:
		return uint64(n), n >= 0 && n == float64(uint64(n))
	case json.Number:
		x, e := strconv.ParseUint(string(n), 10, 64)
		return x, e == nil
	}
	return 0, false
}

func lensResultMap(m map[string]any, key string) map[string]any {
	x, _ := m[key].(map[string]any)
	if x == nil {
		return map[string]any{}
	}
	return x
}
func lensAnySlice(v any) []any { x, _ := v.([]any); return x }
func appendUniqueObjects(dst, src []any) []any {
	for _, x := range src {
		dst = append(dst, x)
	}
	return dst
}
func cloneAnyMap(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
func stringSliceAny(xs []string) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}
func sortedBoolKeys(m map[string]bool) []any {
	keys := []string{}
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return stringSliceAny(keys)
}
func mapValues(m map[string]any) []any {
	keys := []string{}
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, m[k])
	}
	return out
}
