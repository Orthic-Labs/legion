package council

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	mkdirs(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func noEnv(string) (string, bool) { return "", false }

func TestAssetRootFindsAnInstalledRelease(t *testing.T) {
	install := t.TempDir()
	current := filepath.Join(install, "current")
	exe := filepath.Join(current, "bin", "lg-council")
	writeFile(t, exe, "binary")
	assets := filepath.Join(current, "share", "legion", "assets")
	plugin := filepath.Join(current, "plugin")
	resolve := func(lookup func(string) (string, bool)) string {
		d := &Deps{Lookup: lookup, Executable: func() (string, error) { return exe, nil }}
		return d.pluginRoot()
	}
	if got := resolve(noEnv); got != current {
		t.Fatalf("with no assets the root falls back to the release folder, got %s", got)
	}
	mkdirs(t, filepath.Join(assets, "skills", "council"))
	if got := resolve(noEnv); got != assets {
		t.Errorf("a release with only share/legion/assets must resolve there, got %s", got)
	}
	mkdirs(t, filepath.Join(plugin, "skills", "council"))
	if got := resolve(noEnv); got != plugin {
		t.Errorf("the plugin tree comes first, got %s", got)
	}
	host := t.TempDir()
	mkdirs(t, filepath.Join(host, "skills", "council"))
	if got := resolve(func(k string) (string, bool) { return host, k == "CLAUDE_PLUGIN_ROOT" }); got != host {
		t.Errorf("a host environment variable with council assets still wins, got %s", got)
	}
	foreign := t.TempDir()
	if got := resolve(func(k string) (string, bool) { return foreign, k == "CLAUDE_PLUGIN_ROOT" }); got != plugin {
		t.Errorf("another plugin's root must not win, got %s", got)
	}
}

func TestAssetRootKeepsTheSourceCheckout(t *testing.T) {
	repo := t.TempDir()
	mkdirs(t, filepath.Join(repo, "skills", "council"), filepath.Join(repo, "bin"))
	d := &Deps{Lookup: noEnv, Executable: func() (string, error) { return filepath.Join(repo, "bin", "lg-council"), nil }}
	if got := d.pluginRoot(); got != repo {
		t.Errorf("a source checkout resolves to the repository root, got %s", got)
	}
}

func TestInstalledReleaseServesCouncilCommands(t *testing.T) {
	install := t.TempDir()
	root := repoRoot(t)
	plugin := filepath.Join(install, "current", "plugin")
	council := filepath.Join(plugin, "skills", "council")
	brains := filepath.Join(council, "brains")
	writeFile(t, filepath.Join(install, "current", "bin", "lg-council"), "binary")
	writeFile(t, filepath.Join(brains, "roster.json"), `{"seats": [{"slug": "ada-lovelace", "name": "Ada Lovelace", "pillar": "Engines", "question": "Can the engine do it?", "dimension": "Generality"}]}`)
	writeFile(t, filepath.Join(brains, "boards.json"), `{}`)
	writeFile(t, filepath.Join(brains, "ada-lovelace", "_hot.md"), "# Hot\n## Where this lens misfires\nWhen the machine is not general.\n")
	for _, name := range []string{"red-team.md"} {
		text, err := os.ReadFile(filepath.Join(root, "skills", "council", "references", "stances", name))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(council, "references", "stances", name), string(text))
	}

	deps := Deps{Lookup: noEnv, Home: t.TempDir(), Executable: func() (string, error) { return filepath.Join(install, "current", "bin", "lg-council"), nil }}
	if got := runCLI(t, deps, "board", "--list"); got.code != 0 || !strings.Contains(got.out, `"brain": "ada-lovelace"`) {
		t.Errorf("board must read the installed brains: %s", got.golden())
	}
	td := testdata(t)
	got := runCLI(t, deps, "seat-payload", "--instructions", td+"instructions.txt", "--packet", td+"packet.txt", "--stance", "red-team", "--brain", "ada-lovelace")
	if got.code != 0 || !strings.Contains(got.out, "PRACTITIONER SEAT: Ada Lovelace") {
		t.Errorf("seat-payload must read the installed stances and brains: %s", got.golden())
	}
}
