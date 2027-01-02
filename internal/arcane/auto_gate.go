package arcane

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Orthic-Labs/legion/internal/gatecompletion"
)

// QualificationContract is the named, immutable contract that permits one
// authoritative Gate result to settle one delegated Delivery check. A Gate
// notification or a bare status has no qualification authority.
type QualificationContract struct {
	Name               string `json:"name"`
	Repository         string `json:"repository"`
	Commit             string `json:"commit"`
	Tree               string `json:"tree"`
	Target             string `json:"target"`
	Policy             string `json:"policy"`
	PlanDigest         string `json:"planDigest"`
	GatePolicyDigest   string `json:"gatePolicyDigest"`
	ArtifactID         string `json:"artifactId"`
	RequiredProof      string `json:"requiredProof"`
	JudgeProofDigest   string `json:"judgeProofDigest"`
	ProofSpecDigest    string `json:"proofSpecDigest,omitempty"`
	ReviewPrincipal    string `json:"reviewPrincipal,omitempty"`
	ReviewSession      string `json:"reviewSession,omitempty"`
	ReviewKeyID        string `json:"reviewKeyId,omitempty"`
	GateRepositoryRoot string `json:"gateRepositoryRoot,omitempty"`
	GateEvidenceHome   string `json:"gateEvidenceHome,omitempty"`
	GateOutputRef      string `json:"gateOutputRef,omitempty"`
	GateOutputStep     string `json:"gateOutputStep,omitempty"`
	Milestone          string `json:"milestone"`
}

// GateQualificationBinding fences a delegated order to one lease and one
// request. No field is inferred from an event, artifact, or notification.
type GateQualificationBinding struct {
	RequestID     string                `json:"requestId"`
	RunID         string                `json:"runId"`
	OrderID       string                `json:"orderId"`
	OrderRevision int                   `json:"orderRevision"`
	Attempt       int64                 `json:"attempt"`
	Generation    int64                 `json:"generation"`
	Milestone     string                `json:"milestone"`
	Contract      QualificationContract `json:"contract"`
}

type gateBindingRecord struct {
	GateQualificationBinding
	ContractDigest string
}

const gateBindingSchema = "arcane.gate-qualification/1"

