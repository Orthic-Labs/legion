package pluginbundle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectAntigravityAgentsConvertsTiersAndWriteTools(t *testing.T) {
	plugin := t.TempDir()
	src := filepath.Join(plugin, "adapters", "claude", "agents")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	oracle := "---\nname: oracle\ndescription: \"Read-only reviewer.\"\ntools: Read, Grep, Glob, Bash\nmodel: opus\n---\nReview body.\n"
	alchemist := "---\nname: alchemist\ndescription: \"Bounded writer.\"\ntools: Read, Edit, Write, Bash\nmodel: haiku\n---\nWrite body.\n"
	sentry := "---\nname: sentry\ndescription: \"Watchdog.\"\ntools: Read, Agent\nmodel: haiku\n---\nSentry body.\n"
	for name, content := range map[string]string{"oracle.md": oracle, "alchemist.md": alchemist, "sentry.md": sentry} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	n, err := ProjectAntigravityAgents(plugin, AntigravityAgentSpec{SourceDir: "adapters/claude/agents"})
	if err != nil || n != 3 {
		t.Fatalf("count=%d err=%v", n, err)
	}
	gotOracle, _ := os.ReadFile(filepath.Join(plugin, "agents", "oracle.md"))
	if !strings.Contains(string(gotOracle), "model: pro\nenableWriteTools: false\n") {
		t.Fatalf("oracle:\n%s", gotOracle)
	}
	gotAlch, _ := os.ReadFile(filepath.Join(plugin, "agents", "alchemist.md"))
	if !strings.Contains(string(gotAlch), "model: flash\nenableWriteTools: true\n") {
		t.Fatalf("alchemist:\n%s", gotAlch)
	}
	gotSentry, _ := os.ReadFile(filepath.Join(plugin, "agents", "sentry.md"))
	if !strings.Contains(string(gotSentry), "enableSubagentTools: true\n") {
		t.Fatalf("sentry:\n%s", gotSentry)
	}
}

func TestNormalizeAntigravityManifestAndMuseAndRoot(t *testing.T) {
	plugin := t.TempDir()
	for rel, body := range map[string]string{
		".antigravity-plugin/plugin.json": `{"name":"legion","version":"1.0.20","keywords":["a"],"license":"MIT"}`,
		".codex-plugin/plugin.json":       `{"name":"legion","version":"1.0.20","skills":"./skills/","hooks":"./core/hooks/codex.json"}`,
		".muse-plugin/plugin.json":        `{"name":"legion","version":"1.0.20","capabilities":{"skills":[{"id":"audit","path":"library/engineering/audit/SKILL.md"}]}}`,
		"skills/audit/SKILL.md":           "---\nname: audit\ndescription: Audit.\n---\n",
		"assets/logo.svg":                 "<svg/>",
	} {
		p := filepath.Join(plugin, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := NormalizeAntigravityManifest(plugin, AntigravityManifestSpec{
		DisplayName:      "Legion",
		Logo:             "assets/logo.svg",
		Homepage:         "https://github.com/Orthic-Labs/legion",
		Repository:       "https://github.com/Orthic-Labs/legion",
		SuggestedPrompts: []string{"Audit this repository"},
	}); err != nil {
		t.Fatal(err)
	}
	var agy map[string]any
	raw, _ := os.ReadFile(filepath.Join(plugin, ".antigravity-plugin", "plugin.json"))
	_ = json.Unmarshal(raw, &agy)
	if agy["displayName"] != "Legion" || agy["logo"] != "assets/logo.svg" || agy["keywords"] != nil || agy["license"] != nil {
		t.Fatalf("agy manifest = %+v", agy)
	}
	if err := RewriteMuseSkillPaths(plugin); err != nil {
		t.Fatal(err)
	}
	museRaw, _ := os.ReadFile(filepath.Join(plugin, ".muse-plugin", "plugin.json"))
	if !strings.Contains(string(museRaw), `"skills/audit/SKILL.md"`) {
		t.Fatalf("muse manifest not flattened: %s", museRaw)
	}
	if err := WriteRootManifest(plugin, RootManifestSpec{
		Name:        "legion",
		Version:     "1.0.20",
		Description: "Legion",
		Author:      &Author{Name: "Orthic Labs"},
		License:     "SEE LICENSE IN LICENSE",
		Homepage:    "https://github.com/Orthic-Labs/legion",
		Repository:  "https://github.com/Orthic-Labs/legion",
		Keywords:    []string{"agents", "hooks"},
	}); err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	rootRaw, _ := os.ReadFile(filepath.Join(plugin, "plugin.json"))
	_ = json.Unmarshal(rootRaw, &root)
	if root["license"] != "SEE LICENSE IN LICENSE" || root["homepage"] != "https://github.com/Orthic-Labs/legion" || root["extensions"] == nil {
		t.Fatalf("root manifest = %+v", root)
	}
}
