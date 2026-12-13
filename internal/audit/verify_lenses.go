package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// VerifyLensVerdict checks single & partitioned receipt/result pairs. The
// projection cannot establish candidate unions or a repository verdict.
func VerifyLensVerdict(run string, epochKey, verifiedPlan []byte) (map[string]any, error) {
	if strings.TrimSpace(run) == "" || len(epochKey) == 0 {
		return nil, errors.New("run and epoch key are required")
	}
	plan, err := decodeVerifyDocument(verifiedPlan)
	if err != nil {
		return nil, errors.New("invalid verified plan")
	}
	epoch, _ := nestedString(plan, "epoch", "digest")
	if epoch != domainDigest("legion-audit-epoch:v1", epochKey) {
		return nil, errors.New("lens epoch differs from plan")
	}
	execution, err := readLensJSON(filepath.Join(run, "execution.json"))
	if err != nil {
		return nil, fmt.Errorf("execution.json: %w", err)
	}
	report, err := readLensJSON(filepath.Join(run, "report.json"))
	if err != nil {
		return nil, fmt.Errorf("report.json: %w", err)
	}

	planDigest, _ := execution["planDigest"].(string)
	generation, _ := execution["generation"].(string)
	inventoryDigest, _ := execution["inventoryDigest"].(string)
	selected := stringSet(execution["selectedReasoningLenses"])
	pendingHost := stringSet(execution["pendingHost"])
	seal, _ := nestedMap(plan, "seal")
	if seal["digest"] != planDigest || seal["signature"] != stringValue(execution["planSignature"]) {
		return nil, errors.New("execution does not match signed plan")
	}
	if !canonicalDigest(planDigest) || generation == "" || !canonicalDigest(inventoryDigest) || len(pendingHost) == 0 || len(selected) == 0 {
		return nil, errors.New("execution lacks frozen lens identity or pending providers")
	}
	dir := filepath.Join(run, "lens-receipts")
	if _, err := regularDir(dir); err != nil {
		return nil, errors.New("missing or unsafe lens receipt directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("lens-receipts: %w", err)
	}
	if len(entries) > 4096 {
		return nil, errors.New("too many lens receipt entries")
	}
	seen := map[string]bool{}
	parts := map[string]uint64{}
	unresolved := map[string]bool{}
	ingested := []string{}
	ran := []string{}
	gaps := []string{}
	findingCount := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") || strings.HasPrefix(name, ".") {
			continue
		}
		envelope, e := readLensJSON(filepath.Join(run, "lens-receipts", name))
		if e != nil {
			return nil, fmt.Errorf("%s: %w", name, e)
		}
		provider, _ := envelope["provider"].(string)
		result, ok := envelope["result"].(map[string]any)
		number, total, partErr := lensPartNumbers(envelope["part"])
		wantName := provider + ".json"
		if number > 0 {
			wantName = fmt.Sprintf("%s.part-%04d.json", provider, number)
		}
		if !ok || envelope["kind"] != "legion-lens-receipt" || envelope["schemaVersion"] != json.Number("1") || strings.TrimSpace(provider) == "" || !pendingHost[provider] || name != wantName || partErr != nil {
			return nil, fmt.Errorf("%s: malformed receipt envelope", name)
		}
		resultRaw, _ := json.Marshal(result)
		receiptRaw, ok := resultDetailsReceipt(result)
		if !ok {
			return nil, fmt.Errorf("%s: authenticated execution receipt is missing", name)
		}
		receipt, e := DecodeReasoningReceipt(receiptRaw)
		if e != nil || VerifyReceiptMAC(receiptRaw, epochKey) != nil {
			return nil, fmt.Errorf("%s: authenticated receipt rejected", name)
		}
		var authentication map[string]any
		if json.Unmarshal(receipt.Authentication, &authentication) != nil || authentication["epochDigest"] != domainDigest("legion-audit-epoch:v1", epochKey) {
			return nil, errors.New("receipt epoch differs from run")
		}
		if receipt.ProviderID != provider || receipt.PlanDigest != planDigest || receipt.PlanSignature != execution["planSignature"] ||
			receipt.InventoryGeneration != generation || receipt.InventoryDigest != inventoryDigest {
			return nil, fmt.Errorf("%s: receipt is not bound to this run", name)
		}
		expected, e := lensPacketExpectation(run, provider, name, number, total, plan, result)
		if e != nil {
			return nil, e
		}
		if e = VerifyAuthenticatedResult(receiptRaw, expected, resultRaw, epochKey); e != nil {
			return nil, fmt.Errorf("%s: authenticated result rejected", name)
		}
		if seen[provider] && (total == 0 || parts[provider] != total) {
			return nil, fmt.Errorf("duplicate receipt for %s", provider)
		}
		if !seen[provider] {
			ingested = append(ingested, provider)
		}
		seen[provider] = true
		if total > 0 {
			parts[provider] = total
			gaps = append(gaps, "partitioned-lens-union-unverified:"+provider)
			for _, lens := range resultDetailsStrings(result, "lensIds") {
				unresolved[lens] = true
			}
			continue
		}
		complete, _ := result["complete"].(bool)
		status, _ := result["status"].(string)
		if !complete || status != "pass" && status != "fail" && status != "candidates" || len(stringSlice(result["coverageGaps"])) != 0 || !receipt.Complete {
			gaps = append(gaps, "reasoning-lens-pending:"+provider)
			continue
		}
		if lenses := resultDetailsStrings(result, "lensIds"); len(lenses) != 0 {
			for _, lens := range lenses {
				if !selected[lens] {
					return nil, errors.New("receipt includes unselected lens")
				}
			}
			ran = append(ran, lenses...)
		} else {
			return nil, errors.New("completed receipt has no lens identity")
		}
		findingCount += len(anySlice(result["findings"]))
	}
	for provider := range pendingHost {
		if !seen[provider] {
			gaps = append(gaps, "reasoning-lens-pending:"+provider)
		}
	}
	for lens := range selected {
		if !contains(ran, lens) {
			gaps = append(gaps, "reasoning-lens-pending:"+lens)
		}
	}
	sort.Strings(ingested)
	sort.Strings(ran)
	sort.Strings(gaps)
	gaps = unique(gaps)
	ran = unique(ran)
	claims, _ := report["claims"].(map[string]any)
	stored := stringSet(claims["lensesRan"])
	for lens := range selected {
		if !unresolved[lens] && stored[lens] != contains(ran, lens) {
			return nil, errors.New("stored lens completion differs from authenticated receipts")
		}
	}
	gaps = append(gaps, "packet ownership & complete provider verdict remain unverified")
	return map[string]any{
		"status": "incomplete", "gaps": gaps, "findingCount": findingCount,
		"lensesRan": ran, "ingestedLenses": ingested,
		"pendingLenses": sortedKeys(selected, ran), "clean": false,
	}, nil
}

