package audit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOwnerChecksBindReportScopeAndRejectUntrustedEvidence(t *testing.T) {
	const name = "reports/code.sarif"
	report := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"example","version":"1"}},"invocations":[{"executionSuccessful":true,"exitCode":0}],"results":[{"ruleId":"size","level":"warning","message":{"text":"long line"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"main.go"},"region":{"startLine":1}}}]}]}]}`
	files := map[string]string{"main.go": "package main\n", "policy.md": "Maintain one owner per component.\n", name: report}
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
