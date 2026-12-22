package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGrokIsRegisteredByOneFileOfItsOwn(t *testing.T) {
	f := newHostFixture(t, "grok")
	file := filepath.Join(f.home, ".grok", "hooks", "legion.json")
	other := filepath.Join(f.home, ".grok", "hooks", "mine.json")
	writeFixtureFile(t, other, `{"hooks":{}}`)
	run := func(op string) HostOperation {
		t.Helper()
		res, err := RunHostOperation(DefaultHosts(), f.env, op, HostOperationOptions{Only: []string{"grok"}, Confirm: true})
		if err != nil || res.Status != "complete" {
			t.Fatalf("%s: %+v %v", op, res, err)
		}
		return res
	}
	if res := run(OpInstall); res.Hosts[0].State != StateCurrent {
		t.Fatalf("after install: %+v", res.Hosts)
	}
	raw, err := os.ReadFile(file)
	var got struct {
		Hooks map[string][]struct {
			Hooks []struct{ Type, Command string }
		}
	}
	if err != nil || json.Unmarshal(raw, &got) != nil || len(got.Hooks["PreToolUse"]) != 1 {
		t.Fatalf("hook file: %v %s", err, raw)
	}
	if command := got.Hooks["PreToolUse"][0].Hooks[0].Command; !strings.Contains(command, "legion-hook") || !strings.HasSuffix(command, " grok pre_tool") {
		t.Fatalf("command %q", command)
	}
	writeFixtureFile(t, file, `{"hooks":{"Stop":[]}}`)
	if res := run(OpRefresh); res.Hosts[0].State != StateCurrent || res.Steps[0].Kind != "write" {
		t.Fatalf("a stale file is written again: %+v", res)
	}
	run(OpUninstall)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("uninstall left the file: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("uninstall touched the user's own hook file: %v", err)
	}
	if len(f.runner.calls) != 0 {
		t.Fatalf("no harness command runs: %v", f.runner.joined())
	}
}
