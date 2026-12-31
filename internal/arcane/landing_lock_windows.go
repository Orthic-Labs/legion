//go:build windows

package arcane

import (
	"context"
	"golang.org/x/sys/windows"
	"os"
)

type landingLock struct{ file *os.File }

func acquireLandingLock(ctx context.Context, path string) (*landingLock, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &windows.Overlapped{}); err != nil {
		_ = f.Close()
		return nil, err
	}
	return &landingLock{file: f}, nil
}

func (l *landingLock) close() error {
	if l == nil || l.file == nil {
		return nil
	}
	err := windows.UnlockFileEx(windows.Handle(l.file.Fd()), 0, 1, 0, &windows.Overlapped{})
	if closeErr := l.file.Close(); err == nil {
		err = closeErr
	}
	return err
}
