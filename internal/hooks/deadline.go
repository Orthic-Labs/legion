package hooks

import (
	"context"
	"fmt"
	"sync"
)

type dispatchTrackerKey struct{}

// dispatchTracker keeps stores alive until every callback started by a
// dispatch has returned, including callbacks which outlive its deadline.
type dispatchTracker struct {
	mu      sync.Mutex
	active  int
	closing bool
	cleanup func() error
	cleaned bool
	report  func(error)
}

// trackDispatch attaches callback lifetime accounting to ctx. finish runs
// cleanup synchronously when drained, otherwise the last callback runs it.
func trackDispatch(ctx context.Context) (context.Context, func(func() error)) {
	tracked, finish := trackDispatchWithCleanupReporter(ctx, nil)
	return tracked, func(cleanup func() error) { _ = finish(cleanup) }
}

func trackDispatchWithCleanupReporter(ctx context.Context, report func(error)) (context.Context, func(func() error) error) {
	if ctx == nil {
		ctx = context.Background()
	}
	t := &dispatchTracker{report: report}
	tracked := context.WithValue(ctx, dispatchTrackerKey{}, t)
	return tracked, func(cleanup func() error) error {
		t.mu.Lock()
		if t.closing {
			t.mu.Unlock()
			return nil
		}
		t.closing = true
		t.cleanup = cleanup
		ready := t.active == 0
		if ready {
			t.cleaned = true
		}
		t.mu.Unlock()
		if ready && cleanup != nil {
			return t.runCleanup(cleanup)
		}
		return nil
	}
}

func (t *dispatchTracker) runCleanup(cleanup func() error) error {
	err := cleanup()
	if err != nil && t.report != nil {
		t.report(err)
	}
	return err
}

func (t *dispatchTracker) start() func() {
	t.mu.Lock()
	if t.closing {
		t.mu.Unlock()
		return nil
	}
	t.active++
	t.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			var cleanup func() error
			t.mu.Lock()
			t.active--
			if t.active == 0 {
				if t.closing && !t.cleaned {
					t.cleaned = true
					cleanup = t.cleanup
				}
			}
			t.mu.Unlock()
			if cleanup != nil {
				_ = t.runCleanup(cleanup)
			}
		})
	}
}

func dispatchTrackerFrom(ctx context.Context) *dispatchTracker {
	if ctx == nil {
		return nil
	}
	// Keep lookup independent of request cancellation. The callback itself
	// still receives ctx, so awaitHandler can return promptly on timeout.
	tracker, _ := context.WithoutCancel(ctx).Value(dispatchTrackerKey{}).(*dispatchTracker)
	return tracker
}

// awaitHandler bounds the dispatcher's wait even when a handler ignores
// cancellation. The handler still owns cleanup. A late result cannot replace
// the fallback or block on delivery after the caller has returned.
func awaitHandler[T any](ctx context.Context, invoke func() (T, error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	type outcome struct {
		value T
		err   error
	}
	done := make(chan outcome, 1)
	finishCallback := func() {}
	if tracker := dispatchTrackerFrom(ctx); tracker != nil {
		finishCallback = tracker.start()
		if finishCallback == nil {
			return zero, context.Canceled
		}
	}
	go func() {
		var out outcome
		defer func() {
			if v := recover(); v != nil {
				out = outcome{err: fmt.Errorf("hook panic: %v", v)}
			}
			done <- out
			finishCallback()
		}()
		out.value, out.err = invoke()
	}()
	select {
	case out := <-done:
		return out.value, out.err
	case <-ctx.Done():
		// A completed decision wins a simultaneous cancellation. Never wait
		// for a callback that has not already supplied its result.
		select {
		case out := <-done:
			return out.value, out.err
		default:
			return zero, ctx.Err()
		}
	}
}
