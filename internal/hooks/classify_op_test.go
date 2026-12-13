package hooks

import (
	"encoding/json"
	"strings"
	"testing"
)

func classifyTool(kind, name string, input map[string]json.RawMessage) Envelope {
	return Envelope{Event: "pre_tool", Tool: &Tool{Kind: kind, Name: name, Input: input}}
}

func TestClassifyOperationFailureClasses(t *testing.T) {
	cmd := "git status"
	got, err := ClassifyOperation(classifyTool("shell", "bash", map[string]json.RawMessage{}), `C:\repo`, ClassificationPolicy{Build: func(string) bool { return false }})
	if err == nil || got != "" {
		t.Fatalf("missing command: got %q, err %v", got, err)
	}
	tests := []struct {
		name string
		cmd  string
		want OperationClass
	}{
		{"destructive", "git push origin main", OpDestructive},
		{"class a", "rightkit-host-gate --to check", OpClassA},
		{"build", "go test ./...", OpBuild},
		{"read", "git status", OpRead},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmd = tc.cmd
			env := classifyTool("shell", "bash", map[string]json.RawMessage{})
			env.Tool.Command = &cmd
			got, err := ClassifyOperation(env, `C:\repo`, ClassificationPolicy{Build: func(s string) bool { return strings.Contains(s, "go test") }})
			if err != nil || got != tc.want {
				t.Fatalf("got %q, err %v; want %q", got, err, tc.want)
			}
		})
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

func TestClassifyOperationBuildWinsOverCompoundClassA(t *testing.T) {
	cmd := "rightkit-host-gate --to check && go build ./..."
	env := classifyTool("shell", "bash", nil)
	env.Tool.Command = &cmd
	got, err := ClassifyOperation(env, `C:\repo`, ClassificationPolicy{Build: func(command string) bool { return strings.HasPrefix(command, "go build") }})
	if err != nil || got != OpBuild {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestClassifyOperationWrappedBuildKeepsArguments(t *testing.T) {
	cmd := "env FOO=1 go build -o out ./cmd"
	env := classifyTool("shell", "bash", nil)
	env.Tool.Command = &cmd
	got, err := ClassifyOperation(env, `C:\repo`, ClassificationPolicy{Build: func(command string) bool { return command == "go build -o out ./cmd" }})
	if err != nil || got != OpBuild {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestClassifyOperationStopClaim(t *testing.T) {
	got, err := ClassifyOperation(Envelope{Event: "stop"}, "", ClassificationPolicy{})
	if err != nil || got != OpClaim {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestHeredocDataIsNotACommand(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    OperationClass
	}{
		{"cat <<EOF\nrightkit-host-gate --to check\nEOF", OpRead},
		{"cat <<'END'\ngit push\nEND\ngo build ./...", OpBuild},
		{"cat <<<VALUE\ngit push", OpDestructive},
	} {
		env := classifyTool("shell", "bash", nil)
		env.Tool.Command = &tc.command
		got, err := ClassifyOperation(env, "", ClassificationPolicy{Build: func(s string) bool { return strings.HasPrefix(s, "go build") }})
		if err != nil || got != tc.want {
			t.Fatalf("%q: got %v, %v", tc.command, got, err)
		}
	}
}

func TestShellWrapperRetainsExecutableArguments(t *testing.T) {
	for _, cmd := range []string{"bash -c 'go build ./cmd'", "pwsh -command \"go build ./cmd\""} {
		env := classifyTool("shell", "bash", nil)
		env.Tool.Command = &cmd
		got, err := ClassifyOperation(env, "", ClassificationPolicy{Build: func(s string) bool { return s == "go build ./cmd" }})
		if err != nil || got != OpBuild {
			t.Fatalf("%q classified as %v: %v", cmd, got, err)
		}
	}
}
