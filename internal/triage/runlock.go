package triage

import (
	"fmt"
	"os"
	"path/filepath"
)

// lockRun takes the run's supervisor lock. The OS drops it if the holder dies.
func lockRun(runDir string) (func(), error) {
	f, err := os.OpenFile(filepath.Join(runDir, "supervisor.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("triage supervise: another process is already supervising %s: %w", runDir, err)
	}
	return func() { _ = f.Close() }, nil
}
