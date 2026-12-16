package legioncli

import (
	"path/filepath"
	"testing"

	"github.com/Orthic-Labs/legion/internal/host"
)

func useConfigRootsFromEnvironment(t *testing.T) {
	t.Helper()
	fake := setupHostEnvFactory
	setupHostEnvFactory = func(h, c string) host.HostEnv {
		env := fake(h, c)
		env.ConfigRoots = host.ConfigRootsFromEnvironment()
		return env
	}
	t.Cleanup(func() { setupHostEnvFactory = fake })
}

func TestSetupInstallReadsBackUnderClaudeConfigDir(t *testing.T) {
	home, current, rec := useFakeHostEnv(t, "claude")
	useConfigRootsFromEnvironment(t)
	profile := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(profile, ".claude"))
	rec.effect = claudeRegisters(t, profile, current)
	got, code, diag := runSetupJSON(t, "install", "--client", "claude-code", "--current", current, "--confirm")
	if code != 0 || got.Status != "complete" {
		t.Fatalf("install under CLAUDE_CONFIG_DIR: code=%d got=%+v diag=%s", code, got, diag)
	}
	status, code, diag := runSetupJSON(t, "status", "--client", "claude-code", "--current", current)
	if code != 0 || len(status.Hosts) != 1 || status.Hosts[0].State != host.StateCurrent {
		t.Fatalf("status under CLAUDE_CONFIG_DIR: code=%d got=%+v diag=%s", code, status, diag)
	}
}

func TestSetupHomeFlagIgnoresClaudeConfigDir(t *testing.T) {
	home, current, rec := useFakeHostEnv(t, "claude")
	useConfigRootsFromEnvironment(t)
	profile := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(profile, ".claude"))
	rec.effect = claudeRegisters(t, profile, current)
	got, code, diag := runSetupJSON(t, "install", "--client", "claude-code", "--home", home, "--current", current, "--confirm")
	if code == 0 || got.Status != "failed" {
		t.Fatalf("with --home the read-back must look under that home only: code=%d got=%+v diag=%s", code, got, diag)
	}
}
