package hookcli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The hook launchers are core/hooks/legion-hook and legion-hook.cmd. The names
// of the first releases (the old launcher names, spelled in pieces below so this
// file does not hold them whole) must not come back, and no host definition may
// point at one: a host that names a launcher the plugin does not hold has no
// hooks, and says nothing.
const (
	oldLauncherDir  = "core/hooks/"
	oldLauncherName = "lg" + "-hook"
)

func repoRoot() string { return filepath.Join("..", "..") }

func TestNoTrackedFileNamesTheOldLauncher(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not installed: %v", err)
	}
	listing, err := exec.Command("git", "-C", repoRoot(), "ls-files", "-z").Output()
	if err != nil {
		t.Skipf("not a git checkout: %v", err)
	}
	// History is left as written: provenance, dated plans and audits, the
	// migration ledger and its generator (a frozen path), and a dispatch note.
	exempt := []string{"docs/provenance/", "docs/plans/", "docs/audits/"}
	exemptFiles := map[string]bool{}
	for _, name := range []string{"contracts/tools/build_ledger.py", "docs/legion-1.0/MIGRATION-LEDGER.csv", "docs/architecture/dispatch/NEXT.md"} {
		exemptFiles[name] = true
	}
	old := oldLauncherDir + oldLauncherName
	needles := [][]byte{
		[]byte(old),
		[]byte(strings.ReplaceAll(old, "/", `\`)),
		[]byte(strings.ReplaceAll(old, "/", `\\`)),
	}
	for _, name := range strings.Split(string(listing), "\x00") {
		if name == "" || exemptFiles[name] {
			continue
		}
		skip := false
		for _, prefix := range exempt {
			if strings.HasPrefix(name, prefix) {
				skip = true
			}
		}
		if skip {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(repoRoot(), filepath.FromSlash(name)))
		if err != nil {
			continue // deleted in the working tree, or not a regular file
		}
		for _, needle := range needles {
			if bytes.Contains(raw, needle) {
				t.Errorf("%s names the old launcher %q; the launcher is core/hooks/legion-hook", name, needle)
			}
		}
	}
	for _, left := range []string{oldLauncherName, oldLauncherName + ".cmd"} {
		if _, err := os.Stat(filepath.Join(repoRoot(), "core", "hooks", left)); err == nil {
			t.Errorf("core/hooks/%s is still in the tree; the release ships one launcher per system, named legion-hook", left)
		}
	}
}

var launcherRef = regexp.MustCompile(`core[/\\]+hooks[/\\]+([A-Za-z0-9_.-]+)`)

// Claude Code reads hooks/hooks.json (assembled into hooks/claude-hooks.json),
// Codex reads core/hooks/codex.json, Antigravity reads the root hooks.json, and
// Muse starts the per-event shims. After `legion update` each host reads these
// files from the plugin copy it was given, so the plugin's own files are the whole
// registration: each must name a launcher that the plugin holds.
func TestEveryHostHookFileNamesALauncherThePluginHolds(t *testing.T) {
	files := map[string]string{
		"Claude Code": "hooks/hooks.json",
		"Codex":       "core/hooks/codex.json",
		"Antigravity": "hooks.json",
	}
	for host, rel := range files {
		raw, err := os.ReadFile(filepath.Join(repoRoot(), filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("%s: %v", host, err)
		}
		refs := launcherRef.FindAllStringSubmatch(string(raw), -1)
		if len(refs) == 0 {
			t.Fatalf("%s: %s names no launcher", host, rel)
		}
		for _, m := range refs {
			name := strings.TrimRight(m[1], `\`)
			if name == "codex.json" {
				continue
			}
			if name != "legion-hook" && name != "legion-hook.cmd" {
				t.Errorf("%s: %s names %q; the launchers are legion-hook and legion-hook.cmd", host, rel, name)
				continue
			}
			if info, err := os.Stat(filepath.Join(repoRoot(), "core", "hooks", name)); err != nil || !info.Mode().IsRegular() {
				t.Errorf("%s: %s names core/hooks/%s, which the plugin does not hold", host, rel, name)
			}
		}
	}
	shims, err := filepath.Glob(filepath.Join(repoRoot(), "core", "hooks", "muse", "*.sh"))
	if err != nil || len(shims) != 7 {
		t.Fatalf("Muse has %d per-event shims (%v), want 7", len(shims), err)
	}
	for _, shim := range shims {
		raw, err := os.ReadFile(shim)
		if err != nil {
			t.Fatal(err)
		}
		event := strings.TrimSuffix(filepath.Base(shim), ".sh")
		want := `exec sh "$(dirname -- "$0")/../legion-hook" muse ` + event + ` "$@"`
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s does not run the launcher as %q: %q", shim, want, raw)
		}
	}
}
