package hooks

import (
	"strings"
	"testing"
)

func TestCodeRightEventFromTheEnvironment(t *testing.T) {
	t.Setenv("CODERIGHT_HOOK_EVENT", "PreToolUse")
	t.Setenv("CODERIGHT_HOOK_SESSION", "cr-1")
	t.Setenv("CODERIGHT_HOOK_TOOL", "bash")
	t.Setenv("CODERIGHT_HOOK_ARGS_JSON", `{"command":"git push --force"}`)
	env, err := DecodeEnvelope(HostCodeRight, "pre_tool", nil)
	if err != nil || env.Session != "cr-1" || env.Tool == nil || env.Tool.Kind != "shell" || env.Tool.Command == nil || *env.Tool.Command != "git push --force" || env.Cwd == "" {
		t.Fatalf("%+v %v", env, err)
	}
	if out, _ := renderCodeRightEnv(HookResult{Decision: "allow"}); out != "" {
		t.Errorf("an allowed call must leave CodeRight's own approval alone: %q", out)
	}
	if out, _ := renderCodeRightEnv(HookResult{Decision: "deny", Reason: "no", Context: "why"}); !strings.Contains(out, `"decision":"deny"`) || !strings.Contains(out, `"additionalContext":"why"`) {
		t.Errorf("deny: %q", out)
	}
	if out, _ := renderCodeRightEnv(HookResult{Decision: "halt"}); !strings.Contains(out, `"continue":false`) {
		t.Errorf("halt: %q", out)
	}
}

func TestCodeRightEventOnStdinIsUnchanged(t *testing.T) {
	t.Setenv("CODERIGHT_HOOK_EVENT", "")
	env, err := DecodeEnvelope(HostCodeRight, "prompt", []byte(`{"session":"s","cwd":"/r","prompt":"hi"}`))
	if err != nil || env.Session != "s" || env.Prompt == nil || *env.Prompt != "hi" {
		t.Fatalf("%+v %v", env, err)
	}
}
