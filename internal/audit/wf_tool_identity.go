package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ToolStatus is the terminal status of a version probe.
type ToolStatus string

const (
	ToolMissingExecutable ToolStatus = "missing-executable"
	ToolProbeError        ToolStatus = "probe-error"
	ToolTimeout           ToolStatus = "timeout"
	ToolAvailable         ToolStatus = "available"
)

type ToolProbe struct {
	Command      []string `json:"command"`
	OutputDigest string   `json:"outputDigest"`
	ExitCode     *int     `json:"exitCode,omitempty"`
	Signal       string   `json:"signal,omitempty"`
}

type ToolQualification struct {
	Status           ToolStatus `json:"status"`
	Name             string     `json:"name"`
	Version          *string    `json:"version,omitempty"`
	Probe            ToolProbe  `json:"probe"`
	ExecutableDigest *string    `json:"executableDigest,omitempty"`
	Error            string     `json:"error,omitempty"`
}

// QualifyTool runs one bounded version probe. A zero timeout uses five seconds.
func QualifyTool(ctx context.Context, name, executable string, versionArgs []string, timeout time.Duration) ToolQualification {
	return qualifyToolIn(ctx, name, executable, versionArgs, timeout, "")
}

func qualifyToolIn(ctx context.Context, name, executable string, versionArgs []string, timeout time.Duration, project string) ToolQualification {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	if len(versionArgs) == 0 {
		versionArgs = []string{"--version"}
	}
	command := append([]string{executable}, versionArgs...)
	result := ToolQualification{Name: name, Probe: ToolProbe{Command: command}}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	home, err := os.MkdirTemp("", "legion-version-")
	if err != nil {
		result.Status = ToolProbeError
		result.Error = err.Error()
		return result
	}
	defer os.RemoveAll(home)
	cmd := exec.CommandContext(probeCtx, executable, versionArgs...)
	cmd.Dir = home
	cmd.Env = scannerEnv(home, project)
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &boundedBuffer{buf: &stdout, limit: 65536}
	cmd.Stderr = &boundedBuffer{buf: &stderr, limit: 65536}
	err = cmd.Run()
	out := stdout.Bytes()
	if len(bytes.TrimSpace(out)) == 0 {
		out = stderr.Bytes()
	}
	sum := sha256.Sum256(out)
	result.Probe.OutputDigest = "sha256:" + hex.EncodeToString(sum[:])
	// A program that is not there is missing however long the search for it
	// took: on a busy machine the PATH search alone can outlast the timeout.
	if err != nil && (errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist)) {
		result.Status = ToolMissingExecutable
		return result
	}
	if probeCtx.Err() == context.DeadlineExceeded {
		result.Status = ToolTimeout
		result.Error = probeCtx.Err().Error()
		return result
	}
	if err != nil {
		result.Status = ToolProbeError
		result.Error = err.Error()
		if ee, ok := err.(*exec.ExitError); ok {
			code := ee.ExitCode()
			result.Probe.ExitCode = &code
		}
		return result
	}
	code := 0
	result.Probe.ExitCode = &code
	result.Status = ToolAvailable
	line := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	result.Version = &line
	if filepath.IsAbs(executable) {
		if data, readErr := os.ReadFile(executable); readErr == nil {
			d := sha256.Sum256(data)
			digest := "sha256:" + hex.EncodeToString(d[:])
			result.ExecutableDigest = &digest
		}
	}
	return result
}

// ProbeTool is a concise alias for callers that already use probe terminology.
func ProbeTool(ctx context.Context, name, executable string, versionArgs []string, timeout time.Duration) ToolQualification {
	return QualifyTool(ctx, name, executable, versionArgs, timeout)
}
