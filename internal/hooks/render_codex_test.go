package hooks

import (
	"encoding/json"
	"testing"
)

func TestRenderCodexMuseFixtures(t *testing.T) {
	tests := []struct {
		name, host, event string
		decision          HookResult
		want              string
	}{
		{"halt default reason", HostMuse, "prompt", HookResult{Decision: "halt"}, `{"continue":false,"stopReason":"halted"}`},
		{"prompt context message", HostMuse, "prompt", HookResult{Context: "ctx", UserMessage: "msg"}, `{"hookSpecificOutput":{"additionalContext":"ctx","hookEventName":"UserPromptSubmit"},"systemMessage":"msg"}`},
		{"codex ask denied", HostCodex, "pre_tool", HookResult{Decision: "ask", Reason: "why"}, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"why"}}`},
		{"unknown host ask retained", "future", "pre_tool", HookResult{Decision: "ask", Reason: "why"}, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"why"}}`},
		{"replacement object stdout", HostMuse, "post_tool_batch", HookResult{ReplaceOutput: map[string]any{"stdout": "out"}, Context: "ctx"}, `{"decision":"block","reason":"out\n\nctx"}`},
		{"stop deny", HostCodex, "stop", HookResult{Decision: "deny", Reason: "blocked"}, `{"decision":"block","reason":"blocked"}`},
		{"unknown event", HostMuse, "model_switch", HookResult{Context: "ctx", UserMessage: "msg"}, `{}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := renderCodexMuse(tt.host, tt.event, FillDecision(tt.decision))
			if err != nil {
				t.Fatal(err)
			}
			var gotJSON, wantJSON any
			if err := json.Unmarshal([]byte(got), &gotJSON); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tt.want), &wantJSON); err != nil {
				t.Fatal(err)
			}
			gotBytes, _ := json.Marshal(gotJSON)
			wantBytes, _ := json.Marshal(wantJSON)
			if string(gotBytes) != string(wantBytes) {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}