// Derive the request identity from frozen inputs independently of the
// presented receipt. Partitioned packets need their own union checks.
func lensPartNumbers(raw any) (uint64, uint64, error) {
	if raw == nil {
		return 0, 0, nil
	}
	part, _ := raw.(map[string]any)
	read := func(k string) (uint64, error) {
		n, _ := part[k].(json.Number)
		return strconv.ParseUint(n.String(), 10, 32)
	}
	number, e := read("number")
	total, f := read("total")
	if e != nil || f != nil || number == 0 || number > total {
		return 0, 0, errors.New("invalid logical packet part")
	}
	return number, total, nil
}

func lensPacketExpectation(run, provider, name string, number, total uint64, plan, result map[string]any) (ReceiptExpectation, error) {
	var empty ReceiptExpectation
	invalid := errors.New("lens packet does not match frozen request")
	if !reasoningPacketProviders[provider] {
		return empty, invalid
	}
	dir, err := regularDir(filepath.Join(run, "lens-packets"))
	if err != nil {
		return empty, invalid
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return empty, invalid
	}
	var count uint64
	for _, entry := range entries {
		if total > 0 && entry.Name() == provider+".json" {
			return empty, invalid
		}
		if strings.HasPrefix(entry.Name(), provider+".part-") && strings.HasSuffix(entry.Name(), ".json") {
			n, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(entry.Name(), provider+".part-"), ".json"), 10, 32)
			if err != nil || n == 0 || n > total || entry.Name() != fmt.Sprintf("%s.part-%04d.json", provider, n) {
				return empty, invalid
			}
			count++
		}
	}
	if count != total {
		return empty, invalid
	}
	work, err := readLensJSON(filepath.Join(dir, name))
	if err != nil || work["providerId"] != provider || work["status"] != "pending-host" {
		return empty, invalid
	}
	r, err := DecodeReasoningInvocation(marshalRuntimeJSON(work["request"]))
	seal, _ := nestedMap(plan, "seal")
	if err != nil || r.ProviderID != provider || r.PlanDigest != seal["digest"] || r.PlanSignature != seal["signature"] || r.RepositoryID != plan["repository"] {
		return empty, invalid
	}
	body, ok := nestedMap(plan, "nativePlan", "plan")
	if !ok || r.InventoryGeneration != body["inventoryGeneration"] || r.InventoryDigest != body["inventoryDigest"] {
		return empty, invalid
	}
	found := false
	for _, raw := range anySlice(body["providers"]) {
		p, _ := raw.(map[string]any)
		if p["id"] != provider {
			continue
		}
		if config, exists := p["configuration"]; exists {
			c, ok := config.(map[string]any)
			if !ok || c["denominatorDigest"] != r.DenominatorDigest || !sameJSON(c["denominatorCount"], r.DenominatorCount) {
				return empty, invalid
			}
		}
		found = true
	}
	if !found {
		return empty, invalid
	}
	digest, _ := nestedString(result, "details", "ingest", "packetDigest")
	bound, err := BindPacket(r.Packet, PacketExpectation{ProviderID: provider, Digest: digest})
	if err != nil {
		return empty, invalid
	}
	packet, err := decodeVerifyDocument(r.Packet)
	if err != nil {
		return empty, invalid
	}
	n, t, e := lensPartNumbers(packet["part"])
	if e != nil || n != number || t != total {
		return empty, invalid
	}
	if number != 0 {
		coverage, _ := nestedMap(result, "details", "packetCoverage")
		n, t, e = lensPartNumbers(coverage["part"])
		if e != nil || n != number || t != total {
			return empty, invalid
		}
	}
	for _, gap := range bound.Gaps {
		if !contains(stringSlice(result["coverageGaps"]), gap) {
			return empty, errors.New("lens result omitted packet coverage gap")
		}
	}
	identity := map[string]any{
		"invocationEpoch": "pending-host", "packetDigest": digest, "providerId": provider, "contract": r.Contract,
		"planDigest": r.PlanDigest, "planSignature": r.PlanSignature, "repositoryId": r.RepositoryID,
		"inventoryGeneration": r.InventoryGeneration, "inventoryDigest": r.InventoryDigest, "denominatorDigest": r.DenominatorDigest,
		"denominatorCount": r.DenominatorCount, "denominatorPaths": r.DenominatorPaths,
	}
	id, err := CanonicalEvidenceDigest(marshalRuntimeJSON(identity))
	if err != nil || r.RequestID != id {
		return empty, invalid
	}
	return ReceiptExpectation{RequestID: id, ProviderID: provider, RepositoryID: r.RepositoryID, Contract: r.Contract, PlanDigest: r.PlanDigest, PlanSignature: r.PlanSignature, InventoryGeneration: r.InventoryGeneration, InventoryDigest: r.InventoryDigest, DenominatorDigest: r.DenominatorDigest, DenominatorCount: r.DenominatorCount}, nil
}