func digestGate(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func validGateBinding(b GateQualificationBinding) error {
	for name, value := range map[string]string{
		"request_id": b.RequestID, "run_id": b.RunID, "order_id": b.OrderID,
		"milestone": b.Milestone, "contract.name": b.Contract.Name,
		"contract.repository": b.Contract.Repository, "contract.commit": b.Contract.Commit,
		"contract.tree": b.Contract.Tree, "contract.target": b.Contract.Target,
		"contract.policy": b.Contract.Policy, "contract.plan_digest": b.Contract.PlanDigest,
		"contract.gate_policy_digest": b.Contract.GatePolicyDigest,
		"contract.artifact_id":        b.Contract.ArtifactID, "contract.required_proof": b.Contract.RequiredProof,
	} {
		if strings.TrimSpace(value) == "" || strings.ContainsAny(value, "\x00\r\n") {
			return fmt.Errorf("arcane: %s is required", name)
		}
	}
	if b.Contract.ProofSpecDigest != "" {
		if b.Contract.ReviewPrincipal != "" || b.Contract.ReviewSession != "" || b.Contract.ReviewKeyID != "" {
			if !gateBindingID.MatchString(b.Contract.ReviewPrincipal) || !gateBindingID.MatchString(b.Contract.ReviewSession) || !gateBindingID.MatchString(b.Contract.ReviewKeyID) {
				return errors.New("arcane: incomplete independently approved review identity")
			}
		}
		if !softwareProofDigest(b.Contract.ProofSpecDigest) || b.Contract.JudgeProofDigest != "" || b.Contract.GateOutputRef == "" || b.Contract.GateOutputStep == "" || b.Contract.GateRepositoryRoot == "" || b.Contract.GateEvidenceHome == "" {
			return errors.New("arcane: approved proof spec must be separate from future judge receipt and bound to output scope")
		}
	} else if strings.TrimSpace(b.Contract.JudgeProofDigest) == "" || strings.ContainsAny(b.Contract.JudgeProofDigest, "\x00\r\n") {
		return errors.New("arcane: missing judge-qualified proof digest")
	}
	if b.OrderRevision < 1 || b.Attempt < 1 || b.Generation < 1 {
		return errors.New("arcane: qualification binding has invalid revision or lease")
	}
	if !validMilestone(b.Milestone) || b.Contract.Milestone != b.Milestone {
		return errors.New("arcane: qualification milestone does not match contract")
	}
	return nil
}

func (c QualificationContract) digest() string {
	raw, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	digest, err := gatecompletion.QualificationContractDigest(raw)
	if err != nil {
		return ""
	}
	return digest
}

func (c *Coordinator) ensureGateBindingTable(ctx context.Context) error {
	_, err := c.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS arcane_gate_qualification_bindings (
	 request_id TEXT PRIMARY KEY, run_id TEXT NOT NULL, order_id TEXT NOT NULL,
	 order_revision INTEGER NOT NULL, attempt INTEGER NOT NULL, generation INTEGER NOT NULL,
	 milestone TEXT NOT NULL, contract_digest TEXT NOT NULL, contract_json TEXT NOT NULL,
	 created_at INTEGER NOT NULL)`)
	return err
}

// BindGateQualification validates every binding against the current run,
// lease, order and authenticated Gate request in one coordinator transaction.
// It is idempotent for the exact same binding and rejects a changed contract.
func (c *Coordinator) BindGateQualification(ctx context.Context, b GateQualificationBinding) error {
	if c == nil || c.db == nil {
		return errors.New("arcane: coordinator is closed")
	}
	if err := validGateBinding(b); err != nil {
		return err
	}
	contractDigest := b.Contract.digest()
	contractJSON, _ := json.Marshal(b.Contract)
	if _, err := gatecompletion.NewStore(c.db); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ensureGateBindingTable(ctx); err != nil {
		return err
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old gateBindingRecord
	var oldJSON string
	err = tx.QueryRowContext(ctx, `SELECT run_id,order_id,order_revision,attempt,generation,milestone,contract_digest,contract_json FROM arcane_gate_qualification_bindings WHERE request_id=?`, b.RequestID).Scan(&old.RunID, &old.OrderID, &old.OrderRevision, &old.Attempt, &old.Generation, &old.Milestone, &old.ContractDigest, &oldJSON)
	existing := err == nil
	if !existing && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var run Run
	var created, updated int64
	err = tx.QueryRowContext(ctx, `SELECT id,request_id,repo,plan_digest,plan_revision,commit_sha,tree_sha,target,mode,policy,budget_units,reserved_units,spent_units,status,epoch,created_at,updated_at FROM arcane_runs WHERE id=?`, b.RunID).Scan(&run.ID, &run.RequestID, &run.Repo, &run.PlanDigest, &run.PlanRevision, &run.Commit, &run.Tree, &run.Target, &run.Mode, &run.Policy, &run.BudgetUnits, &run.ReservedUnits, &run.SpentUnits, &run.Status, &run.Epoch, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if run.Mode == "scratch" || run.RequestID == "" || run.Repo != b.Contract.Repository || run.Commit != b.Contract.Commit || run.Tree != b.Contract.Tree || run.Target != b.Contract.Target || run.Policy != b.Contract.Policy {
		return ErrConflict
	}
	if !existing && run.PlanDigest != b.Contract.PlanDigest {
		return ErrConflict
	}
	var revision int
	var attempt, generation, leaseUntil int64
	var status, requiredMilestone, hold string
	err = tx.QueryRowContext(ctx, `SELECT revision,attempt,generation,status,required_milestone,hold,lease_until FROM arcane_orders WHERE run_id=? AND order_id=?`, b.RunID, b.OrderID).Scan(&revision, &attempt, &generation, &status, &requiredMilestone, &hold, &leaseUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if revision != b.OrderRevision || attempt != b.Attempt || generation != b.Generation || (status != "leased" && !(existing && status == "passed")) || hold != "" || requiredMilestone != b.Milestone || (status != "passed" && leaseUntil <= millis(c.now().UTC())) {
		return ErrStaleLease
	}
	var principal, session, host, repository, route, target, commit, tree, plan, policy, artifact, required string
	var authenticated int
	err = tx.QueryRowContext(ctx, `SELECT principal,session_id,host,authenticated,repository,route,target,source_revision,source_tree,plan_digest,policy_digest,artifact_id,required_proof FROM gate_completion_requests WHERE request_id=?`, b.RequestID).Scan(&principal, &session, &host, &authenticated, &repository, &route, &target, &commit, &tree, &plan, &policy, &artifact, &required)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if authenticated == 0 || repository != b.Contract.Repository || commit != b.Contract.Commit || tree != b.Contract.Tree || target != b.Contract.Target || plan != b.Contract.PlanDigest || policy != b.Contract.GatePolicyDigest || artifact != b.Contract.ArtifactID || required != b.Contract.RequiredProof {
		return ErrConflict
	}
	if b.Contract.JudgeProofDigest == "" && b.Contract.ProofSpecDigest == "" {
		return errors.New("arcane: missing judge-qualified proof digest")
	}
	if existing {
		if old.RunID != b.RunID || old.OrderID != b.OrderID || old.OrderRevision != b.OrderRevision || old.Attempt != b.Attempt || old.Generation != b.Generation || old.Milestone != b.Milestone || old.ContractDigest != contractDigest || oldJSON != string(contractJSON) {
			return ErrConflict
		}
		if status == "passed" {
			// The acknowledgement is a separate durable write. Allow an exact
			// accepted Gate receipt to be read back after run closure, but do
			// not admit new Gate evidence for an order settled by another path.
			var gateReceipt string
			if err := tx.QueryRowContext(ctx, `SELECT receipt_id FROM gate_completion_receipts WHERE request_id=?`, b.RequestID).Scan(&gateReceipt); err != nil {
				return ErrConflict
			}
			receiptID, eventID := gateQualificationIDs(b, gateReceipt)
			var accepted int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM arcane_receipts WHERE receipt_id=? AND event_id=? AND run_id=? AND order_id=? AND order_revision=? AND attempt=? AND generation=? AND result='pass' AND milestone=? AND candidate_sha=? AND commit_sha=? AND tree_sha=? AND target=? AND policy=?`, receiptID, eventID, b.RunID, b.OrderID, b.OrderRevision, b.Attempt, b.Generation, b.Milestone, b.Contract.ArtifactID, b.Contract.Commit, b.Contract.Tree, b.Contract.Target, b.Contract.Policy).Scan(&accepted); err != nil || accepted != 1 {
				return ErrConflict
			}
			return tx.Commit()
		}
		if run.Status != RunReady && run.Status != RunRunning {
			return ErrConflict
		}
		return tx.Commit()
	}
	if run.Status != RunReady && run.Status != RunRunning {
		return ErrConflict
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO arcane_gate_qualification_bindings(request_id,run_id,order_id,order_revision,attempt,generation,milestone,contract_digest,contract_json,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, b.RequestID, b.RunID, b.OrderID, b.OrderRevision, b.Attempt, b.Generation, b.Milestone, contractDigest, string(contractJSON), millis(c.now().UTC())); err != nil {
		return err
	}
	return tx.Commit()
}

