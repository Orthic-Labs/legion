package hooks

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
)

const maxHostInputBytes = 1 << 20

// RunHost preserves run.py argument order and usage handling. The Go
// runtime rejects malformed input before touching either store. Empty
// input is allowed. Diagnostics must never suppress a rendered denial.
func RunHost(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, deps DispatchDependencies, sqlite driver.Driver, home, project, commonDir string) int {
	if stderr == nil {
		stderr = io.Discard
	}
	host, hook, err := ParseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, ErrUsage)
		return 0
	}
	if !KnownHost(host) {
		fmt.Fprintln(stderr, "hooks: unknown host")
		return 1
	}
	var raw []byte
	if stdin != nil {
		raw, err = readHostInput(ctx, stdin)
		if err != nil {
			if ctx != nil && ctx.Err() != nil {
				response := canceledHostResponse(host, hook, ctx.Err())
				return emitHostResponse(stdout, stderr, response, ctx.Err())
			}
			fmt.Fprintln(stderr, "hooks: cannot read request")
			return 1
		}
	}
	if _, kind := decodeObject(raw); kind == InputMalformed || kind == InputNotObject {
		fmt.Fprintln(stderr, "hooks: invalid request")
		return 1
	}
	if sqlite == nil {
		fmt.Fprintln(stderr, "hooks: missing SQLite driver")
		return 1
	}
	response, err := DispatchWithRuntime(ctx, DispatchRequest{Host: host, Hook: hook, Input: raw}, deps, sqlite, home, project, commonDir)
	// A cancellation can happen before stores open (or while they close), so
	// there may be no rendered result to deliver. Hosts still need an explicit
	// refusal; never let an interrupted hook look like an allow.
	if response.Output == "" && ctx != nil && ctx.Err() != nil {
		response = canceledHostResponse(host, hook, ctx.Err())
	}
	return emitHostResponse(stdout, stderr, response, err)
}

// readHostInput bounds host payloads and observes cancellation even when a
// host's stdin implementation blocks. The worker is intentionally detached:
// one-shot host processes exit after the decision, while the caller receives
// its refusal immediately.
func readHostInput(ctx context.Context, stdin io.Reader) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	type result struct {
		data []byte
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(stdin, maxHostInputBytes+1))
		if err == nil && len(data) > maxHostInputBytes {
			err = errors.New("hooks: request exceeds input limit")
		}
		ch <- result{data: data, err: err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case got := <-ch:
		return got.data, got.err
	}
}

func canceledHostResponse(host, hook string, cause error) DispatchResponse {
	env, _ := DecodeEnvelope(host, hook, nil)
	reason, code := "hook canceled", "hook_canceled"
	if errors.Is(cause, context.DeadlineExceeded) {
		reason, code = "hook timed out", "hook_timeout"
	}
	result := HookResult{Decision: "deny", Reason: reason, Code: code}
	output, _ := Render(host, hook, result)
	return DispatchResponse{Envelope: env, Result: result, Output: output}
}

func emitHostResponse(stdout, stderr io.Writer, response DispatchResponse, err error) int {
	if response.Output != "" {
		if stdout == nil {
			fmt.Fprintln(stderr, "hooks: missing output stream")
			return 1
		}
		n, writeErr := io.WriteString(stdout, response.Output)
		if writeErr != nil || n != len(response.Output) {
			fmt.Fprintln(stderr, "hooks: cannot deliver decision")
			return 1
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "hooks: dispatch reported a failure")
		if !response.Envelope.KnownHost {
			return 1
		}
	}
	return 0
}
