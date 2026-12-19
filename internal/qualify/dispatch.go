package qualify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const HookTimeout = 10 * time.Second

type ExecRequest struct {
	Path    string
	Args    []string
	Dir     string
	Env     []string
	Stdin   []byte
	Timeout time.Duration
}

type ExecResult struct {
	Stdout   []byte
	Exit     int
	TimedOut bool
}

type ExecFunc func(ExecRequest) (ExecResult, error)

func osExec(req ExecRequest) (ExecResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), req.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, req.Path, req.Args...)
	cmd.Dir = req.Dir
	cmd.Env = req.Env
	cmd.Stdin = bytes.NewReader(req.Stdin)
	cmd.WaitDelay = time.Second
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return ExecResult{TimedOut: true}, nil
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) && !errors.Is(err, exec.ErrWaitDelay) {
		return ExecResult{}, err
	}
	return ExecResult{Stdout: out.Bytes(), Exit: cmd.ProcessState.ExitCode()}, nil
}

func mergeEnv(extra map[string]string) []string {
	if len(extra) == 0 {
		return nil
	}
	keys := make([]string, 0, len(extra))
	for key := range extra {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	env := os.Environ()
	for _, key := range keys {
		env = append(env, key+"="+extra[key])
	}
	return env
}

type Dispatcher struct {
	Hook    string
	Home    string
	Exec    ExecFunc
	Timeout time.Duration
}

type Result struct {
	Output    any
	Exit      int
	ElapsedMS float64
}

func (d Dispatcher) Dispatch(root, harness, event string, body map[string]any, envExtra map[string]string) (*Result, string) {
	info, err := os.Stat(d.Hook)
	if err != nil || info.IsDir() {
		return nil, "hook binary absent: " + Norm(d.Hook)
	}
	raw, err := marshalPlain(body)
	if err != nil {
		return nil, "cannot encode payload: " + err.Error()
	}
	var args []string
	// The hook is a subcommand of legion; the launcher script (legion-hook) and the lg-hook
	// program of an earlier release take the hook's arguments directly.
	if name := strings.ToLower(strings.TrimSuffix(filepath.Base(d.Hook), filepath.Ext(d.Hook))); name == "legion" {
		args = append(args, "hook")
	}
	if d.Home != "" {
		args = append(args, "--home", d.Home)
	}
	args = append(args, harness, event)
	run := d.Exec
	if run == nil {
		run = osExec
	}
	timeout := d.Timeout
	if timeout <= 0 {
		timeout = HookTimeout
	}
	started := time.Now()
	res, err := run(ExecRequest{Path: d.Hook, Args: args, Dir: root, Env: mergeEnv(envExtra), Stdin: raw, Timeout: timeout})
	if err != nil {
		return nil, "cannot run hook: " + err.Error()
	}
	if res.TimedOut {
		return nil, fmt.Sprintf("hook timed out after %.0fs", timeout.Seconds())
	}
	elapsed := float64(time.Since(started)) / float64(time.Millisecond)
	text := strings.TrimSpace(strings.ToValidUTF8(string(res.Stdout), "\ufffd"))
	var output any
	if text == "" {
		output = map[string]any{}
	} else if err := json.Unmarshal([]byte(text), &output); err != nil {
		if event != "session_start" && event != "pre_compact" {
			return nil, "non-JSON hook output"
		}
		output = map[string]any{"plain_stdout": text}
	}
	return &Result{Output: output, Exit: res.Exit, ElapsedMS: elapsed}, ""
}
