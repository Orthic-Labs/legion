package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDescriptorReadsRustMechanismObject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "descriptor.json")
	data := []byte(`{"schemaVersion":1,"kind":"legion-host-descriptor","id":"codex","displayName":"Codex","installOwner":"plugin","surfaces":{"skills":{"fidelity":"strong","mechanism":{"kind":"agent-plugins","path":"~/.codex/skills","table":"plugins","key":"legion"}}}}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	d, err := LoadDescriptor(path)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Surfaces["skills"]
	if s.Mechanism.Kind != "agent-plugins" || s.Mechanism.Path != "~/.codex/skills" || s.Mechanism.Table != "plugins" || s.Mechanism.Key != "legion" {
		t.Fatalf("mechanism was not preserved: %+v", s.Mechanism)
	}
}

func TestDiscoverRequiresSessionEvidence(t *testing.T) {
	clients := Discover(Evidence{Environment: map[string]string{"CLAUDECODE": "1"}})
	for _, c := range clients {
		if c.ID == "claude-code" && c.Detected {
			t.Fatal("incomplete Claude evidence detected")
		}
	}
}

func TestPlanRegistrationRejectsForeignContentAndRollsBackOwned(t *testing.T) {
	c := Client{ID: "codex", Detected: true}
	if _, err := PlanRegistration(c, map[string][]byte{"x": []byte("user")}, map[string][]byte{"x": []byte("new")}); err == nil {
		t.Fatal("foreign content accepted")
	}
	old := ownedBlock(t, c.ID, "old")
	next := ownedBlock(t, c.ID, "new")
	current := map[string][]byte{"x": old}
	p, err := PlanRegistration(c, current, map[string][]byte{"x": next})
	if err != nil {
		t.Fatal(err)
	}
	current["x"] = next
	if err := Rollback(p, current); err != nil {
		t.Fatal(err)
	}
	if string(current["x"]) != string(old) {
		t.Fatalf("rollback = %q", current["x"])
	}
}

func ownedBlock(t *testing.T, owner, payload string) []byte {
	t.Helper()
	mark, err := NewOwnershipMark(owner, "g1", []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	return []byte(mark.Marker() + "\n" + payload + "\n<!-- /legion-owned -->")
}

func TestRollbackRemovesNewOwnedPath(t *testing.T) {
	c := Client{ID: "codex"}
	p, err := PlanRegistration(c, nil, map[string][]byte{"x": ownedBlock(t, c.ID, "new")})
	if err != nil {
		t.Fatal(err)
	}
	current := map[string][]byte{"x": p.Mutations[0].Bytes}
	if err := Rollback(p, current); err != nil {
		t.Fatal(err)
	}
	if _, ok := current["x"]; ok {
		t.Fatal("new path survived rollback")
	}
}

func TestPlanRegistrationRejectsUnsafePath(t *testing.T) {
	if _, err := PlanRegistration(Client{ID: "codex"}, nil, map[string][]byte{"../x": []byte("x")}); err == nil {
		t.Fatal("unsafe path accepted")
	}
}

func TestRegistrationPreservesMixedContentAndPreflightsRollback(t *testing.T) {
	c := Client{ID: "codex"}
	block := ownedBlock(t, c.ID, "new")
	if _, err := PlanRegistration(c, map[string][]byte{"a": append([]byte("user"), block...)}, map[string][]byte{"a": block}); err == nil {
		t.Fatal("mixed file considered replaceable")
	}
	plan, err := PlanRegistration(c, nil, map[string][]byte{"a": block, "b": block})
	if err != nil {
		t.Fatal(err)
	}
	current := map[string][]byte{"a": block, "b": []byte("user")}
	if Rollback(plan, current) == nil || current["a"] == nil {
		t.Fatal("partially rolled back after conflict")
	}
}

func TestDiscoverIncludesMuseWithoutSessionMarker(t *testing.T) {
	var museFound bool
	for _, c := range Discover(Evidence{Environment: map[string]string{"CODEX_THREAD_ID": "t"}}) {
		if c.ID == "muse" {
			museFound = true
			if c.Detected {
				t.Fatal("muse detected without a session marker")
			}
		}
		if c.ID == "codex" && !c.Detected {
			t.Fatal("codex session marker not honored")
		}
	}
	if !museFound {
		t.Fatal("muse missing from discovery")
	}
}

func TestTheInstallerAcceptsLegionForEveryHarness(t *testing.T) {
	if err := Product().Check(); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, spec := range DefaultHosts() {
		ids = append(ids, spec.ID)
	}
	if got, want := strings.Join(ids, " "), "claude-code codex cursor pi antigravity devin muse grok coderight"; got != want {
		t.Fatalf("harnesses %q, want %q", got, want)
	}
}

func TestDetectCurrentFromExecutable(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "bin"), 0o755)
	os.MkdirAll(filepath.Join(root, "plugin"), 0o755)
	if got := DetectCurrentFromExecutable(filepath.Join(root, "bin", "legion.exe")); got != root {
		t.Fatalf("got %q", got)
	}
	if got := DetectCurrentFromExecutable(filepath.Join(root, "elsewhere", "legion.exe")); got != "" {
		t.Fatalf("non-bin executable accepted: %q", got)
	}
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "bin"), 0o755)
	if got := DetectCurrentFromExecutable(filepath.Join(other, "bin", "legion.exe")); got != "" {
		t.Fatalf("payload without plugin accepted: %q", got)
	}
}

// The installer's own tests run on a product of theirs, so this is what holds the
// names and hooks Legion is registered with. A change here changes what every
// harness runs.
func TestWhatLegionTellsTheInstaller(t *testing.T) {
	const want = `{"id":"legion","displayName":"Legion","claudeMarketplace":"orthic-labs","codexMarketplace":"legion",
"releaseFile":"share/legion/release.json","progressVariable":"LEGION_PROGRESS",
"fingerprint":{"antigravity":[".antigravity-plugin/plugin.json","hooks.json","rules/AGENTS.md"],
"claude-code":[".claude-plugin/plugin.json","hooks/claude-hooks.json","rules/AGENTS.md"],
"codex":[".codex-plugin/plugin.json","core/hooks/codex.json","hooks.json"]},
"hookLauncher":"core/hooks/legion-hook",
"grokHooks":[{"event":"SessionStart","name":"session_start","timeout":10},{"event":"UserPromptSubmit","name":"prompt","timeout":8},
{"event":"PreToolUse","name":"pre_tool","timeout":8},{"event":"PostToolUse","name":"post_tool","timeout":8},
{"event":"PostToolUseFailure","name":"post_tool","timeout":8},{"event":"PreCompact","name":"pre_compact","timeout":10},
{"event":"SubagentStart","name":"subagent_start","timeout":5}],
"codeRightHooks":[{"event":"SessionStart","name":"session_start","timeout":10},{"event":"UserPromptSubmit","name":"prompt","timeout":8},
{"event":"PreToolUse","name":"pre_tool","matcher":"shell|powershell","timeout":8},{"event":"Stop","name":"stop","timeout":60},
{"event":"PreCompact","name":"pre_compact","timeout":10},{"event":"SubagentStart","name":"subagent_start","timeout":5}],
"codexKeep":["core/hooks/legion-hook","core/hooks/legion-hook.cmd","legion-release.json"],
"deadCodexHooks":"core/hooks","deadMcpCommand":["mcp","server"]}`
	got, err := json.Marshal(Product())
	if err != nil {
		t.Fatal(err)
	}
	if flat := strings.ReplaceAll(want, "\n", ""); string(got) != flat {
		t.Fatalf("got  %s\nwant %s", got, flat)
	}
}
