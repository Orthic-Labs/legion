package hooks

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestHostRoundTripFixtures exercises the pure cross-host path represented by
// DecodeEnvelope -> PlanEnvelope -> MergeResults -> Render. Fixtures are raw
// host payloads only; no handler, process, or host side effect is involved.
func TestHostRoundTripFixtures(t *testing.T) {
	tests := []struct {
		name, host, hook, raw, wantEvent, wantKey, wantJSON string
	}{
		{
			"claude alias post_web",
			HostClaude, "post_web",
			`{"session_id":"claude-1","tool_name":"Bash","tool_input":{"command":"pwd"},"tool_response":{"stdout":"ok"}}`,
			"post_tool", "post_tool", `{"hookSpecificOutput":{"hookEventName":"PostToolUse","additionalContext":"seen"}}`,
		},
		{
			"codex pre_tool ask",
			HostCodex, "pre_tool",
			`{"session_id":"codex-1","tool_name":"Bash","tool_input":{"command":"go test"}}`,
			"pre_tool", "pre_tool_shell", `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"confirm"}}`,
		},
		{
			"muse alias post_batch replacement",
			HostMuse, "post_batch",
			`{"session_id":"muse-1","tool_calls":[{"tool_name":"Read","tool_input":{"path":"x"},"tool_response":{"stdout":"old"}}]}`,
			"post_tool_batch", "post_tool_batch", `{"decision":"block","reason":"new output\n\nmerged context"}`,
		},
		{
			"coderight native alias post_batch",
			HostCodeRight, "post_batch",
			`{"v":1,"event":"post_batch","session":"right-1","cwd":"C:\\repo","tool":{"name":"Read","kind":"other","input":{"path":"x"}},"calls":[{"name":"Read","output":"old"}]}`,
			"post_tool_batch", "post_tool_batch", `{"decision":"allow","reason":"","context":"merged context","user_message":"","replace_output":{"stdout":"new output"}}`,
		},
		{
			"agy prompt", HostAgy, "prompt", `{"prompt":"continue"}`,
			"prompt", "prompt", `{"injectSteps":[{"systemMessage":{"systemMessage":"seen"}}]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env, err := DecodeEnvelope(tt.host, tt.hook, []byte(tt.raw))
			if err != nil {
				t.Fatal(err)
			}
			if env.Event != tt.wantEvent {
				t.Fatalf("event = %q, want %q", env.Event, tt.wantEvent)
			}
			plan := PlanEnvelope(env, "")
			if plan.Key != tt.wantKey {
				t.Fatalf("plan key = %q, want %q", plan.Key, tt.wantKey)
			}

			partial := HookResult{}
			switch tt.host {
			case HostCodex:
				partial = HookResult{Decision: "ask", Reason: "confirm"}
			default:
				partial = HookResult{Context: "seen"}
			}
			if tt.host == HostMuse || tt.host == HostCodeRight {
				partial = HookResult{ReplaceOutput: map[string]any{"stdout": "new output"}, Context: "merged context"}
			}
			merged := MergeResults([]HookResult{partial})
			got, err := Render(tt.host, tt.hook, merged)
			if err != nil {
				t.Fatal(err)
			}
			assertJSONEqual(t, got, tt.wantJSON)
		})
	}
}

func TestPreInvocationConditionalRoundTrip(t *testing.T) {
	for _, host := range []string{HostClaude, HostCodex, HostMuse, HostCodeRight} {
		t.Run(host, func(t *testing.T) {
			raw := `{"session_id":"s-1","prompt":"continue"}`
			if host == HostCodeRight {
				raw = `{"v":1,"event":"pre_invocation","session":"s-1","prompt":"continue"}`
			}
			env, err := DecodeEnvelope(host, "pre_invocation", []byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			plan := PlanEnvelope(env, "")
			if plan.Key != "pre_invocation" || len(plan.Handlers) != 1 || plan.Handlers[0] != "pre_invocation" {
				t.Fatalf("conditional plan = %+v", plan)
			}
			prompt := PlanFor("prompt", "", "")
			if !reflect.DeepEqual(plan.OnNewPrompt, prompt.Handlers) {
				t.Fatalf("on-new-prompt = %v, want %v", plan.OnNewPrompt, prompt.Handlers)
			}
			got, err := Render(host, "pre_invocation", MergeResults([]HookResult{{Context: "continue"}}))
			if err != nil {
				t.Fatal(err)
			}
			if host == HostCodeRight {
				assertJSONEqual(t, got, `{"decision":"allow","reason":"","context":"continue","user_message":"","replace_output":null}`)
				return
			}
			assertJSONEqual(t, got, `{"hookSpecificOutput":{"additionalContext":"continue","hookEventName":"UserPromptSubmit"}}`)
		})
	}
}

func assertJSONEqual(t *testing.T, got, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal([]byte(got), &gotValue); err != nil {
		t.Fatalf("rendered %q is not JSON: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("rendered = %#v, want %#v", gotValue, wantValue)
	}
}
