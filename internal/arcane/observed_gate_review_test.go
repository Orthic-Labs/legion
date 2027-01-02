package arcane

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/gatecompletion"
)

// Deterministic fixture key is test-only; no production key provisioning.
func TestIndependentObservedReviewSignatureAndScope(t *testing.T) {
	oldP, oldS, oldK, oldPub := gateReviewPrincipal, gateReviewSession, gateReviewKeyID, gateReviewPublicKeyHex
	t.Cleanup(func() {
		gateReviewPrincipal, gateReviewSession, gateReviewKeyID, gateReviewPublicKeyHex = oldP, oldS, oldK, oldPub
	})
	private := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	pub := private.Public().(ed25519.PublicKey)
	gateReviewPrincipal, gateReviewSession, gateReviewKeyID, gateReviewPublicKeyHex = "reviewer", "review-session", "review-key", hex.EncodeToString(pub)
	sha := "sha256:" + strings.Repeat("a", 64)
	now := time.Now().UTC()
	commit, tree := strings.Repeat("a", 40), strings.Repeat("b", 40)
	q := QualificationContract{Name: "software-test", Repository: "repo", Commit: commit, Tree: tree, Target: "windows", Policy: "policy", PlanDigest: sha, GatePolicyDigest: sha, RequiredProof: "named-go-test", ArtifactID: "artifact", ProofSpecDigest: sha, ReviewPrincipal: gateReviewPrincipal, ReviewSession: gateReviewSession, ReviewKeyID: gateReviewKeyID, Milestone: MilestoneQualified}
	b := GateQualificationBinding{RequestID: "request", RunID: "run", OrderID: "order", OrderRevision: 1, Attempt: 1, Generation: 1, Milestone: MilestoneQualified, Contract: q}
	req := gatecompletion.Request{RequestID: b.RequestID, Route: "build", Origin: gatecompletion.Origin{Principal: "worker", SessionID: "worker-session", Authenticated: true}}
	g := gatecompletion.Receipt{ReceiptID: "receipt", RequestID: b.RequestID, Route: "build", Repository: q.Repository, SourceRevision: q.Commit, SourceTree: q.Tree, Target: q.Target, ArtifactID: q.ArtifactID, PlanDigest: q.PlanDigest, PolicyDigest: q.GatePolicyDigest, Status: "unknown", Digest: sha, RawReceiptSHA256: strings.Repeat("b", 64), ProofDigest: sha, IssuedAt: now.Add(-time.Second)}
	d := ContractGoDiagnostic{Status: "observed-named-go-review-diagnostic-hold", GraphDigest: q.PlanDigest, ReceiptDigest: g.Digest, RawReceiptSHA: g.RawReceiptSHA256, PinSHA: sha, CaseCount: 1}
	body := IndependentGateReview{Schema: IndependentGateReviewSchema, ReviewID: "review", Principal: gateReviewPrincipal, Session: gateReviewSession, KeyID: gateReviewKeyID, RequestID: b.RequestID, RunID: b.RunID, OrderID: b.OrderID, OrderRevision: b.OrderRevision, Attempt: b.Attempt, Generation: b.Generation, QualificationDigest: q.digest(), ProofSpecDigest: q.ProofSpecDigest, GateReceiptID: g.ReceiptID, GateReceiptDigest: g.Digest, GateRawReceiptSHA: g.RawReceiptSHA256, ObservedResultDigest: g.ProofDigest, GraphDigest: q.PlanDigest, PinSHA: d.PinSHA, DiagnosticDigest: digestGate(d), Repository: q.Repository, Commit: q.Commit, Tree: q.Tree, Target: q.Target, ArtifactID: q.ArtifactID, Verdict: "pass", ReviewedAt: now}
	sign := func(body IndependentGateReview) SignedGateReview {
		m, err := reviewBodyBytes(body)
		if err != nil {
			t.Fatal(err)
		}
		return SignedGateReview{body, hex.EncodeToString(ed25519.Sign(private, m))}
	}
	r := sign(body)
	if err := verifyIndependentGateReview(r, b, req, g, d, now); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*IndependentGateReview){func(x *IndependentGateReview) { x.ProofSpecDigest = "other" }, func(x *IndependentGateReview) { x.ObservedResultDigest = "other" }, func(x *IndependentGateReview) { x.GateRawReceiptSHA = "other" }, func(x *IndependentGateReview) { x.Generation++ }, func(x *IndependentGateReview) { x.DiagnosticDigest = "other" }, func(x *IndependentGateReview) { x.Verdict = "fail" }} {
		x := body
		mutate(&x)
		if verifyIndependentGateReview(sign(x), b, req, g, d, now) == nil {
			t.Fatal("wrong signed binding accepted")
		}
	}
	r.Signature = strings.Repeat("0", 128)
	if verifyIndependentGateReview(r, b, req, g, d, now) == nil {
		t.Fatal("unverified signature accepted")
	}
	req.Origin.Principal = gateReviewPrincipal
	if verifyIndependentGateReview(sign(body), b, req, g, d, now) == nil {
		t.Fatal("worker self-review accepted")
	}
	req.Origin.Principal = "worker"
	gateReviewPublicKeyHex = ""
	if verifyIndependentGateReview(sign(body), b, req, g, d, now) == nil {
		t.Fatal("unprovisioned issuer accepted")
	}
}

