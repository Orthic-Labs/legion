//go:build linux || darwin

package audit

import (
	"os"
	"syscall"
)

func historyPrivateFile(parent, file os.FileInfo) bool {
	owner, ok := file.Sys().(*syscall.Stat_t)
	dir, valid := parent.Sys().(*syscall.Stat_t)
	return ok && valid && int(owner.Uid) == os.Geteuid() && (dir.Uid == 0 || int(dir.Uid) == os.Geteuid()) && parent.Mode().Perm()&0022 == 0 && file.Mode().Perm()&0077 == 0
}
