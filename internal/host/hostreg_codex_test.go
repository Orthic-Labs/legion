package host

import (
	"encoding/json"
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

func TestCodexOldLegionHooksAreEmptiedInPlace(t *testing.T) {
	f := newHostFixture(t, "codex")
	file := filepath.Join(f.home, ".codex", "hooks.json")
	dead, _ := json.Marshal(`sh "` + f.current + `/core/hooks/lg-hook" codex pre_tool`)
	writeFixtureFile(t, file, `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":`+string(dead)+`}]},{"hooks":[{"type":"command","command":"other <a> & b"}]}]}}`)
	spec, _ := FindHost(DefaultHosts(), "codex")
	if found := FindStray(spec, f.env); len(found) != 1 {
		t.Fatalf("found %+v", found)
	}
	if changed, err := RemoveStray(spec, f.env); err != nil || len(changed) != 1 {
		t.Fatalf("%v %v", changed, err)
	}
	raw, _ := os.ReadFile(file)
	var got struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct{ Command string }
		}
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	groups := got.Hooks["PreToolUse"]
	if len(groups) != 2 || len(groups[0].Hooks) != 0 || len(groups[1].Hooks) != 1 || groups[1].Hooks[0].Command != "other <a> & b" {
		t.Fatalf("Codex keeps approvals by position, so the emptied group stays: %s", raw)
	}
	if found := FindStray(spec, f.env); len(found) != 0 {
		t.Fatalf("still found %+v", found)
	}
}
