package arcane

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/workorder"
)

func testCoordinator(t *testing.T, req StartRequest) (*Coordinator, Run) {
	t.Helper()
	c, err := Open(t.TempDir() + "/delivery.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	run, err := c.Begin(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return c, run
}

func testOrder(id string, revision int, milestone string) OrderInput {
	return OrderInput{
		ID: id, Revision: revision, Goal: "goal-" + id, Base: "commit-1",
		Target: "scratch", Required: "proof-" + id, Milestone: milestone,
		WriteScope: []string{"internal/" + id}, Check: "check-" + id,
	}
}

func testStart(orders ...OrderInput) StartRequest {
	return StartRequest{
		RequestID: "request-935", Repo: "coderight", PlanDigest: "plan-1",
		PlanRevision: 1, Commit: "commit-1", Tree: "tree-1", Target: "scratch",
		Mode: "scratch", Policy: "policy-1", BudgetUnits: 10, Orders: orders,
	}
}

func testReceipt(run Run, lease Lease, result, milestone, candidate string) Receipt {
	evidence := "evidence-" + candidate
	return Receipt{
		EventID:   "event-" + lease.OrderID + "-" + candidate,
		ReceiptID: "receipt-" + lease.OrderID + "-" + candidate,
		RunID:     run.ID, OrderID: lease.OrderID, OrderRevision: lease.OrderRevision,
		Attempt: lease.Attempt, Generation: lease.Generation, Commit: run.Commit,
		Tree: run.Tree, Target: run.Target, Policy: run.Policy, Result: result,
		Milestone: milestone, Candidate: candidate, ProofDigest: Digest([]byte(evidence)), Evidence: evidence,
	}
}

func leaseByID(t *testing.T, leases []Lease, id string) Lease {
	t.Helper()
	for _, lease := range leases {
		if lease.OrderID == id {
			return lease
		}
	}
	t.Fatalf("missing lease %s", id)
	return Lease{}
}

// #935 is amended twice while #895 remains leased and untouched. Its exact
// qualified proof is the only event allowed to release #888 and #936.
func TestCoordinator935AmendmentAndMilestoneAdmission(t *testing.T) {
	c, run := testCoordinator(t, testStart(testOrder("935", 1, MilestoneQualified), testOrder("895", 1, MilestoneIntegrated)))
	ctx := context.Background()
	leases, err := c.Lease(ctx, run.ID, "worker-1", 2, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	old935 := leaseByID(t, leases, "935")
	old895 := leaseByID(t, leases, "895")

	first, err := c.Amend(ctx, Amendment{
		RunID: run.ID, ExpectedRevision: 1, NewPlanDigest: "plan-2",
		Orders: []OrderInput{testOrder("935", 2, MilestoneQualified), testOrder("936", 1, MilestoneIntegrated)},
		Edges:  []EdgeInput{{UpstreamID: "935", UpstreamRevision: 2, DownstreamID: "936", DownstreamRevision: 1, Milestone: MilestoneQualified}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.PlanRevision != 2 {
		t.Fatalf("first amendment revision = %d", first.PlanRevision)
	}
	if _, err = c.Submit(ctx, testReceipt(run, old935, "pass", MilestoneQualified, "old-935")); !errors.Is(err, ErrStaleLease) {
		t.Fatalf("stale pre-amend receipt error = %v", err)
	}

	second, err := c.Amend(ctx, Amendment{
		RunID: run.ID, ExpectedRevision: 2, NewPlanDigest: "plan-3",
		Orders: []OrderInput{testOrder("888", 1, MilestoneIntegrated)},
		Edges:  []EdgeInput{{UpstreamID: "935", UpstreamRevision: 2, DownstreamID: "888", DownstreamRevision: 1, Milestone: MilestoneQualified}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.PlanRevision != 3 {
		t.Fatalf("second amendment revision = %d", second.PlanRevision)
	}
	// Unchanged #895 keeps its original individual revision and lease.
	if ok, err := c.Submit(ctx, testReceipt(run, old895, "pass", MilestoneIntegrated, "candidate-895")); err != nil || !ok {
		t.Fatalf("unchanged #895 receipt: ok=%v err=%v", ok, err)
	}
	changed := testReceipt(run, old895, "pass", MilestoneIntegrated, "candidate-895")
	changed.Evidence = "changed-evidence"
	changed.ProofDigest = Digest([]byte(changed.Evidence))
	if _, err = c.Submit(ctx, changed); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed duplicate receipt error = %v", err)
	}
	if ok, err := c.Submit(ctx, testReceipt(run, old895, "pass", MilestoneIntegrated, "candidate-895")); err != nil || !ok {
		t.Fatalf("duplicate #895 receipt: ok=%v err=%v", ok, err)
	}

	ready, err := c.Lease(ctx, run.ID, "worker-2", 4, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	new935 := leaseByID(t, ready, "935")
	if len(ready) != 1 {
		t.Fatalf("before #935 proof, leased %d orders", len(ready))
	}
	if _, err = c.Submit(ctx, testReceipt(run, new935, "pass", MilestoneIntegrated, "candidate-935")); !errors.Is(err, ErrConflict) {
		t.Fatalf("wrong milestone error = %v", err)
	}
	if ok, err := c.Submit(ctx, testReceipt(run, new935, "pass", MilestoneQualified, "candidate-935")); err != nil || !ok {
		t.Fatalf("qualified #935 receipt: ok=%v err=%v", ok, err)
	}
	children, err := c.Lease(ctx, run.ID, "worker-3", 4, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(children) != 2 || leaseByID(t, children, "936").OrderRevision != 1 || leaseByID(t, children, "888").OrderRevision != 1 {
		t.Fatalf("released children = %#v", children)
	}
}

func TestCoordinatorRejectsInvalidAmendmentAtomically(t *testing.T) {
	c, run := testCoordinator(t, testStart(testOrder("935", 1, MilestoneIntegrated), testOrder("895", 1, MilestoneIntegrated)))
	ctx := context.Background()
	for name, edges := range map[string][]EdgeInput{
		"unknown": {{UpstreamID: "missing", UpstreamRevision: 1, DownstreamID: "935", DownstreamRevision: 2, Milestone: MilestoneIntegrated}},
		"cycle": {
			{UpstreamID: "935", UpstreamRevision: 2, DownstreamID: "895", DownstreamRevision: 1, Milestone: MilestoneIntegrated},
			{UpstreamID: "895", UpstreamRevision: 1, DownstreamID: "935", DownstreamRevision: 2, Milestone: MilestoneIntegrated},
		},
	} {
		_, err := c.Amend(ctx, Amendment{RunID: run.ID, ExpectedRevision: 1, NewPlanDigest: "bad-" + name, Orders: []OrderInput{testOrder("935", 2, MilestoneIntegrated)}, Edges: edges})
		if err == nil {
			t.Fatalf("%s amendment unexpectedly succeeded", name)
		}
		current, readErr := c.Run(ctx, run.ID)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if current.PlanRevision != 1 || current.PlanDigest != "plan-1" {
			t.Fatalf("%s amendment partially committed: %#v", name, current)
		}
	}
}

func TestCoordinatorExpiryCancellationAndBudgetReservations(t *testing.T) {
	c, run := testCoordinator(t, testStart(testOrder("935", 1, MilestoneIntegrated)))
	ctx := context.Background()
	if err := c.Pause(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	paused, err := c.Run(ctx, run.ID)
	if err != nil || paused.Status != RunPaused {
		t.Fatalf("pause: %#v err=%v", paused, err)
	}
	if err := c.Resume(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if err := c.Cancel(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Lease(ctx, run.ID, "worker", 1, time.Hour); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("lease after cancel error = %v", err)
	}

	// Separate run exercises atomic reservation accounting under contention.
	c2, run2 := testCoordinator(t, testStart(testOrder("budget", 1, MilestoneIntegrated)))
	var wg sync.WaitGroup
	results := make(chan bool, 2)
	for _, id := range []string{"r1", "r2"} {
		wg.Add(1)
		go func(reservation string) {
			defer wg.Done()
			ok, _ := c2.Reserve(ctx, run2.ID, reservation, "budget", 6)
			results <- ok
		}(id)
	}
	wg.Wait()
	close(results)
	var admitted int
	for ok := range results {
		if ok {
			admitted++
		}
	}
	if admitted != 1 {
		t.Fatalf("concurrent reservations admitted %d", admitted)
	}

	// Run was cancelled above, so use a fresh coordinator/run to test expiry.
	c3, run3 := testCoordinator(t, testStart(testOrder("expiring", 1, MilestoneIntegrated)))
	leaseList, err := c3.Lease(ctx, run3.ID, "worker-expiring", 1, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	oldNow := c3.now()
	c3.now = func() time.Time { return oldNow.Add(2 * time.Second) }
	if _, err = c3.Submit(ctx, testReceipt(run3, leaseList[0], "pass", MilestoneIntegrated, "candidate-expiring")); !errors.Is(err, ErrStaleLease) {
		t.Fatalf("expired receipt error = %v", err)
	}
	if err = c3.Recover(ctx, run3.ID, c3.now()); err != nil {
		t.Fatal(err)
	}
	if err = c3.Reconcile(ctx, run3.ID, leaseList[0].OrderID, "release"); err != nil {
		t.Fatal(err)
	}
}

func TestCoordinatorPreservesPlannerHoldAndUnsettledLease(t *testing.T) {
	ctx := context.Background()
	c, run := testCoordinator(t, testStart(testOrder("held", 1, MilestoneIntegrated)))
	if _, err := c.db.ExecContext(ctx, `UPDATE arcane_orders SET hold='planner hold' WHERE run_id=? AND order_id=?`, run.ID, "held"); err != nil {
		t.Fatal(err)
	}
	if err := c.Control(ctx, run.ID, "held", "pause"); err != nil {
		t.Fatal(err)
	}
	if err := c.Control(ctx, run.ID, "held", "resume"); err != nil {
		t.Fatal(err)
	}
	var status, hold string
	if err := c.db.QueryRowContext(ctx, `SELECT status,hold FROM arcane_orders WHERE run_id=? AND order_id=?`, run.ID, "held").Scan(&status, &hold); err != nil {
		t.Fatal(err)
	}
	if status != "ready" || hold != "planner hold" {
		t.Fatalf("planner hold changed during control: status=%s hold=%s", status, hold)
	}
	if leases, err := c.Lease(ctx, run.ID, "worker-held", 1, time.Hour); err != nil || len(leases) != 0 {
		t.Fatalf("planner-held order leased: leases=%v err=%v", leases, err)
	}

	c2, run2 := testCoordinator(t, testStart(testOrder("active", 1, MilestoneIntegrated)))
	leases, err := c2.Lease(ctx, run2.ID, "worker-active", 1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := c2.Control(ctx, run2.ID, "active", "pause"); err != nil {
		t.Fatal(err)
	}
	if err := c2.Control(ctx, run2.ID, "active", "resume"); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("unsettled lease resume error = %v", err)
	}
	if _, err := c2.db.ExecContext(ctx, `UPDATE arcane_orders SET lease_until=0 WHERE run_id=? AND order_id=?`, run2.ID, "active"); err != nil {
		t.Fatal(err)
	}
	if err := c2.Control(ctx, run2.ID, "active", "resume"); err != nil {
		t.Fatal(err)
	}
	if len(leases) != 1 {
		t.Fatal("expected active lease")
	}
}

func TestCoordinatorAmendDropsIncomingEdgesAndRefusesPassedOrder(t *testing.T) {
	ctx := context.Background()
	start := testStart(testOrder("parent", 1, MilestoneIntegrated), testOrder("child", 1, MilestoneIntegrated))
	start.Edges = []EdgeInput{{UpstreamID: "parent", UpstreamRevision: 1, DownstreamID: "child", DownstreamRevision: 1, Milestone: MilestoneIntegrated}}
	c, run := testCoordinator(t, start)
	leases, err := c.Lease(ctx, run.ID, "worker-parent", 1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := c.Submit(ctx, testReceipt(run, leases[0], "pass", MilestoneIntegrated, "candidate-parent")); err != nil || !ok {
		t.Fatalf("parent receipt: ok=%v err=%v", ok, err)
	}
	if _, err := c.Amend(ctx, Amendment{RunID: run.ID, ExpectedRevision: 1, NewPlanDigest: "plan-passed", Orders: []OrderInput{testOrder("parent", 2, MilestoneIntegrated)}}); !errors.Is(err, ErrNotEligible) {
		t.Fatalf("amend passed parent error = %v", err)
	}
	if _, err := c.db.ExecContext(ctx, `UPDATE arcane_orders SET candidate_sha='stale-candidate' WHERE run_id=? AND order_id=?`, run.ID, "child"); err != nil {
		t.Fatal(err)
	}
	updated, err := c.Amend(ctx, Amendment{RunID: run.ID, ExpectedRevision: 1, NewPlanDigest: "plan-drop-edge", Orders: []OrderInput{testOrder("child", 2, MilestoneIntegrated)}})
	if err != nil {
		t.Fatal(err)
	}
	if updated.PlanRevision != 2 {
		t.Fatalf("drop-edge revision = %d", updated.PlanRevision)
	}
	childLease, err := c.Lease(ctx, run.ID, "worker-child", 1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(childLease) != 1 || childLease[0].OrderID != "child" || childLease[0].Attempt != 1 || childLease[0].Generation != 1 {
		t.Fatalf("child lease after dropped edge = %#v", childLease)
	}
	var candidate string
	if err := c.db.QueryRowContext(ctx, `SELECT candidate_sha FROM arcane_orders WHERE run_id=? AND order_id=?`, run.ID, "child").Scan(&candidate); err != nil {
		t.Fatal(err)
	}
	if candidate != "" {
		t.Fatalf("stale candidate survived amendment: %q", candidate)
	}
}

func TestExplicitZeroBudgetAndReservationBinding(t *testing.T) {
	ctx := context.Background()
	in := testStart(testOrder("work", 1, MilestoneIntegrated))
	in.BudgetUnits = 0
	c, r := testCoordinator(t, in)
	if ok, err := c.Reserve(ctx, r.ID, "call", "work", 1); err == nil || ok {
		t.Fatal("zero budget authorized spend")
	}
	in.BudgetUnits = 10
	c, r = testCoordinator(t, in)
	if ok, err := c.Reserve(ctx, r.ID, "call", "work", 1); err != nil || !ok {
		t.Fatal(err)
	}
	if _, err := c.Reserve(ctx, r.ID, "call", "work", 2); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed reservation %v", err)
	}
	if ok, err := c.Reserve(ctx, r.ID, "call2", "work", 1<<63-1); err == nil || ok {
		t.Fatal("overflow bypassed budget")
	}
	if _, err := c.Amend(ctx, Amendment{RunID: r.ID, ExpectedRevision: 1, NewPlanDigest: "bad", Orders: in.Orders}); !errors.Is(err, ErrConflict) {
		t.Fatalf("same revision accepted %v", err)
	}
}

func TestCoordinatorAmendPausedOrderResetsAttemptKeepsGeneration(t *testing.T) {
	ctx := context.Background()
	order := testOrder("paused", 1, MilestoneIntegrated)
	c, run := testCoordinator(t, testStart(order))
	leases, err := c.Lease(ctx, run.ID, "patch:host", 1, time.Hour)
	if err != nil || len(leases) != 1 {
		t.Fatalf("initial lease = %#v err=%v", leases, err)
	}
	old := leases[0]
	order.Hold = "planner hold" // New revision adds a hold after the first lease.
	if err = c.Control(ctx, run.ID, order.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Amend(ctx, Amendment{RunID: run.ID, ExpectedRevision: 1, NewPlanDigest: "plan-paused", Orders: []OrderInput{func() OrderInput {
		next := testOrder(order.ID, 2, MilestoneIntegrated)
		next.Hold = order.Hold
		return next
	}()}}); err != nil {
		t.Fatal(err)
	}
	var status, hold, worker string
	var attempt, generation, leaseUntil int64
	if err = c.db.QueryRowContext(ctx, `SELECT status,hold,worker,attempt,generation,lease_until FROM arcane_orders WHERE run_id=? AND order_id=?`, run.ID, order.ID).Scan(&status, &hold, &worker, &attempt, &generation, &leaseUntil); err != nil {
		t.Fatal(err)
	}
	if status != "paused" || hold != order.Hold || worker != "" || leaseUntil != 0 || attempt != 0 || generation != old.Generation {
		t.Fatalf("amend changed paused state: status=%s hold=%s worker=%s attempt=%d generation=%d lease=%d", status, hold, worker, attempt, generation, leaseUntil)
	}
	if err = c.Control(ctx, run.ID, order.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	next, err := c.Lease(ctx, run.ID, "patch:host", 1, time.Hour)
	if err != nil || len(next) != 0 {
		t.Fatalf("planner-held resumed order leased: %#v err=%v", next, err)
	}
	if _, err = c.db.ExecContext(ctx, `UPDATE arcane_orders SET hold='' WHERE run_id=? AND order_id=?`, run.ID, order.ID); err != nil {
		t.Fatal(err)
	}
	next, err = c.Lease(ctx, run.ID, "patch:host", 1, time.Hour)
	if err != nil || len(next) != 1 || next[0].Attempt != 1 || next[0].Generation != old.Generation+1 {
		t.Fatalf("new revision lease identity: %#v err=%v", next, err)
	}
}

func TestPatchPauseReconciliationKeepsPausedHold(t *testing.T) {
	ctx := context.Background()
	order := testOrder("patch-pause", 1, MilestoneIntegrated)
	c, run := testCoordinator(t, testStart(order))
	leases, err := c.Lease(ctx, run.ID, "patch:host", 1, time.Hour)
	if err != nil || len(leases) != 1 {
		t.Fatalf("lease = %#v err=%v", leases, err)
	}
	if _, err = c.db.ExecContext(ctx, `UPDATE arcane_orders SET status='paused',worker='patch:host',hold='planner hold' WHERE run_id=? AND order_id=?`, run.ID, order.ID); err != nil {
		t.Fatal(err)
	}
	oldGeneration := leases[0].Generation
	if err = c.clearPatchAttempts(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	var status, hold, worker string
	var leaseUntil, generation int64
	if err = c.db.QueryRowContext(ctx, `SELECT status,hold,worker,lease_until,generation FROM arcane_orders WHERE run_id=? AND order_id=?`, run.ID, order.ID).Scan(&status, &hold, &worker, &leaseUntil, &generation); err != nil {
		t.Fatal(err)
	}
	if status != "paused" || hold != "planner hold" || worker != "" || leaseUntil != 0 || generation != oldGeneration+1 {
		t.Fatalf("startup reconciliation changed paused order: status=%s hold=%s worker=%s lease=%d generation=%d", status, hold, worker, leaseUntil, generation)
	}
}

func TestDescribeDoesNotClaimLeaseLiveness(t *testing.T) {
	ctx := context.Background()
	commit, tree := strings.Repeat("a", 40), strings.Repeat("b", 40)
	evidence := workorder.Evidence{Commit: commit, Tree: tree, Workspace: "fixture", Query: "query", Blueprint: "fixture", Gate: "fixture"}
	p := workorder.Plan{Batch: "batch", Revision: 1, Target: "scratch", Host: "local", Mode: "scratch", Authority: "policy", SourceCommit: commit, SourceTree: tree, EvidenceID: workorder.Digest(evidence), Requirements: []string{"req"}, Time: workorder.TimeBounds{SoftSeconds: 1, HardSeconds: 10, NoProgressSeconds: 1}, Orders: []workorder.Order{{ID: "order", Revision: 1, Goal: "goal", Scope: "scope", Base: "base", Ref: "main", Target: "scratch", Host: "local", AllowedFiles: []string{"internal/x"}, Method: workorder.Method{Type: "patch", InputHash: "sha256:" + strings.Repeat("c", 64)}, Acceptance: []workorder.Check{{ID: "check", Kind: "sha256", Target: "scratch", Command: strings.Repeat("d", 64) + " internal/x"}}, Time: workorder.TimeBounds{SoftSeconds: 1, HardSeconds: 10, NoProgressSeconds: 1}, Attempts: workorder.AttemptBounds{MaxAttempts: 1, Time: workorder.TimeBounds{SoftSeconds: 1, HardSeconds: 10, NoProgressSeconds: 1}}, Authority: "policy", Requirements: []string{"req"}, Source: []string{"internal/x"}, Writes: []string{"internal/x"}, Check: "check"}}}
	g, err := workorder.Freeze(p, evidence)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err = c.saveGraph(ctx, g); err != nil {
		t.Fatal(err)
	}
	run, err := c.Begin(ctx, StartRequest{RequestID: "status", Repo: "fixture", PlanDigest: g.Digest, PlanRevision: 1, Commit: commit, Tree: tree, Target: "scratch", Mode: "scratch", Policy: "policy", Orders: []OrderInput{testOrder("order", 1, MilestoneIntegrated)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Lease(ctx, run.ID, "patch:host", 1, time.Hour); err != nil {
		t.Fatal(err)
	}
	report, err := c.describe(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if report.Supervisor != "worker lease unexpired; liveness unknown" {
		t.Fatalf("status overclaimed liveness: %q", report.Supervisor)
	}
}

func TestPausedScratchResumeFencesOldWorkerWithoutLosingOnlyTry(t *testing.T) {
	ctx := context.Background()
	c, r := testCoordinator(t, testStart(testOrder("one", 1, MilestoneIntegrated)))
	leased, err := c.Lease(ctx, r.ID, "patch:local", 1, time.Hour)
	if err != nil || len(leased) != 1 {
		t.Fatal(leased, err)
	}
	if err = c.Control(ctx, r.ID, "one", "pause"); err != nil {
		t.Fatal(err)
	}
	if err = c.clearPatchOrder(ctx, r.ID, "one", 1, leased[0].Generation); err != nil {
		t.Fatal(err)
	}
	if err = c.Control(ctx, r.ID, "one", "resume"); err != nil {
		t.Fatal(err)
	}
	next, err := c.Lease(ctx, r.ID, "patch:local", 1, time.Hour)
	if err != nil || len(next) != 1 || next[0].Attempt != 1 || next[0].Generation <= leased[0].Generation {
		t.Fatal(next, err)
	}
	if _, err = c.Submit(ctx, testReceipt(r, leased[0], "pass", MilestoneIntegrated, "old")); !errors.Is(err, ErrStaleLease) {
		t.Fatal(err)
	}
}

func TestSecondCoordinatorCannotCloseSupersededPlan(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/two.db"
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	r, err := first.Begin(ctx, testStart(testOrder("one", 1, MilestoneIntegrated)))
	if err != nil {
		t.Fatal(err)
	}
	l, err := first.Lease(ctx, r.ID, "worker", 1, time.Hour)
	if err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
	if _, err = first.Submit(ctx, testReceipt(r, l[0], "pass", MilestoneIntegrated, "one")); err != nil {
		t.Fatal(err)
	}
	if _, err = second.Amend(ctx, Amendment{RunID: r.ID, ExpectedRevision: 1, NewPlanDigest: "two", Orders: []OrderInput{testOrder("two", 1, MilestoneIntegrated)}}); err != nil {
		t.Fatal(err)
	}
	if err = first.completeRevision(ctx, r.ID, r.PlanDigest); !errors.Is(err, ErrNotEligible) {
		t.Fatal(err)
	}
	if err = second.Cancel(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if err = first.Resume(ctx, r.ID); err == nil {
		t.Fatal("cancel lost")
	}
}

func TestCrossProcessAdmissionAndCancellation(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := dir + "/coordinator.db"
	one, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer one.Close()
	two, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer two.Close()
	r, err := one.Begin(ctx, testStart(testOrder("one", 1, MilestoneIntegrated), testOrder("two", 1, MilestoneIntegrated)))
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	got := make(chan Lease, 2)
	for _, c := range []*Coordinator{one, two} {
		go func() {
			<-start
			ls, e := c.Lease(ctx, r.ID, "patch:fixture", 1, time.Hour)
			if e != nil || len(ls) != 1 {
				t.Errorf("admission %v %v", ls, e)
				got <- Lease{}
				return
			}
			got <- ls[0]
		}()
	}
	close(start)
	a, b := <-got, <-got
	if a.OrderID == b.OrderID {
		t.Fatal("duplicate admission")
	}
	if err = one.clearPatchAttempts(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if err = two.Control(ctx, r.ID, a.OrderID, "cancel"); err != nil {
		t.Fatal(err)
	}
	if err = two.Cancel(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if err = one.drive(ctx, r.ID, dir); err != nil {
		t.Fatal(err)
	}
	if current, e := two.Run(ctx, r.ID); e != nil || current.Status != "cancelled" {
		t.Fatal(current, e)
	}
}
