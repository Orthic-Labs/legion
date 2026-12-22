package lgtask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A repository rule for shell commands guards nothing since C04 22D-1. Doctor
// says so and names the file, so no one relies on it.
func TestDoctorReportsAGateRuleThatHasNoEffect(t *testing.T) {
	te := newTestEnv(t)
	te.vars["LEGION_PROJECT_DIR"] = te.proj
	path := RepoConfigPath(te.proj)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"gate":{"rules":[{"match":"kubectl\\s+apply","decision":"deny"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, problems := te.LoadConfig(te.proj)
	if len(problems.NoEffect) != 1 || !strings.Contains(problems.NoEffect[0], "gate.rules in "+path+" has no effect") {
		t.Fatalf("the rule must be named with its file: %+v", problems.NoEffect)
	}
	te.PluginRoot = t.TempDir()
	RunDoctor(te.Env, nil)
	if out := te.out.String(); !strings.Contains(out, "gate.rules in ") || strings.Contains(out, "config is valid") {
		t.Fatalf("doctor lacks the setting:\n%s", out)
	}
	if err := os.WriteFile(path, []byte(`{"gate":{"enabled":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, problems = te.LoadConfig(te.proj); len(problems.NoEffect) != 0 {
		t.Fatalf("a setting that works was reported: %+v", problems.NoEffect)
	}
}
