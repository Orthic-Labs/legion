package hooks

import (
	"os"
	"path/filepath"
	"testing"
)

func hgWriteConfig(t *testing.T, root, body string) {
	t.Helper()
	dir := filepath.Join(root, ".legion")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultHookConfigMatchesSchemaDefaults(t *testing.T) {
	cfg := DefaultHookConfig()
	if got := cfgStrings(cfg, "gate.protected_branches"); !hgSameStrings(got, []string{"main", "master", "production", "prod", "release"}) {
		t.Fatalf("protected branches: %q", got)
	}
	if !cfgBool(cfg, "gate.enabled", false) || !cfgBool(cfg, "gate.secret_scan_on_commit", false) {
		t.Fatal("gate defaults must be on")
	}
	if cfgString(cfg, "interrupt.policy") != "minimal" || cfgString(cfg, "ladder.mode") != "local" {
		t.Fatal("string defaults")
	}
	if got := cfgNumber(cfg, "model_switch.warn_over_usd", 0); got != 0.5 {
		t.Fatalf("warn_over_usd = %v", got)
	}
	if len(cfgStrings(cfg, "budget.expensive")) != 8 {
		t.Fatalf("budget.expensive has %d patterns", len(cfgStrings(cfg, "budget.expensive")))
	}
	// A second tree must not share lists with the first.
	again := DefaultHookConfig()
	hgSetPath(again, "gate.protected_branches", []string{"only"})
	if len(cfgStrings(DefaultHookConfig(), "gate.protected_branches")) != 5 {
		t.Fatal("defaults were mutated through a shared slice")
	}
}

func TestLoadHookConfigLayersAndIgnoresBadValues(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	hgWriteConfig(t, home, `{"gate":{"protected_branches":["trunk"]},"budget":{"dedupe_ttl_h":"x"},"approvals":{"ttl_s":600},"nonsense":1}`)
	cfg := LoadHookConfig(home, project)
	if got := cfgStrings(cfg, "gate.protected_branches"); !hgSameStrings(got, []string{"trunk"}) {
		t.Fatalf("user layer: %q", got)
	}
	if got := cfgNumber(cfg, "budget.dedupe_ttl_h", 0); got != 12 {
		t.Fatalf("a value of the wrong type must keep the default, got %v", got)
	}
	if ttl, ok := cfg["approvals"].(map[string]any)["ttl_s"].(int); !ok || ttl != 600 {
		t.Fatalf("ttl_s = %#v", cfg["approvals"])
	}
	hgWriteConfig(t, project, `{"gate":{"protected_branches":["dev"]},"approvals":{"ttl_s":60.5}}`)
	cfg = LoadHookConfig(home, project)
	if got := cfgStrings(cfg, "gate.protected_branches"); !hgSameStrings(got, []string{"dev"}) {
		t.Fatalf("repository layer must win: %q", got)
	}
	if ttl, ok := cfg["approvals"].(map[string]any)["ttl_s"].(int); !ok || ttl != 600 {
		t.Fatalf("a fractional int must be refused and the lower layer kept: %#v", cfg["approvals"])
	}
}

func TestLoadHookConfigSkipsUnparseableLayer(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	hgWriteConfig(t, home, `{not json`)
	hgWriteConfig(t, project, `{"gate":{"secret_scan_on_commit":false}}`)
	cfg := LoadHookConfig(home, project)
	if cfgBool(cfg, "gate.secret_scan_on_commit", true) {
		t.Fatal("the valid layer must still apply")
	}
	if !cfgBool(cfg, "gate.enabled", false) {
		t.Fatal("defaults must survive an unparseable layer")
	}
}

func TestLoadHookConfigManagedNeedsFullLadder(t *testing.T) {
	project := t.TempDir()
	hgWriteConfig(t, project, `{"ladder":{"mode":"managed"}}`)
	if got := cfgString(LoadHookConfig("", project), "ladder.mode"); got != "local" {
		t.Fatalf("an incomplete managed ladder must fall back to local, got %q", got)
	}
	hgWriteConfig(t, project, `{"ladder":{"mode":"managed","R0":{"source":"verdict","verdict_file":"v.json"},"R2":{"source":"receipt"},"R3":{"source":"receipt"}}}`)
	if got := cfgString(LoadHookConfig("", project), "ladder.mode"); got != "managed" {
		t.Fatalf("a complete managed ladder must stay managed, got %q", got)
	}
}

func TestLoadHookConfigRejectsMalformedRules(t *testing.T) {
	project := t.TempDir()
	hgWriteConfig(t, project, `{"gate":{"rules":[{"match":"x","decision":"maybe"}]}}`)
	if got := rulesOf(LoadHookConfig("", project)); len(got) != 0 {
		t.Fatalf("a rule with an unknown decision must drop the whole key: %#v", got)
	}
	hgWriteConfig(t, project, `{"gate":{"rules":[{"match":"kubectl apply","decision":"ask","reason":"live"}]}}`)
	if got := rulesOf(LoadHookConfig("", project)); len(got) != 1 {
		t.Fatalf("a valid rule must load: %#v", got)
	}
}

func rulesOf(cfg map[string]any) []any {
	v, _ := hgGetPath(cfg, "gate.rules")
	rules, _ := v.([]any)
	return rules
}
