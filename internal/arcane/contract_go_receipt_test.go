package arcane

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/gatecompletion"
	"github.com/Orthic-Labs/legion/internal/workorder"
)

func TestContractGoReceiptDiagnostic(t *testing.T) {
	marshal := func(v any) []byte {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	commit, tree := strings.Repeat("a", 40), strings.Repeat("b", 40)
	e := workorder.Evidence{Commit: commit, Tree: tree, Workspace: "root", Query: "behavior", Blueprint: "fresh", Generation: "g", Gate: "observed"}
	p := workorder.Plan{Batch: "batch", Revision: 1, Target: "linux", Host: "local", Mode: "scratch", Authority: "owner", SourceCommit: commit, SourceTree: tree, EvidenceID: workorder.Digest(e), Requirements: []string{"req"}, Time: workorder.TimeBounds{SoftSeconds: 1, HardSeconds: 10, NoProgressSeconds: 1}}
	p.Orders = []workorder.Order{{ID: "order", Revision: 1, Goal: "goal", Scope: "scope", Base: "base", Ref: "main", Target: "linux", Host: "local", AllowedFiles: []string{"product.go"}, Method: workorder.Method{Type: "patch", InputHash: "sha256:" + strings.Repeat("c", 64)}, Acceptance: []workorder.Check{{ID: "case", Kind: "go-test", Command: "go-test test_test.go TestReal", Target: "linux"}}, Time: p.Time, Attempts: workorder.AttemptBounds{MaxAttempts: 1, Time: p.Time}, Authority: "owner", Requirements: []string{"req"}, Source: []string{"product.go"}, Writes: []string{"product.go"}, PinnedReads: []string{"approved.json", "test_test.go"}, Check: "check"}}
	source := []byte("package proof\nimport \"testing\"\nfunc TestReal(t *testing.T) {}\n")
	a := marshal(workorder.ContractApproval{Schema: "legion.contract.approved.v1", Target: p.Target, Requirements: []workorder.ContractRequirement{{ID: "req", Source: "PRODUCT.md#req", State: "current", Layer: "software", Cases: []workorder.ContractCase{{ID: "positive", Kind: "positive", Expected: "result"}}}}})
	trace := marshal(workorder.ContractTrace{Schema: "legion.contract.trace.v1", ApprovalSHA: Digest(a), PlanSHA: Digest(marshal(p)), Bindings: []workorder.ContractBinding{{Requirement: "req", Case: "positive", Order: "order", Check: "case", Expected: "result", TestFile: "test_test.go", TestSHA: Digest(source), TestID: "TestReal"}}})
	p.Contract = &workorder.ContractSeal{ApprovalPath: "approved.json", ApprovalSHA: Digest(a), Approval: a, Trace: trace, Tests: map[string][]byte{"test_test.go": source}}
	g, err := workorder.Freeze(p, e)
	if err != nil {
		t.Fatal(err)
	}
	gr := marshal(g)
	command := "go test -json -count=1 example/proof"
	logRaw := []byte("$ " + command + "\n" + `{"Action":"start","Package":"example/proof"}` + "\n" + `{"Action":"run","Package":"example/proof","Test":"TestReal"}` + "\n" + `{"Action":"pass","Package":"example/proof","Test":"TestReal","Elapsed":0.01}` + "\n" + `{"Action":"pass","Package":"example/proof","Elapsed":0.01}` + "\n")
	x := GoTestExecution{Schema: "rustright.go-test-execution/1", Commit: commit, Tree: tree, Workspace: "root", Step: "test:1", StepKey: "step-key", JobID: "20270102123456789012-abcdef", Platform: "linux/amd64", CommandSHA: strings.TrimPrefix(Digest([]byte(command)), "sha256:"), LogSHA: strings.TrimPrefix(Digest(logRaw), "sha256:"), Status: "observed", Cases: []GoTestExecutionCase{{Package: "example/proof", Test: "TestReal", Status: "pass", Run: true}}}
	pin := ContractGoProofPin{ParserSHA: provisionalGateParserSHA, Schema: "legion.contract.go-proof-pin/1", GraphDigest: g.Digest, ApprovalSHA: Digest(a), RequestID: "request", ReceiptID: "receipt", OrderID: "order", Workspace: "root", Step: "test:1", StepKey: "step-key", JobID: "20270102123456789012-abcdef", Platform: "linux/amd64", Command: command, CommandSHA: x.CommandSHA, LogSHA: x.LogSHA, Cases: []ContractGoExpectedCase{{Requirement: "req", Case: "positive", Check: "case", Package: "example/proof", Test: "TestReal", File: "test_test.go", FileSHA: Digest(source)}}}
	exitCode := 0
	var mutateDocument func(map[string]any)
	prove := func(obs any, pin ContractGoProofPin, want bool) {
		t.Helper()
		var jobRaw []byte
		if rows, ok := obs.([]map[string]any); ok && len(rows) > 0 {
			if manifest, ok := rows[0]["go_test_execution"].(GoTestExecution); ok {
				jobRaw = marshal(nativeGoJobProof{Schema: "rustright.go-test-job/1", JobID: manifest.JobID, Commit: manifest.Commit, Tree: manifest.Tree, Workspace: manifest.Workspace, Step: manifest.Step, StepKey: manifest.StepKey, CommandSHA: manifest.CommandSHA, LogName: "01-test-1.log", ExitCode: &exitCode, Manifest: manifest})
				pin.JobSHA = strings.TrimPrefix(Digest(jobRaw), "sha256:")
				rows[0]["go_test_job_sha256"] = pin.JobSHA
			}
		}
		doc := map[string]any{"schema": "rustright.test/1", "commit": commit, "tree": tree, "status": "pass", "test_policy": "workload-v1", "rust_tests": "not-run", "rust_migration": "open", "build_digest": strings.Repeat("a", 64), "counts": map[string]int{"pass": 1, "fail": 0, "total": 1}, "outcomes": obs}
		if mutateDocument != nil {
			mutateDocument(doc)
		}
		rawDoc := marshal(doc)
		proof := strings.TrimPrefix(Digest(rawDoc), "sha256:")
		q := QualificationContract{Name: "contract", Repository: "repo", Commit: commit, Tree: tree, Target: "linux", Policy: "policy", PlanDigest: g.Digest, GatePolicyDigest: "policy-sha", ArtifactID: "artifact", RequiredProof: "test", JudgeProofDigest: proof, Milestone: "qualified"}
		pin.QualificationDigest = q.digest()
		terminal := marshal(map[string]string{"schema": "rustright.ci/1", "request_id": "request", "repo": "repo", "commit": commit, "tree": tree, "target": "linux", "route": "gate", "plan_digest": g.Digest, "policy_digest": "policy-sha", "artifact_id": "artifact", "required_proof": "test", "test_digest": proof, "status": "pass", "build_digest": strings.Repeat("a", 64)})
		r := gatecompletion.Receipt{ReceiptID: "receipt", RequestID: "request", Repository: "repo", Route: "gate", SourceRevision: commit, SourceTree: tree, Target: "linux", PlanDigest: g.Digest, PolicyDigest: "policy-sha", ArtifactID: "artifact", ProofDigest: proof, RawReceiptSHA256: Digest(terminal), Status: "pass", Digest: "fixture-not-store"}
		pinRaw := marshal(pin)
		out, err := verifyContractGoReceipt(r, terminal, gr, pinRaw, rawDoc, logRaw, jobRaw, Digest(pinRaw), q)
		if want {
			if err != nil || out.Status != "log-correlation-diagnostic-hold" || out.CaseCount != 1 {
				t.Fatalf("diagnostic %v %v", out, err)
			}
		} else if err == nil {
			t.Fatal("accepted invalid per-case proof")
		}
		if _, err := verifyContractGoReceipt(r, terminal, gr, pinRaw, append(rawDoc, ' '), logRaw, jobRaw, Digest(pinRaw), q); err == nil {
			t.Fatal("changed stored bytes accepted")
		}
		if want {
			spec := ContractGoProofSpec{ParserSHA: pin.ParserSHA, Schema: "legion.contract.go-proof-spec/1", GraphDigest: pin.GraphDigest, ApprovalSHA: pin.ApprovalSHA, OrderID: pin.OrderID, Workspace: pin.Workspace, Step: pin.Step, StepKey: pin.StepKey, Platform: pin.Platform, Command: pin.Command, CommandSHA: pin.CommandSHA, Cases: pin.Cases}
			specRaw := marshal(spec)
			q.ProofSpecDigest = Digest(specRaw)
			q.JudgeProofDigest = ""
			pin.QualificationDigest = q.digest()
			pinRaw = marshal(pin)
			var native map[string]any
			if err := json.Unmarshal(terminal, &native); err != nil {
				t.Fatal(err)
			}
			native["schema"] = "rustright.gate.qualified-output/1"
			native["status"] = "unknown"
			native["route"] = "build"
			native["approved_proof_spec_digest"] = q.ProofSpecDigest
			native["observed_result_digest"] = "sha256:" + proof
			native["proof_digest"] = "sha256:" + proof
			r.Status = "unknown"
			r.Route = "build"
			r.ProofDigest = "sha256:" + proof
			terminal = marshal(native)
			r.RawReceiptSHA256 = Digest(terminal)
			got, err := verifyContractGoReceiptMode(r, terminal, gr, pinRaw, rawDoc, logRaw, jobRaw, Digest(pinRaw), q, specRaw)
			if err != nil || got.Status != "observed-named-go-review-diagnostic-hold" || got.CaseCount != 1 {
				t.Fatalf("observed proof must stay diagnostic HOLD: %v %v", got, err)
			}
			assertObservedReviewSettlementFixture(t, q, r, terminal, gr, specRaw, pin, rawDoc, logRaw, jobRaw)
			if _, err = verifyContractGoReceipt(r, terminal, gr, pinRaw, rawDoc, logRaw, jobRaw, Digest(pinRaw), q); err == nil {
				t.Fatal("observed proof crossed legacy route")
			}
			modified := spec
			modified.StepKey = "different"
			if _, err = verifyContractGoReceiptMode(r, terminal, gr, pinRaw, rawDoc, logRaw, jobRaw, Digest(pinRaw), q, marshal(modified)); err == nil {
				t.Fatal("changed proof spec accepted")
			}
			r.Status = "pass"
			if _, err = verifyContractGoReceiptMode(r, terminal, gr, pinRaw, rawDoc, logRaw, jobRaw, Digest(pinRaw), q, specRaw); err == nil {
				t.Fatal("spec-only observation admitted as qualified pass")
			}
		}

	}
	outcomes := func(obs GoTestExecution) any {
		return []map[string]any{{"workspace": "root", "name": "test:1", "key": "step-key", "status": "pass", "log": "gate/jobs/20270102123456789012-abcdef/01-test-1.log", "seconds": 0.01, "go_test_execution": obs}}
	}
	prove(outcomes(x), pin, true)
	// Every edited document is rehashed and rebound above; these failures are
	// schema failures, not merely rejected stale digests.
	for _, field := range []string{"build_digest", "commit", "tree", "status"} {
		mutateDocument = func(doc map[string]any) { delete(doc, field) }
		prove(outcomes(x), pin, false)
	}
	for _, field := range []string{"pass", "fail", "total"} {
		mutateDocument = func(doc map[string]any) { delete(doc["counts"].(map[string]int), field) }
		prove(outcomes(x), pin, false)
		mutateDocument = func(doc map[string]any) {
			previous := doc["counts"].(map[string]int)
			next := map[string]any{"pass": previous["pass"], "fail": previous["fail"], "total": previous["total"]}
			next[field] = nil
			doc["counts"] = next
		}
		prove(outcomes(x), pin, false)
	}
	mutateDocument = func(doc map[string]any) { delete(doc["outcomes"].([]map[string]any)[0], "seconds") }
	prove(outcomes(x), pin, false)
	mutateDocument = func(doc map[string]any) { doc["outcomes"].([]map[string]any)[0]["seconds"] = nil }
	prove(outcomes(x), pin, false)
	mutateDocument = nil
	exitCode = 1
	prove(outcomes(x), pin, false)
	exitCode = 0
	prove([]map[string]any{{"status": "pass"}}, pin, false)
	for _, mutate := range []func(*GoTestExecution){
		func(v *GoTestExecution) { v.Cases[0].Status = "skip" },
		func(v *GoTestExecution) { v.Cases[0].Status = "fail" },
		func(v *GoTestExecution) { v.Cases[0].Run = false },
		func(v *GoTestExecution) { v.Cases[0].Package = "other" },
		func(v *GoTestExecution) { v.Cases = append(v.Cases, v.Cases[0]) },
		func(v *GoTestExecution) { v.Cases = nil },
		func(v *GoTestExecution) { v.Tree = "other" },
		func(v *GoTestExecution) { v.LogSHA = strings.Repeat("f", 64) },
		func(v *GoTestExecution) { v.CommandSHA = strings.Repeat("f", 64) },
		func(v *GoTestExecution) { v.Status = "cached" },
	} {
		v := x
		v.Cases = append([]GoTestExecutionCase(nil), x.Cases...)
		mutate(&v)
		prove(outcomes(v), pin, false)
	}
	saved := logRaw
	for _, status := range []string{"pass", "skip"} {
		// Rebind the actual event log and sidecar so only child status differs.
		child := GoTestExecutionCase{Package: "example/proof", Test: "TestReal/row", Status: status, Run: true}
		events := ""
		for _, action := range []string{"run", status} {
			events += string(marshal(map[string]string{"Package": child.Package, "Test": child.Test, "Action": action})) + "\n"
		}
		terminal := `{"Action":"pass","Package":"example/proof","Test":"TestReal"`
		logRaw = []byte(strings.Replace(string(saved), terminal, events+terminal, 1))
		manifest := x
		manifest.Cases = []GoTestExecutionCase{x.Cases[0], child}
		manifest.LogSHA = strings.TrimPrefix(Digest(logRaw), "sha256:")
		childPin := pin
		childPin.LogSHA = manifest.LogSHA
		prove(outcomes(manifest), childPin, status == "pass")
	}
	logRaw = []byte("$ " + command + "\nfixture only\n")
	falseManifest := x
	falseManifest.LogSHA = strings.TrimPrefix(Digest(logRaw), "sha256:")
	falsePin := pin
	falsePin.LogSHA = falseManifest.LogSHA
	prove(outcomes(falseManifest), falsePin, false)
	logRaw = saved
	wrongParser := pin
	wrongParser.ParserSHA = strings.Repeat("0", 64)
	prove(outcomes(x), wrongParser, false)
	wrong := pin
	wrong.Cases = append([]ContractGoExpectedCase(nil), pin.Cases...)
	wrong.Cases[0].FileSHA = "sha256:" + strings.Repeat("0", 64)
	prove(outcomes(x), wrong, false)
}

func TestContractGoR3NativeFramingHierarchy(t *testing.T) {
	cmd := "go test -json -count=1 example/proof"
	start := `{"Action":"start","Package":"example/proof"}` + "\n"
	run := `{"Action":"run","Package":"example/proof","Test":"TestReal"}` + "\n"
	child := `{"Action":"run","Package":"example/proof","Test":"TestReal/child"}` + "\n"
	childDone := `{"Action":"pass","Package":"example/proof","Test":"TestReal/child"}` + "\n"
	done := `{"Action":"pass","Package":"example/proof","Test":"TestReal"}` + "\n"
	end := `{"Action":"pass","Package":"example/proof"}` + "\n"
	frame := `{"Action":"output","Package":"example/proof","Test":"TestReal","Output":"frame","OutputType":"frame"}` + "\n"
	for _, tc := range []struct {
		body string
		ok   bool
	}{
		{run + frame + child + childDone + done, true},
		{child + childDone, false},
		{run + child + done + childDone, false},
		{run + done + child + childDone, false},
		{run + strings.Replace(frame, `"OutputType":"frame"`, `"OutputType":"unknown"`, 1) + done, false},
	} {
		_, ok := contractGoExecutionCases([]byte("$ "+cmd+"\n"+start+tc.body+end), cmd, 0)
		if ok != tc.ok {
			t.Fatalf("hierarchy/framing mismatch: %q", tc.body)
		}
	}
}
