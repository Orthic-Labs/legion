package audit

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Owner conclusions and the native citation scan are independent obligations.
// Quoting the documentation back to itself cannot prove consumer behavior.
type documentClaim struct {
	Authority, Consumer      ReasoningAnchor
	Baseline, Status, Reason string
}

// datedRecordRe matches a document whose own path carries a date: a plan, report or evidence note written for that day.
// The files it names were the tree of that day, so a later deletion does not make it wrong.
var datedRecordRe = regexp.MustCompile(`(?:^|[^0-9])20[0-9]{2}-[01][0-9]-[0-3][0-9](?:[^0-9]|$)`)

// deadCitations states, once per document, the paths it cites that the audited tree does not hold. The scan proves
// that by itself, so there is no question left for a reviewer.
// liveDatedRe matches decision records. They carry a date in the name and still govern the code.
var liveDatedRe = regexp.MustCompile(`(?i)(?:^|/)(?:adrs?|decisions?|rfcs?)/`)

func datedRecord(p string) bool { return datedRecordRe.MatchString(p) && !liveDatedRe.MatchString(p) }

func deadCitations(items []any) []ToolFinding {
	type document struct {
		line  int
		paths []string
	}
	docs := map[string]*document{}
	for _, raw := range items {
		row, _ := raw.(map[string]any)
		name, claim, line := stringValue(row["authority"]), stringValue(row["claim"]), 0
		if n, ok := row["line"].(int); ok {
			line = n
		}
		if name == "" || datedRecord(name) {
			continue
		}
		if docs[name] == nil {
			docs[name] = &document{line: line}
		}
		docs[name].paths = append(docs[name].paths, strings.TrimPrefix(claim, name+" cites "))
	}
	var out []ToolFinding
	for _, name := range slices.Sorted(maps.Keys(docs)) {
		d := docs[name]
		shown := strings.Join(d.paths[:min(len(d.paths), 5)], ", ")
		if more := len(d.paths) - 5; more > 0 {
			shown += fmt.Sprintf(" and %d more", more)
		}
		out = append(out, repoFinding("docs-dead-citation", "low", name, d.line, fmt.Sprintf("cites %d path(s) that are not in the audited tree: %s", len(d.paths), shown)))
	}
	return out
}

// DocsOutcome settles the document check from the citation scan alone.
func DocsOutcome(p PlannedProvider, citations any, gaps []string, expected, examined any) ProviderOutcome {
	items := anySlice(citations)
	status := "partial"
	if len(gaps) == 0 {
		status = "complete"
	}
	result := NewProviderResult(p.ID, p.Required, status, len(gaps) == 0, gaps, nil, map[string]any{
		"deadCitations": items, "deadCitationCount": len(items), "expected": expected, "examined": examined})
	var records []ResultFinding
	for _, f := range deadCitations(items) {
		records = append(records, ResultFinding{ID: f.ID, Title: f.Title, Message: f.Message, Severity: f.Severity, Location: f.Location, Evidence: map[string]any{"check": p.ID, "location": f.Location}})
	}
	if len(records) > 0 {
		AttachFindings(result, records)
	}
	return ProviderOutcome{ID: p.ID, Outcome: "finished", Attempts: 1, Result: result}
}

func reconcileDocumentClaims(in toolPlanInput, plan *NativePlan, expected []string, details map[string]any, results []targetResult) ([]ToolFinding, []string) {
	scan, err := RunOrdinaryDocsContract(in.Root, plan.Inventory, plan.InventoryDigest)
	if err != nil {
		return nil, []string{"docs-input-rejected"}
	}
	items := anySlice(scan["findings"])
	details["expected"], details["examined"] = scan["expected"], scan["examined"]
	details["deadCitations"], details["deadCitationCount"] = items, len(items)
	findings, gaps := deadCitations(items), []string(nil)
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
		return findings, append(gaps, missing...)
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
