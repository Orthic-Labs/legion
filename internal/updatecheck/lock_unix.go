//go:build !windows

package updatecheck

import (
	"errors"
	"os"
	"syscall"
)

func lockOpen(path string) (*os.File, error) {
	for attempt := 0; attempt < 8; attempt++ {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
		if err != nil {
			return nil, err
		}
		if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = file.Close()
			return nil, err
		}
		held, heldErr := file.Stat()
		named, namedErr := os.Stat(path)
		if heldErr == nil && namedErr == nil && os.SameFile(held, named) {
			return file, nil
		}
		_ = file.Close()
	}
	return nil, errors.New("the lock file kept changing")
}

func lockClose(file *os.File, path string) {
	_ = os.Remove(path)
	_ = file.Close()
}
