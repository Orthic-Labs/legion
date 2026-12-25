package hooks

import (
	"context"
	"errors"
)

// GenericHandler reports whether pre_invocation detected a new prompt.
type GenericHandler func(context.Context, string, Envelope) (HookResult, bool, error)

// RunGeneric merges decisions and reports callback errors in dispatch order.
func RunGeneric(ctx context.Context, env Envelope, disabled string, handler GenericHandler) (HookResult, error) {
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

	results := make([]HookResult, 0, len(plan.Handlers)+len(plan.OnNewPrompt))
	var failures []error
	newPrompt := false
	run := func(names []string) {
		for _, name := range names {
			if err := runCtx.Err(); err != nil {
				failures = append(failures, HandlerError{Name: name, Err: err})
				return
			}
			if handler == nil {
				failures = append(failures, HandlerError{Name: name, Err: errors.New("missing handler callback")})
				continue
			}
			type response struct {
				result HookResult
				fresh  bool
			}
			out, err := timed(runCtx, name, func() (response, error) {
				result, fresh, err := handler(runCtx, name, env)
				return response{result, fresh}, err
			}, func(r response) (string, string, bool) { return resultAnswer(r.result) })
			result, fresh := out.result, out.fresh
			if name == "pre_invocation" {
				newPrompt = fresh
			}
			if err != nil {
				failures = append(failures, HandlerError{Name: name, Err: err})
				continue
			}
			if name == "record_turn" {
				continue
			}
			if result.Decision != "" || result.Reason != "" || result.Context != "" || result.UserMessage != "" || result.ReplaceOutput != nil || result.Code != nil {
				results = append(results, result)
			}
			if result.Decision == "deny" || result.Decision == "halt" {
				return
			}
		}
	}

	if plan.Key == "pre_invocation" {
		run(plan.Handlers)
		if len(plan.OnNewPrompt) > 0 && newPrompt {
			run(plan.OnNewPrompt)
		}
	} else {
		run(plan.Handlers)
	}

	merged := MergeResults(results)
	if len(failures) == 0 {
		return merged, nil
	}
	return merged, errors.Join(failures...)
}
