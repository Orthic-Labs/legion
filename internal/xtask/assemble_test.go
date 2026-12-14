package xtask

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/hooks"
	"github.com/Orthic-Labs/legion/internal/productstatus"
)

func writeAssembleFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// copyRealRepoFile brings a file the assembler reads from the real checkout
// (the payload spec, its rules template and the logo) into the fixture, so the
// test exercises the committed source files rather than a stand-in.
func copyRealRepoFile(t *testing.T, repo, rel string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("real repository file %s: %v", rel, err)
	}
	writeAssembleFile(t, repo, rel, string(raw))
}

const fixtureMCPSchema = `{"schemaVersion":1,"kind":"legion-mcp-tool-schema","tools":[{"name":"legion_m1_status","inputSchema":{"type":"object"}}]}`

const fixturePolicy = `{"effectRules":[
 {"effectClass":"FILE_WRITE","rule":"allow","approvalRequired":false,"trustMinimum":"capability-signature","requiredEnforcement":"strong","note":"scoped & checked at the gate"},
 {"effectClass":"FILE_DELETE","rule":"allow","approvalRequired":true,"trustMinimum":"capability-signature","requiredEnforcement":"strong"}]}`

func newAssembleRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	for _, rel := range []string{"adapters/templates/plugin-payload.json", "adapters/templates/plugin-rules.md", ".github/orthic-labs-mark.svg"} {
		copyRealRepoFile(t, repo, rel)
	}
	files := map[string]string{
		"release/version.json":                                 `{"schemaVersion":1,"kind":"legion-release-version","version":"1.0.1"}`,
		".claude-plugin/plugin.json":                           `{"name":"legion","version":"1.0.1","description":"a & b"}`,
		".codex-plugin/plugin.json":                            `{"name":"legion","version":"1.0.1"}`,
		".antigravity-plugin/plugin.json":                      `{"name":"legion","version":"1.0.1"}`,
		".muse-plugin/plugin.json":                             `{"name":"legion","version":"1.0.1"}`,
		".claude-plugin/marketplace.json":                      `{"name":"orthic-labs","owner":{"name":"Orthic Labs"},"plugins":[{"name":"legion","source":"./","version":"1.0.1"}]}`,
		".agents/plugins/marketplace.json":                     `{"name":"legion","plugins":[{"name":"legion","source":{"source":"local","path":"./"},"category":"Coding"}]}`,
		"hooks.json":                                           `{"legion":{}}`,
		"hooks/hooks.json":                                     `{"hooks":{}}`,
		"skills/alchemist/SKILL.md":                            "command skill\n",
		"skills/alchemist/__pycache__/x.pyc":                   "junk",
		"adapters/claude/agents/alchemist.md":                  "agent\n",
		"adapters/codex/agents/alchemist.toml":                 "agent\n",
		"core/hooks/run.py":                                    "print(1)\n",
		"core/hooks/__pycache__/run.cpython.pyc":               "junk",
		"src/registry/skills/index.json":                       `{"schemaVersion":2,"bundles":[{"id":"alchemist","source":"skills/alchemist/SKILL.md","manifest":null},{"id":"plan","source":"skills/plan/SKILL.md","manifest":null}]}`,
		"src/config/capability-aliases.json":                   `{}`,
		"src/registry/providers.json":                          `{}`,
		"src/lib/minimize/POLICY.md":                           "policy\n",
		"packs/native/manifest.v1.json":                        `{}`,
		"src/registry/mcp-tools.json":                          fixtureMCPSchema,
		"src/lib/guard/compat/policy/arcane-policy-v1.json":    fixturePolicy,
		"cmd/legion/main.go":                                   "package main\n",
		"cmd/lg-hook/main.go":                                  "package main\n",
		"cmd/xtask/main.go":                                    "package main\n",
		"skill-library/library/engineering/plan/SKILL.md":      "library skill\n",
		"skill-library/library/engineering/alchemist/SKILL.md": "library skill must lose\n",
		"skill-library/library/_shared/shared.md":              "shared\n",
		"skill-library/library/manifest.json":                  "{}",
	}
	for rel, content := range files {
		writeAssembleFile(t, repo, rel, content)
	}
	return repo
}

func newAssembleBins(t *testing.T, suffix string) string {
	t.Helper()
	bins := t.TempDir()
	for _, name := range []string{"legion", "lg-hook", "xtask"} {
		writeAssembleFile(t, bins, name+suffix, "binary "+name)
	}
	return bins
}

func hostSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func exists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

