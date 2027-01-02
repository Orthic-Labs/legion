// Package labels persists the shared mailstore fixture's current label.
package labels

import "os"

// PersistLabel replaces the saved label or reports the filesystem error.
func PersistLabel(name string) error {
	return os.WriteFile("label.txt", []byte(name), 0o600)
}
