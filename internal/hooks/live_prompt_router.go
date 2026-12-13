package hooks

import (
	"context"
	"strings"
)

// livePromptRouter is deterministic tier-0 routing for live hooks. It emits
// the same public route-line shape as core/router/classify.route_line.
func livePromptRouter(_ context.Context, env Envelope) (HookResult, error) {
	if env.Prompt == nil || !livePromptTyped(*env.Prompt) {
		return HookResult{}, nil
	}
	text := strings.ToLower(strings.TrimSpace(*env.Prompt))
	role, intent, risk, domain := "", "do", "L0", "other"
	if strings.Contains(text, "design") || strings.Contains(text, "proposal") || strings.Contains(text, "compare") {
		intent, risk = "design", "L2"
	}
	if strings.Contains(text, "test") || strings.Contains(text, "build") || strings.Contains(text, "code") || strings.Contains(text, "src/") {
		domain = "engineering"
	}
	for _, item := range []struct{ key, name string }{{"independent review", "oracle"}, {"check my work", "oracle"}, {"debug", "legion"}, {"fix", "alchemist"}, {"implement", "alchemist"}, {"design", "sage"}} {
		if strings.Contains(text, item.key) {
			role = item.name
			if role == "alchemist" {
				risk = "L1"
			}
			break
		}
	}
	if role == "" && (strings.Contains(text, "critical") || strings.Contains(text, "production")) {
		role, risk = "alchemist-specialist", "L3"
	}
	line := "legion route: role=" + role + "; intent=" + intent + "; risk=" + risk + "; domain=" + domain
	return HookResult{Context: line}, nil
}
