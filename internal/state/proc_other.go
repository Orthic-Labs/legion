//go:build !windows

package state

import (
	"context"
	"os/exec"
)

func hideWindow(cmd *exec.Cmd) {}

// ShellCommand runs line through /bin/sh -c, like Python's shell=True.
func ShellCommand(ctx context.Context, dir, line string) *exec.Cmd {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", line)
	cmd.Dir = dir
	return cmd
}

// FullSpeed does nothing: only Windows slows a program that has no window.
func FullSpeed() {}
