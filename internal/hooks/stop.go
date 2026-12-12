package hooks

import (
	"context"
	"errors"
)

// StopResult is the effect-free result reported by one stop module. Module is
// always assigned by RunStop from the plan.
type StopResult struct {
	Module      string
	Reopen      bool
	Reason      string
	Kind        string
	BPCondition any
}

// StopHandler is the injected stop-module dispatcher. It performs no effect
// itself; callers choose the implementation behind this callback.
type StopHandler func(context.Context, string, Envelope) ([]StopResult, error)

// StopArbiter is the injected final stop decision. It receives all module
// results in plan order.
type StopArbiter func(context.Context, Envelope, []StopResult) (HookResult, error)

// RunStop ports run.py's run_stop orchestration. It plans through
// PlanEnvelope, applies its timeout to every callback, collects module results
// in order, then invokes one arbiter. It never performs hook effects.
func RunStop(ctx context.Context, env Envelope, disabled string, handler StopHandler, arbiter StopArbiter) (HookResult, error) {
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

	results := make([]StopResult, 0)
	var failures []error
	for _, name := range plan.Handlers {
		if err := runCtx.Err(); err != nil {
			failures = append(failures, HandlerError{Name: name, Err: err})
			break
		}
		if handler == nil {
			failures = append(failures, HandlerError{Name: name, Err: errors.New("missing handler callback")})
			continue
		}
		got, err := awaitHandler(runCtx, func() ([]StopResult, error) { return handler(runCtx, name, env) })
		if err != nil {
			failures = append(failures, HandlerError{Name: name, Err: err})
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
		result, err := awaitHandler(runCtx, func() (HookResult, error) { return arbiter(runCtx, env, results) })
		if err == nil {
			merged = MergeResults([]HookResult{result})
		} else {
			merged = MergeResults(nil)
			failures = append(failures, HandlerError{Name: "stop_arbiter", Err: err})
		}
	}
	if len(failures) == 0 {
		return merged, nil
	}
	return merged, errors.Join(failures...)
}
