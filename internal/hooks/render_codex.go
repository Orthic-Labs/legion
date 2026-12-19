package hooks

// renderCodexMuse ports harness._render_codex_muse. Inputs are already
// canonicalized and filled by Render.
func renderCodexMuse(host, event string, d HookResult) (string, error) {
	ctx, msg := d.Context, d.UserMessage
	if d.Decision == "halt" {
		return dumpHook(map[string]any{
			"continue":   false,
			"stopReason": firstNonEmpty(d.Reason, "halted"),
		})
	}

	switch event {
	case "session_start", "prompt", "subagent_start":
		out := map[string]any{}
		if ctx != "" {
			out = hookSpecific(event, map[string]any{"additionalContext": ctx})
		}
		if msg != "" {
			out["systemMessage"] = msg
		}
		return dumpHook(out)

	case "pre_tool":
		decision := d.Decision
		if decision == "ask" && host == HostCodex {
			decision = "deny"
		}
		if decision == "deny" || decision == "ask" {
			return dumpHook(hookSpecific(event, map[string]any{
				"permissionDecision":       decision,
				"permissionDecisionReason": d.Reason,
				"additionalContext":        ctx,
			}))
		}
		if ctx != "" {
			return dumpHook(hookSpecific(event, map[string]any{"additionalContext": ctx}))
		}
		return dumpHook(map[string]any{})

	case "post_tool", "post_tool_batch":
		if d.ReplaceOutput != nil {
			text := replacementText(d.ReplaceOutput)
			if ctx != "" {
				text += "\n\n" + ctx
			}
			return dumpHook(map[string]any{"decision": "block", "reason": text})
		}
		if ctx != "" {
			return dumpHook(hookSpecific("post_tool", map[string]any{"additionalContext": ctx}))
		}
		return dumpHook(map[string]any{})

	case "stop":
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
		return dumpHook(map[string]any{})
	default:
		return dumpHook(map[string]any{})
	}
}

func firstNonEmpty(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}
