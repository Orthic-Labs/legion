package gatecompletion

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestQualifiedLocalOutputObservedSpecCannotPass(t *testing.T) {
	s := testCompletionStore(t)
	ctx := context.Background()
	home := t.TempDir()
	repo := t.TempDir()
	digest := "sha256:" + strings.Repeat("a", 64)
	req := testRequest()
	req.Route = "build"
	req.Target = "windows"
	req.PlanDigest = digest
	req.PolicyDigest = digest
	if _, err := s.BindRequest(ctx, req); err != nil {
		t.Fatal(err)
	}
	_, err := s.DB.Exec(`CREATE TABLE arcane_gate_qualification_bindings(request_id TEXT,contract_digest TEXT,contract_json TEXT,run_id TEXT,order_id TEXT,order_revision INTEGER,attempt INTEGER,generation INTEGER,milestone TEXT); CREATE TABLE arcane_runs(id TEXT,status TEXT,mode TEXT,repo TEXT,commit_sha TEXT,tree_sha TEXT,target TEXT,policy TEXT,plan_digest TEXT); CREATE TABLE arcane_orders(run_id TEXT,order_id TEXT,status TEXT,required_milestone TEXT,hold TEXT,revision INTEGER,attempt INTEGER,generation INTEGER,lease_until INTEGER);`)
	if err != nil {
		t.Fatal(err)
	}
	contract := map[string]any{"repository": req.Repository, "commit": req.SourceRevision, "tree": req.SourceTree, "target": req.Target, "planDigest": req.PlanDigest, "gatePolicyDigest": req.PolicyDigest, "policy": "policy", "artifactId": req.ArtifactID, "requiredProof": req.RequiredProof, "proofSpecDigest": digest, "judgeProofDigest": "", "gateRepositoryRoot": repo, "gateEvidenceHome": home, "gateOutputRef": "app/program", "gateOutputStep": "build:1", "milestone": "qualified"}
	rawContract, _ := json.Marshal(contract)
	contractDigest, err := QualificationContractDigest(rawContract)
	if err != nil {
		t.Fatal(err)
	}
	lease := time.Now().Add(time.Minute).UnixMilli()
	if _, err = s.DB.Exec(`INSERT INTO arcane_gate_qualification_bindings VALUES(?,?,?,?,?,?,?,?,?)`, req.RequestID, contractDigest, string(rawContract), "run", "order", 1, 1, 1, "qualified"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(`INSERT INTO arcane_runs VALUES(?,?,?,?,?,?,?,?,?)`, "run", "running", "hosted", req.Repository, req.SourceRevision, req.SourceTree, req.Target, "policy", req.PlanDigest); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(`INSERT INTO arcane_orders VALUES(?,?,?,?,?,?,?,?,?)`, "run", "order", "leased", "qualified", "", 1, 1, 1, lease); err != nil {
		t.Fatal(err)
	}
	write := func(path string, raw []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	artifact := []byte("fixture program")
	outputSHA := qsha(artifact)
	folder := filepath.Join(home, "artifacts", "key")
	write(filepath.Join(folder, "program"), artifact)
	build := map[string]any{"schema": "rustright.build/1", "status": "pass", "commit": req.SourceRevision, "tree": req.SourceTree, "workspaces": map[string]any{"app": map[string]any{"status": "pass", "steps": []any{map[string]any{"name": "build:1", "status": "pass", "folder": folder, "sha256": map[string]string{"program": outputSHA}}}}}}
	buildRaw, _ := json.Marshal(build)
	buildSHA := qsha(buildRaw)
	testRaw, _ := json.Marshal(map[string]any{"schema": "rustright.test/1", "status": "pass", "commit": req.SourceRevision, "tree": req.SourceTree, "build_digest": buildSHA})
	testSHA := qsha(testRaw)
	proof := "sha256:" + testSHA
	base := filepath.Join(home, "events", "receipts", req.RequestID+".qualification")
	write(base+"-build.json", buildRaw)
	write(base+"-test.json", testRaw)
	native := "00000000000000000001-abcdef"
	path := filepath.Join(home, "events", "receipts", req.RequestID+".json")
	binding := map[string]any{"schema": "legion.arcane.active-gate-binding/1", "request_id": req.RequestID, "run_id": "run", "order_id": "order", "order_revision": 1, "attempt": 1, "generation": 1, "lease_until_ms": lease, "contract_digest": contractDigest, "repository": req.Repository, "repository_root": repo, "gate_evidence_home": home, "route": req.Route, "target": req.Target, "commit": req.SourceRevision, "tree": req.SourceTree, "plan_digest": req.PlanDigest, "policy_digest": req.PolicyDigest, "artifact_id": req.ArtifactID, "required_proof": req.RequiredProof, "judge_proof_digest": "", "proof_spec_digest": digest, "output_ref": "app/program", "output_step": "build:1"}
	doc := map[string]any{"schema": "rustright.gate.qualified-output/1", "request_id": req.RequestID, "run_id": native, "repo": req.Repository, "commit": req.SourceRevision, "tree": req.SourceTree, "route": req.Route, "target": req.Target, "plan_digest": req.PlanDigest, "policy_digest": req.PolicyDigest, "artifact_id": req.ArtifactID, "required_proof": req.RequiredProof, "output_ref": "app/program", "output_step": "build:1", "output_sha256": outputSHA, "output_folder": folder, "proof_digest": proof, "observed_result_digest": proof, "approved_proof_spec_digest": digest, "qualification_binding": binding, "build_digest": buildSHA, "test_digest": testSHA, "build_receipt_ref": base + "-build.json", "test_receipt_ref": base + "-test.json", "status": "unknown"}
	check := func(want bool) {
		t.Helper()
		raw, _ := json.Marshal(doc)
		write(path, raw)
		endRaw, _ := json.Marshal(map[string]any{"run_id": native, "status": "pass", "route": req.Route, "commit": req.SourceRevision, "folder": repo, "qualification_request_id": req.RequestID, "qualification_receipt_ref": path, "qualification_receipt_sha256": qsha(raw)})
		write(filepath.Join(home, "runs", native+".json"), endRaw)
		var parsed map[string]any
		if err := decodeObject(raw, &parsed); err != nil {
			t.Fatal(err)
		}
		err := s.verifyQualifiedLocalOutput(ctx, home, parsed, path, req, raw)
		if (err == nil) != want {
			t.Fatalf("typed receipt verification: %v", err)
		}
	}
	check(true)
	doc["status"] = "pass"
	check(false)
	doc["status"] = "unknown"
	doc["observed_result_digest"] = digest
	check(false)
	doc["observed_result_digest"] = proof
	write(filepath.Join(folder, "program"), []byte("changed"))
	check(false)
}

func TestQualifiedJSONRejectsAmbiguity(t *testing.T) {
	for _, raw := range []string{`{"key":1,"key":2}`, `{"nested":{"Name":1,"name":2}}`, `{"key":1} {}`, `[]`, `null`, `{"key":`} {
		var doc map[string]any
		if decodeQualifiedObject([]byte(raw), &doc) == nil {
			t.Fatalf("accepted malformed typed evidence %q", raw)
		}
	}
	var doc map[string]any
	if err := decodeQualifiedObject([]byte(`{"key":[{"name":1}]}`), &doc); err != nil {
		t.Fatal(err)
	}
}
