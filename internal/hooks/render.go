package hooks

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Render formats a merged decision for the receiving host. It never invokes
// handlers or writes to the host. The caller owns exactly-once delivery.
func Render(host, event string, decision HookResult) (string, error) {
	d := FillDecision(decision)
	event = CanonicalEvent(event)
	switch host {
	case HostCodeRight:
		if codeRightByEnv() {
			return renderCodeRightEnv(d)
		}
		return dumpHook(d)
	case HostClaude:
		return renderClaude(event, d)
	case HostGrok:
		return renderGrok(event, d)
	case HostAgy:
		return renderAgy(event, d)
	default:
		return renderCodexMuse(host, event, d)
	}
}

func dumpHook(value any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

var hostEventNames = map[string]string{
	"session_start": "SessionStart", "prompt": "UserPromptSubmit", "pre_tool": "PreToolUse", "post_tool": "PostToolUse",
	"post_tool_failure": "PostToolUseFailure",
	"post_tool_batch":   "PostToolBatch", "stop": "Stop", "pre_compact": "PreCompact", "post_compact": "PostCompact",
	"subagent_start": "SubagentStart", "model_switch": "PreModelSwitch",
}

func hookSpecific(event string, fields map[string]any) map[string]any {
	name, ok := hostEventNames[event]
	if !ok {
		name = event
	}
	output := map[string]any{"hookEventName": name}
	for k, v := range fields {
		if v != nil && v != "" {
			output[k] = v
		}
	}
	return map[string]any{"hookSpecificOutput": output}
}

func replacementText(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) == nil {
		if text, ok := asString(obj["stdout"]); ok && text != "" {
			return text
		}
	}
	return responseText(raw)
}
