package arcane

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/gatecompletion"
)

const IndependentGateReviewSchema = "legion.arcane.independent-gate-review/1"
const ObservedGateReviewAcceptanceSchema = "legion.arcane.observed-gate-review-acceptance/1"

// The approved host release must pin the independently registered Review
// principal, host session, key ID and public key. No task input, environment,
// command flag or Review message may provision these pins. Empty defaults
// disable acceptance. This source neither creates keys nor dispatches Review.
var gateReviewPrincipal, gateReviewSession, gateReviewKeyID, gateReviewPublicKeyHex string

type IndependentGateReview struct {
	Schema               string    `json:"schema"`
	ReviewID             string    `json:"review_id"`
	Principal            string    `json:"principal"`
	Session              string    `json:"session"`
	KeyID                string    `json:"key_id"`
	RequestID            string    `json:"request_id"`
	RunID                string    `json:"run_id"`
	OrderID              string    `json:"order_id"`
	OrderRevision        int       `json:"order_revision"`
	Attempt              int64     `json:"attempt"`
	Generation           int64     `json:"generation"`
	QualificationDigest  string    `json:"qualification_digest"`
	ProofSpecDigest      string    `json:"proof_spec_digest"`
	GateReceiptID        string    `json:"gate_receipt_id"`
	GateReceiptDigest    string    `json:"gate_receipt_digest"`
	GateRawReceiptSHA    string    `json:"gate_raw_receipt_sha256"`
	ObservedResultDigest string    `json:"observed_result_digest"`
	GraphDigest          string    `json:"graph_digest"`
	PinSHA               string    `json:"pin_sha256"`
	DiagnosticDigest     string    `json:"diagnostic_digest"`
	Repository           string    `json:"repository"`
	Commit               string    `json:"commit"`
	Tree                 string    `json:"tree"`
	Target               string    `json:"target"`
	ArtifactID           string    `json:"artifact_id"`
	Verdict              string    `json:"verdict"`
	ReviewedAt           time.Time `json:"reviewed_at"`
}
type SignedGateReview struct {
	Body      IndependentGateReview `json:"body"`
	Signature string                `json:"signature"`
}
type observedGateReviewEvidence struct {
	Schema     string                 `json:"schema"`
	Contract   QualificationContract  `json:"contract"`
	Gate       gatecompletion.Receipt `json:"gate"`
	Review     SignedGateReview       `json:"review"`
	Diagnostic ContractGoDiagnostic   `json:"diagnostic"`
}
type AcceptedObservedQualification struct {
	Receipt    Receipt                `json:"receipt"`
	Gate       gatecompletion.Receipt `json:"gate"`
	Contract   QualificationContract  `json:"contract"`
	Review     SignedGateReview       `json:"review"`
	Diagnostic ContractGoDiagnostic   `json:"diagnostic"`
}
type observedReviewFence struct{ RequestID, ContractDigest string }

