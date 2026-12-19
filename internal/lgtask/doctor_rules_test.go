package lgtask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A repository rule whose pattern does not compile guards nothing: the hooks
// leave it out and keep the built-in rules. Doctor says so, and names the file.
func TestDoctorReportsAnInvalidGateRulePattern(t *testing.T) {
	te := newTestEnv(t)
	te.vars["LEGION_PROJECT_DIR"] = te.proj
	path := RepoConfigPath(te.proj)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"gate":{"rules":[{"match":"kubectl\\s+apply","decision":"deny"},{"match":"(","decision":"deny","reason":"x"}]}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, problems := te.LoadConfig(te.proj)
	if len(problems.InvalidRules) != 1 || !strings.Contains(problems.InvalidRules[0], "gate.rules[1]") || !strings.Contains(problems.InvalidRules[0], path) {
		t.Fatalf("the invalid rule must be named with its file: %+v", problems.InvalidRules)
	}
	te.PluginRoot = t.TempDir()
	if code := RunDoctor(te.Env, nil); code != 1 {
		t.Fatalf("an invalid rule is an error, exit %d:\n%s", code, te.out.String())
	}
	out := te.out.String()
	if !strings.Contains(out, "gate.rules[1]") || !strings.Contains(out, "built-in rules stay active") {
		t.Fatalf("doctor lacks the rule:\n%s", out)
	}
	if strings.Contains(out, "config is valid") {
		t.Fatalf("doctor must not call the config valid:\n%s", out)
	}
	// A valid rule list reports nothing.
	if err := os.WriteFile(path, []byte(`{"gate":{"rules":[{"match":"kubectl\\s+apply","decision":"deny"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, problems = te.LoadConfig(te.proj); len(problems.InvalidRules) != 0 {
		t.Fatalf("a valid rule reported: %+v", problems.InvalidRules)
	}
}
