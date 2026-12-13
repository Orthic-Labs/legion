// Package runtime provides bounded admission, priority scheduling and durable
// execution bookkeeping for Go callers.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var (
	ErrAdmissionClosed = errors.New("runtime admission is closed")
	ErrBudgetExceeded  = errors.New("runtime budget exhausted")
	ErrDeadline        = errors.New("runtime deadline exceeded")
)

type RuntimeState uint8

const (
	Running RuntimeState = iota
	Quiescing
	Stopped
)

type DrainReport struct {
	Drained, Forced int
	State           RuntimeState
}

// Admission is a linearizable gate. A lease keeps an operation counted until
// Release, including operations which outlive their caller's context.
type Admission struct {
	mu      sync.Mutex
	state   RuntimeState
	active  int
	leases  map[*Lease]struct{}
	changed chan struct{}
}

// RuntimeAdmission is retained as the descriptive name used by the Rust API.
type RuntimeAdmission = Admission
type Lease struct {
	once   sync.Once
	owner  *Admission
	ctx    context.Context
	cancel context.CancelFunc
}

func NewAdmission() *Admission {
	return &Admission{leases: make(map[*Lease]struct{}), changed: make(chan struct{})}
}
func NewRuntimeAdmission() *RuntimeAdmission { return NewAdmission() }
func (a *Admission) State() RuntimeState     { a.mu.Lock(); defer a.mu.Unlock(); return a.state }
func (a *Admission) Admit(ctx context.Context) (*Lease, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.leases == nil {
		a.leases = make(map[*Lease]struct{})
	}
	if a.state != Running {
		return nil, ErrAdmissionClosed
	}
	child, cancel := context.WithCancel(ctx)
	l := &Lease{owner: a, ctx: child, cancel: cancel}
	a.leases[l] = struct{}{}
	a.active++
	return l, nil
}
func (l *Lease) Context() context.Context { return l.ctx }
func (l *Lease) Release() {
	l.once.Do(func() {
		l.cancel()
		a := l.owner
		a.mu.Lock()
		delete(a.leases, l)
		a.active--
		close(a.changed)
		a.changed = make(chan struct{})
		a.mu.Unlock()
	})
}
func (a *Admission) Quiesce(ctx context.Context) DrainReport {
	if ctx == nil {
		ctx = context.Background()
	}
	a.mu.Lock()
	if a.state == Stopped {
		a.mu.Unlock()
		return DrainReport{State: Stopped}
	}
	a.state = Quiescing
	before := a.active
	a.mu.Unlock()
	for {
		a.mu.Lock()
		active := a.active
		ch := a.changed
		a.mu.Unlock()
		if active == 0 {
			return a.stop(before, 0)
		}
		select {
		case <-ch:
		case <-ctx.Done():
			a.mu.Lock()
			forced := a.active
			for l := range a.leases {
				l.cancel()
			}
			a.state = Stopped
			a.mu.Unlock()
			return DrainReport{Drained: before - forced, Forced: forced, State: Stopped}
		}
	}
}
func (a *Admission) stop(before, forced int) DrainReport {
	a.mu.Lock()
	a.state = Stopped
	a.mu.Unlock()
	return DrainReport{Drained: before - forced, Forced: forced, State: Stopped}
}

type Budget struct {
	MaxActiveTime, MaxCost, MaxOutput       uint64
	SpentActiveTime, SpentCost, SpentOutput uint64
}

func (b Budget) Remaining() Budget {
	return Budget{MaxActiveTime: b.MaxActiveTime - bounded(b.SpentActiveTime, b.MaxActiveTime), MaxCost: b.MaxCost - bounded(b.SpentCost, b.MaxCost), MaxOutput: b.MaxOutput - bounded(b.SpentOutput, b.MaxOutput)}
}
func bounded(v, max uint64) uint64 {
	if v > max {
		return max
	}
	return v
}
func (b *Budget) Reserve(r Budget) error {
	if r.MaxActiveTime > b.Remaining().MaxActiveTime || r.MaxCost > b.Remaining().MaxCost || r.MaxOutput > b.Remaining().MaxOutput {
		return ErrBudgetExceeded
	}
	b.SpentActiveTime += r.MaxActiveTime
	b.SpentCost += r.MaxCost
	b.SpentOutput += r.MaxOutput
	return nil
}

type Work struct {
	ID           string
	Priority     int
	Dependencies []string
	Estimate     Budget
	Run          func(context.Context) error
}
type Result struct {
	ID                string
	Err               error
	Started, Finished time.Time
}
type Scheduler struct {
	Admission    *Admission
	Journal      *Journal
	Budget       Budget
	CleanupGrace time.Duration
}

func (s *Scheduler) Run(ctx context.Context, work []Work) ([]Result, error) {
	if s.Admission == nil {
		s.Admission = NewAdmission()
	}
	if s.CleanupGrace <= 0 {
		s.CleanupGrace = 2500 * time.Millisecond
	}
	if ctx == nil {
		ctx = context.Background()
	}
	completed := map[string]bool{}
	if s.Journal != nil {
		var err error
		completed, err = s.Journal.Completed()
		if err != nil {
			return nil, err
		}
	}
	remaining := append([]Work(nil), work...)
	results := make([]Result, 0, len(work))
	sort.SliceStable(remaining, func(i, j int) bool { return remaining[i].Priority > remaining[j].Priority })
	for len(remaining) > 0 {
		idx := -1
		for i, w := range remaining {
			ready := true
			for _, d := range w.Dependencies {
				if !completed[d] {
					ready = false
				}
			}
			if ready {
				idx = i
				break
			}
		}
		if idx < 0 {
			return results, fmt.Errorf("unsatisfied work dependencies")
		}
		w := remaining[idx]
		remaining = append(remaining[:idx], remaining[idx+1:]...)
		if completed[w.ID] {
			continue
		}
		if err := s.Budget.Reserve(w.Estimate); err != nil {
			return results, err
		}
		lease, err := s.Admission.Admit(ctx)
		if err != nil {
			return results, err
		}
		started := time.Now()
		if s.Journal != nil {
			if err = s.Journal.Append("started", w.ID); err != nil {
				lease.Release()
				return results, err
			}
		}
		r := Result{ID: w.ID, Started: started}
		if w.Run == nil {
			r.Err = errors.New("work has no runner")
		} else {
			r.Err = runBounded(lease.Context(), w.Run, s.CleanupGrace, lease.Release)
		}
		r.Finished = time.Now()
		if w.Run == nil {
			lease.Release()
		}
		state := "complete"
		if r.Err != nil {
			state = "failed"
		}
		if s.Journal != nil {
			if e := s.Journal.Append("terminal", w.ID, state); e != nil && r.Err == nil {
				r.Err = e
			}
		}
		if r.Err == nil {
			completed[w.ID] = true
		}
		results = append(results, r)
		if r.Err != nil {
			return results, r.Err
		}
	}
	return results, nil
}
func runBounded(ctx context.Context, fn func(context.Context) error, grace time.Duration, onExit func()) error {
	done := make(chan error, 1)
	go func() {
		err := fn(ctx)
		// Snapshot cancellation before releasing the lease cancels its own context.
		if err == nil {
			err = workContextError(ctx)
		}
		onExit()
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case err := <-done:
			return err
		case <-timer.C:
			return workContextError(ctx)
		}
	}
}

func workContextError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrDeadline
	}
	return ctx.Err()
}
