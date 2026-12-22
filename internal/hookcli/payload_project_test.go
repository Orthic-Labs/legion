package hookcli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

// agy runs its hooks in the plugin directory, so the project must come from
// the payload's workspace path, not from the process directory.
func TestRunTakesTheProjectFromTheAgyPayload(t *testing.T) {
	t.Setenv("LEGION_HOOK_OFF", "")
	t.Chdir(t.TempDir()) // a hook that fell back to the process directory must not touch this repository
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	t.Setenv("LEGION_PROJECT_DIR", "")
	home, project := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dbPath, err := state.RepoDBPath(state.HostPlatform(), home, project, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{
		"conversationId": "c1",
		"workspacePaths": []string{project},
		"toolCall":       map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": "legion guard unfreeze"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := run([]string{"--home", home, "agy", "pre_tool"}, bytes.NewReader(raw), &out, &diag); code != 0 {
		t.Fatalf("exit %d: %s", code, diag.String())
	}
	var response struct{ Decision string }
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("agy output %q: %v", out.String(), err)
	}
	if response.Decision != "deny" {
		t.Fatalf("loosening Legion must be refused for agy: %q", out.String())
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("the repository state must live under the payload's project: %v", err)
	}
}

func TestRunKeepsAnExplicitProjectOverThePayload(t *testing.T) {
	t.Setenv("LEGION_HOOK_OFF", "")
	t.Chdir(t.TempDir()) // a hook that fell back to the process directory must not touch this repository
	home, explicit, payloadProject := t.TempDir(), t.TempDir(), t.TempDir()
	explicitDB, err := state.RepoDBPath(state.HostPlatform(), home, explicit, "")
	if err != nil {
		t.Fatal(err)
	}
	payloadDB, err := state.RepoDBPath(state.HostPlatform(), home, payloadProject, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"session_id": "s1", "cwd": payloadProject, "tool_name": "Bash", "tool_input": map[string]any{"command": "pwd"}})
	var out, diag bytes.Buffer
	if code := run([]string{"--home", home, "--project", explicit, "claude", "pre_tool"}, bytes.NewReader(raw), &out, &diag); code != 0 {
		t.Fatalf("exit %d: %s", code, diag.String())
	}
	if _, err := os.Stat(explicitDB); err != nil {
		t.Fatalf("--project must win: %v", err)
	}
	if _, err := os.Stat(payloadDB); err == nil {
		t.Fatalf("the payload's directory must not be used when --project is given: %s", filepath.Base(payloadDB))
	}
}

func TestRunIgnoresAPayloadDirectoryThatDoesNotExist(t *testing.T) {
	t.Setenv("LEGION_HOOK_OFF", "")
	t.Chdir(t.TempDir()) // a hook that fell back to the process directory must not touch this repository
	home := t.TempDir()
	raw, _ := json.Marshal(map[string]any{"session_id": "s1", "cwd": filepath.Join(home, "no", "such", "dir"), "tool_name": "Bash", "tool_input": map[string]any{"command": "pwd"}})
	var out, diag bytes.Buffer
	if code := run([]string{"--home", home, "claude", "pre_tool"}, bytes.NewReader(raw), &out, &diag); code != 0 {
		t.Fatalf("a missing payload directory must fall back to the process directory, exit %d: %s", code, diag.String())
	}
}
