package hooks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
		if err := os.MkdirAll(home, 0o700); err != nil {
			return fmt.Errorf("hooks: create failure log directory: %w", err)
		}
		// Match _private_dir: best-effort privacy tightening for an existing
		// directory, while preserving portability on filesystems that reject it.
		_ = os.Chmod(home, 0o700)

		path := filepath.Join(home, "hook-errors.log")
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return fmt.Errorf("hooks: open failure log: %w", err)
		}
		_, writeErr := file.WriteString(line + "\n")
		closeErr := file.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			return fmt.Errorf("hooks: write failure log: %w", err)
		}
		return nil
	}
}
