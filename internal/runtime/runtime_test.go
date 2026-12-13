package runtime

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestJournalRecoveryAndPriority(t *testing.T) {
	dir := t.TempDir()
	j := NewJournal(filepath.Join(dir, ".legion", "runtime", "run.journal"))
	order := []string{}
	s := &Scheduler{Journal: j}
	work := []Work{{ID: "low", Priority: 1, Run: func(context.Context) error { order = append(order, "low"); return nil }}, {ID: "high", Priority: 9, Run: func(context.Context) error { order = append(order, "high"); return nil }}}
	if _, err := s.Run(context.Background(), work); err != nil {
		t.Fatal(err)
	}
	if order[0] != "high" {
		t.Fatalf("priority order %v", order)
	}
	s2 := &Scheduler{Journal: j}
	if _, err := s2.Run(context.Background(), work); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 {
		t.Fatalf("recovery reran work: %v", order)
	}
	if _, err := os.Stat(j.Path()); err != nil {
		t.Fatal(err)
	}
}

func TestJournalIgnoresOnlyTruncatedFinalRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.journal")
	if err := os.WriteFile(path, []byte(`{"Kind":"terminal","ID":"done","State":"complete"}`+"\n"+`{"Kind":"terminal","ID":"partial"`), 0600); err != nil {
		t.Fatal(err)
	}
	done, err := NewJournal(path).Completed()
	if err != nil || !done["done"] {
		t.Fatalf("recovery=%v done=%v", err, done)
	}
}
func TestAdmissionQuiesceCancelsActive(t *testing.T) {
	a := NewAdmission()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l, err := a.Admit(ctx)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan DrainReport, 1)
	go func() { done <- a.Quiesce(context.Background()) }()
	time.Sleep(time.Millisecond)
	l.Release()
	r := <-done
	if r.Forced != 0 || r.State != Stopped {
		t.Fatalf("drain %+v", r)
	}
	if _, err := a.Admit(context.Background()); err != ErrAdmissionClosed {
		t.Fatalf("admit after stop: %v", err)
	}
	a = NewAdmission()
	l, err = a.Admit(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	stop, cancelStop := context.WithCancel(context.Background())
	cancelStop()
	r = a.Quiesce(stop)
	if r.Forced != 1 || r.State != Stopped || l.Context().Err() == nil {
		t.Fatalf("forced drain %+v, context=%v", r, l.Context().Err())
	}
	l.Release()
}
func TestDeadlineAndBudget(t *testing.T) {
	s := &Scheduler{Budget: Budget{MaxCost: 1}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	_, err := s.Run(ctx, []Work{{ID: "x", Estimate: Budget{MaxCost: 2}, Run: func(context.Context) error { return nil }}})
	if err != ErrBudgetExceeded {
		t.Fatalf("budget: %v", err)
	}
	s.Budget = Budget{}
	_, err = s.Run(ctx, []Work{{ID: "x", Run: func(context.Context) error { time.Sleep(20 * time.Millisecond); return nil }}})
	if err != ErrDeadline {
		t.Fatalf("deadline: %v", err)
	}
}

func TestRunBoundedKeepsLeaseUntilDetachedWorkExits(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	exited := make(chan struct{})
	done := make(chan struct{})
	go func() {
		if err := runBounded(ctx, func(context.Context) error {
			close(started)
			<-release
			return nil
		}, time.Millisecond, func() { close(exited) }); err != context.Canceled {
			t.Errorf("runBounded error = %v", err)
		}
		close(done)
	}()
	<-started
	cancel()
	select {
	case <-exited:
		t.Fatal("lease released before detached work exited")
	case <-time.After(5 * time.Millisecond):
	}
	close(release)
	<-done
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("detached work did not release lease")
	}
}

func TestRunBoundedReleaseCannotCancelSuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := runBounded(ctx, func(context.Context) error { return nil }, time.Second, cancel); err != nil {
		t.Fatalf("release changed successful outcome: %v", err)
	}
	if ctx.Err() == nil {
		t.Fatal("work completed before release")
	}
}
