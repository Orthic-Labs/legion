package audit

import (
	"bytes"
	"os"
	"path/filepath"
)

const goCheckFileLimit = 1 << 20

// builtInAuditChecks are the tool-table rows Legion settles in process over the frozen files.
func builtInAuditChecks() []ToolSpec {
	checks := append(securityGoChecks(), repoGoChecks()...)
	checks = append(checks, inventoryChecks()...)
	return append(checks, targetChecks()...)
}

// text returns a frozen file's content when it is a regular text file of at most 1 MiB.
func (in toolPlanInput) text(p string) (string, bool) {
	if !in.Has[p] {
		return "", false
	}
	full := filepath.Join(in.Root, filepath.FromSlash(p))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		in.missed(p, "input-unreadable")
		return "", false
	}
	if info.Size() > goCheckFileLimit {
		if repoSourceExts[repoExt(p)] {
			in.missed(p, "source-over-read-limit")
		}
		return "", false
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		in.missed(p, "input-unreadable")
		return "", false
	}
	if want, ok := in.digests[p]; ok && want != bytesDigest(raw) {
		in.missed(p, "input-changed")
		return "", false
	}
	if bytes.IndexByte(raw[:min(len(raw), 8192)], 0) >= 0 {
		return "", false
	}
	return string(raw), true
}

func (in toolPlanInput) missed(p, reason string) {
	if in.unread != nil {
		in.unread[p] = reason
	}
}

func (in toolPlanInput) observe(key string, value any) {
	if in.observed != nil {
		in.observed[key] = value
	}
}
