package host

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestProjectionRegistrationAbsentUsesReadOnlyClientFields(t *testing.T) {
	root := t.TempDir()
	if !ProjectionRegistrationAbsent("claude-code", root) {
		t.Fatal("missing Claude config should be absent")
	}
	writeTestFile(t, filepath.Join(root, ".claude.json"), `{"mcpServers":{"legion":{"command":"ignored"}}}`)
	if ProjectionRegistrationAbsent("claude-code", root) {
		t.Fatal("Claude MCP registration should be present")
	}
	if !ProjectionRegistrationAbsent("codex", root) {
		t.Fatal("missing Codex config should be absent")
	}
	writeTestFile(t, filepath.Join(root, ".codex", "config.toml"), "[mcp_servers]\nother = {}\n")
	if !ProjectionRegistrationAbsent("codex", root) {
		t.Fatal("Codex without Legion should be absent")
	}
	writeTestFile(t, filepath.Join(root, ".codex", "config.toml"), "[mcp_servers.legion]\ncommand = \"ignored\"\n")
	if ProjectionRegistrationAbsent("codex", root) {
		t.Fatal("Codex Legion table should be present")
	}
}

func TestProjectionRegistrationAbsentDevinRequiresHooks(t *testing.T) {
	root := t.TempDir()
	devin := filepath.Join(root, ".config", "devin")
	if runtime.GOOS == "windows" {
		devin = filepath.Join(root, "AppData", "Roaming", "devin")
	}
	writeTestFile(t, filepath.Join(devin, "mcp_config.json"), `{"mcpServers":{"legion":{}}}`)
	writeTestFile(t, filepath.Join(devin, "config.json"), `{"hooks":{"SessionStart":[{"hooks":[{"command":"other"}]}]}}`)
	if !ProjectionRegistrationAbsent("devin", root) {
		t.Fatal("Devin without Legion hook should be absent")
	}
	writeTestFile(t, filepath.Join(devin, "config.json"), `{"hooks":{"SessionStart":[{"hooks":[{"command":"/bin/legion-hook"}]}]}}`)
	if ProjectionRegistrationAbsent("devin", root) {
		t.Fatal("Devin Legion hook should be present")
	}
}

func writeTestFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCodexRegistrationRequiresWholeDocument(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".codex", "config.toml")
	for _, bad := range []string{"[mcp_servers.legion]\ninvalid", "[mcp_servers.legion]\ncommand=\"open", "[mcp_servers.legion]\n[mcp_servers.legion]\n", "[mcp_servers]\nlegion = {\n"} {
		writeTestFile(t, path, bad)
		if !ProjectionRegistrationAbsent("codex", root) {
			t.Errorf("malformed registration %q", bad)
		}
	}
	writeTestFile(t, path, "[mcp_servers.\"legion\"]\nargs=[\n\"a#b\",\n]\n")
	if ProjectionRegistrationAbsent("codex", root) {
		t.Fatal("quoted server not detected")
	}
}
