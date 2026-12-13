package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// VerifyLensVerdict checks whole-lens receipt/result pairs. The projection
// cannot establish packet ownership, partition unions or a repository verdict.
func VerifyLensVerdict(run string, epochKey []byte) (map[string]any, error) {
	if strings.TrimSpace(run) == "" || len(epochKey) == 0 {
		return nil, errors.New("run and epoch key are required")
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
		if !ok || strings.TrimSpace(provider) == "" || !pendingHost[provider] || name != provider+".json" || envelope["part"] != nil {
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
		// VerifyAuthenticatedResult performs the complete structural, digest,
		// coverage and embedded-receipt comparison. Unknown identity fields are
		// checked above against execution, while receipt-owned fields are bound
		// to themselves only after MAC authentication.
		expected := ReceiptExpectation{
			RequestID: receipt.RequestID, ProviderID: provider, RepositoryID: receipt.RepositoryID,
			Contract: receipt.Contract, PlanDigest: planDigest, PlanSignature: receipt.PlanSignature,
			InventoryGeneration: generation, InventoryDigest: inventoryDigest,
			DenominatorDigest: receipt.DenominatorDigest, DenominatorCount: receipt.DenominatorCount,
		}
		if e = VerifyAuthenticatedResult(receiptRaw, expected, resultRaw, epochKey); e != nil {
			return nil, fmt.Errorf("%s: authenticated result rejected", name)
		}
		if seen[provider] {
			return nil, fmt.Errorf("duplicate receipt for %s", provider)
		}
		seen[provider] = true
		ingested = append(ingested, provider)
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
	for _, lens := range selected {
		if stored[lens] != contains(ran, lens) {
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
