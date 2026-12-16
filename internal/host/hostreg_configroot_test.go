package host

import (
	"os"
	"path/filepath"
	"testing"
)

func moveConfig(t *testing.T, f *hostFixture, top string) string {
	t.Helper()
	moved := filepath.Join(t.TempDir(), "profile", top)
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(f.home, top), moved); err != nil {
		t.Fatal(err)
	}
	return moved
}

func TestProbeClaudeReadsTheConfigRootTheProfileNames(t *testing.T) {
	f := newHostFixture(t, "claude")
	f.claudeStore(f.userEntry("1.0.1"), f.current, false)
	moved := moveConfig(t, f, ".claude")
	if got := stateOf(t, "claude-code", f); got.State != StateAbsent {
		t.Fatalf("without the config root: state = %s, want %s", got.State, StateAbsent)
	}
	f.env.ConfigRoots = map[string]string{".claude": moved}
	if got := stateOf(t, "claude-code", f); got.State != StateCurrent {
		t.Fatalf("with the config root: state = %s, want %s; evidence=%v reason=%s", got.State, StateCurrent, got.Evidence, got.Reason)
	}
}

func TestProbeCodexReadsTheConfigRootTheProfileNames(t *testing.T) {
	f := newHostFixture(t, "codex")
	f.codexConfig(f.current, "true")
	f.copyPlugin(filepath.Join(f.home, ".codex", "plugins", "cache", "legion", "legion", "1.0.1"), ".codex-plugin/plugin.json", "hooks.json")
	moved := moveConfig(t, f, ".codex")
	if got := stateOf(t, "codex", f); got.State != StateAbsent {
		t.Fatalf("without the config root: state = %s, want %s", got.State, StateAbsent)
	}
	f.env.ConfigRoots = map[string]string{".codex": moved}
	if got := stateOf(t, "codex", f); got.State != StateCurrent {
		t.Fatalf("with the config root: state = %s, want %s; evidence=%v reason=%s", got.State, StateCurrent, got.Evidence, got.Reason)
	}
}

func TestStrayChecksReadTheConfigRoot(t *testing.T) {
	f := newHostFixture(t, "claude")
	f.claudeStore(`[{"scope":"user","version":"1.0.1"},{"scope":"project","projectPath":"D:\\proj","version":"1.0.1"}]`, f.current, false)
	withHome := stateOf(t, "claude-code", f)
	moved := moveConfig(t, f, ".claude")
	f.env.ConfigRoots = map[string]string{".claude": moved}
	withRoot := stateOf(t, "claude-code", f)
	if len(withHome.Stray) == 0 {
		t.Fatalf("a project-scope registration was not found as stray under home")
	}
	if len(withRoot.Stray) != len(withHome.Stray) {
		t.Fatalf("stray under the config root = %v, under home = %v", withRoot.Stray, withHome.Stray)
	}
}

func TestConfigRootsFromEnvironment(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join("profile", "claude-config"))
	t.Setenv("CODEX_HOME", "")
	roots := ConfigRootsFromEnvironment()
	if roots[".claude"] != filepath.Join("profile", "claude-config") {
		t.Fatalf(".claude = %q", roots[".claude"])
	}
	if _, ok := roots[".codex"]; ok {
		t.Fatalf("an empty CODEX_HOME named a root: %v", roots)
	}
	t.Setenv("CODEX_HOME", filepath.Join("profile", "codex"))
	if got := ConfigRootsFromEnvironment()[".codex"]; got != filepath.Join("profile", "codex") {
		t.Fatalf(".codex = %q", got)
	}
	env := HostEnv{Home: "home", ConfigRoots: map[string]string{".claude": "cfg"}}
	if got := env.ConfigPath(".claude/plugins/installed_plugins.json"); got != filepath.Join("cfg", "plugins", "installed_plugins.json") {
		t.Fatalf("ConfigPath .claude = %q", got)
	}
	if got := env.ConfigPath(".muse/plugins/installed_plugins.json"); got != filepath.Join("home", ".muse", "plugins", "installed_plugins.json") {
		t.Fatalf("ConfigPath .muse = %q", got)
	}
}
