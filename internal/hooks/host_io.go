package hooks

import (
	"context"
	"database/sql/driver"
	"fmt"
	"io"
)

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
		raw, err = io.ReadAll(stdin)
		if err != nil {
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
	return emitHostResponse(stdout, stderr, response, err)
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
