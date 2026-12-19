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
	if event == "post_compact" {
		// Claude Code rejects hookSpecificOutput on PostCompact (measured on
		// 2.1.346), so nothing reaches the model from here. The state is
		// carried by session_start with source compact.
		if msg != "" {
			return dumpHook(map[string]any{"systemMessage": msg})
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
			out := map[string]any{"decision": "block", "reason": d.Reason}
			if msg != "" {
				out["systemMessage"] = msg
			}
			return dumpHook(out)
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
