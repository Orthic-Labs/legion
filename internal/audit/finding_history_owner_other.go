//go:build !linux && !darwin

package audit

import (
	"os"
	"runtime"
)

// Native Windows verification uses the host state directory & a regular ledger.
func historyPrivateFile(parent, file os.FileInfo) bool {
	return runtime.GOOS == "windows" && parent.IsDir() && file.Mode().IsRegular()
}