func TestAssembleNativeReleaseWritesAVerifiedPayload(t *testing.T) {
	repo := newAssembleRepo(t)
	bins := newAssembleBins(t, hostSuffix())
	out := filepath.Join(t.TempDir(), "payload")
	res, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: bins, Out: out})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "complete" || !res.Verified || res.ReleaseVersion != "1.0.1" || res.RuntimeSHA256 == "" {
		t.Fatalf("result = %+v", res)
	}
	if strings.Join(res.Binaries, ",") != "legion"+hostSuffix()+",lg-hook"+hostSuffix() {
		t.Fatalf("binaries = %v (the build tool must not ship)", res.Binaries)
	}
	for _, rel := range []string{
		"bin/legion" + hostSuffix(), "bin/lg-hook" + hostSuffix(),
		"share/legion/release.json", "share/legion/composition.json",
		"share/legion/assets/registry/index.json", "share/legion/assets/registry/capability-aliases.json",
		"share/legion/assets/schemas/mcp-tools.schema.json", "share/legion/assets/policy/arcane-m1-policy.json",
		"share/legion/assets/skills/alchemist/SKILL.md", "share/legion/assets/skills/plan/SKILL.md", "share/legion/assets/skills/_shared/shared.md",
		"plugin/.claude-plugin/plugin.json", "plugin/.codex-plugin/plugin.json", "plugin/.antigravity-plugin/plugin.json", "plugin/.muse-plugin/plugin.json",
		"plugin/skills/alchemist/SKILL.md", "plugin/hooks.json", "plugin/hooks/claude-hooks.json",
		"plugin/rules/AGENTS.md", "plugin/assets/logo.svg", "plugin/core/hooks/run.py",
		".claude-plugin/marketplace.json", ".agents/plugins/marketplace.json",
	} {
		if !exists(out, rel) {
			t.Errorf("payload lacks %s", rel)
		}
	}
	for _, rel := range []string{"plugin/hooks/hooks.json", "plugin/AGENTS.md", "bin/xtask" + hostSuffix(), "share/legion/assets/skills/alchemist/__pycache__", "plugin/core/hooks/__pycache__"} {
		if exists(out, rel) {
			t.Errorf("payload must not contain %s", rel)
		}
	}
	if got := readFile(t, out, "share/legion/assets/skills/alchemist/SKILL.md"); got != "command skill\n" {
		t.Errorf("a library skill replaced an agent command skill: %q", got)
	}
}

func TestAssembledReleaseJSONIsWhatStatusAccepts(t *testing.T) {
	repo := newAssembleRepo(t)
	bins := newAssembleBins(t, hostSuffix())
	out := filepath.Join(t.TempDir(), "payload")
	if _, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: bins, Out: out}); err != nil {
		t.Fatal(err)
	}
	var m productstatus.Manifest
	if err := json.Unmarshal([]byte(readFile(t, out, "share/legion/release.json")), &m); err != nil {
		t.Fatal(err)
	}
	if err := productstatus.ValidateManifest(m); err != nil {
		t.Fatal(err)
	}
	platform, arch := productstatus.HostRuntimeIdentity()
	if m.Runtime.Platform != platform || m.Runtime.Architecture != arch || m.PluginSHA256 != nil || m.NativeMarketplaces != nil {
		t.Fatalf("manifest = %+v", m)
	}
	runtimeDigest, err := productstatus.FileDigest(filepath.Join(out, "bin", "legion"+hostSuffix()))
	if err != nil || m.Runtime.SHA256 != runtimeDigest || !strings.HasPrefix(m.Runtime.Provenance, "local-build://"+platform+"-"+arch+"/") {
		t.Fatalf("runtime binding wrong: %+v err=%v", m.Runtime, err)
	}
	assetsDigest, err := productstatus.DirectoryDigest(filepath.Join(out, "share", "legion", "assets"))
	if err != nil || assetsDigest != m.DeclarativeAssetsSHA256 {
		t.Fatalf("assets digest %s != %s (%v)", assetsDigest, m.DeclarativeAssetsSHA256, err)
	}
	var composition struct {
		Kind           string `json:"kind"`
		ReleaseBinding struct {
			RuntimeProvenance string `json:"runtimeProvenance"`
			AssetsKind        string `json:"declarativeAssetsKind"`
		} `json:"releaseBinding"`
		PolicyPack struct {
			Rules []struct {
				ID string `json:"id"`
			} `json:"effect_rules"`
		} `json:"policyPack"`
	}
	if err := json.Unmarshal([]byte(readFile(t, out, "share/legion/composition.json")), &composition); err != nil {
		t.Fatal(err)
	}
	if composition.Kind != "legion-m1-composition" || composition.ReleaseBinding.RuntimeProvenance != m.Runtime.Provenance || composition.ReleaseBinding.AssetsKind != "directory" {
		t.Fatalf("composition = %+v", composition)
	}
	if len(composition.PolicyPack.Rules) != 2 || composition.PolicyPack.Rules[0].ID != "installed-m1-file-write" {
		t.Fatalf("policy rules = %+v", composition.PolicyPack.Rules)
	}
}

