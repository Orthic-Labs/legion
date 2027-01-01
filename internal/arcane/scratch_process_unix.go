//go:build !windows

package arcane

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"
)

func runScratchProcess(ctx context.Context, cmd *exec.Cmd) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Create the group before execution and target only that owned group.
	// exec.Wait reaps the direct child before the worker returns.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var killFailed atomic.Bool
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		if err != nil {
			killFailed.Store(true)
		}
		return err
	}
	cmd.WaitDelay = 3 * time.Second
	err := cmd.Run()
	if killFailed.Load() || errors.Is(err, exec.ErrWaitDelay) {
		return errors.Join(err, errScratchCleanupUnconfirmed)
	}
	return err
}
