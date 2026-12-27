package lifecycle

import (
	"errors"
	"os"
	"time"
)

// Ported from core/lib/owned_worker.py: run an argv under a process group on
// POSIX or a kill-on-close Job Object on Windows, with a deadline and
// cooperative cancellation, and no stdio.

var (
	// ErrWorkerTimeout reports that the worker deadline elapsed.
	ErrWorkerTimeout = errors.New("worker deadline elapsed")
	// ErrWorkerCancelled reports that the worker was cancelled.
	ErrWorkerCancelled = errors.New("worker cancelled")
)

func checkWorker(deadline time.Time, cancelled func() bool) error {
	if cancelled != nil && cancelled() {
		return ErrWorkerCancelled
	}
	if !time.Now().Before(deadline) {
		return ErrWorkerTimeout
	}
	return nil
}

// RunOwned runs argv in cwd and returns its exit status. The whole process
// tree is killed when the call returns, whatever the reason.
func RunOwned(argv []string, cwd string, deadline time.Time, cancelled func() bool) (int, error) {
	return RunOwnedLogged(argv, cwd, nil, deadline, cancelled)
}

// RunOwnedLogged is RunOwned with standard output and error written to log.
func RunOwnedLogged(argv []string, cwd string, log *os.File, deadline time.Time, cancelled func() bool) (int, error) {
	if len(argv) == 0 {
		return 0, errors.New("empty worker command")
	}
	if err := checkWorker(deadline, cancelled); err != nil {
		return 0, err
	}
	return runOwned(argv, cwd, log, deadline, cancelled)
}
