//go:build windows

package arcane

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// MoveFileExW requests a write-through replacement after the temporary file
// was flushed and closed. Windows does not support the POSIX parent-directory
// Sync used by the other implementation. Do not fall back to copy/delete or
// ignore any error from the filesystem.
func durableLandingReplace(source, target string) error {
	from, err := landingWindowsPath(source)
	if err != nil {
		return err
	}
	to, err := landingWindowsPath(target)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return &os.LinkError{Op: "replace", Old: source, New: target, Err: err}
	}
	return nil
}

func landingWindowsPath(path string) (*uint16, error) {
	full, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(full, `\\?\`) {
		if strings.HasPrefix(full, `\\`) {
			full = `\\?\UNC\` + full[2:]
		} else {
			full = `\\?\` + full
		}
	}
	return windows.UTF16PtrFromString(full)
}
