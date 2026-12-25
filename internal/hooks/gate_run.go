package hooks

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Gate prints the id of its run as "run <id>", as "run_id" in JSON, or alone when
// the run goes on by itself. Older versions print only where a run's logs are.
var (
	gateRunID   = regexp.MustCompile(`^\d{20}-[0-9a-f]{6}$`)
	gateRunSaid = regexp.MustCompile(`(?m)^run (\d{20}-[0-9a-f]{6})(?::|\s*$)|"run_id"\s*:\s*"(\d{20}-[0-9a-f]{6})"`)
	gateRunBare = regexp.MustCompile(`(?m)^(\d{20}-[0-9a-f]{6})()\s*$`)
	gateJob     = regexp.MustCompile(`((?:[A-Za-z]:[/\\]|/)[^/\\\r\n][^\r\n]*?[/\\]jobs[/\\]\d{20}-[0-9a-f]{6})[/\\]`)
)

// gateRunOf is the id of the Gate run that a finished call shows, "" when it
// shows none or more than one. Nothing is guessed from the time or the folder.
func gateRunOf(tool *Tool) string {
	if tool == nil || tool.Command == nil || tool.Output == nil || !runsGate(*tool.Command) {
		return ""
	}
	id := ""
	one := func(found string) bool {
		same := id == "" || id == found
		id = found
		return same
	}
	said := gateRunSaid.FindAllStringSubmatch(*tool.Output, -1)
	if strings.Contains(*tool.Command, "--detach") {
		said = append(said, gateRunBare.FindAllStringSubmatch(*tool.Output, -1)...)
	}
	for _, m := range said {
		if !one(m[1] + m[2]) {
			return ""
		}
	}
	if id != "" {
		return id
	}
	read := map[string]bool{}
	for _, m := range gateJob.FindAllStringSubmatch(*tool.Output, -1) {
		if read[m[1]] {
			continue
		}
		read[m[1]] = true
		raw, err := os.ReadFile(filepath.Join(m[1], "run"))
		if text := strings.TrimSpace(string(raw)); err != nil || !gateRunID.MatchString(text) || !one(text) {
			return ""
		}
	}
	return id
}

func runsGate(command string) bool {
	for _, e := range ParseShellEntries(strings.ReplaceAll(command, "\r", "")) {
		if strings.EqualFold(e.Exe, "gate") || strings.EqualFold(e.Exe, "gate.exe") {
			return true
		}
	}
	return false
}
