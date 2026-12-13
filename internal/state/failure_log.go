package state

import (
	"errors"
	"fmt"
	"os"
)

// OpenFailureLog opens the fixed hook log under a verified directory. A
// missing log is created exclusively. An existing file must retain its
// identity through open, before any diagnostic bytes are written.
func OpenFailureLog(home string) (*os.File, error) {
	if home == "" {
		return nil, errors.New("hooks: empty failure log home")
	}
	root, err := openCreationRoot(home)
	if err != nil {
		return nil, fmt.Errorf("hooks: create failure log directory: %w", err)
	}
	defer root.Close()
	_ = protectDirectory(root)
	const name = "hook-errors.log"
	const flags = os.O_WRONLY | os.O_APPEND
	f, err := root.OpenFile(name, flags|os.O_CREATE|os.O_EXCL, 0600)
	if !errors.Is(err, os.ErrExist) {
		return f, err
	}
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("hooks: failure log is not a regular file")
	}
	f, err = root.OpenFile(name, flags, 0600)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil, errors.New("hooks: failure log changed")
	}
	return f, nil
}
