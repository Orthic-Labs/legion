package host

import "os"

// Discover never infers a client from installation directories. A client is
// discovered only from its session marker or an explicitly supplied selector.
func Discover(e Evidence) []Client {
	get := func(name string) string {
		if e.Environment != nil {
			return e.Environment[name]
		}
		return ""
	}
	clients := []Client{
		{ID: "claude-code", DisplayName: "Claude Code", Mechanism: "claude-native-plugin"},
		{ID: "codex", DisplayName: "Codex", Mechanism: "codex-agent-plugins", ExplicitOnly: true},
		{ID: "cursor", DisplayName: "Cursor", Mechanism: "cursor-agent-plugins"},
		{ID: "pi", DisplayName: "Pi", Mechanism: "pi-skills-only", ExplicitOnly: true},
		{ID: "antigravity", DisplayName: "Antigravity", Mechanism: "antigravity-agent-plugins-portable-core"},
		{ID: "devin", DisplayName: "Devin", Mechanism: "devin-user-surfaces"},
	}
	for i := range clients {
		switch clients[i].ID {
		case "claude-code":
			clients[i].Detected = get("CLAUDECODE") != "" && get("CLAUDE_CODE_SESSION_ID") != ""
		case "codex":
			clients[i].Detected = get("CODEX_THREAD_ID") != "" || get("CODEX_SESSION_ID") != ""
		default:
			clients[i].Detected = false
		}
	}
	return clients
}

func EnvironmentEvidence() Evidence {
	keys := []string{"CLAUDECODE", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID", "CODEX_SESSION_ID"}
	e := Evidence{Environment: map[string]string{}}
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			e.Environment[k] = v
		}
	}
	return e
}
