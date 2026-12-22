//go:build windows

package state

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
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

// FullSpeed asks Windows not to slow this process down to save power. Windows
// does that to a program without a window, which every hook is: the same work
// then takes two to three times as long. It is best effort.
func FullSpeed() {
	const powerThrottling, executionSpeed = 4, 1
	request := struct{ version, control, state uint32 }{1, executionSpeed, 0}
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		return
	}
	set := syscall.NewLazyDLL("kernel32.dll").NewProc("SetProcessInformation")
	if set.Find() == nil {
		_, _, _ = set.Call(uintptr(self), powerThrottling, uintptr(unsafe.Pointer(&request)), unsafe.Sizeof(request))
	}
}
