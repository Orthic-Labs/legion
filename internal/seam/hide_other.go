//go:build !windows

package seam

import "os/exec"

// hideWindow does nothing off Windows, where child processes have no console window.
func hideWindow(cmd *exec.Cmd) {}