// ConsumeGateQualification imports only request-derived Gate files, verifies
// the durable receipt and exact judge proof, then submits a deterministic
// Coordinator receipt. It never treats a status notification as evidence.
func (c *Coordinator) ConsumeGateQualification(ctx context.Context, b GateQualificationBinding, gateHome string) (bool, error) {
	if err := validGateBinding(b); err != nil {
		return false, err
	}
	if err := c.BindGateQualification(ctx, b); err != nil {
		return false, err
	}
	store, err := gatecompletion.NewStore(c.db)
	if err != nil {
		return false, err
	}
	imported, event, err := store.IngestGateFiles(ctx, gateHome, b.RequestID)
	if err != nil {
		return false, err
	}
	receipt, err := store.VerifiedReceipt(ctx, imported.ReceiptID)
	if err != nil {
		return false, err
	}
	// A projection can inherit routing metadata from a request. Qualification
	// additionally requires the immutable proof itself to carry these bindings.
	raw, err := gatecompletion.VerifyRawReceipt(receipt.ReceiptRef, receipt.RawReceiptSHA256)
	if err != nil {
		return false, err
	}
	var terminal map[string]any
	if json.Unmarshal(raw, &terminal) != nil {
		return false, ErrConflict
	}
	for k, want := range map[string]string{"request_id": b.RequestID, "plan_digest": b.Contract.PlanDigest, "policy_digest": b.Contract.GatePolicyDigest, "required_proof": b.Contract.RequiredProof, "artifact_id": b.Contract.ArtifactID, "target": b.Contract.Target, "repo": b.Contract.Repository, "commit": b.Contract.Commit, "tree": b.Contract.Tree, "route": receipt.Route} {
		if terminal[k] != want {
			return false, ErrConflict
		}
	}
	if b.Contract.ProofSpecDigest != "" {
		return false, fmt.Errorf("post-execution qualification HOLD: independently authenticated review of exact approved proof spec and original observed Gate receipt is not yet available")
	}
	if receipt.Status != "pass" || strings.TrimSpace(receipt.ArtifactID) == "" || receipt.ArtifactID != b.Contract.ArtifactID || receipt.ProofDigest != b.Contract.JudgeProofDigest || receipt.SourceRevision != b.Contract.Commit || receipt.SourceTree != b.Contract.Tree || receipt.Target != b.Contract.Target || receipt.PolicyDigest != b.Contract.GatePolicyDigest || receipt.PlanDigest != b.Contract.PlanDigest {
		return false, ErrConflict
	}
	evidence, _ := json.Marshal(struct {
		Schema         string                         `json:"schema"`
		Contract       QualificationContract          `json:"contract"`
		ContractDigest string                         `json:"contractDigest"`
		Receipt        gatecompletion.Receipt         `json:"receipt"`
		Event          gatecompletion.CompletionEvent `json:"event"`
	}{gateBindingSchema, b.Contract, b.Contract.digest(), receipt, event})
	proof := Digest(evidence)
	receiptID, eventID := gateQualificationIDs(b, imported.ReceiptID)
	ok, err := c.Submit(ctx, Receipt{EventID: eventID, ReceiptID: receiptID, RunID: b.RunID, OrderID: b.OrderID, OrderRevision: b.OrderRevision, Attempt: b.Attempt, Generation: b.Generation, Commit: b.Contract.Commit, Tree: b.Contract.Tree, Target: b.Contract.Target, Policy: b.Contract.Policy, Result: "pass", Milestone: b.Milestone, Candidate: receipt.ArtifactID, ProofDigest: proof, Evidence: string(evidence)})
	if err != nil || !ok {
		return ok, err
	}
	return true, store.Ack(ctx, "arcane:delivery", event.EventID)
}

