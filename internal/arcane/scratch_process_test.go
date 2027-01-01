package arcane

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// The child is this test binary, not a shell or external job. Its only
// observable effect is a disposable marker and a deliberately delayed write.
func TestScratchCancelChildFixture(t *testing.T) {
	dir := os.Getenv("ARCANE_SCRATCH_CANCEL_FIXTURE")
	if dir == "" {
		return
	}
	child := exec.Command(os.Args[0], "-test.run=^TestScratchCancelGrandchildFixture$")
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	if err := os.WriteFile(filepath.Join(dir, "started"), []byte("running"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "finished"), []byte("must not happen"), 0600); err != nil {
		t.Fatal(err)
	}
}

// A descendant deliberately keeps inherited output open. An owned-process
// cancellation must stop the group/job, not merely reap the direct child.
func TestScratchCancelGrandchildFixture(t *testing.T) {
	dir := os.Getenv("ARCANE_SCRATCH_CANCEL_FIXTURE")
	if dir == "" {
		return
	}
	for i := 0; i < 500; i++ {
		if err := os.WriteFile(filepath.Join(dir, "heartbeat"), []byte(strconv.Itoa(i)), 0600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := os.WriteFile(filepath.Join(dir, "descendant-finished"), []byte("must not happen"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestScratchCancellationStopsAndSettlesOwnedAttempt(t *testing.T) {
	for _, wholeRun := range []bool{false, true} {
		name := "one order"
		if wholeRun {
			name = "whole run"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			req := testStart(testOrder("active", 1, MilestoneIntegrated), testOrder("waiting", 1, MilestoneIntegrated))
			path := filepath.Join(t.TempDir(), "delivery.db")
			c, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			r, err := c.Begin(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			operator, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer operator.Close()
			leases, err := c.Lease(ctx, r.ID, "patch:fixture", 1, time.Minute)
			if err != nil || len(leases) != 1 || leases[0].OrderID != "active" {
				t.Fatal(leases, err)
			}
			l := leases[0]
			deadline, end := context.WithTimeout(ctx, 15*time.Second)
			defer end()
			attempt, stop := c.watchPatchLease(deadline, l)
			defer stop()
			dir := t.TempDir()
			cmd := exec.CommandContext(attempt, os.Args[0], "-test.run=^TestScratchCancelChildFixture$")
			cmd.Env = append(os.Environ(), "ARCANE_SCRATCH_CANCEL_FIXTURE="+dir)
			done := make(chan error, 1)
			go func() { _, err := scratchOutput(attempt, cmd, true); done <- err }()
			until := time.Now().Add(5 * time.Second)
			for {
				if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
					if heartbeat, err := os.ReadFile(filepath.Join(dir, "heartbeat")); err == nil && len(heartbeat) > 0 {
						break
					}
				}
				if time.Now().After(until) {
					t.Fatal("owned child did not start")
				}
				select {
				case err := <-done:
					t.Fatal("child stopped before control", err)
				case <-time.After(20 * time.Millisecond):
				}
			}
			if wholeRun {
				err = operator.Cancel(ctx, r.ID)
			} else {
				err = operator.Control(ctx, r.ID, l.OrderID, "cancel")
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err == nil || errors.Is(err, errScratchCleanupUnconfirmed) {
					t.Fatal("unconfirmed termination", err)
				}
				if cmd.ProcessState == nil {
					t.Fatal("worker returned without waiting for its child")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("active command failed to stop before its own deadline")
			}
			if !errors.Is(context.Cause(attempt), errPatchCancelled) {
				t.Fatal(context.Cause(attempt))
			}
			if _, err := os.Stat(filepath.Join(dir, "finished")); !os.IsNotExist(err) {
				t.Fatal("child continued after cancellation", err)
			}
			before, err := os.ReadFile(filepath.Join(dir, "heartbeat"))
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(200 * time.Millisecond)
			after, err := os.ReadFile(filepath.Join(dir, "heartbeat"))
			if err != nil || string(after) != string(before) {
				t.Fatal("descendant continued after cancellation", string(before), string(after), err)
			}
			if _, err := os.Stat(filepath.Join(dir, "descendant-finished")); !os.IsNotExist(err) {
				t.Fatal("descendant completed after cancellation", err)
			}
			// A late pass cannot cross the cancellation fence. The returned
			// worker can retain only a non-passing exact cancellation receipt.
			if ok, err := c.Submit(ctx, testReceipt(r, l, "pass", MilestoneIntegrated, "late")); ok || err == nil {
				t.Fatal("accepted late candidate", ok, err)
			}
			rc := patchReceipt(r, r.PlanDigest, l, ScratchProof{}, errPatchCancelled)
			if ok, err := c.Submit(ctx, rc); !ok || err != nil {
				t.Fatal(ok, err)
			}
			if ok, err := c.Submit(ctx, rc); !ok || err != nil {
				t.Fatal("cancelled receipt replay", ok, err)
			}
			var state, result, candidate string
			if err := c.db.QueryRowContext(ctx, `SELECT o.status,r.result,o.candidate_sha FROM arcane_orders o JOIN arcane_receipts r ON r.run_id=o.run_id AND r.order_id=o.order_id WHERE o.run_id=? AND o.order_id=?`, r.ID, l.OrderID).Scan(&state, &result, &candidate); err != nil || state != "blocked" || result != "cancelled" || candidate != "" {
				t.Fatal(state, result, candidate, err)
			}
			if !wholeRun {
				next, err := c.Lease(ctx, r.ID, "patch:other", 1, time.Minute)
				if err != nil || len(next) != 1 || next[0].OrderID != "waiting" {
					t.Fatal("unrelated order not preserved", next, err)
				}
			} else {
				if next, err := c.Lease(ctx, r.ID, "patch:other", 1, time.Minute); len(next) != 0 || !errors.Is(err, ErrNotEligible) {
					t.Fatal("cancelled run admitted new work", next, err)
				}
			}
		})
	}
}

func TestScratchWatchDoesNotStopUnrelatedLeaseOnAmendment(t *testing.T) {
	ctx := context.Background()
	c, r := testCoordinator(t, testStart(testOrder("active", 1, MilestoneIntegrated), testOrder("other", 1, MilestoneIntegrated)))
	leases, err := c.Lease(ctx, r.ID, "patch:fixture", 1, time.Minute)
	if err != nil || len(leases) != 1 {
		t.Fatal(leases, err)
	}
	l := leases[0]
	attempt, stop := c.watchPatchLease(ctx, l)
	defer stop()
	if _, err := c.Amend(ctx, Amendment{RunID: r.ID, ExpectedRevision: 1, NewPlanDigest: "plan-2", Orders: []OrderInput{testOrder("other", 2, MilestoneIntegrated)}}); err != nil {
		t.Fatal(err)
	}
	if err := c.patchLeaseControl(ctx, l); err != nil {
		t.Fatal(err)
	}
	select {
	case <-attempt.Done():
		t.Fatal("unrelated amendment cancelled worker", context.Cause(attempt))
	case <-time.After(120 * time.Millisecond):
	}
	if _, err := c.Amend(ctx, Amendment{RunID: r.ID, ExpectedRevision: 2, NewPlanDigest: "plan-3", Orders: []OrderInput{testOrder("active", 2, MilestoneIntegrated)}}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-attempt.Done():
		if !errors.Is(context.Cause(attempt), ErrStaleLease) {
			t.Fatal(context.Cause(attempt))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("superseded lease was not stopped")
	}
}
