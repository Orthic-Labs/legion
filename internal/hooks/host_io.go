package hooks

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"os"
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
	if host == HostCodeRight && codeRightByEnv() {
		stdin = nil // CodeRight writes nothing to the pipe and may leave it open.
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
	if response.Pin != nil {
		if code, ok := runPinnedProgram(ctx, *response.Pin, host, hook, raw, stdout, stderr, home, project, commonDir); ok {
			return code
		}
		deps.SessionPin = nil
		response, err = DispatchWithRuntime(ctx, DispatchRequest{Host: host, Hook: hook, Input: raw}, deps, sqlite, home, project, commonDir)
	}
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

// ReadHostInput reads one bounded host payload and observes cancellation. The
// command reads the payload itself when it must pick the project from it.
func ReadHostInput(ctx context.Context, stdin io.Reader) ([]byte, error) {
	return readHostInput(ctx, stdin)
}

func firstEnv(names ...string) string {
	for _, name := range names {
		if v := os.Getenv(name); v != "" {
			return v
		}
	}
	return ""
}

// PayloadCwd ports harness.payload_cwd: the working directory a host reports,
// with "/" separators. agy runs hooks in the plugin directory, so its
// workspace path comes first. When the payload names none, the host's project
// variables are used. The caller falls back to the process directory.
func PayloadCwd(host string, raw []byte) string {
	m, _ := decodeObject(raw)
	if host == HostAgy {
		if cwd := agyCwd(m); cwd != "" {
			return cwd
		}
		return slash(firstEnv("LEGION_PROJECT_DIR", "CLAUDE_PROJECT_DIR"))
	}
	if cwd := slash(orString(m, "cwd")); cwd != "" {
		return cwd
	}
	return slash(firstEnv("CLAUDE_PROJECT_DIR", "LEGION_PROJECT_DIR"))
}
