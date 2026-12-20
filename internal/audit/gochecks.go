package audit

import (
	"bytes"
	"os"
	"path/filepath"
)

const goCheckFileLimit = 1 << 20

// builtInAuditChecks are the tool-table rows Legion settles in process over the frozen files.
func builtInAuditChecks() []ToolSpec {
	return append(securityGoChecks(), repoGoChecks()...)
}

// text returns a frozen file's content when it is a regular text file of at most 1 MiB.
func (in toolPlanInput) text(p string) (string, bool) {
	if !in.Has[p] {
		return "", false
	}
	full := filepath.Join(in.Root, filepath.FromSlash(p))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() || info.Size() > goCheckFileLimit {
		return "", false
	}
	raw, err := os.ReadFile(full)
	if err != nil || bytes.IndexByte(raw[:min(len(raw), 8192)], 0) >= 0 {
		return "", false
	}
	return string(raw), true
}
