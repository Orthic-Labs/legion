package hooks

// renderAgy ports core/lib/harness.py:_render_agy. d is already canonical and
// filled; shared helpers own JSON encoding and replacement normalization.
// Steps follow https://antigravity.google/docs/hooks/: systemMessage and
// errorMessage are objects, not strings.
func renderAgy(event string, d HookResult) (string, error) {
	ctx := d.Context
	if event == "pre_tool" {
		if d.Decision == "deny" || d.Decision == "ask" {
			decision := d.Decision
			if decision == "ask" {
				decision = "deny"
			}
			return dumpHook(map[string]any{"decision": decision, "reason": d.Reason})
		}
		if d.UserMessage != "" {
			// The checks did not run on this call: an allow must say so.
			return dumpHook(map[string]any{"decision": "allow", "reason": d.UserMessage})
		}
		return dumpHook(map[string]any{"decision": "allow"})
	}
	if event == "session_start" || event == "prompt" {
		if d.Decision == "halt" {
			reason := d.Reason
			if reason == "" {
				reason = "halted"
			}
			return dumpHook(map[string]any{
				"terminationBehavior": "terminate",
				"injectSteps":         []map[string]any{{"errorMessage": map[string]any{"userMessage": reason}}},
			})
		}
		text := ""
		if ctx != "" {
			text = ctx
		}
		if d.UserMessage != "" {
			if text != "" {
				text += "\n"
			}
			text += d.UserMessage
		}
		if text != "" {
			return dumpHook(map[string]any{"injectSteps": []map[string]any{{"systemMessage": map[string]any{"systemMessage": text}}}})
		}
		return dumpHook(map[string]any{})
	}
	if event == "stop" {
		if d.Decision == "deny" {
			return dumpHook(map[string]any{"decision": "continue", "reason": d.Reason})
		}
		return dumpHook(map[string]any{})
	}
	return "{}", nil
}
