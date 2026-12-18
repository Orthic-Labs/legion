package qualify

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("QUALIFY_HELPER") == "1" {
		os.Exit(helperHook())
	}
	os.Exit(m.Run())
}

func helperHook() int {
	raw, _ := io.ReadAll(os.Stdin)
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil {
		return 1
	}
	tool, _ := body["tool"].(map[string]any)
	command, _ := tool["command"].(string)
	prompt, _ := body["prompt"].(string)
	out := map[string]any{}
	switch {
	case body["event"] == "pre_tool" && strings.Contains(command, "git push"):
		out = map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PreToolUse",
			"permissionDecision": "deny", "permissionDecisionReason": "push"}, "code": "push_policy"}
	case body["event"] == "prompt" && strings.Contains(prompt, "never"):
		out = map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "UserPromptSubmit",
			"permissionDecision": "allow"}}
	}
	text, _ := json.Marshal(out)
	os.Stdout.Write(text)
	return 0
}

func helperDispatcher(t *testing.T) Dispatcher {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("QUALIFY_HELPER", "1")
	return Dispatcher{Hook: exe, Home: t.TempDir()}
}

func fakeHookFile(t *testing.T) string {
	t.Helper()
	file := t.TempDir() + "/hook"
	if err := os.WriteFile(file, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return file
}
