package arcane

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Host describes an execution target without granting it Delivery authority.
// A coordinator records this identity in each attempt and receipt.
type Host struct {
	ID           string   `json:"id"`
	OS           string   `json:"os"`
	Architecture string   `json:"architecture"`
	Toolchain    string   `json:"toolchain,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
}

func (h Host) Valid() bool {
	return strings.TrimSpace(h.ID) != "" && strings.TrimSpace(h.OS) != "" && strings.TrimSpace(h.Architecture) != ""
}

// CommandResult is an evidence-bearing bounded host command result.
type CommandResult struct {
	Host       Host      `json:"host"`
	Argv       []string  `json:"argv"`
	State      string    `json:"state"` // pass, fail, cancelled, unknown
	ExitCode   int       `json:"exit_code"`
	Stdout     string    `json:"stdout,omitempty"`
	Stderr     string    `json:"stderr,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Reason     string    `json:"reason,omitempty"`
}

// RunHostCheck runs one deterministic check selected by the frozen order.
// It never interprets model text and never promotes a result to an order.
func RunHostCheck(parent context.Context, h Host, dir string, argv []string, timeout time.Duration) CommandResult {
	return runHostCheck(parent, h, dir, argv, nil, timeout)
}

func runHostCheck(parent context.Context, h Host, dir string, argv, env []string, timeout time.Duration) CommandResult {
	r := CommandResult{Host: h, Argv: append([]string(nil), argv...), State: "unknown", StartedAt: time.Now().UTC()}
	finish := func() CommandResult { r.FinishedAt = time.Now().UTC(); return r }
	if !h.Valid() || dir == "" || len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		r.State = "fail"
		r.Reason = "incomplete host check"
		return finish()
	}
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	c.Dir = dir
	if len(env) != 0 {
		c.Env = append(os.Environ(), env...)
	}
	var out, errOut boundedBuffer
	out.limit, errOut.limit = outputLimit, outputLimit
	c.Stdout = &out
	c.Stderr = &errOut
	err := c.Run()
	r.Stdout, r.Stderr = out.String(), errOut.String()
	if out.over || errOut.over {
		r.State = "fail"
		r.Reason = "check output exceeded limit"
		return finish()
	}
	if ctx.Err() != nil {
		r.State = "cancelled"
		r.Reason = ctx.Err().Error()
		return finish()
	}
	if err != nil {
		r.State = "fail"
		r.ExitCode = exitCode(err)
		r.Reason = err.Error()
		return finish()
	}
	r.State = "pass"
	r.ExitCode = 0
	return finish()
}

func EncodeCommandResult(r CommandResult) ([]byte, error) { return json.Marshal(r) }

// HostReceipt validates that a result names the exact host and command that
// the frozen check requested. It is intentionally strict about identity.
func HostReceipt(r CommandResult, h Host, argv []string) error {
	if r.Host.ID != h.ID || r.Host.OS != h.OS || r.Host.Architecture != h.Architecture {
		return fmt.Errorf("host identity mismatch")
	}
	if strings.Join(r.Argv, "\x00") != strings.Join(argv, "\x00") {
		return fmt.Errorf("check command mismatch")
	}
	if r.State != "pass" && r.State != "fail" && r.State != "cancelled" && r.State != "unknown" {
		return fmt.Errorf("invalid host result state %q", r.State)
	}
	return nil
}
