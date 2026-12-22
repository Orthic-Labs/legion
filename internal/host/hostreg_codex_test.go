package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCodexKeepsTheHookProgramOfEarlierReleasesOnly(t *testing.T) {
	f := newHostFixture(t, "codex")
	writeFixtureFile(t, filepath.Join(f.plugin, "core", "hooks", "legion-hook"), "launcher")
	spec, _ := FindHost(DefaultHosts(), "codex")
	cache := filepath.Join(f.home, ".codex", "plugins", "cache", "legion", "legion")
	kept := filepath.Join(cache, "0.9.9", "core", "hooks", "legion-hook")
	writeFixtureFile(t, kept, "still there")
	before := []string{"0.9.2", "0.9.3", "0.9.4", "0.9.5", "0.9.9", "0.9.10", "1.0.1", "1.0.2", "not-a-version"}
	if err := forwardOpenCodexSessions(spec, f.env, before); err != nil {
		t.Fatal(err)
	}
	for version, want := range map[string]bool{"0.9.10": true, "0.9.5": true, "0.9.4": true, "0.9.3": true, "0.9.2": false, "1.0.1": false, "1.0.2": false, "not-a-version": false} {
		raw, err := os.ReadFile(filepath.Join(cache, version, "core", "hooks", "legion-hook"))
		if (err == nil && string(raw) == "launcher") != want {
			t.Errorf("%s: kept %v, want %v", version, err == nil, want)
		}
	}
	if raw, _ := os.ReadFile(kept); string(raw) != "still there" {
		t.Errorf("a folder Codex left alone was rewritten: %q", raw)
	}
}

func TestCodexHoldingLegionsHooksBackIsSaid(t *testing.T) {
	if codexHookNotice("[plugins.\"legion@legion\"]\nenabled = true\n") == "" {
		t.Error("no approval recorded, and nothing said")
	}
	if got := codexHookNotice("[hooks.state.\"legion@legion:core/hooks/codex.json:pre_tool_use:0:0\"]\ntrusted_hash = \"sha256:x\"\n"); got != "" {
		t.Errorf("approved hooks are reported: %q", got)
	}
}
