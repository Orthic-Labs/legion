package hooks

import (
	"encoding/json"
	"testing"
)

func classifyTool(kind, name string, input map[string]json.RawMessage) Envelope {
	return Envelope{Event: "pre_tool", Tool: &Tool{Kind: kind, Name: name, Input: input}}
}

// No shell command has a class that a failed hook could refuse, whatever it
// says and even when the host sent none (C04 22D-1).
func TestClassifyOperationReadsAShellCommandAsRead(t *testing.T) {
	for _, cmd := range []string{"", "git push origin main", "gate preflight .", "go test ./...", "rm -rf /", "git status"} {
		env := classifyTool("shell", "bash", map[string]json.RawMessage{})
		if cmd != "" {
			env.Tool.Command = &cmd
		}
		if got, err := ClassifyOperation(env, `C:\repo`, ClassificationPolicy{}); err != nil || got != OpRead {
			t.Fatalf("%q: got %q, err %v", cmd, got, err)
		}
	}
}

func TestClassifyOperationEditUsesNormalizedProtectedPolicy(t *testing.T) {
	env := classifyTool("edit", "edit", map[string]json.RawMessage{"file_path": json.RawMessage(`".legion/config.json"`)})
	got, err := ClassifyOperation(env, `C:\repo`, ClassificationPolicy{ProtectedPath: func(path string) bool { return path == ".legion/config.json" }})
	if err != nil || got != OpProtectedEdit {
		t.Fatalf("got %q, err %v", got, err)
	}
	if got, err := ClassifyOperation(classifyTool("edit", "edit", nil), `C:\repo`, ClassificationPolicy{ProtectedPath: func(string) bool { return false }}); err != nil || got != OpProtectedEdit {
		t.Fatalf("malformed edit must fail closed: got %q, err %v", got, err)
	}
}

func TestClassifyOperationRealProtectedPath(t *testing.T) {
	env := classifyTool("edit", "edit", map[string]json.RawMessage{"file_path": json.RawMessage(`"config.json"`)})
	got, err := ClassifyOperation(env, `C:\repo`, ClassificationPolicy{
		RealProtectedPath: func(path string) (string, error) {
			if path == "config.json" {
				return `.legion/config.json`, nil
			}
			return path, nil
		},
		ProtectedPath: func(path string) bool { return path == `.legion/config.json` },
	})
	if err != nil || got != OpProtectedEdit {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestClassifyOperationStopClaim(t *testing.T) {
	got, err := ClassifyOperation(Envelope{Event: "stop"}, "", ClassificationPolicy{})
	if err != nil || got != OpClaim {
		t.Fatalf("got %q, err %v", got, err)
	}
}
