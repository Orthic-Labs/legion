package hooks

// renderGrok writes Grok Build's answer. Grok reads a hook's output for a tool
// call only, and knows allow and deny there; it ignores every other event's.
func renderGrok(event string, d HookResult) (string, error) {
	if event != "pre_tool" || (d.Decision != "deny" && d.Decision != "ask" && d.Decision != "halt") {
		return "", nil
	}
	return dumpHook(map[string]any{"decision": "deny", "reason": firstNonEmpty(d.Reason, "refused by Legion")})
}