// Synthetic accepted-observation fixture exercises the existing coordinator
// receipt/lease/ack mechanism without invoking Gate or a real signer. No
// test key is generated until this source fixture is actually run.
func assertObservedReviewSettlementFixture(t *testing.T, q QualificationContract, g gatecompletion.Receipt, terminal, graphRaw, specRaw []byte, pin ContractGoProofPin, testRaw, logRaw, jobRaw []byte) {
	t.Helper()
	ctx := context.Background()
	c, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	oldP, oldS, oldK, oldPub := gateReviewPrincipal, gateReviewSession, gateReviewKeyID, gateReviewPublicKeyHex
	defer func() {
		gateReviewPrincipal, gateReviewSession, gateReviewKeyID, gateReviewPublicKeyHex = oldP, oldS, oldK, oldPub
	}()
	private := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	gateReviewPrincipal, gateReviewSession, gateReviewKeyID, gateReviewPublicKeyHex = "reviewer", "review-session", "key", hex.EncodeToString(private.Public().(ed25519.PublicKey))
	q.ReviewPrincipal, q.ReviewSession, q.ReviewKeyID = gateReviewPrincipal, gateReviewSession, gateReviewKeyID
	q.GateRepositoryRoot = t.TempDir()
	q.GateEvidenceHome = t.TempDir()
	q.GateOutputRef = "app/program"
	q.GateOutputStep = "build:1"
	run, err := c.Begin(ctx, StartRequest{RequestID: "delivery", Repo: q.Repository, PlanDigest: q.PlanDigest, PlanRevision: 1, Commit: q.Commit, Tree: q.Tree, Target: q.Target, Mode: "hosted", Policy: q.Policy, Orders: []OrderInput{{ID: pin.OrderID, Revision: 1, Goal: "qualify", Base: q.Commit, Target: q.Target, Required: "gate", Milestone: MilestoneQualified, Check: "review"}}})
	if err != nil {
		t.Fatal(err)
	}
	leases, err := c.Lease(ctx, run.ID, "fixture-worker", 1, time.Minute)
	if err != nil || len(leases) != 1 {
		t.Fatalf("lease %v %v", leases, err)
	}
	l := leases[0]
	b := GateQualificationBinding{RequestID: g.RequestID, RunID: run.ID, OrderID: l.OrderID, OrderRevision: l.OrderRevision, Attempt: l.Attempt, Generation: l.Generation, Milestone: MilestoneQualified, Contract: q}
	store, err := c.GateCompletion()
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Submit(ctx, gatecompletion.Request{RequestID: g.RequestID, Origin: gatecompletion.Origin{Principal: "worker", SessionID: "worker-session", Host: "linux", Authenticated: true}, Repository: q.Repository, Route: g.Route, Target: q.Target, SourceRevision: q.Commit, SourceTree: q.Tree, PlanDigest: q.PlanDigest, PolicyDigest: q.GatePolicyDigest, ArtifactID: q.ArtifactID, RequiredProof: q.RequiredProof})
	if err != nil {
		t.Fatal(err)
	}
	if err = c.BindGateQualification(ctx, b); err != nil {
		t.Fatal(err)
	}
	g.BuildID = "native"
	g.AttemptID = "attempt"
	g.ReceiptRef = filepath.Join(t.TempDir(), "receipt.json")
	g.IssuedAt = time.Now().UTC().Add(-time.Second)
	if err = os.WriteFile(g.ReceiptRef, terminal, 0600); err != nil {
		t.Fatal(err)
	}
	g, _, err = store.RecordTerminalVerified(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	pin.QualificationDigest = q.digest()
	pinRaw, err := json.Marshal(pin)
	if err != nil {
		t.Fatal(err)
	}
	pinSHA := Digest(pinRaw)
	diagnostic, err := VerifyObservedContractGoReceipt(ctx, store, g.ReceiptID, graphRaw, specRaw, pinRaw, testRaw, logRaw, jobRaw, pinSHA, q)
	if err != nil {
		t.Fatal(err)
	}
	body := IndependentGateReview{Schema: IndependentGateReviewSchema, ReviewID: "review", Principal: gateReviewPrincipal, Session: gateReviewSession, KeyID: gateReviewKeyID, RequestID: b.RequestID, RunID: b.RunID, OrderID: b.OrderID, OrderRevision: b.OrderRevision, Attempt: b.Attempt, Generation: b.Generation, QualificationDigest: q.digest(), ProofSpecDigest: q.ProofSpecDigest, GateReceiptID: g.ReceiptID, GateReceiptDigest: g.Digest, GateRawReceiptSHA: g.RawReceiptSHA256, ObservedResultDigest: g.ProofDigest, GraphDigest: q.PlanDigest, PinSHA: pinSHA, DiagnosticDigest: digestGate(diagnostic), Repository: q.Repository, Commit: q.Commit, Tree: q.Tree, Target: q.Target, ArtifactID: q.ArtifactID, Verdict: "pass", ReviewedAt: time.Now().UTC()}
	message, err := reviewBodyBytes(body)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := json.Marshal(SignedGateReview{body, hex.EncodeToString(ed25519.Sign(private, message))})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		ok, err := c.AcceptObservedGateReview(ctx, b.RequestID, signed, graphRaw, specRaw, pinRaw, testRaw, logRaw, jobRaw, pinSHA)
		if err != nil || !ok {
			t.Fatalf("accept/replay %v %v", ok, err)
		}
	}
	accepted, err := c.VerifiedObservedGateQualification(ctx, b.RequestID)
	if err != nil || accepted.Receipt.Result != "pass" || accepted.Gate.Status != "unknown" || accepted.Contract.ProofSpecDigest != q.ProofSpecDigest || accepted.Review.Body.ObservedResultDigest != g.ProofDigest {
		t.Fatalf("accepted distinct proof %v %v", accepted, err)
	}
	var eventPayload string
	if err = c.db.QueryRowContext(ctx, `SELECT payload FROM arcane_events WHERE event_id=?`, accepted.Receipt.EventID).Scan(&eventPayload); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", `{"result":"pass"}`} {
		if _, err = c.db.ExecContext(ctx, `UPDATE arcane_events SET payload=? WHERE event_id=?`, invalid, accepted.Receipt.EventID); err != nil {
			t.Fatal(err)
		}
		if _, err = c.VerifiedObservedGateQualification(ctx, b.RequestID); err == nil {
			t.Fatal("missing or tampered accepted event payload verified")
		}
	}
	if _, err = c.db.ExecContext(ctx, `UPDATE arcane_events SET payload=? WHERE event_id=?`, eventPayload, accepted.Receipt.EventID); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(g.ReceiptRef, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.VerifiedObservedGateQualification(ctx, b.RequestID); err == nil {
		t.Fatal("retrieved acceptance with changed original Gate receipt")
	}
}
