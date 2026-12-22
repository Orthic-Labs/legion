package legioncli

import (
	"path/filepath"
	"testing"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

func useConfigRootsFromEnvironment(t *testing.T) {
	t.Helper()
	fake := setupHostEnvFactory
	setupHostEnvFactory = func(h, c string) plugininstall.HostEnv {
		env := fake(h, c)
		env.ConfigRoots = plugininstall.ConfigRootsFromEnvironment()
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
	if code != 0 || len(status.Hosts) != 1 || status.Hosts[0].State != plugininstall.StateCurrent {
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
