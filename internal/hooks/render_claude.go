package hooks

// renderClaude ports core/lib/harness.py:_render_claude. d is already
// canonical and filled; dumpHook and hookSpecific provide shared JSON
// encoding and Claude event-name mapping.
func renderClaude(event string, d HookResult) (string, error) {
	ctx, msg := d.Context, d.UserMessage
	if d.Decision == "halt" {
		out := map[string]any{"continue": false, "stopReason": d.Reason}
		if out["stopReason"] == "" {
			out["stopReason"] = "halted"
		}
		if msg != "" {
			out["systemMessage"] = msg
		}
		return dumpHook(out)
	}

	if event == "session_start" {
		if msg != "" {
			out := map[string]any{"systemMessage": msg}
			for k, v := range hookSpecific(event, map[string]any{"additionalContext": ctx}) {
				out[k] = v
			}
			return dumpHook(out)
		}
		if ctx != "" {
			return ctx + "\n", nil
		}
		return "", nil
	}
	if event == "pre_compact" {
		if ctx != "" {
			return ctx + "\n", nil
		}
		return "", nil
	}
	if event == "pre_tool" {
		out := map[string]any{}
		if d.Decision == "deny" || d.Decision == "ask" {
			out = hookSpecific(event, map[string]any{
				"permissionDecision":       d.Decision,
				"permissionDecisionReason": d.Reason,
				"additionalContext":        ctx,
			})
		} else if ctx != "" {
			out = hookSpecific(event, map[string]any{"additionalContext": ctx})
		}
		if msg != "" {
			out["systemMessage"] = msg
		}
		if len(out) == 0 {
			return "", nil
		}
		return dumpHook(out)
	}
	if event == "post_tool" {
		out := map[string]any{}
		if d.ReplaceOutput != nil {
			out = hookSpecific(event, map[string]any{"updatedToolOutput": d.ReplaceOutput, "additionalContext": ctx})
		} else if ctx != "" {
			out = hookSpecific(event, map[string]any{"additionalContext": ctx})
		}
		if msg != "" {
			out["systemMessage"] = msg
		}
		if len(out) == 0 {
			return "", nil
		}
		return dumpHook(out)
	}
	if event == "stop" {
		if d.Decision == "deny" {
			return dumpHook(map[string]any{"decision": "block", "reason": d.Reason})
		}
		if msg != "" {
			return dumpHook(map[string]any{"systemMessage": msg})
		}
		return "", nil
	}
	out := map[string]any{}
	if ctx != "" {
		out = hookSpecific(event, map[string]any{"additionalContext": ctx})
	}
	if msg != "" {
		out["systemMessage"] = msg
	}
	if len(out) == 0 {
		return "", nil
	}
	return dumpHook(out)
}
