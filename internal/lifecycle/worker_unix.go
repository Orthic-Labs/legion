//go:build !windows

package lifecycle

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func runOwned(argv []string, cwd string, log *os.File, deadline time.Time, cancelled func() bool) (int, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = cwd
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if log != nil {
		cmd.Stdout, cmd.Stderr = log, log
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	finished := false
	defer func() {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		if !finished {
			<-done
		}
	}()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := checkWorker(deadline, cancelled); err != nil {
			return 0, err
		}
		select {
		case waitErr := <-done:
			finished = true
			if err := checkWorker(deadline, cancelled); err != nil {
				return 0, err
			}
			var exit *exec.ExitError
			if errors.As(waitErr, &exit) {
				return exit.ExitCode(), nil
			}
			if waitErr != nil {
				return 1, nil
			}
			return 0, nil
		case <-ticker.C:
		}
	}
}
