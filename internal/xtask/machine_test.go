package xtask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMachineNextVersion(t *testing.T) {
	for from, want := range map[string]string{"1.0.1": "1.0.2", "2.9.99": "2.9.100", "1.0.1-rc": "1.0.1-rc.1"} {
		if got := machineNextVersion(from); got != want {
			t.Fatalf("%s -> %s, want %s", from, got, want)
		}
	}
}

func TestMachineEnvKeepsTheScratchHomeApart(t *testing.T) {
	t.Setenv("LEGION_HOME", "/real/legion")
	t.Setenv("CLAUDE_CONFIG_DIR", "/real/claude")
	t.Setenv("CLAUDE_PLUGIN_ROOT", "/real/plugin")
	t.Setenv("XDG_DATA_HOME", "/real/data")
	scratch := filepath.Join(t.TempDir(), "home")
	env, err := machineEnv(scratch)
	if err != nil {
		t.Fatal(err)
	}
	joined := "\n" + strings.Join(env, "\n") + "\n"
	for _, gone := range []string{"/real/legion", "/real/claude", "/real/plugin", "/real/data"} {
		if strings.Contains(joined, gone) {
			t.Fatalf("the scratch environment still names %s", gone)
		}
	}
	if !strings.Contains(joined, "\nHOME="+scratch+"\n") || !strings.Contains(joined, "\nUSERPROFILE="+scratch+"\n") {
		t.Fatalf("the scratch home is not set:%s", joined)
	}
	machine, err := machineEnv("")
	if err != nil {
		t.Fatal(err)
	}
	joined = strings.Join(machine, "\n")
	if !strings.Contains(joined, "LEGION_HOME=/real/legion") || strings.Contains(joined, "/real/plugin") {
		t.Fatalf("the machine environment keeps the owner's install root and drops a session's plugin root:\n%s", joined)
	}
}

func TestMachineVariantSourceCopiesTheCheckoutWithTheNextVersion(t *testing.T) {
	repo := t.TempDir()
	for rel, body := range map[string]string{
		"release/version.json": `{"version": "1.0.1"}`,
		"cmd/tool/main.go":     "package main\n",
		".gitignore":           "dist/\n",
		"dist/built":           "ignored",
	} {
		path := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := RunCommand(repo, nil, "git", "init", "-q"); err != nil {
		t.Skipf("git is not usable here: %v %s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "src")
	if err := machineVariantSource(repo, dest, "1.0.1", "1.0.2", RunCommand); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dest, "release", "version.json"))
	if string(raw) != `{"version": "1.0.2"}` {
		t.Fatalf("version file: %s", raw)
	}
	if _, err := os.Stat(filepath.Join(dest, "cmd", "tool", "main.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "dist", "built")); err == nil {
		t.Fatal("an ignored file was copied")
	}
	if err := machineVariantSource(repo, filepath.Join(t.TempDir(), "other"), "9.9.9", "9.9.10", RunCommand); err == nil {
		t.Fatal("a version the checkout does not carry was accepted")
	}
}

func TestMachineReportMarkdownListsEveryCheckAndTheCasesByHand(t *testing.T) {
	report := MachineReport{System: "linux/amd64", Home: "scratch", Version: "1.0.1", Failed: 1, Checks: []MachineCheck{{Name: "one", Result: machinePass, Detail: "a|b\nc"}, {Name: "two", Result: machineFail}}, ByHand: machineByHand}
	got := report.Markdown()
	for _, want := range []string{"| one | pass | a\\|b c |", "| two | fail |", "Failed: 1.", "You cancel a turn"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the report lacks %q:\n%s", want, got)
		}
	}
}

func TestMachinePluginSourceReadsLegionsOwnEntry(t *testing.T) {
	listed := "Installed plugins:\n\n  > legion@orthic-labs\n    Version: 1.0.1\n    Read from: /root/Legion/current/plugin\n    Scope: user\n\n  > pulse@right-plugins\n    Version: 2.0.0\n    Read from: /Volumes/D/claude/right-plugins/plugins/claude/pulse\n"
	if got := machinePluginSource(listed, "legion@"); got != "Read from: /root/Legion/current/plugin" {
		t.Fatalf("got %q", got)
	}
	if got := machinePluginSource("  \u276f pulse@right-plugins\n    Read from: /elsewhere\n\n  \u276f legion@orthic-labs\n    Read from: /root/Legion/current/plugin\n    Status: \u2714 enabled\n", "legion@"); got != "Read from: /root/Legion/current/plugin" {
		t.Fatalf("the marker a full terminal prints was not read: %q", got)
	}
	if got := machinePluginSource("  > pulse@right-plugins\n    Read from: /elsewhere\n  > legion@orthic-labs\n    Version: 1.0.1\n", "legion@"); got != "" {
		t.Fatalf("another plugin's folder was taken for Legion's: %q", got)
	}
}

func TestTheHelpersReportIsTheResultOfAnUpdate(t *testing.T) {
	handed := `{"status": "handed-off", "root": "r", "steps": [{"name": "handoff", "status": "ok"}]}` + "\n"
	if got := machineLastReport(handed); got.registered() {
		t.Fatalf("a hand-over alone was read as an install: %+v", got)
	}
	if got := machineLastReport(handed + `{"status": "failed", "root": "r"}`); got.registered() || len(got.Steps) != 0 {
		t.Fatalf("a failed helper was read as an install: %+v", got)
	}
	if got := machineLastReport(handed + `{"status": "applied", "root": "r"}`); !got.registered() || got.Root != "r" {
		t.Fatalf("the helper's result was not read: %+v", got)
	}
}
