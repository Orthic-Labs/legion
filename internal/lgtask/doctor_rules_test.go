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
	if err := os.WriteFile(path, []byte(`{"gate":{"enabled":true},"depth":{"critical_paths":["x/**"]},"loops":{"task_halt_n":9},"push":{"qualification":"ci"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, problems = te.LoadConfig(te.proj); len(problems.NoEffect) != 0 {
		t.Fatalf("a setting that works was reported: %+v", problems.NoEffect)
	}
}

// Each setting doctor calls inert is read by no program, and each setting that
// no program names is called inert: neither list can drift from the code.
func TestTheInertSettingsAreTheOnesNoCodeReads(t *testing.T) {
	// These name settings without acting on them: the schemas, the owner-only
	// rule of `legion guard config`, the digest of the policy, and gatetools,
	// which holds the contracts to their text.
	declares := map[string]bool{"hooks/hook_config.go": true, "lgtask/config.go": true, "lifecycle/signer.go": true, "evidence/record.go": true}
	// Settings read under another spelling: a whole section, or a joined name.
	joined := []string{"decide.", "update.", "ladder.R", "ladder.freshness_s", "interrupt.policy"}
	var source strings.Builder
	err := filepath.WalkDir("..", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel("..", path)
		if declares[filepath.ToSlash(rel)] || strings.HasPrefix(filepath.ToSlash(rel), "gatetools/") {
			return nil
		}
		raw, err := os.ReadFile(path)
		source.Write(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	code := source.String()
	for _, k := range schema {
		_, inert := noEffect[k.Key]
		read := strings.Contains(code, `"`+k.Key+`"`)
		for _, prefix := range joined {
			read = read || strings.HasPrefix(k.Key, prefix)
		}
		if k.Key == "budget.dedupe_env" { // part of the evidence digest
			read = true
		}
		if inert == read {
			t.Errorf("%s: read by code %v, reported as inert %v", k.Key, read, inert)
		}
	}
}