func gateQualificationIDs(b GateQualificationBinding, gateReceiptID string) (string, string) {
	receiptID := "gateq-receipt-" + strings.TrimPrefix(digestGate(b.RequestID+"\x00"+gateReceiptID), "sha256:")
	eventID := "gateq-event-" + strings.TrimPrefix(digestGate(b.RequestID+"\x00"+gateReceiptID+"\x00"+b.OrderID), "sha256:")
	return receiptID, eventID
}

// HandleGateCompletion is the host event callback. It resolves the persisted
// binding, including after restart. Event contents never supply a new contract.
func (c *Coordinator) HandleGateCompletion(ctx context.Context, gateHome, requestID string) (bool, error) {
	if err := c.ensureGateBindingTable(ctx); err != nil {
		return false, err
	}
	var b GateQualificationBinding
	b.RequestID = requestID
	var raw, hash string
	err := c.db.QueryRowContext(ctx, `SELECT run_id,order_id,order_revision,attempt,generation,milestone,contract_digest,contract_json FROM arcane_gate_qualification_bindings WHERE request_id=?`, requestID).Scan(&b.RunID, &b.OrderID, &b.OrderRevision, &b.Attempt, &b.Generation, &b.Milestone, &hash, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if json.Unmarshal([]byte(raw), &b.Contract) != nil || hash != b.Contract.digest() {
		return false, ErrConflict
	}
	return c.ConsumeGateQualification(ctx, b, gateHome)
}
