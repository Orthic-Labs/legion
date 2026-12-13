package hooks

import (
	"encoding/json"
	"testing"
)

func TestNativeToolFull(t *testing.T) {
	raw := json.RawMessage(`{"name":"Bash","kind":"custom","input":{"command":"ls"},"command":"ls -la","output":"ok","output_obj":{"stdout":"ok"},"exit_code":3}`)
	tool := nativeTool(raw)
	if tool == nil {
		t.Fatal("nil tool")
	}
	if tool.Name != "Bash" || tool.Kind != "custom" {
		t.Fatalf("name/kind %q %q", tool.Name, tool.Kind)
	}
	if string(tool.Input["command"]) != `"ls"` {
		t.Fatalf("input %v", tool.Input)
	}
	if tool.Command == nil || *tool.Command != "ls -la" {
		t.Fatalf("command %v", tool.Command)
	}
	if tool.Output == nil || *tool.Output != "ok" {
		t.Fatalf("output %v", tool.Output)
	}
	if string(tool.OutputObj) != `{"stdout":"ok"}` {
		t.Fatalf("output_obj %s", tool.OutputObj)
	}
	if tool.ExitCode == nil || *tool.ExitCode != 3 {
		t.Fatalf("exit %v", tool.ExitCode)
	}
}

func TestNativeToolDoesNotGuess(t *testing.T) {
	tool := nativeTool(json.RawMessage(`{"name":"bash","input":{"cmd":"ls"}}`))
	if tool == nil {
		t.Fatal("nil tool")
	}
	if tool.Kind != "" {
		t.Fatalf("kind guessed %q", tool.Kind)
	}
	if tool.Command != nil || tool.Output != nil || tool.ExitCode != nil || tool.OutputObj != nil {
		t.Fatalf("fields invented %+v", tool)
	}
}

func TestNativeToolNullAndMistypedFields(t *testing.T) {
	validNulls := json.RawMessage(`{"name":"x","kind":null,"input":null,"command":null,"output":null,"output_obj":null,"exit_code":null}`)
	tool := nativeTool(validNulls)
	if tool == nil {
		t.Fatal("nil for valid name with null siblings")
	}
	if tool.Name != "x" || tool.Kind != "" {
		t.Fatalf("valid name not preserved: %q %q", tool.Name, tool.Kind)
	}
	if tool.Input == nil || len(tool.Input) != 0 || tool.Command != nil || tool.Output != nil || tool.ExitCode != nil || tool.OutputObj != nil {
		t.Fatalf("null fields not ignored: %+v", tool)
	}

	for _, c := range []string{
		`{"name":7,"kind":[],"input":"ls","command":5,"output":{},"exit_code":"1"}`,
		`{"exit_code":true}`,
		`{"exit_code":1.5}`,
	} {
		tool := nativeTool(json.RawMessage(c))
		if tool == nil {
			t.Fatalf("nil for %s", c)
		}
		if tool.Input == nil || len(tool.Input) != 0 {
			t.Fatalf("input for %s: %v", c, tool.Input)
		}
		if tool.Command != nil || tool.Output != nil || tool.ExitCode != nil || tool.OutputObj != nil {
			t.Fatalf("fields set for %s: %+v", c, tool)
		}
		if tool.Name != "" || tool.Kind != "" {
			t.Fatalf("name/kind set for %s: %q %q", c, tool.Name, tool.Kind)
		}
	}
}

func TestNativeToolEmptyStringsPreserved(t *testing.T) {
	tool := nativeTool(json.RawMessage(`{"name":"a","command":"","output":""}`))
	if tool == nil || tool.Command == nil || tool.Output == nil || *tool.Command != "" || *tool.Output != "" {
		t.Fatalf("empty strings lost %+v", tool)
	}
}

func TestNativeToolNotObject(t *testing.T) {
	for _, c := range []string{``, `null`, `[]`, `"bash"`, `7`, `{`, `true`} {
		if tool := nativeTool(json.RawMessage(c)); tool != nil {
			t.Fatalf("expected nil for %q, got %+v", c, tool)
		}
	}
}

func TestNativeToolLeavesRawUntouched(t *testing.T) {
	raw := json.RawMessage(`{"name":"a","input":{"k":1}}`)
	before := string(raw)
	nativeTool(raw)
	if string(raw) != before {
		t.Fatalf("raw mutated %s", raw)
	}
}

func TestNativeToolViewPreservesOriginal(t *testing.T) {
	env := mustDecode(t, "coderight", "pre_tool", `{"tool":{"kind":"shell","command":"ls","extra":42}}`)
	if env.Tool == nil || env.Tool.Kind != "shell" || env.Tool.Command == nil || *env.Tool.Command != "ls" || string(env.Native["tool"]) != `{"kind":"shell","command":"ls","extra":42}` {
		t.Fatalf("native tool: %+v", env)
	}
}
