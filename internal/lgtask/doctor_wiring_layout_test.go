package lgtask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

func wiringText(command string) string {
	events := map[string]any{}
	for _, name := range doctorClaudeEvents {
		events[name] = []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command}}}}
	}
	return state.PyJSON(state.OMap{{Key: "hooks", Value: events}}, state.DefaultStyle)
}

func writeWiring(t *testing.T, root, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "hooks", name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The installed plugin carries Claude's hook wiring as hooks/claude-hooks.json;
// a checkout holds it as hooks/hooks.json. The doctor reads whichever the root
// has and names that file.
func TestDoctorWiringReadsTheInstalledAndTheCheckoutHookFile(t *testing.T) {
	for _, file := range []string{"claude-hooks.json", "hooks.json"} {
		root := t.TempDir()
		writeWiring(t, root, file, wiringText("legion-hook claude event"))
		te := newTestEnv(t)
		te.PluginRoot = root
		rep := &doctorReport{}
		te.doctorWiring(rep)
		if len(rep.rows) != 1 || rep.rows[0].Level != "ok" || !strings.Contains(rep.rows[0].Text, "hooks/"+file) {
			t.Errorf("%s: want one ok row naming hooks/%s, got %+v", file, file, rep.rows)
		}
	}
}

func TestDoctorWiringPrefersTheInstalledHookFile(t *testing.T) {
	root := t.TempDir()
	writeWiring(t, root, "claude-hooks.json", wiringText("legion-hook claude event"))
	writeWiring(t, root, "hooks.json", wiringText("python run.py"))
	te := newTestEnv(t)
	te.PluginRoot = root
	rep := &doctorReport{}
	te.doctorWiring(rep)
	if rep.errors() != 0 {
		t.Fatalf("the installed file is read first and is whole: %+v", rep.rows)
	}

	// A broken installed file is an error of its own, not hidden by the other.
	writeWiring(t, root, "claude-hooks.json", wiringText("python run.py"))
	writeWiring(t, root, "hooks.json", wiringText("legion-hook claude event"))
	rep = &doctorReport{}
	te.doctorWiring(rep)
	if rep.errors() != len(doctorClaudeEvents) {
		t.Fatalf("every event of the installed file misses legion-hook: %+v", rep.rows)
	}
}

func TestDoctorWiringNamesTheCheckoutFileWhenNoneExists(t *testing.T) {
	te := newTestEnv(t)
	te.PluginRoot = t.TempDir()
	rep := &doctorReport{}
	te.doctorWiring(rep)
	if len(rep.rows) != 1 || rep.rows[0].Level != "error" || !strings.Contains(rep.rows[0].Text, "hooks/hooks.json") {
		t.Fatalf("no hook file is one error naming hooks/hooks.json: %+v", rep.rows)
	}
}

func TestDoctorHooksFileNamesEitherLayout(t *testing.T) {
	for _, file := range []string{"claude-hooks.json", "hooks.json"} {
		root := t.TempDir()
		writeWiring(t, root, file, "{}")
		if got := doctorHooksFile(root); got != "hooks/"+file {
			t.Errorf("%s: doctorHooksFile = %q", file, got)
		}
	}
}

// `legion doctor` run from a terminal has no plugin-root variable: it finds the
// wiring from the path of the program. An installed release keeps it in
// <install>/current/plugin, beside bin/.
func TestPluginRootIsFoundFromAnInstalledReleaseAndFromACheckout(t *testing.T) {
	t.Run("installed: current/bin/legion finds current/plugin", func(t *testing.T) {
		install := t.TempDir()
		plugin := filepath.Join(install, "current", "plugin")
		writeWiring(t, plugin, "claude-hooks.json", wiringText("legion-hook claude event"))
		exe := filepath.Join(install, "current", "bin", "legion")
		if got := pluginRootFrom(exe); got != plugin {
			t.Fatalf("pluginRootFrom(%s) = %q, want %q", exe, got, plugin)
		}
		te := newTestEnv(t)
		te.PluginRoot = pluginRootFrom(exe)
		rep := &doctorReport{}
		te.doctorWiring(rep)
		if len(rep.rows) != 1 || rep.rows[0].Level != "ok" || !strings.Contains(rep.rows[0].Text, "hooks/claude-hooks.json") {
			t.Fatalf("the hook wiring is checked from the installed plugin: %+v", rep.rows)
		}
	})
	t.Run("installed: a launcher in the install root finds current/plugin", func(t *testing.T) {
		install := t.TempDir()
		plugin := filepath.Join(install, "current", "plugin")
		writeWiring(t, plugin, "claude-hooks.json", wiringText("legion-hook claude event"))
		if got := pluginRootFrom(filepath.Join(install, "bin", "legion")); got != plugin {
			t.Fatalf("got %q, want %q", got, plugin)
		}
	})
	t.Run("installed: plugin beside bin is found too", func(t *testing.T) {
		tree := t.TempDir()
		plugin := filepath.Join(tree, "plugin")
		writeWiring(t, plugin, "hooks.json", wiringText("legion-hook claude event"))
		if got := pluginRootFrom(filepath.Join(tree, "bin", "legion")); got != plugin {
			t.Fatalf("got %q, want %q", got, plugin)
		}
	})
	t.Run("a checkout is found as before, and before any installed plugin", func(t *testing.T) {
		repo := t.TempDir()
		writeWiring(t, repo, "hooks.json", wiringText("legion-hook claude event"))
		writeWiring(t, filepath.Join(repo, "plugin"), "claude-hooks.json", wiringText("legion-hook claude event"))
		for _, exe := range []string{filepath.Join(repo, "bin", "legion"), filepath.Join(repo, "dist", "bin", "legion")} {
			if got := pluginRootFrom(exe); got != repo {
				t.Errorf("pluginRootFrom(%s) = %q, want the checkout %q", exe, got, repo)
			}
		}
	})
	t.Run("nothing near the program is no root", func(t *testing.T) {
		if got := pluginRootFrom(filepath.Join(t.TempDir(), "bin", "legion")); got != "" {
			t.Fatalf("got %q", got)
		}
	})
}
