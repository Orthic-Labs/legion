package host

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const claudePluginRecord = `{"version":2,"plugins":{"other@x":[{"scope":"user","version":"9"}],"legion@orthic-labs":[{"scope":"%s","installPath":"/p","version":"1.0.10"}]}}`

// Claude Code registers Legion as a native plugin, so its registration is the
// plugin record the setup status probe reads. A leftover MCP entry is no
// registration: Legion declares no MCP server.
func TestProjectionRegistrationAbsentReadsTheNativeClaudePluginRecord(t *testing.T) {
	root := t.TempDir()
	if !ProjectionRegistrationAbsent("claude-code", root) {
		t.Fatal("missing Claude config should be absent")
	}
	writeTestFile(t, filepath.Join(root, ".claude.json"), `{"mcpServers":{"legion":{"command":"ignored"}}}`)
	if !ProjectionRegistrationAbsent("claude-code", root) {
		t.Fatal("an old MCP entry is not a registration")
	}
	record := filepath.Join(root, ".claude", "plugins", "installed_plugins.json")
	writeTestFile(t, record, `{"version":2,"plugins":{"other@x":[{"scope":"user","version":"9"}]}}`)
	if !ProjectionRegistrationAbsent("claude-code", root) {
		t.Fatal("a plugin record without Legion should be absent")
	}
	writeTestFile(t, record, sprintfRecord("project"))
	if !ProjectionRegistrationAbsent("claude-code", root) {
		t.Fatal("a registration that is not at user scope is not the native one")
	}
	writeTestFile(t, record, `{not json`)
	if !ProjectionRegistrationAbsent("claude-code", root) {
		t.Fatal("an unreadable plugin record should be absent")
	}
	writeTestFile(t, record, sprintfRecord("user"))
	if ProjectionRegistrationAbsent("claude-code", root) {
		t.Fatal("the user-scope plugin record should be present, though its copy is stale or missing")
	}
	// The skill copy the old check also accepted is no registration either.
	other := t.TempDir()
	writeTestFile(t, filepath.Join(other, ".claude", "skills", "legion", ".claude-plugin", "plugin.json"), `{}`)
	if !ProjectionRegistrationAbsent("claude-code", other) {
		t.Fatal("a projected skill copy is not a plugin registration")
	}
}

func sprintfRecord(scope string) string { return fmt.Sprintf(claudePluginRecord, scope) }

func TestProjectionRegistrationAbsentReadsTheNativeCodexPluginRecord(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, ".codex", "config.toml")
	if !ProjectionRegistrationAbsent("codex", root) {
		t.Fatal("missing Codex config should be absent")
	}
	writeTestFile(t, config, "[mcp_servers.legion]\ncommand = \"ignored\"\n")
	if !ProjectionRegistrationAbsent("codex", root) {
		t.Fatal("an old MCP table is not a registration")
	}
	writeTestFile(t, config, "[plugins.\"other@x\"]\nenabled = true\n")
	if !ProjectionRegistrationAbsent("codex", root) {
		t.Fatal("Codex without Legion should be absent")
	}
	writeTestFile(t, config, "[plugins.\"legion@legion\"]\nenabled = false\n")
	if !ProjectionRegistrationAbsent("codex", root) {
		t.Fatal("a disabled plugin is not registered")
	}
	writeTestFile(t, config, "[plugins.\"legion@legion\"]\nenabled = true\n")
	if ProjectionRegistrationAbsent("codex", root) {
		t.Fatal("an enabled Legion plugin should be present")
	}
}

// The projection check and `setup status` read the same record, so they agree.
func TestProjectionRegistrationAgreesWithTheHostProbe(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".claude", "plugins", "installed_plugins.json"), sprintfRecord("user"))
	writeTestFile(t, filepath.Join(root, ".codex", "config.toml"), "[plugins.\"legion@legion\"]\nenabled = true\n")
	for _, id := range []string{"claude-code", "codex"} {
		spec, _ := FindHost(DefaultHosts(), id)
		res := hostProbes[spec.Probe.Kind](spec, HostEnv{Home: root})
		if res.Registered == ProjectionRegistrationAbsent(id, root) {
			t.Errorf("%s: probe registered=%v, projection absent=%v", id, res.Registered, ProjectionRegistrationAbsent(id, root))
		}
	}
}

func TestProjectionRegistrationAbsentDevinRequiresALegionHook(t *testing.T) {
	root := t.TempDir()
	devin := filepath.Join(root, ".config", "devin")
	if runtime.GOOS == "windows" {
		devin = filepath.Join(root, "AppData", "Roaming", "devin")
	}
	// An MCP entry and the program of an earlier release are not a registration.
	writeTestFile(t, filepath.Join(devin, "mcp_config.json"), `{"mcpServers":{"legion":{}}}`)
	writeTestFile(t, filepath.Join(devin, "config.json"), `{"hooks":{"SessionStart":[{"hooks":[{"command":"other"}]}]}}`)
	if !ProjectionRegistrationAbsent("devin", root) {
		t.Fatal("Devin without a Legion hook should be absent")
	}
	writeTestFile(t, filepath.Join(devin, "config.json"), `{"hooks":{"SessionStart":[{"hooks":[{"command":"/bin/legion-hook"}]}]}}`)
	if !ProjectionRegistrationAbsent("devin", root) {
		t.Fatal("legion-hook is a program that no longer exists and runs nothing")
	}
	for _, command := range []string{"legion hook devin SessionStart", "/opt/Legion/current/bin/legion hook devin SessionStart", `"C:\Legion\current\bin\legion.exe" hook devin SessionStart`} {
		writeTestFile(t, filepath.Join(devin, "config.json"), `{"hooks":{"SessionStart":[{"hooks":[{"command":`+jsonString(command)+`}]}]}}`)
		if ProjectionRegistrationAbsent("devin", root) {
			t.Errorf("%q runs legion hook and should be present", command)
		}
	}
	writeTestFile(t, filepath.Join(devin, "config.json"), `{"hooks":{"SessionStart":[{"hooks":[{"command":"legion status"}]}]}}`)
	if !ProjectionRegistrationAbsent("devin", root) {
		t.Fatal("legion status is not the hook")
	}
}

func jsonString(s string) string {
	out := []byte{'"'}
	for i := 0; i < len(s); i++ {
		if s[i] == '"' || s[i] == '\\' {
			out = append(out, '\\')
		}
		out = append(out, s[i])
	}
	return string(append(out, '"'))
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
