//go:build darwin || linux || freebsd || openbsd || netbsd || dragonfly

package legioncli

import (
	"os"
	"syscall"
)

func claimSetupLock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}