func readLensJSON(path string) (map[string]any, error) {
	b, err := boundedRead(path, 64<<20)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(b)))
	decoder.UseNumber()
	if ValidateEvidenceJSON(b) != nil || decoder.Decode(&out) != nil || out == nil {
		return nil, errors.New("invalid JSON")
	}
	return out, nil
}

func resultDetailsReceipt(result map[string]any) ([]byte, bool) {
	d, _ := result["details"].(map[string]any)
	r, ok := d["executionReceipt"]
	if !ok {
		return nil, false
	}
	b, err := json.Marshal(r)
	return b, err == nil
}
func resultDetailsStrings(result map[string]any, key string) []string {
	d, _ := result["details"].(map[string]any)
	return stringSlice(d[key])
}
func stringSet(v any) map[string]bool {
	out := map[string]bool{}
	for _, s := range stringSlice(v) {
		out[s] = true
	}
	return out
}
func stringSlice(v any) []string {
	a, _ := v.([]any)
	out := make([]string, 0, len(a))
	for _, x := range a {
		if s, ok := x.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}
func anySlice(v any) []any { a, _ := v.([]any); return a }
func contains(a []string, want string) bool {
	for _, s := range a {
		if s == want {
			return true
		}
	}
	return false
}
func unique(a []string) []string {
	out := a[:0]
	for _, s := range a {
		if !contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
func sortedKeys(set map[string]bool, ran []string) []string {
	out := []string{}
	for s := range set {
		if !contains(ran, s) {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
