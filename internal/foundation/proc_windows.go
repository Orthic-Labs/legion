//go:build windows

package foundation

import (
	"os/exec"
	"syscall"
)

// createNoWindow is the Win32 CREATE_NO_WINDOW process flag.
const createNoWindow = 0x08000000

// hideWindow keeps git from opening a console window, as the Python's
// creationflags=CREATE_NO_WINDOW does.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}
