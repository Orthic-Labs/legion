package hooks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// PreToolHandler is the injected, effect-free hook dispatcher. name identifies
// the planned handler; callers decide how (or whether) that handler is run.
type PreToolHandler func(context.Context, string, Envelope) (HookResult, error)

// HandlerError preserves handler failure order without hiding a result that
// may contain a mandatory denial.
type HandlerError struct {
	Name string
	Err  error
}

func (e HandlerError) Error() string { return fmt.Sprintf("%s: %v", e.Name, e.Err) }
func (e HandlerError) Unwrap() error { return e.Err }

// RunPreTool orchestrates run.py's run_pre_tool. It never performs a hook
// effect: handler is the only execution seam. An ask is deliberately returned
// unchanged so the caller can apply harness-specific ask conversion.
//
// disabled is the LEGION_HOOK_OFF value supplied to PlanEnvelope. A missing
// injected handler is reported as a failure for each planned module; a
// mandatory module then receives FailureDecision's safe fallback. Failures are
// joined in dispatch order, after the merged decision has been computed.
func RunPreTool(ctx context.Context, env Envelope, disabled string, op OperationClass, handler PreToolHandler) (HookResult, error) {
	return runPreTool(ctx, env, disabled, func() (OperationClass, error) { return op, nil }, handler)
}

// Classification is only needed on failure. In particular, a missing build
// classifier must not stop working mandatory handlers from running.
func runPreTool(ctx context.Context, env Envelope, disabled string, classify func() (OperationClass, error), handler PreToolHandler) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	plan := PlanEnvelope(env, disabled)
	results := make([]HookResult, 0, len(plan.Handlers))
	var failures []error

	// PlanEnvelope's timeout is a hook budget. With an already earlier caller
	// deadline, context.WithTimeout preserves that earlier deadline.
	runCtx := ctx
	if plan.TimeoutSeconds > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, dispatchBudget(plan.TimeoutSeconds))
		defer cancel()
	}

	for _, name := range plan.Handlers {
		if err := runCtx.Err(); err != nil {
			// No callback started; the dispatcher owns an already-expired
			// runner context.
			failures = append(failures, HandlerError{Name: "dispatcher", Err: err})
			break
		}

		var result HookResult
		var err error
		if handler == nil {
			err = errors.New("missing handler callback")
		} else {
			result, err = timed(runCtx, name, func() (HookResult, error) { return handler(runCtx, name, env) }, resultAnswer)
		}
		if err != nil {
			// If the runner deadline fired while awaiting this handler, the
			// dispatcher owns timeout attribution. Do not make the handler look
			// like the source of a deadline it did not control.
			if runCtx.Err() != nil {
				break
			}
			failure := HandlerError{Name: name, Err: err}
			failures = append(failures, failure)
			// Every failure contributes operation evidence, including optional
			// modules. classify is cached by the caller and therefore runs once.
			op, classErr := classify()
			if classErr != nil {
				failures = append(failures, classErr)
			}
			if IsMandatoryModule(name) {
				if classErr != nil {
					results = append(results, classifyFailure(env, classErr.Error()))
				} else if FailureDecision("pre_tool", name, op) == DecisionDeny {
					results = append(results, preToolFallback(op))
				}
			}
			// A mandatory denial is a hard stop: no subsequent action may run.
			if len(results) > 0 && results[len(results)-1].Decision == string(DecisionDeny) {
				break
			}
			continue
		}
		if result.Decision != "" || result.Reason != "" || result.Context != "" || result.UserMessage != "" || result.ReplaceOutput != nil || result.Code != nil {
			results = append(results, result)
		}
		if result.Decision == "deny" || result.Decision == "halt" {
			break
		}
	}

	if err := runCtx.Err(); err != nil {
		// A runner timeout is dispatcher-owned even if a handler was the
		// callback being awaited. Caller cancellation remains caller-owned.
		if !errors.Is(errors.Join(failures...), err) {
			failures = append(failures, HandlerError{Name: "dispatcher", Err: err})
		}
		op, classErr := classify()
		if classErr != nil {
			return MergeResults(append(results, classifyFailure(env, classErr.Error()))), errors.Join(append(failures, classErr)...)
		}
		return MergeResults(append(results, preToolFallback(op))), errors.Join(failures...)
	}
	merged := MergeResults(results)
	if len(failures) == 0 {
		return merged, nil
	}
	return merged, errors.Join(failures...)
}

// checksDidNotRun marks a line that every host must hear, or its hook log.
const checksDidNotRun = "its checks did not run"

func preToolFallback(op OperationClass) HookResult {
	if FailureDecision("pre_tool", "dispatcher", op) != DecisionDeny {
		note := "legion: a hook failed or ran out of time; " + checksDidNotRun + " on this call."
		return HookResult{Decision: "allow", Context: note, UserMessage: note, Code: "hook_failure"}
	}
	return HookResult{Decision: "deny", Reason: fmt.Sprintf("[legion] a mandatory hook module failed; %s operations are refused until it is repaired (legion doctor lists the error).", strings.ReplaceAll(string(op), "_", " ")), Code: "hook_failure"}
}

// Leave a second for the host and 200ms for merge and rendering (run.py).
func dispatchBudget(timeout int) time.Duration {
	return time.Duration(max(1, timeout-1))*time.Second - 200*time.Millisecond
}
