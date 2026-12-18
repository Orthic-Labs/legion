package hooks

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRenderAgyFixtures(t *testing.T) {
	tests := []struct {
		name, event string
		d           HookResult
		want        any
	}{
		{"pre tool ask", "pre_tool", HookResult{Decision: "ask", Reason: "confirm"}, map[string]any{"decision": "deny", "reason": "confirm"}},
		{"pre tool allow", "pre_tool", HookResult{Decision: "allow"}, map[string]any{"decision": "allow"}},
		{"prompt halt default", "prompt", HookResult{Decision: "halt"}, map[string]any{"terminationBehavior": "terminate", "injectSteps": []any{map[string]any{"errorMessage": map[string]any{"userMessage": "halted"}}}}},
		{"session message", "session_start", HookResult{Context: "ctx", UserMessage: "msg"}, map[string]any{"injectSteps": []any{map[string]any{"systemMessage": map[string]any{"systemMessage": "ctx\nmsg"}}}}},
		{"stop deny", "stop", HookResult{Decision: "deny", Reason: "blocked"}, map[string]any{"decision": "continue", "reason": "blocked"}},
		{"unknown", "post_tool", HookResult{Context: "ctx"}, map[string]any{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := renderAgy(tt.event, tt.d)
			if err != nil {
				t.Fatal(err)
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
