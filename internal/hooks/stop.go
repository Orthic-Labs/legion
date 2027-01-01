package hooks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// StopResult is the effect-free result reported by one stop module. Module is
// always assigned by RunStop from the plan.
type StopResult struct {
	Module      string
	Reopen      bool
	Reason      string
	Kind        string
	BPCondition any
	Why         string // Why a nudge fired.
}

// StopHandler is the injected stop-module dispatcher. It performs no effect
// itself; callers choose the implementation behind this callback.
type StopHandler func(context.Context, string, Envelope) ([]StopResult, error)

// StopArbiter is the injected final stop decision. It receives all module
// results in plan order.
type StopArbiter func(context.Context, Envelope, []StopResult) (HookResult, error)

// StopTimeoutError names a stop check that did not finish before its deadline.
// It unwraps to context.DeadlineExceeded so callers still see a timeout.
type StopTimeoutError struct {
	Check string
	Limit time.Duration
}

func (e StopTimeoutError) Error() string {
	if e.Limit > 0 {
		return fmt.Sprintf("stop check %s did not finish within %s", e.Check, e.Limit.Round(time.Millisecond))
	}
	return fmt.Sprintf("stop check %s did not finish", e.Check)
}

func (e StopTimeoutError) Unwrap() error { return context.DeadlineExceeded }

// stopReserve is the time kept outside the checks for the arbiter and for the
// one visible warning, capped so a short caller deadline still leaves a share.
const stopReserve = 2 * time.Second

// stopTimeoutWarning is the single visible notice for checks that did not
// finish. The stop is allowed, but it is unverified, not passed.
func stopTimeoutWarning(timedOut, notRun []string) string {
	var parts []string
	if len(timedOut) > 0 {
		parts = append(parts, strings.Join(timedOut, ", ")+" timed out")
	}
	if len(notRun) > 0 {
		parts = append(parts, strings.Join(notRun, ", ")+" did not run")
	}
	if len(parts) == 0 {
		return ""
	}
	return "[legion] verification did not finish: " + strings.Join(parts, "; ") +
		". This stop was allowed unverified; check the work yourself before relying on it."
}

// RunStop ports run.py's run_stop orchestration. It plans through
// PlanEnvelope, applies its timeout to every callback, collects module results
// in order, then invokes one arbiter. It never performs hook effects.
//
// The checks run under a deadline that ends before the stop's own, so a check
// that never finishes cannot also consume the time to arbitrate and warn. A
// check that did not finish yields no result (it never reopens the turn), is
// named in the returned error, and adds one warning to the merged result.
func RunStop(ctx context.Context, env Envelope, disabled string, handler StopHandler, arbiter StopArbiter) (HookResult, error) {
	result, err, _ := runStop(ctx, env, disabled, handler, arbiter)
	return result, err
}

// stopRecordWindow is the exact reserve allocated outside the stop checks.
// It is passed back to Dispatch so an early failure cannot borrow more time.
type stopRecordWindow struct {
	deadline time.Time
	reserve  time.Duration
}

func allocateStopRecordWindow(deadline, now time.Time) stopRecordWindow {
	return stopRecordWindow{deadline: deadline, reserve: max(0, min(stopReserve, deadline.Sub(now)/4))}
}

func runStop(ctx context.Context, env Envelope, disabled string, handler StopHandler, arbiter StopArbiter) (HookResult, error, stopRecordWindow) {
	if ctx == nil {
		ctx = context.Background()
	}
	plan := PlanEnvelope(env, disabled)
	runCtx := ctx
	if plan.TimeoutSeconds > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, dispatchBudget(plan.TimeoutSeconds))
		defer cancel()
	}
	checkCtx := runCtx
	var checkLimit time.Duration
	var window stopRecordWindow
	if deadline, ok := runCtx.Deadline(); ok {
		window = allocateStopRecordWindow(deadline, time.Now())
		if window.reserve > 0 {
			var cancel context.CancelFunc
			checkCtx, cancel = context.WithDeadline(runCtx, deadline.Add(-window.reserve))
			defer cancel()
			checkLimit = time.Until(deadline.Add(-window.reserve))
		}
	}

	results := make([]StopResult, 0)
	var failures []error
	var timedOut, notRun []string
	// A deadline is "did not finish", never a pass: name the check and warn.
	unfinished := func(name string, err error, started bool) error {
		if !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		if started {
			timedOut = append(timedOut, name)
		} else {
			notRun = append(notRun, name)
		}
		return StopTimeoutError{Check: name, Limit: checkLimit}
	}
	for _, name := range plan.Handlers {
		if err := checkCtx.Err(); err != nil {
			failures = append(failures, HandlerError{Name: name, Err: unfinished(name, err, false)})
			continue
		}
		if handler == nil {
			failures = append(failures, HandlerError{Name: name, Err: errors.New("missing handler callback")})
			continue
		}
		got, err := timed(checkCtx, name, func() ([]StopResult, error) { return handler(checkCtx, name, env) }, stopAnswer)
		if err != nil {
			failures = append(failures, HandlerError{Name: name, Err: unfinished(name, err, true)})
			continue
		}
		for _, item := range got {
			item.Module = name
			results = append(results, item)
		}
	}

	var merged HookResult
	if !plan.StopArbiter {
		merged = MergeResults(nil)
	} else if arbiter == nil {
		failures = append(failures, HandlerError{Name: "stop_arbiter", Err: errors.New("missing arbiter callback")})
		merged = MergeResults(nil)
	} else {
		// The arbiter has the reserve, not the checks' spent deadline, so a
		// confirmed finding from a check that did finish can still reopen once.
		result, err := timed(runCtx, "stop_arbiter", func() (HookResult, error) { return arbiter(runCtx, env, results) }, resultAnswer)
		if err == nil {
			merged = MergeResults([]HookResult{result})
		} else {
			merged = MergeResults(nil)
			failures = append(failures, HandlerError{Name: "stop_arbiter", Err: unfinished("stop_arbiter", err, true)})
		}
	}
	// The warning is built here, not in the arbiter: the arbiter may itself be
	// out of time or fail, and the warning must still reach the host.
	if warning := stopTimeoutWarning(timedOut, notRun); warning != "" {
		if merged.UserMessage != "" {
			merged.UserMessage += "\n"
		}
		merged.UserMessage += warning
	}
	if len(failures) == 0 {
		return merged, nil, window
	}
	return merged, errors.Join(failures...), window
}
