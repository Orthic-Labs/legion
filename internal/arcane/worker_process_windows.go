//go:build windows

package arcane

import "os/exec"

func startProcess(*exec.Cmd) {}
func stopProcess(c *exec.Cmd) {
	if c.Process != nil {
		_ = c.Process.Kill()
	}
}
