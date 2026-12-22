package hooks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sessionStartText(t *testing.T, env Envelope, cfg map[string]any) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LEGION_DECIDE_BACKEND", "")
	t.Setenv("LEGION_DECIDE_MODEL", "")
	t.Setenv("CLAUDE_ENV_FILE", "")
	got, err := liveSessionStartCfg(context.Background(), liveSessionStores{}, env, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return got.Context
}

func TestSessionStartOutsideAGitRepository(t *testing.T) {
	dir := t.TempDir()
	text := sessionStartText(t, Envelope{Host: HostClaude, ProjectRoot: dir}, DefaultHookConfig())
	for _, want := range []string{
		"[legion] " + filepath.Base(dir) + " (not a git repo: the diff checks at the end of a turn are off)",
		"decision model: off (rules only)",
		"rules: (1) Smallest diff that solves it;",
		"(7) Pre-digested tools beat raw output",
		"legion: rule changes unsigned",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "legion tools:") || strings.Contains(text, "gate.rules:") {
		t.Errorf("claude gets neither the tools path nor the gate.rules note:\n%s", text)
	}
}

func TestSessionStartInARepository(t *testing.T) {
	repo := hgTestRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".legion", "handoff"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".legion", "handoff", "next.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	text := sessionStartText(t, Envelope{Host: HostCodex, ProjectRoot: repo, Source: "compact"}, DefaultHookConfig())
	for _, want := range []string{
		"[legion] " + filepath.Base(repo) + " @ ",
		" dirty=",
		"latest handoff: .legion/handoff/next.md (read it first if continuing)",
		"context was just compacted: re-read the plan and the latest handoff before continuing.",
		"legion tools: ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	for _, gone := range []string{"lifecycle=", "evidence=", "gate.rules", "unproven"} {
		if strings.Contains(text, gone) {
			t.Errorf("a session start works out no %q:\n%s", gone, text)
		}
	}
	if strings.Contains(text, "!! task") || strings.Contains(text, "hook error") {
		t.Errorf("no task and no errors means no warnings:\n%s", text)
	}
}

func TestSessionStartDecisionModelLine(t *testing.T) {
	cfg := DefaultHookConfig()
	t.Setenv("LEGION_DECIDE_BACKEND", "")
	t.Setenv("LEGION_DECIDE_MODEL", "")
	if got := liveDecisionModel(cfg); got != "off (rules only)" {
		t.Fatalf("default: %q", got)
	}
	t.Setenv("LEGION_DECIDE_BACKEND", "None")
	if got := liveDecisionModel(cfg); got != "off (rules only)" {
		t.Fatalf("none: %q", got)
	}
	t.Setenv("LEGION_DECIDE_BACKEND", "TypeSafe")
	t.Setenv("LEGION_DECIDE_MODEL", "m1")
	if got := liveDecisionModel(cfg); got != "typesafe/m1" {
		t.Fatalf("named backend: %q", got)
	}
}

func TestSessionStartGuardsAndPluginKeys(t *testing.T) {
	if got := liveGuardsLine(context.Background(), nil); got != "" {
		t.Fatalf("no store, no guards line: %q", got)
	}
	envFile := filepath.Join(t.TempDir(), "claude.env")
	t.Setenv("CLAUDE_ENV_FILE", envFile)
	t.Setenv("LEGION_DECIDE_BACKEND", "typesafe")
	t.Setenv("CLAUDE_PLUGIN_OPTION_TYPESAFE_API_KEY", "it's-a-key")
	t.Setenv("TYPESAFE_API_KEY", "")
	t.Setenv("OPENROUTER_API_KEY", "already-set")
	t.Setenv("CLAUDE_PLUGIN_OPTION_OPENROUTER_API_KEY", "ignored")
	liveExportPluginKeys(DefaultHookConfig())
	raw, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "export TYPESAFE_API_KEY='it'\\''s-a-key'\n" {
		t.Fatalf("env file = %q", raw)
	}
	t.Setenv("LEGION_DECIDE_BACKEND", "off")
	other := filepath.Join(t.TempDir(), "other.env")
	t.Setenv("CLAUDE_ENV_FILE", other)
	liveExportPluginKeys(DefaultHookConfig())
	if _, err := os.Stat(other); err == nil {
		t.Fatal("nothing is exported while the decision model is off")
	}
}
