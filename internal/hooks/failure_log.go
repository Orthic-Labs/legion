package hooks

import (
	"errors"
	"fmt"
	"io"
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
		file, err := state.OpenFailureLog(home)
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
