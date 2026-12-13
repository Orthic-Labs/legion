package hooks

import "strings"

// PrePushBackupOnly reports whether refs is a non-empty, well-formed stream of
// pre-push records whose remote refs are all under refs/heads/backup/.
// Git supplies four fields separated by ASCII spaces or tabs per record. A
// malformed or missing record never grants the backup exception.
func PrePushBackupOnly(refs string) bool {
	if refs == "" {
		return false
	}
	seen := false
	lines := strings.Split(refs, "\n")
	for i, line := range lines {
		// A terminating newline is part of stdin framing, not a missing record.
		if i == len(lines)-1 && line == "" {
			continue
		}
		line = strings.TrimSuffix(line, "\r")
		fields := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(fields) != 4 {
			return false
		}
		seen = true
		if !strings.HasPrefix(fields[2], "refs/heads/backup/") || fields[2] == "refs/heads/backup/" {
			return false
		}
	}
	return seen
}

// MissingRuntimeActionFromRefs applies the pre-push missing-runtime policy to
// stdin records from a git hook.
func MissingRuntimeActionFromRefs(hook, refs string) RuntimeAction {
	return MissingRuntimeAction(hook, PrePushBackupOnly(refs))
}
