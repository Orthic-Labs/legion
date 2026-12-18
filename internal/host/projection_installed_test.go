package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstalledProjectionInputsMapsAllClients(t *testing.T) {
	root := t.TempDir()
	executable := writeInstalledReleaseFixture(t, root)
	t.Setenv("LEGION_STATE_ROOT", filepath.Join(root, "state"))
	got, err := InstalledProjectionInputs(executable, filepath.Join(root, "home"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 6 || got[0].ClientID != "claude-code" || got[5].ClientID != "devin" {
		t.Fatalf("unexpected projections: %#v", got)
	}
	if got[0].Generation != "1.2.3:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || len(got[0].SkillIDs) != 2 {
		t.Fatalf("release binding not derived: %#v", got[0])
	}
}

// Pi has no plugin mechanism, so it alone receives skill copies, and only in its own
// directory. Plugin hosts read the shared ~/.agents/skills, so nothing may target it.
func TestInstalledProjectionInputsKeepSharedSkillAliasesOffPluginHosts(t *testing.T) {
	root := t.TempDir()
	executable := writeInstalledReleaseFixture(t, root)
	t.Setenv("LEGION_STATE_ROOT", filepath.Join(root, "state"))
	home := filepath.Join(root, "home")
	got, err := InstalledProjectionInputs(executable, home, "")
	if err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(home, ".agents")
	sawPi := false
	for _, in := range got {
		if pathWithin(in.TargetRoot, shared) {
			t.Fatalf("%s projects into the shared skills directory %s", in.ClientID, in.TargetRoot)
		}
		if in.ClientID != "pi" {
			continue
		}
		sawPi = true
		if want := filepath.Join(home, ".pi", "agent", "skills"); in.TargetRoot != want || in.Projection != "skills-only" || len(in.SkillIDs) != 2 {
			t.Fatalf("pi projection = %#v, want skills-only at %s", in, want)
		}
	}
	if !sawPi {
		t.Fatal("pi projection missing")
	}
}

func writeInstalledReleaseFixture(t *testing.T, root string) string {
	t.Helper()
	current := filepath.Join(root, "current")
	if err := os.MkdirAll(filepath.Join(current, "share", "legion", "assets", "registry"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(current, "plugin", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]string{"releaseVersion": "1.2.3", "declarativeAssetsSha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	data, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(current, "share", "legion", "release.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	catalog, _ := json.Marshal(map[string]any{"schemaVersion": 1, "bundles": []map[string]string{{"id": "z", "source": "skills/z/SKILL.md"}, {"id": "a", "source": "skills/a/SKILL.md"}}})
	if err := os.WriteFile(filepath.Join(current, "share", "legion", "assets", "registry", "index.json"), catalog, 0o644); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(current, "bin", "legion")
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	if err := os.MkdirAll(filepath.Dir(executable), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(executable, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	return executable
}

func TestInstalledProjectionInputsRejectsDevelopmentExecutable(t *testing.T) {
	if _, err := InstalledProjectionInputs(filepath.Join(t.TempDir(), "repo", "legion"), t.TempDir(), "claude-code"); err == nil {
		t.Fatal("expected installed binding error")
	}
}

func TestProjectionReleaseRefusesEscapingCurrentBeforeReadingManifest(t *testing.T) {
	install, outside := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(outside, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "bin", "legion"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(install, "current")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if verifyProjectionReleasePaths(install, filepath.Join(install, "current", "bin", "legion")) == nil {
		t.Fatal("release outside installation accepted")
	}
}
