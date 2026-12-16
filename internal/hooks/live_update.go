package hooks

import (
	"os"
	"path/filepath"
	"time"

	"github.com/Orthic-Labs/legion/internal/updatecheck"
)

var (
	liveUpdateExecutable = os.Executable
	liveUpdateStart      = updatecheck.Start
	liveUpdateNow        = time.Now
)

func liveUpdateLine() string {
	exe, err := liveUpdateExecutable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	root, ok := updatecheck.RootOf(exe)
	if !ok {
		return ""
	}
	home, _ := os.UserHomeDir()
	now := liveUpdateNow()
	if updatecheck.ReadSettings(home).Check && updatecheck.Claim(root, now) {
		_ = liveUpdateStart(root)
	}
	return updatecheck.Line(root, now)
}
