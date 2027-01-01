package productstatus

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Orthic-Labs/legion/internal/env"
)

func probeScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the probe programs are shell scripts")
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func versionProbe(min string) object {
	return object{"kind": "command-version", "command": "legion", "min": min}
}

// The lg-* capabilities and legion-hook are now subcommands of legion, so the
// probe must ask the legion that would run, not whether some legion is on PATH.
func TestCommandVersionProbeAsksTheProgramThatWouldRun(t *testing.T) {
	for _, c := range []struct {
		printed string
		want    string
	}{
		{"legion 1.0.10", "available"},
		{"legion 1.0.11", "available"},
		{"legion 1.1.0", "available"},
		{"legion 2.0.0", "available"},
		{"legion 1.0.10-rc1", "available"},
		{"legion 1.0.9", "unavailable"},
		{"legion 0.9.99", "unavailable"},
		{"legion 1.0.8", "unavailable"},
		{"no version here", "unavailable"},
		{"", "unavailable"},
	} {
		dir := t.TempDir()
		probeScript(t, dir, "legion", "echo '"+c.printed+"'")
		e := env.New(map[string]string{"PATH": dir})
		if got := probeAvailability(versionProbe("1.0.10"), e); got != c.want {
			t.Errorf("legion prints %q: got %s, want %s", c.printed, got, c.want)
		}
	}
}

func TestCommandVersionProbeIsUnavailableWhenTheProgramFailsOrIsAbsent(t *testing.T) {
	dir := t.TempDir()
	probeScript(t, dir, "legion", "echo 'legion 1.0.10'; exit 3")
	if got := probeAvailability(versionProbe("1.0.10"), env.New(map[string]string{"PATH": dir})); got != "unavailable" {
		t.Errorf("a program that fails --version is %s", got)
	}
	if got := probeAvailability(versionProbe("1.0.10"), env.New(map[string]string{"PATH": t.TempDir()})); got != "unavailable" {
		t.Errorf("no legion on PATH is %s", got)
	}
	if got := probeAvailability(object{"kind": "command-version", "command": "legion"}, env.New(map[string]string{"PATH": dir})); got != "unknown" {
		t.Errorf("a probe with no minimum is %s, want unknown", got)
	}
	if got := probeAvailability(versionProbe("not-a-version"), env.New(map[string]string{"PATH": dir})); got != "unavailable" {
		t.Errorf("an unreadable minimum is %s", got)
	}
}

// An answer is kept per program file as it stood: a replaced program is asked
// again, so an update during the session is seen.
func TestCommandVersionProbeAsksAgainWhenTheProgramChanges(t *testing.T) {
	dir := t.TempDir()
	e := env.New(map[string]string{"PATH": dir})
	probeScript(t, dir, "legion", "echo 'legion 1.0.9'")
	if got := probeAvailability(versionProbe("1.0.10"), e); got != "unavailable" {
		t.Fatalf("old program: %s", got)
	}
	probeScript(t, dir, "legion", "echo 'legion 1.0.10' # newer, and a different size")
	if got := probeAvailability(versionProbe("1.0.10"), e); got != "available" {
		t.Fatalf("replaced program: %s", got)
	}
}

func TestVersionComparison(t *testing.T) {
	for _, c := range []struct {
		have, want string
		ok         bool
	}{
		{"1.0.10", "1.0.10", true}, {"1.0.9", "1.0.10", false}, {"1.0.100", "1.0.10", true},
		{"1.10.0", "1.9.9", true}, {"0.99.99", "1.0.0", false}, {"2.0.0", "1.99.99", true},
	} {
		have, _ := parseVersion(c.have)
		want, _ := parseVersion(c.want)
		if versionAtLeast(have, want) != c.ok {
			t.Errorf("%s >= %s: want %v", c.have, c.want, c.ok)
		}
	}
}

// lg-designer is a launcher for files kept beside it in a source
// checkout. A launcher left on PATH by an install that no longer ships those
// files must read as unavailable.
func TestCommandCompanionProbeNeedsTheFilesTheLauncherRuns(t *testing.T) {
	probe := object{"kind": "command-companion", "command": "lg-designer", "companion": "../tools/designer"}

	checkout := t.TempDir()
	if err := os.MkdirAll(filepath.Join(checkout, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(checkout, "tools", "designer"), 0o755); err != nil {
		t.Fatal(err)
	}
	probeScript(t, filepath.Join(checkout, "bin"), "lg-designer", "exit 0")
	if got := probeAvailability(probe, env.New(map[string]string{"PATH": filepath.Join(checkout, "bin")})); got != "available" {
		t.Errorf("a checkout with the tool tree: %s", got)
	}

	installed := t.TempDir()
	if err := os.MkdirAll(filepath.Join(installed, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	probeScript(t, filepath.Join(installed, "bin"), "lg-designer", "exit 0")
	if got := probeAvailability(probe, env.New(map[string]string{"PATH": filepath.Join(installed, "bin")})); got != "unavailable" {
		t.Errorf("a launcher with no tool tree beside it: %s", got)
	}

	// A link to a launcher that is gone, as an install that removed its files leaves.
	stale := t.TempDir()
	if err := os.Symlink(filepath.Join(installed, "current", "bin", "lg-designer"), filepath.Join(stale, "lg-designer")); err != nil {
		t.Skip("symlinks are not available")
	}
	if got := probeAvailability(probe, env.New(map[string]string{"PATH": stale})); got != "unavailable" {
		t.Errorf("a link to nothing: %s", got)
	}

	if got := probeAvailability(probe, env.New(map[string]string{"PATH": t.TempDir()})); got != "unavailable" {
		t.Errorf("no launcher: %s", got)
	}
	if got := probeAvailability(object{"kind": "command-companion", "command": "lg-designer"}, env.New(map[string]string{"PATH": filepath.Join(checkout, "bin")})); got != "unknown" {
		t.Errorf("a probe with no companion: %s", got)
	}
}

func TestInstalledBlueprintProbeRequiresHostQualification(t *testing.T) {
	root := t.TempDir()
	data := root
	if runtime.GOOS == "darwin" {
		data = filepath.Join(root, "Library", "Application Support")
	}
	bin := filepath.Join(data, "Orthic Labs", "Blueprint", "current", "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	name := "blueprint"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte("cli"), 0755); err != nil {
		t.Fatal(err)
	}
	environment := env.New(map[string]string{
		"HOME":          root,
		"LOCALAPPDATA":  root,
		"XDG_DATA_HOME": root,
		"PATH":          filepath.Join(root, "misleading-path"),
	})
	if got := probeAvailability(object{"kind": "installed-cli", "product": "blueprint"}, environment); got != "unknown" {
		t.Fatalf("installed Blueprint probe: %s", got)
	}
}

func TestInstalledBlueprintProbeDoesNotUsePATH(t *testing.T) {
	root := t.TempDir()
	name := "blueprint"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(root, name), []byte("shim"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := probeAvailability(object{"kind": "installed-cli", "product": "blueprint"}, env.New(map[string]string{
		"HOME":          root,
		"LOCALAPPDATA":  filepath.Join(root, "missing"),
		"XDG_DATA_HOME": filepath.Join(root, "missing"),
		"PATH":          root,
	})); got != "unavailable" {
		t.Fatalf("PATH-only Blueprint probe: %s", got)
	}
}
