package triage

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

var errShellWorkerPlatform = errors.New("triage: shell-backed workers are not supported on Windows")

func checkWorkerCommand(line string) error {
	if strings.TrimSpace(line) != "" {
		return errShellWorkerPlatform
	}
	return nil
}

func shellWorkerCommand(context.Context, string) (*exec.Cmd, error) {
	return nil, errShellWorkerPlatform
}