func reviewBodyBytes(body IndependentGateReview) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return append([]byte(IndependentGateReviewSchema+"\x00"), raw...), nil
}
func verifyIndependentGateReview(review SignedGateReview, b GateQualificationBinding, req gatecompletion.Request, g gatecompletion.Receipt, d ContractGoDiagnostic, now time.Time) error {
	hold := func(why string) error { return fmt.Errorf("independent Gate review HOLD: %s", why) }
	key, err := hex.DecodeString(gateReviewPublicKeyHex)
	if err != nil || len(key) != ed25519.PublicKeySize || strings.ToLower(gateReviewPublicKeyHex) != gateReviewPublicKeyHex || gateReviewPrincipal == "" || gateReviewSession == "" || gateReviewKeyID == "" {
		return hold("registered independent Review issuer unavailable")
	}
	q := b.Contract
	x := review.Body
	if q.ProofSpecDigest == "" || q.JudgeProofDigest != "" || q.ReviewPrincipal != gateReviewPrincipal || q.ReviewSession != gateReviewSession || q.ReviewKeyID != gateReviewKeyID || x.Principal != gateReviewPrincipal || x.Session != gateReviewSession || x.KeyID != gateReviewKeyID || !req.Origin.Authenticated || req.Route != "build" || g.Route != req.Route || x.Principal == req.Origin.Principal || x.Session == req.Origin.SessionID {
		return hold("issuer not independently authorized for this qualification")
	}
	if x.Schema != IndependentGateReviewSchema || !gateBindingID.MatchString(x.ReviewID) || x.RequestID != b.RequestID || x.RunID != b.RunID || x.OrderID != b.OrderID || x.OrderRevision != b.OrderRevision || x.Attempt != b.Attempt || x.Generation != b.Generation || x.QualificationDigest != q.digest() || x.ProofSpecDigest != q.ProofSpecDigest || x.GateReceiptID != g.ReceiptID || x.GateReceiptDigest != g.Digest || x.GateRawReceiptSHA != g.RawReceiptSHA256 || x.ObservedResultDigest != g.ProofDigest || x.GraphDigest != q.PlanDigest || x.PinSHA != d.PinSHA || x.DiagnosticDigest != digestGate(d) || x.Repository != q.Repository || x.Commit != q.Commit || x.Tree != q.Tree || x.Target != q.Target || x.ArtifactID != q.ArtifactID || x.Verdict != "pass" {
		return hold("Review receipt identity or verdict mismatch")
	}
	if g.Status != "unknown" || g.RequestID != b.RequestID || g.Repository != q.Repository || g.SourceRevision != q.Commit || g.SourceTree != q.Tree || g.Target != q.Target || g.ArtifactID != q.ArtifactID || g.PlanDigest != q.PlanDigest || g.PolicyDigest != q.GatePolicyDigest || !softwareProofDigest(g.ProofDigest) || d.Status != "observed-named-go-review-diagnostic-hold" || d.GraphDigest != q.PlanDigest || d.ReceiptDigest != g.Digest || d.RawReceiptSHA != g.RawReceiptSHA256 || !softwareProofDigest(d.PinSHA) || d.CaseCount < 1 {
		return hold("native diagnostic does not match observed receipt")
	}
	if x.ReviewedAt.IsZero() || g.IssuedAt.IsZero() || x.ReviewedAt.Before(g.IssuedAt) || x.ReviewedAt.After(now) {
		return hold("Review must follow the observed receipt")
	}
	sig, err := hex.DecodeString(review.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize || strings.ToLower(review.Signature) != review.Signature {
		return hold("invalid Review signature")
	}
	message, err := reviewBodyBytes(x)
	if err != nil || !ed25519.Verify(ed25519.PublicKey(key), message, sig) {
		return hold("Review signature does not authenticate exact decision")
	}
	return nil
}

func (c *Coordinator) observedReviewBinding(ctx context.Context, id string) (GateQualificationBinding, error) {
	b := GateQualificationBinding{RequestID: id}
	var raw, hash string
	if c == nil || c.db == nil || id == "" {
		return b, ErrNotFound
	}
	err := c.db.QueryRowContext(ctx, `SELECT run_id,order_id,order_revision,attempt,generation,milestone,contract_digest,contract_json FROM arcane_gate_qualification_bindings WHERE request_id=?`, id).Scan(&b.RunID, &b.OrderID, &b.OrderRevision, &b.Attempt, &b.Generation, &b.Milestone, &hash, &raw)
	if err != nil {
		return b, err
	}
	if strictProofJSON([]byte(raw), &b.Contract, false) != nil || b.Contract.digest() != hash || validGateBinding(b) != nil || !softwareProofDigest(b.Contract.ProofSpecDigest) {
		return b, ErrConflict
	}
	return b, nil
}

// AcceptObservedGateReview accepts only a separately signed review of exact
// observed named Go evidence, reverified from the original Gate receipt, graph,
// spec, test document and native job/log. The current coordinator lease is
// rechecked by the existing receipt settlement transaction. It does not start
// Review, any command or any native test.
func (c *Coordinator) AcceptObservedGateReview(ctx context.Context, requestID string, signedReviewRaw, graphRaw, specRaw, pinRaw, testDocRaw, logRaw, jobRaw []byte, pinSHA string) (bool, error) {
	b, err := c.observedReviewBinding(ctx, requestID)
	if err != nil {
		return false, err
	}
	if err = c.BindGateQualification(ctx, b); err != nil {
		return false, err
	}
	var review SignedGateReview
	if len(signedReviewRaw) > 64<<10 || strictProofJSON(signedReviewRaw, &review, false) != nil {
		return false, ErrConflict
	}
	store := &gatecompletion.Store{DB: c.db}
	g, err := store.VerifiedReceipt(ctx, review.Body.GateReceiptID)
	if err != nil {
		return false, err
	}
	req, err := store.Request(ctx, requestID)
	if err != nil {
		return false, err
	}
	diagnostic, err := VerifyObservedContractGoReceipt(ctx, store, g.ReceiptID, graphRaw, specRaw, pinRaw, testDocRaw, logRaw, jobRaw, pinSHA, b.Contract)
	if err != nil {
		return false, err
	}
	if err = verifyIndependentGateReview(review, b, req, g, diagnostic, c.now().UTC()); err != nil {
		return false, err
	}
	evidence, err := json.Marshal(observedGateReviewEvidence{ObservedGateReviewAcceptanceSchema, b.Contract, g, review, diagnostic})
	if err != nil {
		return false, err
	}
	receiptID, eventID := gateQualificationIDs(b, g.ReceiptID)
	receipt := Receipt{EventID: eventID, ReceiptID: receiptID, RunID: b.RunID, OrderID: b.OrderID, OrderRevision: b.OrderRevision, Attempt: b.Attempt, Generation: b.Generation, Commit: b.Contract.Commit, Tree: b.Contract.Tree, Target: b.Contract.Target, Policy: b.Contract.Policy, Result: "pass", Milestone: b.Milestone, Candidate: b.Contract.ArtifactID, ProofDigest: Digest(evidence), Evidence: string(evidence)}
	accepted, err := c.submitReceipt(ctx, receipt, &observedReviewFence{b.RequestID, b.Contract.digest()})
	if err != nil || !accepted {
		return accepted, err
	}
	return true, store.Ack(ctx, "arcane:delivery", g.EventID)
}

// checkObservedReviewFence prevents the ordinary public Submit path from
// settling a current persisted proof-spec qualification. A private acceptance
// call must have performed exact evidence and signed independent review checks.
// The transaction rechecks binding identity and worker fencing; there is no new
// store or worker role. Other existing receipt paths are unchanged.
func checkObservedReviewFence(ctx context.Context, tx *sql.Tx, r Receipt, review *observedReviewFence) error {
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='arcane_gate_qualification_bindings'`).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		if review != nil {
			return ErrConflict
		}
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT request_id,contract_digest,contract_json,attempt,generation FROM arcane_gate_qualification_bindings WHERE run_id=? AND order_id=? AND order_revision=?`, r.RunID, r.OrderID, r.OrderRevision)
	if err != nil {
		return err
	}
	defer rows.Close()
	count, required := 0, false
	for rows.Next() {
		var id, digest, raw string
		var attempt, generation int64
		if err = rows.Scan(&id, &digest, &raw, &attempt, &generation); err != nil {
			return err
		}
		var q QualificationContract
		if strictProofJSON([]byte(raw), &q, false) != nil || q.digest() != digest {
			return ErrConflict
		}
		if q.ProofSpecDigest == "" {
			continue
		}
		required = true
		if attempt != r.Attempt || generation != r.Generation {
			continue
		}
		count++
		if review == nil || review.RequestID != id || review.ContractDigest != digest || q.ArtifactID != r.Candidate || q.Commit != r.Commit || q.Tree != r.Tree || q.Target != r.Target || q.Policy != r.Policy {
			return ErrNotEligible
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if review != nil && count != 1 {
		return ErrConflict
	}
	if review == nil && required {
		return ErrNotEligible
	}
	if review != nil {
		if err = rows.Close(); err != nil {
			return err
		}
		var worker string
		if err = tx.QueryRowContext(ctx, `SELECT worker FROM arcane_orders WHERE run_id=? AND order_id=?`, r.RunID, r.OrderID).Scan(&worker); err != nil {
			return err
		}
		if worker == "" || worker == gateReviewPrincipal || worker == gateReviewSession {
			return ErrNotEligible
		}
	}
	return nil
}

// VerifiedObservedGateQualification re-reads the immutable accepted Arcane
// receipt and independently verifies its signed decision, original Gate raw
// receipt and bound identity. It never turns the immutable Gate observation
// into a pass. Accepted qualification is the distinct Arcane receipt.
func (c *Coordinator) VerifiedObservedGateQualification(ctx context.Context, requestID string) (AcceptedObservedQualification, error) {
	var out AcceptedObservedQualification
	b, err := c.observedReviewBinding(ctx, requestID)
	if err != nil {
		return out, err
	}
	store := &gatecompletion.Store{DB: c.db}
	var gateID string
	if err = c.db.QueryRowContext(ctx, `SELECT receipt_id FROM gate_completion_receipts WHERE request_id=?`, requestID).Scan(&gateID); err != nil {
		return out, err
	}
	g, err := store.VerifiedReceipt(ctx, gateID)
	if err != nil {
		return out, err
	}
	req, err := store.Request(ctx, requestID)
	if err != nil {
		return out, err
	}
	if _, err = gatecompletion.VerifyRawReceipt(g.ReceiptRef, g.RawReceiptSHA256); err != nil {
		return out, err
	}
	id, event := gateQualificationIDs(b, g.ReceiptID)
	var r Receipt
	var acceptedAt int64
	err = c.db.QueryRowContext(ctx, `SELECT receipt_id,event_id,run_id,order_id,order_revision,attempt,generation,commit_sha,tree_sha,target,policy,result,milestone,candidate_sha,proof_digest,evidence,created_at FROM arcane_receipts WHERE receipt_id=?`, id).Scan(&r.ReceiptID, &r.EventID, &r.RunID, &r.OrderID, &r.OrderRevision, &r.Attempt, &r.Generation, &r.Commit, &r.Tree, &r.Target, &r.Policy, &r.Result, &r.Milestone, &r.Candidate, &r.ProofDigest, &r.Evidence, &acceptedAt)
	if err != nil {
		return out, err
	}
	q := b.Contract
	if r.ReceiptID != id || r.EventID != event || r.RunID != b.RunID || r.OrderID != b.OrderID || r.OrderRevision != b.OrderRevision || r.Attempt != b.Attempt || r.Generation != b.Generation || r.Commit != q.Commit || r.Tree != q.Tree || r.Target != q.Target || r.Policy != q.Policy || r.Result != "pass" || r.Milestone != MilestoneQualified || r.Candidate != q.ArtifactID || r.ProofDigest != Digest([]byte(r.Evidence)) {
		return out, ErrConflict
	}
	var evidence observedGateReviewEvidence
	if strictProofJSON([]byte(r.Evidence), &evidence, false) != nil || evidence.Schema != ObservedGateReviewAcceptanceSchema || evidence.Contract.digest() != q.digest() || digestGate(evidence.Gate) != digestGate(g) {
		return out, ErrConflict
	}
	if err = verifyIndependentGateReview(evidence.Review, b, req, g, evidence.Diagnostic, fromMillis(acceptedAt).Add(time.Millisecond-time.Nanosecond)); err != nil {
		return out, err
	}
	var kind, payload string
	var eventReceipt Receipt
	if err = c.db.QueryRowContext(ctx, `SELECT kind,payload FROM arcane_events WHERE event_id=? AND receipt_id=? AND run_id=?`, event, id, b.RunID).Scan(&kind, &payload); err != nil || kind != "test.independent-review-accepted" || strictProofJSON([]byte(payload), &eventReceipt, false) != nil || !sameReceipt(eventReceipt, r) {
		return out, ErrConflict
	}
	return AcceptedObservedQualification{r, g, q, evidence.Review, evidence.Diagnostic}, nil
}
