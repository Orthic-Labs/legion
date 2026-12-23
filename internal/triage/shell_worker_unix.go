//go:build !windows

package triage

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func checkWorkerCommand(line string) error {
	if strings.TrimSpace(line) == "" {
		return nil
	}
	_, err := exec.LookPath("sh")
	return err
}

func shellWorkerCommand(ctx context.Context, line string) (*exec.Cmd, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", line)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}
