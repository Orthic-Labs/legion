package audit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOwnerClaimsKeepNativeCitationsAndWorkspaceObligations(t *testing.T) {
	files := map[string]string{"guide.md": "Use one worker per batch.\n[missing](missing.txt)\n", "worker.go": "const workers = 1\n"}
	root := repoFixture(t, files)
	plan, err := CompileOrdinaryScope(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	digests := map[string]string{}
	for name, content := range files {
		digests[name] = bytesDigest([]byte(content))
	}
	in := toolPlanInput{Root: root, digests: digests, gate: GateFacts{
		reads: map[string][]string{"a": {"."}, "b": {"."}}, Workspaces: map[string]GateWorkspace{"a": {}, "b": {}},
	}}
	result := targetResult{ownerWorkspace: "a", ID: "guide", Inputs: digests, DocClaims: []documentClaim{{
		Authority: ReasoningAnchor{Path: "guide.md", Line: 1, Text: "Use one worker per batch."},
		Consumer:  ReasoningAnchor{Path: "worker.go", Line: 1, Text: "const workers = 1"},
		Baseline:  "guide.md", Status: "verified", Reason: "The worker count matches.",
	}}}
	details := map[string]any{}
	_, gaps := reconcileDocumentClaims(in, plan, []string{"guide.md"}, details, []targetResult{result})
	if !slices.Contains(gaps, "docs-without-verified-authority:1") || !slices.Contains(gaps, "candidates-unadjudicated:docs.contract:1") || details["candidateCount"] != 1 {
		t.Fatalf("owner report erased missing scope or citation: %v", gaps)
	}
}

func TestOwnerChecksBindReportScopeAndRejectUntrustedEvidence(t *testing.T) {
	const name = "reports/code.sarif"
	report := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"example","version":"1"}},"invocations":[{"executionSuccessful":true,"exitCode":0}],"results":[{"ruleId":"size","level":"warning","message":{"text":"long line"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"main.go"},"region":{"startLine":1}}}]}]}]}`
	files := map[string]string{"main.go": "package main\nconst activeOwner = 1\n", "policy.md": "Maintain one owner per component.\n", name: report}
	root := repoFixture(t, files)
	plan, err := CompileOrdinaryScope(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "audit"), 0700); err != nil {
		t.Fatal(err)
	}
	zero := 0
	hashes := map[string]string{}
	for p, data := range files {
		hashes[p] = bytesDigest([]byte(data))
	}
	r := targetResult{ID: "single-owner", Target: "root", Variant: "mac", Configuration: "default", Tool: "example", Version: "1", Status: "complete", Command: []string{"example"}, ExitCode: &zero, Inputs: hashes, Diagnostics: []targetDiagnostic{}}
	examine := func(id string, r targetResult, complete bool, count int) {
		t.Helper()
		var p PlannedProvider
		for _, slot := range plan.Providers {
			if slot.ID == id {
				p = slot
			}
		}
		if p.ID == "" {
			t.Fatalf("missing %s", id)
		}
		if _, ok := ImportOwnerEvidence(root, plan, p, GateFacts{}); ok {
			t.Fatal("accepted a self-attestation")
		}
		doc := targetReport{SchemaVersion: 1, Kind: "legion-target-report", Check: id, Commit: "abc", Tree: "tree", Workspace: "root", Required: []string{r.ID}, Results: []targetResult{r}}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		file := "audit/" + id + ".json"
		if err := os.WriteFile(filepath.Join(folder, file), raw, 0600); err != nil {
			t.Fatal(err)
		}
		gate := GateFacts{commit: "abc", Tree: "tree", reads: map[string][]string{"root": {"."}}, Workspaces: map[string]GateWorkspace{"root": {}}, reports: map[string][]gateReport{id: {{folder, file, bytesDigest(raw), "root", "b:1"}}}}
		out, ok := ImportOwnerEvidence(root, plan, p, gate)
		if !ok || out.Result["complete"] != complete || len(anySlice(out.Result["findings"])) != count {
			t.Fatalf("%s, want complete %v, %d findings: %v", id, complete, count, out.Result)
		}
	}
	r.Policy = map[string]any{"policy": r.ID, "owner": "team", "authority": "review", "status": "verified", "disposition": "accepted", "evidence": []string{"policy.md"}, "expiresAt": "2099-01-01T00:00:00Z"}
	examine("governance.policy", r, true, 0)
	r.Policy["expiresAt"] = "2000-01-01T00:00:00Z"
	examine("governance.policy", r, false, 0)
	r.Policy = nil
	r.Ownership = &capabilityObservation{Capability: "data", Source: "main.go", Expected: "one", Owner: "two"}
	examine("governance.capability-ownership", r, true, 1)
	r.Ownership.Source = "elsewhere.go"
	examine("governance.capability-ownership", r, false, 0)
	r.Ownership = nil
	claim := documentClaim{
		Authority: ReasoningAnchor{Path: "policy.md", Line: 1, Text: "Maintain one owner per component."},
		Consumer:  ReasoningAnchor{Path: "main.go", Line: 2, Text: "const activeOwner = 1"},
		Baseline:  "policy.md", Status: "verified", Reason: "The program declares one active owner.",
	}
	examine("docs.contract", r, false, 0)
	r.DocClaims = []documentClaim{claim}
	examine("docs.contract", r, true, 0)
	r.DocClaims[0].Status = "contradicted"
	examine("docs.contract", r, true, 1)
	for _, alter := range []func(*documentClaim){
		func(d *documentClaim) { d.Baseline = "missing.md" },
		func(d *documentClaim) { d.Authority.Line = 2 },
		func(d *documentClaim) { d.Consumer.Text = "const activeOwner = 2" },
		func(d *documentClaim) { d.Consumer = d.Authority },
		func(d *documentClaim) { d.Status = "unproven" },
	} {
		r.DocClaims[0] = claim
		alter(&r.DocClaims[0])
		examine("docs.contract", r, false, 0)
	}
	r.DocClaims = nil
	r.SARIF = name
	examine("imported.sarif", r, true, 1)
	r.Version = "2"
	examine("imported.sarif", r, false, 0)
	r.Version = "1"
	if err := os.WriteFile(filepath.Join(root, name), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	examine("imported.sarif", r, false, 0)
}
