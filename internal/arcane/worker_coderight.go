package arcane

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// CodeRightAdapter is the narrow CodeRight CLI boundary used by Arcane. The
// checked-in CodeRight contract defines `run`, `--workspace`, `--ephemeral`,
// `--print`, and `--permission-mode`; this adapter only constructs argv. The
// attempt supervisor decides whether/when an argv is trusted and executed.
type CodeRightAdapter struct {
	Executable string
}

// WorkerCommand constructs a bounded one-shot CodeRight invocation. It uses
// explicit argv, never shell interpolation, and leaves model/provider choice
// to the installed CodeRight contract. No call is made here.
func (a CodeRightAdapter) WorkerCommand(workspace, prompt string) ([]string, error) {
	if strings.TrimSpace(a.Executable) == "" || strings.TrimSpace(workspace) == "" || strings.TrimSpace(prompt) == "" {
		return nil, fmt.Errorf("coderight adapter requires executable, workspace, and prompt")
	}
	exe, err := filepath.Abs(a.Executable)
	if err != nil {
		return nil, fmt.Errorf("coderight executable: %w", err)
	}
	return []string{exe, "run", "--workspace", workspace, "--ephemeral", "--print", "--permission-mode", "auto-safe", prompt}, nil
}

// WorkerSpec packages an already-constructed CodeRight argv as a normal
// bounded worker. It does not broaden scope or grant trust to the executable.
func (a CodeRightAdapter) WorkerSpec(base, dir, attemptID, orderID, lease, prompt string, allowed []string, timeout time.Duration) (WorkerSpec, error) {
	argv, err := a.WorkerCommand(dir, prompt)
	if err != nil {
		return WorkerSpec{}, err
	}
	return WorkerSpec{Base: base, Dir: dir, AttemptID: attemptID, OrderID: orderID, Lease: lease, Command: argv, AllowedWrites: allowed, Timeout: timeout}, nil
}
