package hooks

import (
	"io"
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

func TestCodeRightEditsFromTheEnvironmentReachTheEditGuard(t *testing.T) {
	t.Setenv("CODERIGHT_HOOK_EVENT", "PreToolUse")
	t.Setenv("CODERIGHT_HOOK_SESSION", "cr-1")
	proj := t.TempDir()
	for tool, args := range map[string]string{
		"edit_file":   `{"path":"a.go","old_string":"x","new_string":"y"}`,
		"write_file":  `{"path":"a.go","content":"y"}`,
		"apply_patch": `{"patch":"*** Begin Patch\n*** Update File: a.go\n@@\n-x\n+y\n*** End Patch\n"}`,
	} {
		t.Setenv("CODERIGHT_HOOK_TOOL", tool)
		t.Setenv("CODERIGHT_HOOK_ARGS_JSON", args)
		env, err := DecodeEnvelope(HostCodeRight, "pre_tool", nil)
		if err != nil {
			t.Fatal(err)
		}
		env.ProjectRoot = proj
		if paths, err := NormalizedEditPaths(env, proj); err != nil || strings.Join(paths, ",") != "a.go" {
			t.Errorf("%s: paths %v %v", tool, paths, err)
		}
		if got, err := liveEditGuardCfg(t.Context(), nil, env, nil); err != nil || got.Decision == "deny" || got.Decision == "ask" {
			t.Errorf("%s: an ordinary edit is refused: %+v %v", tool, got, err)
		}
	}
}

type openPipe struct{ t *testing.T }

func (p openPipe) Read([]byte) (int, error) {
	p.t.Error("the hook read a pipe CodeRight may leave open")
	return 0, io.EOF
}

func TestCodeRightEventFromTheEnvironmentDoesNotReadStdin(t *testing.T) {
	t.Setenv("CODERIGHT_HOOK_EVENT", "SessionStart")
	var out, diag strings.Builder
	if code := RunHost(t.Context(), []string{"coderight", "session_start"}, openPipe{t}, &out, &diag, DispatchDependencies{}, nil, t.TempDir(), t.TempDir(), ""); code != 0 {
		t.Logf("exit %d without a store: %s", code, diag.String())
	}
}
