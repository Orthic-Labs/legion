package hooks

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRenderClaudeFixtures(t *testing.T) {
	tests := []struct {
		name  string
		event string
		d     HookResult
		want  any
		raw   string
	}{
		{"halt default", "prompt", HookResult{Decision: "halt"}, map[string]any{"continue": false, "stopReason": "halted"}, ""},
		{"halt message", "prompt", HookResult{Decision: "halt", Reason: "stop", UserMessage: "no"}, map[string]any{"continue": false, "stopReason": "stop", "systemMessage": "no"}, ""},
		{"session context raw", "session_start", HookResult{Context: "ctx"}, nil, "ctx\n"},
		{"pre compact blank", "pre_compact", HookResult{}, nil, ""},
		{"pre tool deny", "pre_tool", HookResult{Decision: "deny", Reason: "why", Context: "ctx", UserMessage: "msg"}, map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "why", "additionalContext": "ctx"}, "systemMessage": "msg"}, ""},
		{"post tool replace", "post_tool", HookResult{ReplaceOutput: "new"}, map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PostToolUse", "updatedToolOutput": "new"}}, ""},
		{"stop deny", "stop", HookResult{Decision: "deny", Reason: "blocked"}, map[string]any{"decision": "block", "reason": "blocked"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := renderClaude(tt.event, tt.d)
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == nil {
				if got != tt.raw {
					t.Fatalf("raw = %q, want %q", got, tt.raw)
				}
				return
			}
			var decoded any
			if err := json.Unmarshal([]byte(got), &decoded); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(decoded, tt.want) {
				t.Fatalf("json = %#v, want %#v", decoded, tt.want)
			}
		})
	}
}
