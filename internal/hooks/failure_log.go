package hooks

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/state"
)

// NewFailureLog returns the last-resort hook failure sink used when the user
// store cannot be written. It ports core/lib/store.py's _log_line: home is the
// caller-resolved Legion private directory, and each call appends one line to
// hook-errors.log without retaining a file descriptor.
//
// The Python caller bounds diagnostic text before calling _log_line; this
// callback deliberately preserves that boundary rather than truncating or
// rotating data itself.
func NewFailureLog(home string) func(string) error {
	return func(line string) error {
		if home == "" {
			return fmt.Errorf("hooks: empty failure log home")
		}
		// Check before MkdirAll: otherwise a pre-existing .legion symlink is
		// followed, and the subsequent chmod can change an unrelated target.
		if err := state.CheckManagedDirectory(home); err != nil {
			return err
		}
		if err := os.MkdirAll(home, 0o700); err != nil {
			return fmt.Errorf("hooks: create failure log directory: %w", err)
		}
		if err := state.CheckManagedDirectory(home); err != nil {
			return err
		}
		path := filepath.Join(home, "hook-errors.log")
		if info, err := os.Lstat(path); err == nil {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("hooks: failure log %q is not a regular file", path)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("hooks: inspect failure log: %w", err)
		}
		// Match _private_dir: best-effort privacy tightening for an existing
		// directory, while preserving portability on filesystems that reject it.
		_ = os.Chmod(home, 0o700)

		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return fmt.Errorf("hooks: open failure log: %w", err)
		}
		payload := []byte(strings.TrimRight(line, "\r\n") + "\n")
		var writeErr error
		for len(payload) > 0 {
			n, err := file.Write(payload)
			payload = payload[n:]
			if err != nil {
				writeErr = err
				break
			}
			if n == 0 {
				writeErr = io.ErrShortWrite
				break
			}
		}
		closeErr := file.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			return fmt.Errorf("hooks: write failure log: %w", err)
		}
		return nil
	}
}
