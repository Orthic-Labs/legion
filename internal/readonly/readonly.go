// Package readonly removes trees, handling Windows read-only attributes.
package readonly

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// RemoveTree removes path and descendants. Missing paths are successful.
// Symlinks are removed as entries and never traversed.
func RemoveTree(path string) error {
	var clearErr error
	if runtime.GOOS == "windows" {
		clearErr = clear(path)
	}
	err := os.RemoveAll(path)
	if err == nil {
		return nil
	}
	if clearErr != nil {
		return fmt.Errorf("%w; clearing read-only attributes failed: %v", err, clearErr)
	}
	return err
}

func clear(root string) error {
	var first error
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			if first == nil {
				first = err
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if info, e := entry.Info(); e == nil && info.Mode().Perm()&0222 == 0 {
			if e = os.Chmod(path, info.Mode().Perm()|0222); e != nil && !os.IsNotExist(e) && first == nil {
				first = e
			}
		} else if e != nil && !os.IsNotExist(e) && first == nil {
			first = e
		}
		return nil
	})
	if err != nil && first == nil {
		first = err
	}
	return first
}
