//go:build !windows

package arcane

import (
	"os/exec"
	"syscall"
)

func detachSupervisor(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
