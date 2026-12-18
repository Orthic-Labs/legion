//go:build !windows

package browser

import (
	"strings"
	"syscall"
)

func fakeSecureFds() {
	syscall.CloseOnExec(3)
	syscall.CloseOnExec(4)
}

func processAlive(pid int) bool {
	rows, err := processRows()
	if err != nil {
		return true
	}
	for _, row := range rows {
		if row.pid == pid {
			return !strings.HasPrefix(row.stat, "Z")
		}
	}
	return false
}
