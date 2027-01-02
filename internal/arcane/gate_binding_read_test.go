package arcane

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/gatecompletion"
)

func TestActiveGateBindingRequiresLiveApprovedScope(t *testing.T) {
	ctx := context.Background()
	c, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	d := "sha256:" + strings.Repeat("a", 64)
	commit := strings.Repeat("a", 40)
	tree := strings.Repeat("b", 40)
	contract := QualificationContract{Name: "proof", Repository: "repo", Commit: commit, Tree: tree, Target: "linux", Policy: "policy", PlanDigest: d, GatePolicyDigest: d, ArtifactID: "artifact", RequiredProof: "reviewed-software-test", ProofSpecDigest: d, GateRepositoryRoot: t.TempDir(), GateEvidenceHome: t.TempDir(), GateOutputRef: "app/program", GateOutputStep: "build:1", Milestone: MilestoneQualified}
	run, err := c.Begin(ctx, StartRequest{RequestID: "run", Repo: contract.Repository, PlanDigest: d, PlanRevision: 1, Commit: commit, Tree: tree, Target: contract.Target, Mode: "hosted", Policy: contract.Policy, Orders: []OrderInput{{ID: "check", Revision: 1, Goal: "qualify", Base: commit, Target: contract.Target, Required: "gate", Milestone: MilestoneQualified, Check: "judge"}}})
	if err != nil {
		t.Fatal(err)
	}
	leases, err := c.Lease(ctx, run.ID, "fixture", 1, time.Minute)
	if err != nil || len(leases) != 1 {
		t.Fatalf("lease %v %v", leases, err)
	}
	l := leases[0]
	binding := GateQualificationBinding{RequestID: "request", RunID: run.ID, OrderID: l.OrderID, OrderRevision: l.OrderRevision, Attempt: l.Attempt, Generation: l.Generation, Milestone: MilestoneQualified, Contract: contract}
	store, err := gatecompletion.NewStore(c.db)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Submit(ctx, gatecompletion.Request{RequestID: binding.RequestID, Origin: gatecompletion.Origin{Principal: "owner", SessionID: "session", Host: "linux", Authenticated: true}, Repository: contract.Repository, Route: "build", Target: contract.Target, SourceRevision: commit, SourceTree: tree, PlanDigest: d, PolicyDigest: d, ArtifactID: contract.ArtifactID, RequiredProof: contract.RequiredProof})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = activeGateBinding(ctx, c.db, binding.RequestID, time.Now()); err == nil {
		t.Fatal("unbound request admitted")
	}
	if err = c.BindGateQualification(ctx, binding); err != nil {
		t.Fatal(err)
	}
	forgedEvidence := "worker claim"
	forged := Receipt{ReceiptID: "forged", EventID: "forged-event", RunID: binding.RunID, OrderID: binding.OrderID, OrderRevision: binding.OrderRevision, Attempt: binding.Attempt, Generation: binding.Generation, Commit: commit, Tree: tree, Target: contract.Target, Policy: contract.Policy, Result: "pass", Milestone: MilestoneQualified, Candidate: contract.ArtifactID, Evidence: forgedEvidence, ProofDigest: Digest([]byte(forgedEvidence))}
	if ok, err := c.Submit(ctx, forged); err == nil || ok {
		t.Fatal("generic worker receipt bypassed independent Review")
	}
	got, err := activeGateBinding(ctx, c.db, binding.RequestID, time.Now())
	if err != nil || got.ProofSpecDigest != d || got.JudgeProofDigest != "" || got.OutputRef != contract.GateOutputRef {
		t.Fatalf("approved binding %v %v", got, err)
	}
	if _, err = activeGateBinding(ctx, c.db, binding.RequestID, time.Now().Add(time.Hour)); err == nil {
		t.Fatal("expired lease admitted")
	}
	changed := binding
	changed.Contract.JudgeProofDigest = d
	if err = validGateBinding(changed); err == nil {
		t.Fatal("mixed spec and judge bound")
	}
	if _, err = c.db.ExecContext(ctx, `UPDATE arcane_orders SET generation=generation+1 WHERE run_id=?`, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = activeGateBinding(ctx, c.db, binding.RequestID, time.Now()); err == nil {
		t.Fatal("stale generation admitted")
	}
	forged.Generation++
	if ok, err := c.Submit(ctx, forged); err == nil || ok {
		t.Fatal("replacement generation bypassed previously bound proof spec")
	}

}

func TestQualificationContractDigestProducerConsumerParity(t *testing.T) {
	q := QualificationContract{Name: "proof <review>", Repository: "repo", Commit: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40), Target: "linux", Policy: "policy", PlanDigest: "sha256:plan", GatePolicyDigest: "sha256:gate", ArtifactID: "app", RequiredProof: "test", JudgeProofDigest: "sha256:judge", Milestone: MilestoneQualified}
	old := digestGate(struct {
		Schema string                `json:"schema"`
		Value  QualificationContract `json:"value"`
	}{gateBindingSchema, q})
	raw, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	consumed, err := gatecompletion.QualificationContractDigest(raw)
	if err != nil || consumed != old || q.digest() != old {
		t.Fatalf("qualification digest changed: %s %s %s %v", old, consumed, q.digest(), err)
	}
}