func TestAssembledPluginHasTheLayoutEveryHarnessReads(t *testing.T) {
	repo := newAssembleRepo(t)
	out := filepath.Join(t.TempDir(), "payload")
	if _, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, hostSuffix()), Out: out}); err != nil {
		t.Fatal(err)
	}
	var claude, agy map[string]any
	if err := json.Unmarshal([]byte(readFile(t, out, "plugin/.claude-plugin/plugin.json")), &claude); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(readFile(t, out, "plugin/.antigravity-plugin/plugin.json")), &agy); err != nil {
		t.Fatal(err)
	}
	if claude["hooks"] != "./hooks/claude-hooks.json" {
		t.Errorf("claude hooks = %v: Claude's hook file must leave the hooks/hooks.json auto-load path agy warns about", claude["hooks"])
	}
	if agy["logo"] != "assets/logo.svg" {
		t.Errorf("agy logo = %v", agy["logo"])
	}
	if !strings.Contains(readFile(t, out, "plugin/.claude-plugin/plugin.json"), "a & b") {
		t.Error("copied manifest text was HTML-escaped")
	}
	if got := readFile(t, out, "plugin/hooks/claude-hooks.json"); got != `{"hooks":{}}` {
		t.Errorf("claude hook file = %q", got)
	}
	var identity struct {
		Kind           string `json:"kind"`
		ReleaseVersion string `json:"releaseVersion"`
	}
	if err := json.Unmarshal([]byte(readFile(t, out, "plugin/"+hooks.PluginIdentityFile)), &identity); err != nil || identity.Kind != "legion-plugin-release" || identity.ReleaseVersion != "1.0.1" {
		t.Errorf("plugin identity = %+v (%v): the plugin must carry the release it was assembled with", identity, err)
	}
	if assemblePluginIdentity != hooks.PluginIdentityFile {
		t.Errorf("the assembler writes %s and the hook reads %s", assemblePluginIdentity, hooks.PluginIdentityFile)
	}
	if !strings.Contains(readFile(t, out, "plugin/rules/AGENTS.md"), "## Output contract") {
		t.Error("rules/AGENTS.md is not the rules template")
	}
	var claudeMarket, agentsMarket struct {
		Description string `json:"description"`
		Plugins     []struct {
			Source json.RawMessage `json:"source"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal([]byte(readFile(t, out, ".claude-plugin/marketplace.json")), &claudeMarket); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(readFile(t, out, ".agents/plugins/marketplace.json")), &agentsMarket); err != nil {
		t.Fatal(err)
	}
	if claudeMarket.Description == "" || string(claudeMarket.Plugins[0].Source) != `"./plugin"` {
		t.Errorf("claude marketplace = %+v", claudeMarket)
	}
	if !strings.Contains(string(agentsMarket.Plugins[0].Source), `"path": "./plugin"`) {
		t.Errorf("codex marketplace source = %s", agentsMarket.Plugins[0].Source)
	}
}

func TestAssembleIsDeterministic(t *testing.T) {
	repo := newAssembleRepo(t)
	bins := newAssembleBins(t, hostSuffix())
	out := filepath.Join(t.TempDir(), "payload")
	opts := AssembleOptions{RepoRoot: repo, BinDir: bins, Out: out}
	if _, err := AssembleNativeRelease(opts); err != nil {
		t.Fatal(err)
	}
	first := readFile(t, out, "share/legion/release.json") + readFile(t, out, "share/legion/composition.json")
	opts.Force = true
	if _, err := AssembleNativeRelease(opts); err != nil {
		t.Fatal(err)
	}
	if second := readFile(t, out, "share/legion/release.json") + readFile(t, out, "share/legion/composition.json"); first != second {
		t.Fatal("two assemblies of the same inputs differ")
	}
}

func TestAssembleCrossTargetDoesNotRunHostSelfCheck(t *testing.T) {
	repo := newAssembleRepo(t)
	bins := newAssembleBins(t, "")
	out := filepath.Join(t.TempDir(), "payload")
	res, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: bins, Out: out, Platform: "linux", Architecture: "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Platform != "linux" || res.Architecture != "aarch64" || res.Verified {
		t.Fatalf("result = %+v", res)
	}
	if !exists(out, "bin/legion") || exists(out, "bin/legion.exe") {
		t.Fatal("linux payload must hold suffixless binaries")
	}
}

func TestAssembleRefusals(t *testing.T) {
	type fixture struct{ repo, bins, out string }
	setup := func(t *testing.T) fixture {
		return fixture{newAssembleRepo(t), newAssembleBins(t, hostSuffix()), filepath.Join(t.TempDir(), "payload")}
	}
	tests := []struct {
		name   string
		mutate func(t *testing.T, f *fixture) AssembleOptions
		want   string
	}{
		{"no repository", func(t *testing.T, f *fixture) AssembleOptions { return AssembleOptions{} }, "repository root is required"},
		{"missing binary", func(t *testing.T, f *fixture) AssembleOptions {
			os.Remove(filepath.Join(f.bins, "lg-hook"+hostSuffix()))
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "lg-hook"},
		{"output holds the repository", func(t *testing.T, f *fixture) AssembleOptions {
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: filepath.Dir(f.repo)}
		}, "contains the repository"},
		{"output exists without force", func(t *testing.T, f *fixture) AssembleOptions {
			writeAssembleFile(t, f.out, "x", "x")
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "--force"},
		{"force refuses a directory it did not make", func(t *testing.T, f *fixture) AssembleOptions {
			writeAssembleFile(t, f.out, "precious.txt", "keep")
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out, Force: true}
		}, "not a previous assembly"},
		{"stale manifest version", func(t *testing.T, f *fixture) AssembleOptions {
			writeAssembleFile(t, f.repo, ".muse-plugin/plugin.json", `{"name":"legion","version":"0.9.0"}`)
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "regenerate the adapters"},
		{"bad release version", func(t *testing.T, f *fixture) AssembleOptions {
			writeAssembleFile(t, f.repo, "release/version.json", `{"schemaVersion":1,"kind":"legion-release-version","version":"1.0"}`)
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "invalid release version"},
		{"duplicate MCP tool", func(t *testing.T, f *fixture) AssembleOptions {
			writeAssembleFile(t, f.repo, "src/registry/mcp-tools.json", `{"schemaVersion":1,"kind":"legion-mcp-tool-schema","tools":[{"name":"a","inputSchema":{}},{"name":"a","inputSchema":{}}]}`)
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "duplicates tool a"},
		{"MCP tool without input schema", func(t *testing.T, f *fixture) AssembleOptions {
			writeAssembleFile(t, f.repo, "src/registry/mcp-tools.json", `{"schemaVersion":1,"kind":"legion-mcp-tool-schema","tools":[{"name":"a"}]}`)
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "lacks inputSchema"},
		{"unknown policy effect class", func(t *testing.T, f *fixture) AssembleOptions {
			writeAssembleFile(t, f.repo, "src/lib/guard/compat/policy/arcane-policy-v1.json", `{"effectRules":[{"effectClass":"TELEPORT","rule":"allow","trustMinimum":"capability-signature","requiredEnforcement":"strong"}]}`)
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "derived policy pack is invalid"},
		{"unsafe payload path", func(t *testing.T, f *fixture) AssembleOptions {
			writeAssembleFile(t, f.repo, "adapters/templates/plugin-payload.json", `{"schemaVersion":1,"kind":"legion-plugin-payload","copy":[{"from":"../escape","to":"x"}]}`)
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "unsafe plugin payload path"},
		{"missing payload source", func(t *testing.T, f *fixture) AssembleOptions {
			os.Remove(filepath.Join(f.repo, "hooks.json"))
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "hooks.json"},
		{"marketplace without the legion plugin", func(t *testing.T, f *fixture) AssembleOptions {
			writeAssembleFile(t, f.repo, ".claude-plugin/marketplace.json", `{"name":"x","plugins":[{"name":"other","source":"./"}]}`)
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "no plugin named legion"},
		{"invalid platform", func(t *testing.T, f *fixture) AssembleOptions {
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out, Platform: "Bad Platform!"}
		}, "invalid release platform"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			opts := tc.mutate(t, &f)
			_, err := AssembleNativeRelease(opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
	t.Run("a refused force leaves the directory alone", func(t *testing.T) {
		f := setup(t)
		writeAssembleFile(t, f.out, "precious.txt", "keep")
		if _, err := AssembleNativeRelease(AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out, Force: true}); err == nil {
			t.Fatal("force replaced a foreign directory")
		}
		if got := readFile(t, f.out, "precious.txt"); got != "keep" {
			t.Fatalf("file changed: %q", got)
		}
	})
}

func TestRealPayloadSpecAndTemplatesAreConsistent(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "adapters", "templates", "plugin-payload.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spec assemblePayloadSpec
	if err := json.Unmarshal(raw, &spec); err != nil || spec.SchemaVersion != 1 || spec.Kind != "legion-plugin-payload" {
		t.Fatalf("spec = %+v err=%v", spec, err)
	}
	paths := []string{spec.Rules.From, spec.Rules.To, spec.Logo.From, spec.Logo.To}
	for _, c := range spec.Copy {
		paths = append(paths, c.From, c.To)
	}
	for _, p := range paths {
		if !assembleSafeRel(p) {
			t.Errorf("unsafe path %q in the payload spec", p)
		}
	}
	for _, f := range []string{spec.Rules.From, spec.Logo.From} {
		if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(f))); err != nil {
			t.Errorf("payload source %s does not exist: %v", f, err)
		}
	}
	if spec.Rules.To != "rules/AGENTS.md" || spec.Logo.To != "assets/logo.svg" {
		t.Errorf("agy needs rules/AGENTS.md and assets/logo.svg, spec has %s and %s", spec.Rules.To, spec.Logo.To)
	}
	hasRootHooks, movesClaudeHooks := false, false
	for _, c := range spec.Copy {
		hasRootHooks = hasRootHooks || c.From == "hooks.json" && c.To == "hooks.json"
		movesClaudeHooks = movesClaudeHooks || c.From == "hooks/hooks.json" && c.To == "hooks/claude-hooks.json"
	}
	if !hasRootHooks || !movesClaudeHooks {
		t.Errorf("spec must ship the root hooks.json and move Claude's hooks out of hooks/hooks.json")
	}
	var market struct {
		Description string `json:"description"`
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "adapters", "templates", "claude-marketplace.json"))
	if err != nil || json.Unmarshal(b, &market) != nil || market.Description == "" {
		t.Errorf("the Claude marketplace template needs a description: %v", err)
	}
}

func TestAssembleHelpers(t *testing.T) {
	for _, tc := range []struct {
		rel string
		ok  bool
	}{{"a/b", true}, {"a", true}, {"", false}, {"/a", false}, {"../a", false}, {"a/../b", false}, {`a\b`, false}, {"a//b", false}, {"c:/x", false}, {"a/./b", false}} {
		if assembleSafeRel(tc.rel) != tc.ok {
			t.Errorf("assembleSafeRel(%q) = %v", tc.rel, !tc.ok)
		}
	}
	f := assembleDefaultFilter()
	for rel, want := range map[string]bool{"a/__pycache__/x": true, "x.pyc": true, "a/.git/config": true, "a/b.md": false} {
		if got := f.excludes(rel); got != want {
			t.Errorf("excludes(%q) = %v", rel, got)
		}
	}
	for in, want := range map[string]string{"x64": "x86_64", "AMD64": "x86_64", "arm64": "arm64"} {
		if got, err := assembleNormalizeArchitecture(in, "windows", "x86_64"); err != nil || got != want {
			t.Errorf("windows arch %q = %q, %v", in, got, err)
		}
	}
	if got, _ := assembleNormalizeArchitecture("arm64", "macos", "x86_64"); got != "aarch64" {
		t.Errorf("macos arm64 = %q", got)
	}
	if _, err := assembleNormalizeArchitecture("Not Valid", "linux", "x86_64"); err == nil {
		t.Error("invalid architecture accepted")
	}
}

func TestAssembleGitHead(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"detached head", map[string]string{".git/HEAD": sha + "\n"}, sha},
		{"loose ref", map[string]string{".git/HEAD": "ref: refs/heads/main\n", ".git/refs/heads/main": sha + "\n"}, sha},
		{"packed ref", map[string]string{".git/HEAD": "ref: refs/heads/main\n", ".git/packed-refs": "# pack-refs\n" + sha + " refs/heads/main\n"}, sha},
		{"gitfile", map[string]string{".git": "gitdir: real\n", "real/HEAD": sha + "\n"}, sha},
		{"uppercase is refused", map[string]string{".git/HEAD": strings.ToUpper(sha) + "\n"}, ""},
		{"short is refused", map[string]string{".git/HEAD": "abc\n"}, ""},
		{"no git", map[string]string{}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			for rel, content := range tc.files {
				writeAssembleFile(t, repo, rel, content)
			}
			if got := assembleGitHead(repo); got != tc.want {
				t.Fatalf("head = %q, want %q", got, tc.want)
			}
		})
	}
}
