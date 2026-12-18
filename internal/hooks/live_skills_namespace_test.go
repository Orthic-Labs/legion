package hooks

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func namespaceTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LEGION_PLUGIN_ROOT", "")
	t.Setenv("CLAUDE_PLUGIN_ROOT", "")
	return home
}

func namespaceTestSkill(t *testing.T, skillsDir, name string) {
	t.Helper()
	dir := filepath.Join(skillsDir, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func namespaceTestCache(home, market, plugin, version string) string {
	return filepath.Join(home, ".claude", "plugins", "cache", market, plugin, version, "skills")
}

func TestLiveCatalogKeepsEachPluginNamespace(t *testing.T) {
	home := namespaceTestHome(t)
	namespaceTestSkill(t, namespaceTestCache(home, "orthic-labs", "legion", "1.0.0"), "audit")
	namespaceTestSkill(t, namespaceTestCache(home, "right-suite", "pulse", "2.0.0"), "status")
	namespaceTestSkill(t, namespaceTestCache(home, "egm", "egm", "0.1.0"), "convene")
	want := []string{"egm:convene", "legion:audit", "pulse:status"}
	if got := liveCatalogSkills(); !reflect.DeepEqual(got, want) {
		t.Fatalf("catalog = %#v, want %#v", got, want)
	}
	if !liveKnownSkill("pulse:status") || liveKnownSkill("legion:status") {
		t.Fatal("a pulse skill must be known as pulse:status and never as legion:status")
	}
}

func TestLiveCatalogPicksTheNewestVersionNumerically(t *testing.T) {
	home := namespaceTestHome(t)
	for _, c := range []struct{ version, skill string }{
		{"0.9.0", "from-0-9"},
		{"0.10.0", "from-0-10"},
		{"1.0.9", "from-1-0-9"},
		{"1.0.10", "from-1-0-10"},
		{"1.0.10-rc.9", "from-rc-9"},
		{"1.0.10-rc.10", "from-rc-10"},
		{"1.0.2", "from-1-0-2"},
	} {
		namespaceTestSkill(t, namespaceTestCache(home, "orthic-labs", "legion", c.version), c.skill)
	}
	want := []string{"legion:from-1-0-10"}
	if got := liveCatalogSkills(); !reflect.DeepEqual(got, want) {
		t.Fatalf("catalog = %#v, want only the newest version %#v", got, want)
	}
}

func TestLiveCatalogPrefersTheLaterPrereleaseOverTheEarlierOne(t *testing.T) {
	home := namespaceTestHome(t)
	namespaceTestSkill(t, namespaceTestCache(home, "orthic-labs", "legion", "2.0.0-rc.9"), "rc-9")
	namespaceTestSkill(t, namespaceTestCache(home, "orthic-labs", "legion", "2.0.0-rc.10"), "rc-10")
	if got, want := liveCatalogSkills(), []string{"legion:rc-10"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("catalog = %#v, want %#v", got, want)
	}
}

func TestLiveCatalogListsEachQualifiedIDOnce(t *testing.T) {
	home := namespaceTestHome(t)
	for _, market := range []string{"legion-installed", "orthic-labs"} {
		namespaceTestSkill(t, namespaceTestCache(home, market, "legion", "1.0.6"), "audit")
	}
	root := t.TempDir()
	namespaceTestSkill(t, filepath.Join(root, "skills"), "audit")
	t.Setenv("LEGION_PLUGIN_ROOT", root)
	t.Setenv("CLAUDE_PLUGIN_ROOT", root)
	if got, want := liveCatalogSkills(), []string{"legion:audit"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("catalog = %#v, want %#v", got, want)
	}
}

func TestLiveCatalogNamesAPluginRootByItsManifest(t *testing.T) {
	namespaceTestHome(t)
	root := t.TempDir()
	namespaceTestSkill(t, filepath.Join(root, "skills"), "status")
	if err := os.MkdirAll(filepath.Join(root, ".claude-plugin"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".claude-plugin", "plugin.json"), []byte(`{"name":"Pulse"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_PLUGIN_ROOT", root)
	if got, want := liveCatalogSkills(), []string{"pulse:status"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("catalog = %#v, want %#v", got, want)
	}
}
