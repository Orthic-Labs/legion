package arcane

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/workorder"
)

// The child has no terminal or stdin. Its only inputs are a durable run
// identity and a local state directory. A retry attaches by the same ID.
func launchSupervisor(runID, dir string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "delivery", "watch", runID, "--dir", dir)
	detachSupervisor(cmd)
	log, err := os.OpenFile(filepath.Join(dir, runID+".log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd.Stderr = log
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Wait for the process exit itself. One abrupt exit gets one reattachment.
// A reported refusal, a normal idle exit or exhausted authority ends the
// watch immediately. No timer, model, or resubmission of a request.
func (c *Coordinator) watch(ctx context.Context, id, dir string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	for n := 0; n < 2; n++ {
		r, err := c.Run(ctx, id)
		if err != nil {
			return err
		}
		if r.Mode != "scratch" {
			return ErrConflict
		}
		if r.Status != RunReady && r.Status != RunRunning && r.Status != RunCancelPending {
			return nil
		}
		cmd := exec.CommandContext(ctx, exe, "delivery", "supervise", r.ID, "--dir", dir)
		cmd.Stderr = os.Stderr
		err = cmd.Run()
		if err == nil {
			return nil
		}
		var exit *exec.ExitError
		if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() == 1 || exit.ExitCode() == 2 || n != 0 {
			return err
		}
		fmt.Fprintln(os.Stderr, "supervisor exited unexpectedly, reattaching once to", r.ID)
	}
	return ErrConflict
}

// One integration writer per run. Each successful commit is retained in
// its own scratch clone. Its evidence and the scheduling decision share
// the coordinator transaction, so a crash cannot publish half a tip.
func (c *Coordinator) drive(ctx context.Context, runID, dir string) error {
	r, err := c.Run(ctx, runID)
	if err != nil {
		return err
	}
	lock, err := acquireLandingLock(ctx, filepath.Join(dir, r.ID))
	if err != nil {
		return err
	}
	defer lock.close()
	// Holding this lock proves that the previous synchronous patch supervisor
	// has exited. Each attempt writes an isolated clone and has no other effects.
	// Foreign workers and outstanding reservations still need host reconciliation.
	if err = c.clearPatchAttempts(ctx, runID); err != nil {
		return err
	}
	if err = c.Recover(ctx, runID, time.Now()); err != nil {
		return err
	}
	for {
		r, err = c.Run(ctx, runID)
		if err != nil {
			return err
		}
		if r.Status == RunCancelPending {
			if err = c.clearPatchAttempts(ctx, runID); err != nil {
				return err
			}
			// The scratch worker is synchronous under this lock. Never release a
			// foreign reservation or claim that an unknown external effect stopped.
			_, err = c.db.ExecContext(ctx, `UPDATE arcane_runs SET status='cancelled',updated_at=? WHERE id=? AND status='cancel_pending' AND reserved_units=0 AND NOT EXISTS (SELECT 1 FROM arcane_orders WHERE run_id=? AND status IN ('leased','running','quarantined','cancel_pending'))`, millis(c.now()), runID, runID)
			return err
		}
		if r.Status != RunReady && r.Status != RunRunning {
			return nil
		}
		g, err := c.loadGraph(ctx, r.PlanDigest)
		if err != nil {
			return err
		}
		if r.Mode != "scratch" || g.Plan.Mode != r.Mode || g.Plan.Authority != r.Policy {
			return ErrConflict
		}
		host, err := os.Hostname()
		if err != nil {
			return err
		}
		if g.Plan.Host != "local" && g.Plan.Host != host {
			return fmt.Errorf("awaiting host %s", g.Plan.Host)
		}
		remaining := time.Until(r.CreatedAt.Add(time.Duration(g.Plan.Time.HardSeconds) * time.Second))
		if remaining <= 0 {
			return c.Pause(ctx, runID)
		}
		leases, err := c.Lease(ctx, runID, "patch:"+host, 1, remaining+time.Minute)
		if errors.Is(err, ErrNotEligible) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(leases) == 0 {
			verifyCtx, done := context.WithTimeout(ctx, remaining)
			err = c.verifyHead(verifyCtx, r, g)
			deadlineErr := verifyCtx.Err()
			done()
			if errors.Is(deadlineErr, context.DeadlineExceeded) {
				return c.Pause(ctx, runID)
			}
			if deadlineErr != nil {
				return deadlineErr
			}
			if err != nil {
				if errors.Is(err, ErrNotEligible) {
					return nil
				}
				return err
			}
			err = c.completeRevision(ctx, runID, g.Digest)
			if errors.Is(err, ErrNotEligible) {
				return nil
			}
			return err
		}
		l := leases[0]
		// Re-read after acquiring the lease. An unrelated amendment can race
		// selection without invalidating this order's identity.
		current, err := c.Run(ctx, runID)
		if err != nil {
			return err
		}
		if current.PlanDigest != r.PlanDigest {
			g, err = c.loadGraph(ctx, current.PlanDigest)
			if err != nil {
				return err
			}
		}
		var w workorder.Order
		for _, order := range g.Plan.Orders {
			if order.ID == l.OrderID && order.Revision == l.OrderRevision {
				w = order
			}
		}
		if w.ID == "" {
			continue
		}
		limit := min(remaining, time.Duration(min(w.Time.HardSeconds, w.Attempts.Time.HardSeconds))*time.Second)
		deadline, end := context.WithTimeout(ctx, limit)
		attempt, stop := c.watchPatchLease(deadline, l)
		proof, why := c.proveOrder(attempt, current, g, w, l, dir)
		if errors.Is(why, errScratchCleanupUnconfirmed) {
			stop()
			end()
			// Never free a mutable resource or claim a stopped worker when
			// cleanup is unconfirmed. Host reconciliation must observe it.
			_, err := c.db.ExecContext(ctx, `UPDATE arcane_orders SET status='quarantined' WHERE run_id=? AND order_id=? AND revision=? AND attempt=? AND generation=? AND status IN ('leased','running','cancel_pending','paused')`, runID, l.OrderID, l.OrderRevision, l.Attempt, l.Generation)
			return errors.Join(why, err)
		}
		if cause := context.Cause(attempt); cause != nil {
			why = cause
		}
		stop()
		end()
		// Recheck after the owned command has returned. Control may have
		// changed between the last watch tick and proof completion.
		if control := c.patchLeaseControl(ctx, l); control != nil {
			why = control
		}
		if errors.Is(why, ErrStaleLease) {
			continue
		}
		if errors.Is(why, errPatchPaused) {
			if err = c.clearPatchOrder(ctx, runID, w.ID, w.Revision, l.Generation); err != nil {
				return err
			}
			continue
		}
		receipt := patchReceipt(r, g.Digest, l, proof, why)
		_, err = c.Submit(ctx, receipt)
		if errors.Is(err, ErrStaleLease) {
			continue
		}
		if errors.Is(err, ErrNotEligible) || errors.Is(err, ErrAlreadySettled) {
			// A cancellation racing submission cannot qualify a candidate.
			// Submit only the exact returned attempt's cancellation evidence.
			if errors.Is(c.patchLeaseControl(ctx, l), errPatchCancelled) {
				_, err = c.Submit(ctx, patchReceipt(r, g.Digest, l, proof, errPatchCancelled))
			}
			if errors.Is(err, ErrNotEligible) || errors.Is(err, ErrAlreadySettled) {
				// Only this worker can attest that its bounded call has returned.
				err = c.clearPatchOrder(ctx, runID, w.ID, w.Revision, l.Generation)
			}
		}
		if err != nil {
			return err
		}
	}
}

var (
	errPatchCancelled = errors.New("scratch attempt cancelled by operator")
	errPatchPaused    = errors.New("scratch attempt paused by operator")
)

// patchLeaseControl reads only the active scratch attempt's own durable
// fence. A run-wide pause stops dispatch, not a previously admitted lease.
// An unrelated amendment does not stop otherwise unchanged work.
func (c *Coordinator) patchLeaseControl(ctx context.Context, l Lease) error {
	var mode, runStatus, orderStatus, worker string
	var revision int
	var attempt, generation, leaseUntil int64
	err := c.db.QueryRowContext(ctx, `SELECT r.mode,r.status,o.status,o.worker,o.revision,o.attempt,o.generation,o.lease_until FROM arcane_runs r JOIN arcane_orders o ON o.run_id=r.id WHERE r.id=? AND o.order_id=?`, l.RunID, l.OrderID).Scan(
		&mode, &runStatus, &orderStatus, &worker, &revision, &attempt, &generation, &leaseUntil)
	if err != nil {
		return err
	}
	if mode != "scratch" || revision != l.OrderRevision || attempt != l.Attempt || generation != l.Generation || worker != l.Worker {
		return ErrStaleLease
	}
	if runStatus == RunCancelPending || orderStatus == "cancel_pending" {
		return errPatchCancelled
	}
	if orderStatus == "paused" {
		return errPatchPaused
	}
	if (runStatus != RunReady && runStatus != RunRunning && runStatus != RunPaused) || (orderStatus != "leased" && orderStatus != "running") || leaseUntil <= millis(c.now().UTC()) {
		return ErrNotEligible
	}
	return nil
}

// A separate CLI process may change the cancellation row while the synchronous
// scratch command is active. Watch only during the bounded attempt; this is
// not a dispatcher, persistent poller, or new source of execution authority.
func (c *Coordinator) watchPatchLease(parent context.Context, l Lease) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(parent)
	done := make(chan struct{})
	// Check the recorded fence before even starting the first child.
	if err := c.patchLeaseControl(ctx, l); err != nil {
		cancel(err)
		close(done)
		return ctx, func() {}
	}
	go func() {
		defer close(done)
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		for {
			if err := c.patchLeaseControl(ctx, l); err != nil {
				cancel(err)
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return ctx, func() {
		cancel(context.Canceled)
		<-done
	}
}

func patchReceipt(r Run, graph string, l Lease, proof ScratchProof, why error) Receipt {
	outcome, reason, milestone, candidate := "pass", "", MilestoneIntegrated, proof.Candidate
	if why != nil {
		outcome, reason, milestone, candidate = "refused", why.Error(), "", ""
		switch {
		case errors.Is(why, errPatchCancelled):
			outcome = "cancelled"
		case errors.Is(why, context.DeadlineExceeded):
			outcome = "interrupted"
		}
	}
	evidence, _ := json.Marshal(struct {
		Proof         ScratchProof
		Lease         Lease
		Graph, Reason string
	}{proof, l, graph, reason})
	return Receipt{EventID: id("event"), ReceiptID: id("proof"), RunID: r.ID, OrderID: l.OrderID, OrderRevision: l.OrderRevision, Attempt: l.Attempt, Generation: l.Generation, Commit: r.Commit, Tree: r.Tree, Target: r.Target, Policy: r.Policy, Result: outcome, Milestone: milestone, Candidate: candidate, ProofDigest: Digest(evidence), Evidence: string(evidence)}
}

// clearPatchAttempts reconciles synchronous patch workers when a supervisor
// starts. A paused order remains paused and keeps its planner hold; only the
// worker lease is retired, and generation advances to fence late output.
func (c *Coordinator) clearPatchAttempts(ctx context.Context, runID string) error {
	_, err := c.db.ExecContext(ctx, `UPDATE arcane_orders SET status=CASE WHEN status='cancel_pending' THEN 'blocked' WHEN status='paused' THEN 'paused' ELSE 'ready' END,
hold=CASE WHEN status='cancel_pending' THEN 'cancelled after stop' ELSE hold END,attempt=CASE WHEN worker LIKE 'patch:%' AND status IN ('leased','paused') AND attempt>0 THEN attempt-1 ELSE attempt END,worker='',lease_until=0,generation=generation+1
WHERE run_id=? AND ((status IN ('leased','cancel_pending','paused') AND worker LIKE 'patch:%') OR (status='cancel_pending' AND worker='' AND lease_until=0))`, runID)
	return err
}

// clearPatchOrder performs same reconciliation after a patch worker returns.
// It covers paused orders because Submit intentionally refuses a receipt for
// a paused order; clearing lease state must not make that order ready.
func (c *Coordinator) clearPatchOrder(ctx context.Context, runID, orderID string, revision int, generation int64) error {
	_, err := c.db.ExecContext(ctx, `UPDATE arcane_orders SET status=CASE WHEN status='paused' THEN 'paused' ELSE 'blocked' END,hold=CASE WHEN status='cancel_pending' THEN 'cancelled after stop' ELSE hold END,attempt=CASE WHEN worker LIKE 'patch:%' AND status IN ('leased','paused') AND attempt>0 THEN attempt-1 ELSE attempt END,worker='',lease_until=0,generation=generation+1 WHERE run_id=? AND order_id=? AND revision=? AND generation=? AND status IN ('leased','cancel_pending','paused') AND (status IN ('cancel_pending','paused') OR EXISTS(SELECT 1 FROM arcane_runs WHERE id=? AND status='cancel_pending'))`, runID, orderID, revision, generation, runID)
	return err
}

func (c *Coordinator) proveOrder(ctx context.Context, r Run, g workorder.Graph, w workorder.Order, l Lease, dir string) (ScratchProof, error) {
	var empty ScratchProof
	if w.Method.Type != "patch" {
		return empty, fmt.Errorf("method %s awaits a qualified host adapter", w.Method.Type)
	}
	if l.Attempt > int64(w.Attempts.MaxAttempts) {
		return empty, errors.New("attempt limit reached")
	}
	key := strings.TrimPrefix(w.Method.InputHash, "sha256:")
	if len(key) != 64 || strings.ContainsAny(key, "/\\") {
		return empty, ErrConflict
	}
	f, err := os.Open(filepath.Join(dir, "inputs", key+".patch"))
	if err != nil {
		return empty, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, outputLimit+1))
	if err != nil {
		return empty, err
	}
	if len(data) > outputLimit || Digest(data) != "sha256:"+key {
		return empty, errors.New("method input does not match frozen digest")
	}
	repo, base := r.Repo, r.Commit
	var prior []workorder.Order
	rows, err := c.db.QueryContext(ctx, `SELECT a.order_id,a.evidence,a.proof_digest FROM arcane_receipts a JOIN arcane_orders o ON o.run_id=a.run_id AND o.order_id=a.order_id AND o.revision=a.order_revision AND o.generation=a.generation WHERE a.run_id=? AND o.status='passed' AND a.result='pass' ORDER BY a.rowid`, r.ID)
	if err != nil {
		return empty, err
	}
	defer rows.Close()
	for rows.Next() {
		var oid, raw, digest string
		if err = rows.Scan(&oid, &raw, &digest); err != nil {
			return empty, err
		}
		var saved struct{ Proof ScratchProof }
		if Digest([]byte(raw)) != digest || json.Unmarshal([]byte(raw), &saved) != nil || saved.Proof.Dir == "" || saved.Proof.Candidate == "" {
			return empty, ErrConflict
		}
		repo, base = saved.Proof.Dir, saved.Proof.Candidate
		for _, old := range g.Plan.Orders {
			if old.ID == oid {
				prior = append(prior, old)
			}
		}
	}
	if err = rows.Err(); err != nil {
		return empty, err
	}
	return ProvePatch(ctx, repo, dir, base, w, prior, data)
}

// Verify all independent checks once more on the exact persisted integration
// commit before finalizing. Never infer a combined pass from individual rows.
func (c *Coordinator) verifyHead(ctx context.Context, r Run, g workorder.Graph) error {
	var count int
	if err := c.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM arcane_orders WHERE run_id=? AND status='passed'`, r.ID).Scan(&count); err != nil {
		return err
	}
	if count != len(g.Plan.Orders) || count == 0 {
		return ErrNotEligible
	}
	var evidence, digest, candidate string
	if err := c.db.QueryRowContext(ctx, `SELECT a.evidence,a.proof_digest,o.candidate_sha FROM arcane_receipts a JOIN arcane_orders o ON o.run_id=a.run_id AND o.order_id=a.order_id AND o.revision=a.order_revision AND o.generation=a.generation WHERE a.run_id=? AND a.result='pass' ORDER BY a.rowid DESC LIMIT 1`, r.ID).Scan(&evidence, &digest, &candidate); err != nil {
		return err
	}
	var item struct{ Proof ScratchProof }
	if Digest([]byte(evidence)) != digest || json.Unmarshal([]byte(evidence), &item) != nil || item.Proof.Candidate != candidate {
		return ErrConflict
	}
	proof := item.Proof
	if proof.CombinedDigest != combinedDigest(proof.Tree, g.Plan.Orders...) {
		return ErrConflict
	}
	tip, err := gitContext(ctx, proof.Dir, "rev-parse", "HEAD")
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || tip != candidate {
		return ErrConflict
	}
	tree, err := gitContext(ctx, proof.Dir, "rev-parse", "HEAD^{tree}")
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || tree != proof.Tree {
		return ErrConflict
	}
	for _, order := range g.Plan.Orders {
		if err = verifyAcceptance(ctx, proof.Dir, tree, order); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
	current, err := c.Run(ctx, r.ID)
	if err != nil {
		return err
	}
	if current.PlanDigest != r.PlanDigest {
		return ErrConflict
	}
	return nil
}
