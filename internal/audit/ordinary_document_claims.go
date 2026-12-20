package audit

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Owner conclusions and the native citation scan are independent obligations.
// Quoting the documentation back to itself cannot prove consumer behavior.
type documentClaim struct {
	Authority, Consumer      ReasoningAnchor
	Baseline, Status, Reason string
}

func reconcileDocumentClaims(in toolPlanInput, plan *NativePlan, expected []string, details map[string]any, results []targetResult) ([]ToolFinding, []string) {
	scan, err := RunOrdinaryDocsContract(in.Root, plan.Inventory, plan.InventoryDigest)
	if err != nil {
		return nil, []string{"docs-input-rejected"}
	}
	items := anySlice(scan["findings"])
	details["expected"], details["examined"] = scan["expected"], scan["examined"]
	details["candidates"], details["candidateCount"] = items, len(items)
	var gaps []string
	if len(items) > 0 {
		gaps = append(gaps, fmt.Sprintf("candidates-unadjudicated:docs.contract:%d", len(items)))
	}
	scanGaps, ok := scan["coverageGaps"].([]string)
	if !ok {
		return nil, []string{"docs-input-rejected"}
	}
	for _, gap := range scanGaps {
		if gap != "docs-claim-authority-unverified" {
			gaps = append(gaps, gap)
		}
	}
	required, missing := in.gate.requiredWorkspaceInputs(expected)
	if required == nil {
		return nil, append(gaps, missing...)
	}
	selected := map[string]bool{}
	for _, p := range expected {
		selected[p] = true
	}
	sources := map[string][]byte{}
	remaining := 128 << 20
	anchored := func(a ReasoningAnchor, inputs map[string]string) bool {
		digest := inputs[a.Path]
		if digest == "" || digest != in.digests[a.Path] {
			return false
		}
		if _, ok := sources[a.Path]; !ok {
			data, err := readSealedInput(in.Root, inventoryEntryDoc{Path: a.Path, Digest: &digest}, min(docsContractMaxBytes, remaining))
			if err != nil || !utf8.Valid(data) {
				return false
			}
			remaining -= len(data)
			sources[a.Path] = data
		}
		return validateReasoningAnchor(a, sources) == nil
	}
	var findings []ToolFinding
	for _, r := range results {
		key := r.ownerWorkspace + "/" + r.ID
		if len(r.DocClaims) == 0 {
			gaps = append(gaps, "docs-claims-missing:"+key)
			continue
		}
		seen := map[[2]ReasoningAnchor]bool{}
		var evidence []map[string]any
		for i, c := range r.DocClaims {
			pair := [2]ReasoningAnchor{c.Authority, c.Consumer}
			if seen[pair] || !selected[c.Authority.Path] || c.Authority.Path == c.Consumer.Path ||
				r.Inputs[c.Baseline] == "" || strings.TrimSpace(c.Reason) == "" || (c.Status != "verified" && c.Status != "contradicted") ||
				!anchored(c.Authority, r.Inputs) || !anchored(c.Consumer, r.Inputs) {
				gaps = append(gaps, fmt.Sprintf("docs-claim-invalid:%s/%d", key, i+1))
				continue
			}
			seen[pair] = true
			delete(required, workspaceInput{r.ownerWorkspace, c.Authority.Path})
			evidence = append(evidence, map[string]any{
				"authority": c.Authority.Path, "line": c.Authority.Line, "consumer": c.Consumer.Path,
				"consumerLine": c.Consumer.Line, "baseline": c.Baseline, "status": c.Status, "reason": c.Reason,
			})
			if c.Status == "contradicted" {
				findings = append(findings, repoFinding("docs-contract-contradicted", "medium", c.Authority.Path, int(c.Authority.Line), c.Reason))
			}
		}
		in.observe("docClaims:"+key, evidence)
	}
	if len(required) > 0 {
		gaps = append(gaps, fmt.Sprintf("docs-without-verified-authority:%d", len(required)))
	}
	return findings, gaps
}
