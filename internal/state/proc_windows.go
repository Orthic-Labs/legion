//go:build windows

package state

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

// hideWindow keeps a child process from opening a console window.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// ShellCommand runs line through the command interpreter the way Python's
// subprocess shell=True does: COMSPEC /c "line", with the line passed
// verbatim instead of being re-quoted by Go.
func ShellCommand(ctx context.Context, dir, line string) *exec.Cmd {
	if ctx == nil {
		ctx = context.Background()
	}
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	cmd := exec.CommandContext(ctx, comspec)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true, CreationFlags: 0x08000000,
		CmdLine: `"` + comspec + `" /c "` + line + `"`,
	}
	return cmd
}
