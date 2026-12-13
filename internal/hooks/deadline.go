package hooks

import (
	"context"
	"fmt"
)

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
	go func() {
		var out outcome
		defer func() {
			if v := recover(); v != nil {
				out = outcome{err: fmt.Errorf("hook panic: %v", v)}
			}
			done <- out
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
