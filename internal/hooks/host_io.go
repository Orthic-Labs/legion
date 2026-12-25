package hooks

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/telemetry"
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
	recorded := func(response DispatchResponse, code int, err error) int {
		env := response.Envelope
		if !env.KnownHost { // it ended before its checks began
			env, _ = DecodeEnvelope(host, hook, raw)
			env.ProjectRoot = CheckoutRoot(project)
		}
		deps.Telemetry.Start(hookRun(host, hook, env))
		if code == 0 {
			suggested(deps.Telemetry, response.Output)
		}
		deps.Telemetry.End(decisionOf(response.Result), codeOf(response.Result.Code), code, err)
		return code
	}
	if stdin != nil {
		raw, err = readHostInput(ctx, stdin)
		if err != nil {
			if ctx != nil && ctx.Err() != nil {
				response := canceledHostResponse(host, hook, nil, ctx.Err(), home, project)
				return recorded(response, emitHostResponse(stdout, stderr, response, ctx.Err()), ctx.Err())
			}
			fmt.Fprintln(stderr, "hooks: cannot read request")
			return recorded(DispatchResponse{}, 1, errors.New("hooks: cannot read request"))
		}
	}
	if _, kind := decodeObject(raw); kind == InputMalformed || kind == InputNotObject {
		fmt.Fprintln(stderr, "hooks: invalid request")
		return recorded(DispatchResponse{}, 1, errors.New("hooks: invalid request"))
	}
	if sqlite == nil {
		fmt.Fprintln(stderr, "hooks: missing SQLite driver")
		return 1
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = telemetry.With(ctx, deps.Telemetry)
	response, err := DispatchWithRuntime(ctx, DispatchRequest{Host: host, Hook: hook, Input: raw}, deps, sqlite, home, project, commonDir)
	if response.Pin != nil {
		deps.Telemetry.Hand(hookRun(host, hook, response.Envelope), response.Pin.Version)
		code, ok := runPinnedProgram(ctx, *response.Pin, host, hook, raw, stdout, stderr, home, project, commonDir)
		deps.Telemetry.HandBack(response.Pin.Version, ok)
		if ok {
			return code
		}
		deps.SessionPin = nil
		response, err = DispatchWithRuntime(ctx, DispatchRequest{Host: host, Hook: hook, Input: raw}, deps, sqlite, home, project, commonDir)
	}
	// A cancellation can happen before stores open (or while they close), so
	// there may be no rendered result to deliver.
	ended := err
	if response.Output == "" && ctx != nil && ctx.Err() != nil {
		response = canceledHostResponse(host, hook, raw, ctx.Err(), home, project)
		ended = errors.Join(err, ctx.Err())
	}
	return recorded(response, emitHostResponse(stdout, stderr, response, err), ended)
}

// readHostInput bounds host payloads and observes cancellation even when a
// host's stdin implementation blocks. The worker is intentionally detached:
// one-shot host processes exit after the decision, while the caller receives
// its answer immediately.
func readHostInput(ctx context.Context, stdin io.Reader) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if held, ok := stdin.(interface{ Len() int }); ok && held.Len() <= maxHostInputBytes {
		return io.ReadAll(stdin) // already in memory: a request that arrived is never lost to a deadline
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

// canceledHostResponse answers for a hook that was cut off. The protected-edit
// policy still decides an edit whose path the payload gives: a protected one is
// refused, an ordinary one goes on. Nothing else is refused, a shell command or
// the end of a turn included (C04 22D-1, 22D-3). Every answer says that the
// checks did not run, and a payload that could not be read says that instead of
// naming a check.
func canceledHostResponse(host, hook string, raw []byte, cause error, home, project string) DispatchResponse {
	env, _ := DecodeEnvelope(host, hook, raw)
	reason, code := "hook canceled", "hook_canceled"
	if errors.Is(cause, context.DeadlineExceeded) {
		reason, code = "hook timed out", "hook_timeout"
	}
	note := "legion: " + reason + "; " + checksDidNotRun + "."
	if len(raw) == 0 {
		note = "legion: " + reason + " before it could read the request; nothing was checked, not even whether an edit is to a protected file."
	}
	result := HookResult{Decision: "allow", Context: note, Code: code}
	switch {
	case hook == "stop" || hook == "subagent_stop":
		result = HookResult{Decision: "allow", UserMessage: note, Code: code}
	case env.Tool != nil && HookKey(env.Event, env.Tool.Kind) == "pre_tool_edit":
		if why := unguardedEdit(env, home, project); why != "" {
			result = HookResult{Decision: "deny", Reason: "[legion] " + reason + "; " + why, Code: code}
		}
	}
	if result.Decision == "allow" && hook == "pre_tool" {
		// The context reaches the agent; this line reaches the person.
		result.UserMessage = note
	}
	output, _ := Render(host, hook, result)
	return DispatchResponse{Envelope: env, Result: result, Output: output}
}

// unguardedEdit says why an edit is refused when the edit guard did not run, or
// "" for an ordinary edit. It opens no store and runs no program.
func unguardedEdit(env Envelope, home, project string) string {
	project = CheckoutRoot(project)
	op, err := ClassifyOperation(env, project, liveEditPolicy(project, LoadHookConfig(home, project)))
	switch {
	case err != nil:
		return "the edit's path could not be read, so it cannot be told from an edit to a protected file."
	case op == OpProtectedEdit:
		return "this edits a protected file, whose guard did not run."
	}
	return ""
}

// CheckoutRoot is the checkout that holds dir, found by its .git entry, or dir.
// The command asks git for it, and a hook can be cut off while git runs.
func CheckoutRoot(dir string) string {
	for at := dir; at != ""; {
		if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil {
			return at
		}
		parent := filepath.Dir(at)
		if parent == at {
			break
		}
		at = parent
	}
	return dir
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
	if said := response.Result.UserMessage; strings.Contains(said, checksDidNotRun) || strings.Contains(said, "nothing was checked") {
		// Grok shows nothing with an allow; the line is in its hook log.
		fmt.Fprintln(stderr, response.Result.UserMessage)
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
