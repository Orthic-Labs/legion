package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"
)

func TestCodeRightIsRegisteredInItsOwnConfigAndNothingElseChanges(t *testing.T) {
	f := newHostFixture(t)
	file := filepath.Join(f.home, ".coderight", "config.toml")
	const own = "model = \"x\" # mine\n\n[hooks]\n[[hooks.PreToolUse]]\ncommand = \"audit.sh\"\n"
	writeFixtureFile(t, file, own)
	clock := f.env.Now()
	run := func(op string) HostOperation {
		t.Helper()
		clock = clock.Add(time.Minute) // each write keeps a backup named by its time
		f.env.Now = func() time.Time { return clock }
		res, err := RunHostOperation(DefaultHosts(), f.env, op, HostOperationOptions{Only: []string{"coderight"}, Confirm: true})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := run(OpInstall); res.Status != "complete" || res.Hosts[0].State != StateCurrent {
		t.Fatalf("install: %+v", res)
	}
	raw, _ := os.ReadFile(file)
	var doc struct {
		Model string
		Hooks map[string][]struct {
			Command, Matcher string
			Timeout          int
		}
	}
	if err := toml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	pre := doc.Hooks["PreToolUse"]
	if !strings.HasPrefix(string(raw), own) || doc.Model != "x" || len(pre) != 2 || pre[0].Command != "audit.sh" || !strings.HasSuffix(pre[1].Command, " coderight pre_tool") || len(doc.Hooks["SessionStart"]) != 1 {
		t.Fatalf("config: %s", raw)
	}
	// CodeRight saves a setting: the hooks stay, comments and marks are gone.
	var saved map[string]any
	if err := toml.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	saved["model"] = "y"
	bare, _ := toml.Marshal(saved)
	writeFixtureFile(t, file, string(bare))
	if res := run(OpRefresh); res.Status != "complete" || res.Hosts[0].State != StateCurrent {
		t.Fatalf("refresh after CodeRight saved the file: %+v", res)
	}
	run(OpUninstall)
	left, _ := os.ReadFile(file)
	var after struct {
		Model string
		Hooks map[string][]struct{ Command string }
	}
	if err := toml.Unmarshal(left, &after); err != nil || after.Model != "y" || len(after.Hooks) != 1 || len(after.Hooks["PreToolUse"]) != 1 {
		t.Fatalf("uninstall after CodeRight saved the file: %v\n%s", err, left)
	}

	writeFixtureFile(t, file, string(raw))
	run(OpRefresh)
	if again, _ := os.ReadFile(file); string(again) != string(raw) {
		t.Fatalf("a second registration changed the file:\n%s", again)
	}
	if res := run(OpUninstall); res.Hosts[0].State != StateAbsent {
		t.Fatalf("uninstall: %+v", res)
	}
	if left, _ := os.ReadFile(file); string(left) != own {
		t.Fatalf("uninstall left %q", left)
	}

	const fixed = "[hooks]\nPreToolUse = [{ command = \"audit.sh\" }]\n"
	writeFixtureFile(t, file, fixed)
	if res := run(OpInstall); res.Status != "failed" {
		t.Fatalf("a config that cannot take the hooks: %+v", res)
	}
	if left, _ := os.ReadFile(file); string(left) != fixed {
		t.Fatalf("a refused registration changed the file: %q", left)
	}
}

func TestCodeRightCommandOnWindowsHasNoQuotes(t *testing.T) {
	if got, want := codeRightCommand("C:/Users/a b/Orthic Labs/plugin", "prompt", "windows"), `C:\Users\a^ b\Orthic^ Labs\plugin\core\hooks\legion-hook.cmd coderight prompt`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
