package arcane

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/gatecompletion"
)

func gateFixture(t *testing.T) (*Coordinator, GateQualificationBinding, string) {
	t.Helper()
	return gateFixtureAt(t, ":memory:")
}

func gateFixtureAt(t *testing.T, path string) (*Coordinator, GateQualificationBinding, string) {
	t.Helper()
	ctx := context.Background()
	c, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	commit, tree := strings.Repeat("a", 40), strings.Repeat("b", 40)
	run, err := c.Begin(ctx, StartRequest{RequestID: "delivery-request", Repo: "fixture", PlanDigest: "sha256:plan", PlanRevision: 1, Commit: commit, Tree: tree, Target: "linux", Mode: "hosted", Policy: "arcane-policy", BudgetUnits: 0, Orders: []OrderInput{{ID: "check", Revision: 1, Goal: "qualify", Base: commit, Target: "linux", Required: "gate", Milestone: MilestoneQualified, Check: "judge"}}})
	if err != nil {
		t.Fatal(err)
	}
	leases, err := c.Lease(ctx, run.ID, "gate-worker", 1, time.Minute)
	if err != nil || len(leases) != 1 {
		t.Fatalf("lease = %+v, %v", leases, err)
	}
	l := leases[0]
	contract := QualificationContract{Name: "desktop-qualified", Repository: "fixture", Commit: commit, Tree: tree, Target: "linux", Policy: "arcane-policy", PlanDigest: "sha256:plan", GatePolicyDigest: "sha256:gate-policy", ArtifactID: "artifact-1", RequiredProof: "judge-contract", JudgeProofDigest: "sha256:judge", Milestone: MilestoneQualified}
	b := GateQualificationBinding{RequestID: "gate-request", RunID: run.ID, OrderID: l.OrderID, OrderRevision: l.OrderRevision, Attempt: l.Attempt, Generation: l.Generation, Milestone: MilestoneQualified, Contract: contract}
	store, err := gatecompletion.NewStore(c.db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Submit(ctx, gatecompletion.Request{RequestID: b.RequestID, Origin: gatecompletion.Origin{Principal: "owner", SessionID: "chat", Host: "ci", Authenticated: true}, Repository: contract.Repository, Route: "remote", Target: contract.Target, SourceRevision: contract.Commit, SourceTree: contract.Tree, PlanDigest: contract.PlanDigest, PolicyDigest: contract.GatePolicyDigest, ArtifactID: contract.ArtifactID, RequiredProof: contract.RequiredProof}); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	writeGateFixture(t, home, b)
	return c, b, home
}

func writeGateFixture(t *testing.T, home string, b GateQualificationBinding) {
	t.Helper()
	receipt := map[string]any{"schema": "rustright.ci/1", "request_id": b.RequestID, "run_id": b.RequestID, "repo": b.Contract.Repository, "commit": b.Contract.Commit, "tree": b.Contract.Tree, "route": "remote", "target": b.Contract.Target, "workflow_run_id": int64(42), "workflow_run_attempt": 1, "status": "completed", "conclusion": "success", "test_digest": b.Contract.JudgeProofDigest, "artifact_id": b.Contract.ArtifactID, "policy_digest": b.Contract.GatePolicyDigest, "plan_digest": b.Contract.PlanDigest, "required_proof": b.Contract.RequiredProof}
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	rawHash := hex.EncodeToString(sum[:])
	eventHash := sha256.Sum256([]byte(b.RequestID + "\x00" + rawHash))
	event := map[string]any{"schema": "rustright.gate.completion-event/1", "event_id": hex.EncodeToString(eventHash[:]), "request_id": b.RequestID, "status": "pass", "terminal": true, "receipt_sha256": rawHash, "repo": b.Contract.Repository, "commit": b.Contract.Commit, "tree": b.Contract.Tree, "route": "remote", "target": b.Contract.Target, "workflow_run_id": int64(42), "workflow_run_attempt": 1, "attempt_id": "42/1"}
	eventRaw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	receiptPath := filepath.Join(home, "events", "receipts", b.RequestID+".json")
	eventPath := filepath.Join(home, "events", "completion", b.RequestID+".json")
	if err := os.MkdirAll(filepath.Dir(receiptPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(eventPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(receiptPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	event["receipt_ref"] = receiptPath
	eventRaw, err = json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(eventPath, eventRaw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGateQualificationBridgeConsumesExactJudgeProofIdempotently(t *testing.T) {
	c, b, home := gateFixture(t)
	ctx := context.Background()
	if err := c.BindGateQualification(ctx, b); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.HandleGateCompletion(ctx, home, b.RequestID); err != nil || !ok {
		t.Fatalf("consume = %v, %v", ok, err)
	}
	if ok, err := c.HandleGateCompletion(ctx, home, b.RequestID); err != nil || !ok {
		t.Fatalf("repeat consume = %v, %v", ok, err)
	}
}

func TestGateQualificationBridgeRejectsForgedProofAndMissingArtifact(t *testing.T) {
	c, b, home := gateFixture(t)
	b.Contract.JudgeProofDigest = "sha256:forged"
	if _, err := c.ConsumeGateQualification(context.Background(), b, home); err == nil {
		t.Fatal("accepted binding with forged judge proof")
	}
	b.Contract.JudgeProofDigest = "sha256:judge"
	b.Contract.ArtifactID = "missing-artifact"
	if _, err := c.ConsumeGateQualification(context.Background(), b, home); err == nil {
		t.Fatal("accepted missing or mismatched artifact")
	}
	_ = c
}

func TestGateEventAcknowledgesOnlyVerifiedAutomation(t *testing.T) {
	c, b, home := gateFixture(t)
	ctx := context.Background()
	if ok, err := c.HandleGateCompletion(ctx, home, b.RequestID); !errors.Is(err, ErrNotFound) || ok {
		t.Fatalf("unbound wake: %v %v", ok, err)
	}
	if err := c.BindGateQualification(ctx, b); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.HandleGateCompletion(ctx, home, b.RequestID); !ok || err != nil {
		t.Fatal(ok, err)
	}
	s, err := gatecompletion.NewStore(c.db)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"arcane:delivery": 0, "pulse:chat": 1, "pulse:unrelated": 0} {
		ev, err := s.Events(ctx, name, 10)
		if err != nil || len(ev) != want {
			t.Fatalf("%s: %d %v", name, len(ev), err)
		}
	}
}

// A crash between accepting the completion and acknowledging it may leave the
// run closed while an exact, previously verified event is still pending.
func TestGateCompletionAcknowledgementRecoveryAfterClose(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "delivery.db")
	c, b, home := gateFixtureAt(t, path)
	if ok, err := c.ConsumeGateQualification(ctx, b, home); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := c.Complete(ctx, b.RunID); err != nil {
		t.Fatal(err)
	}
	// Model the crash gap: the acceptance is durable, independent ack is not.
	if _, err := c.db.ExecContext(ctx, `DELETE FROM gate_completion_deliveries WHERE consumer='arcane:delivery'`); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	recovered, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	store, err := gatecompletion.NewStore(recovered.db)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := store.Events(ctx, "arcane:delivery", 10)
	if err != nil || len(pending) != 1 {
		t.Fatal(pending, err)
	}
	if ok, err := recovered.HandleGateCompletion(ctx, home, b.RequestID); !ok || err != nil {
		t.Fatal(ok, err)
	}
	pending, err = store.Events(ctx, "arcane:delivery", 10)
	if err != nil || len(pending) != 0 {
		t.Fatal(pending, err)
	}
	r, err := recovered.Run(ctx, b.RunID)
	if err != nil || r.Status != RunClosed {
		t.Fatal(r, err)
	}
	var count int
	if err := recovered.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM arcane_receipts WHERE run_id=?`, b.RunID).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	b.Contract.JudgeProofDigest = "sha256:wrong"
	if ok, err := recovered.ConsumeGateQualification(ctx, b, home); ok || err == nil {
		t.Fatal("closed run accepted changed proof", ok, err)
	}
}

func TestClosedRunDoesNotImportNewGateEvidenceForOtherAcceptance(t *testing.T) {
	ctx := context.Background()
	c, b, home := gateFixture(t)
	if err := c.BindGateQualification(ctx, b); err != nil {
		t.Fatal(err)
	}
	r, err := c.Run(ctx, b.RunID)
	if err != nil {
		t.Fatal(err)
	}
	l := Lease{RunID: b.RunID, OrderID: b.OrderID, OrderRevision: b.OrderRevision, Attempt: b.Attempt, Generation: b.Generation}
	if ok, err := c.Submit(ctx, testReceipt(r, l, "pass", b.Milestone, b.Contract.ArtifactID)); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := c.Complete(ctx, b.RunID); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.HandleGateCompletion(ctx, home, b.RequestID); ok || err == nil {
		t.Fatal("closed run imported new Gate evidence", ok, err)
	}
	var count int
	if err := c.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM gate_completion_receipts WHERE request_id=?`, b.RequestID).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}
