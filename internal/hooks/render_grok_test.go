package hooks

import "testing"

func TestGrokPayloadAndAnswer(t *testing.T) {
	env, err := DecodeEnvelope(HostGrok, "pre_tool", []byte(`{"hookEventName":"pre_tool_use","sessionId":"g-1","cwd":"/repo","toolName":"run_terminal_command","toolInput":{"command":"git push --force"},"toolUseId":"t1"}`))
	if err != nil || env.Session != "g-1" || env.Cwd != "/repo" || env.Tool == nil || env.Tool.Kind != "shell" || env.Tool.Command == nil || *env.Tool.Command != "git push --force" || env.Tool.ToolUseID != "t1" {
		t.Fatalf("%+v %v", env, err)
	}
	for _, decision := range []string{"deny", "ask", "halt"} {
		if out, err := renderGrok("pre_tool", HookResult{Decision: decision, Reason: "no"}); err != nil || out != `{"decision":"deny","reason":"no"}`+"\n" && out != `{"decision":"deny","reason":"no"}` {
			t.Errorf("%s: %q %v", decision, out, err)
		}
	}
	if out, _ := renderGrok("pre_tool", HookResult{Decision: "allow", Context: "x"}); out != "" {
		t.Errorf("an allowed call is answered: %q", out)
	}
	if out, _ := renderGrok("prompt", HookResult{Context: "rules"}); out != "" {
		t.Errorf("Grok ignores a prompt's answer: %q", out)
	}
}
