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

const fixtureCommandSkill = "---\nname: alchemist\ndescription: Builds the change.\ndisable-model-invocation: true\nargument-hint: \"[task]\"\n---\n\n# Alchemist\n\ncommand skill\n"

const fixtureLibrarySkill = "---\nname: plan\ndescription: \"Use when a change needs a plan: slices, order and proof.\"\nmetadata:\n  legion:\n    domain: engineering\n    tier: core\n    version: \"1.2.0\"\n    host_requirements: [shell, git]\n    phone_capable: false\n    triggers: [\"plan this\", \"break it down\"]\nallowed-tools: Read, Grep\n---\n\n# Plan\n\nlibrary skill\n"

func newAssembleRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	for _, rel := range []string{"adapters/templates/plugin-payload.json", "adapters/templates/plugin-rules.md", ".github/orthic-labs-mark.svg"} {
		copyRealRepoFile(t, repo, rel)
	}
	for _, rel := range assembleDesignerFiles {
		copyRealRepoFile(t, repo, "tools/designer/"+rel)
	}
	files := map[string]string{
		"release/version.json":                   `{"schemaVersion":1,"kind":"legion-release-version","version":"1.0.1"}`,
		".claude-plugin/plugin.json":             `{"name":"legion","version":"1.0.1","description":"a & b"}`,
		".codex-plugin/plugin.json":              `{"name":"legion","version":"1.0.1"}`,
		".antigravity-plugin/plugin.json":        `{"name":"legion","version":"1.0.1"}`,
		".muse-plugin/plugin.json":               `{"name":"legion","version":"1.0.1"}`,
		".claude-plugin/marketplace.json":        `{"name":"orthic-labs","owner":{"name":"Orthic Labs"},"plugins":[{"name":"legion","source":"./","version":"1.0.1"}]}`,
		".agents/plugins/marketplace.json":       `{"name":"legion","plugins":[{"name":"legion","source":{"source":"local","path":"./"},"category":"Coding"}]}`,
		"hooks.json":                             `{"legion":{}}`,
		"hooks/hooks.json":                       `{"hooks":{}}`,
		"skills/alchemist/SKILL.md":              fixtureCommandSkill,
		"skills/alchemist/__pycache__/x.pyc":     "junk",
		"adapters/claude/agents/alchemist.md":    "---\nname: alchemist\ndescription: \"Builds the change.\"\ntools: Read, Edit, Write, Bash\nmodel: haiku\n---\nagent\n",
		"adapters/codex/agents/alchemist.toml":   "agent\n",
		"core/hooks/legion-hook":                 "#!/bin/sh\n",
		"core/hooks/__pycache__/run.cpython.pyc": "junk",
		"src/registry/capabilities.json":         `{"capabilities":{"shell":{"degradation":"none","remedy":"add a shell","probe":{"kind":"command","command":"sh"}},"okf":{"degradation":"skip","remedy":"add okf","probe":null}}}`,
		"skill-library/library/manifest.json":    `{"skills":[{"id":"plan","path":"library/engineering/plan","domain":"engineering","description":"From the manifest.","effects":["source-read"],"host_requirements":["shell"]}]}`,
		"skill-library/library/engineering/plan/references/route-resources.json": `{"schema_version":2,"methods":{"export":[{"class":"HOST_CAPABILITY","capability":"okf"}]}}`,
		"src/config/capability-aliases.json":                                     `{}`,
		"src/registry/providers.json":                                            `{}`,
		"src/lib/minimize/POLICY.md":                                             "policy\n",
		"packs/native/manifest.v1.json":                                          `{}`,
		"src/registry/mcp-tools.json":                                            fixtureMCPSchema,
		"src/lib/guard/compat/policy/arcane-policy-v1.json":                      fixturePolicy,
		"cmd/legion/main.go":                                                     "package main\n",
		"cmd/legion-dev/main.go":                                                 "package main\n",
		"cmd/xtask/main.go":                                                      "package main\n",
		"skill-library/library/engineering/plan/SKILL.md":                        fixtureLibrarySkill,
		"skill-library/library/_shared/shared.md":                                "shared\n",
	}
	for rel, content := range files {
		writeAssembleFile(t, repo, rel, content)
	}
	return repo
}

func newAssembleBins(t *testing.T, suffix string) string {
	t.Helper()
	bins := t.TempDir()
	for _, name := range []string{"legion", "legion-dev", "xtask"} {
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
	if strings.Join(res.Binaries, ",") != "legion"+hostSuffix() {
		t.Fatalf("binaries = %v (Legion ships one executable: neither the build tool nor the developer tool ships)", res.Binaries)
	}
	if entries, err := os.ReadDir(filepath.Join(out, "bin")); err != nil || len(entries) != 1 || entries[0].Name() != "legion"+hostSuffix() {
		t.Fatalf("bin of the payload = %v (%v)", entries, err)
	}
	for _, rel := range []string{
		"bin/legion" + hostSuffix(),
		"share/legion/release.json", "share/legion/composition.json",
		"share/legion/assets/registry/index.json", "share/legion/assets/registry/capability-aliases.json",
		"share/legion/assets/schemas/mcp-tools.schema.json", "share/legion/assets/policy/arcane-m1-policy.json",
		"share/legion/assets/skills/alchemist/SKILL.md", "share/legion/assets/skills/plan/SKILL.md", "share/legion/assets/skills/_shared/shared.md",
		"plugin/.claude-plugin/plugin.json", "plugin/.codex-plugin/plugin.json", "plugin/.antigravity-plugin/plugin.json", "plugin/.muse-plugin/plugin.json",
		"plugin/skills/alchemist/SKILL.md", "plugin/hooks.json", "plugin/hooks/claude-hooks.json",
		"plugin/rules/AGENTS.md", "plugin/assets/logo.svg", "plugin/core/hooks/legion-hook",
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
	if !exists(out, "plugin/plugin.json") {
		t.Error("payload lacks the root plugin manifest")
	}
	if got := readFile(t, out, "share/legion/assets/skills/plan/SKILL.md"); got != fixtureLibrarySkill {
		t.Errorf("the runtime copy of a library skill must keep the structured metadata: %q", got)
	}
}

func TestThePluginCarriesEverySkillInTheStandardShape(t *testing.T) {
	repo := newAssembleRepo(t)
	out := filepath.Join(t.TempDir(), "payload")
	if _, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, hostSuffix()), Out: out}); err != nil {
		t.Fatal(err)
	}
	if !exists(out, "plugin/skills/_shared/shared.md") {
		t.Error("the plugin lacks the files the library skills share")
	}
	want := "---\nname: plan\ndescription: \"Use when a change needs a plan: slices, order and proof.\"\nmetadata:\n" +
		"  legion-domain: \"engineering\"\n  legion-tier: \"core\"\n  legion-version: \"1.2.0\"\n  legion-host-requirements: \"shell, git\"\n" +
		"  legion-phone-capable: \"false\"\n  legion-triggers: \"plan this, break it down\"\nallowed-tools: Read, Grep\n---\n\n# Plan\n\nlibrary skill\n"
	if got := readFile(t, out, "plugin/skills/plan/SKILL.md"); got != want {
		t.Errorf("projected library skill:\n got %q\nwant %q", got, want)
	}
	if got := readFile(t, out, "plugin/skills/alchemist/SKILL.md"); got != fixtureCommandSkill {
		t.Errorf("a command skill with no Legion metadata must be unchanged: %q", got)
	}
	var root struct {
		Schema     string `json:"$schema"`
		Name       string `json:"name"`
		Version    string `json:"version"`
		Extensions map[string]map[string]any
	}
	if err := json.Unmarshal([]byte(readFile(t, out, "plugin/plugin.json")), &root); err != nil {
		t.Fatal(err)
	}
	if root.Schema != "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json" || root.Name != "legion" || root.Version != "1.0.1" || root.Extensions["com.openai"] == nil {
		t.Errorf("root manifest = %+v", root)
	}
	if exists(out, "plugin/bin") || exists(out, "plugin/.mcp.json") {
		t.Error("the plugin must carry no top-level bin and no MCP server")
	}
}

func TestAPluginSkillThatBreaksTheStandardStopsTheBuild(t *testing.T) {
	for _, c := range []struct {
		name, rel, body, want string
	}{
		{"a library skill with a command's name", "skill-library/library/engineering/alchemist/SKILL.md", strings.Replace(fixtureLibrarySkill, "name: plan", "name: alchemist", 1), "skill name collision"},
		{"two library skills with one name", "skill-library/library/design/plan/SKILL.md", fixtureLibrarySkill, "skill name collision"},
		{"a name that is not the directory", "skill-library/library/engineering/review/SKILL.md", fixtureLibrarySkill, `declares the name "plan"`},
		{"a name outside the allowed characters", "skill-library/library/engineering/Plan_B/SKILL.md", strings.Replace(fixtureLibrarySkill, "name: plan", "name: Plan_B", 1), "lowercase letters, digits and single hyphens"},
		{"a description that is too long", "skill-library/library/engineering/review/SKILL.md", "---\nname: review\ndescription: " + strings.Repeat("x", 1025) + "\n---\nbody\n", "1 to 1024 characters"},
		{"no frontmatter", "skill-library/library/engineering/review/SKILL.md", "# Review\n", "no frontmatter"},
		{"metadata Legion cannot project", "skill-library/library/engineering/review/SKILL.md", "---\nname: review\ndescription: Reviews.\nmetadata:\n  legion:\n    triggers:\n      - one\n---\nbody\n", "is not `key: value` under legion"},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := newAssembleRepo(t)
			writeAssembleFile(t, repo, c.rel, c.body)
			_, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, hostSuffix()), Out: filepath.Join(t.TempDir(), "payload")})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestTheFoldersOfASkillThatMovedToTheLibraryAreNoSkill(t *testing.T) {
	repo := newAssembleRepo(t)
	want, err := assembleFixture(t, repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "skills", "plan", "old"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := assembleFixture(t, repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"plugin/skills/plan/SKILL.md", "share/legion/assets/skills/plan/SKILL.md"} {
		if readFile(t, got, rel) != readFile(t, want, rel) {
			t.Errorf("%s differs because of a leftover folder", rel)
		}
	}
	if exists(got, "plugin/skills/plan/old") {
		t.Error("the leftover folder is in the release")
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
	if agy["logo"] != "assets/logo.svg" || agy["displayName"] != "Legion" {
		t.Errorf("agy manifest = %v", agy)
	}
	if !exists(out, "plugin/agents/alchemist.md") || !strings.Contains(readFile(t, out, "plugin/agents/alchemist.md"), "model: flash\nenableWriteTools: true\n") {
		t.Errorf("antigravity agent projection missing or wrong")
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
			os.Remove(filepath.Join(f.bins, "legion"+hostSuffix()))
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "legion"},
		{"a second program in cmd", func(t *testing.T, f *fixture) AssembleOptions {
			writeAssembleFile(t, f.repo, "cmd/lg-hook/main.go", "package main\n")
			writeAssembleFile(t, f.bins, "lg-hook"+hostSuffix(), "binary lg-hook")
			return AssembleOptions{RepoRoot: f.repo, BinDir: f.bins, Out: f.out}
		}, "Legion ships one executable"},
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

func TestAWindowsTreeStartsClaudeHooksThroughCmd(t *testing.T) {
	plugin := t.TempDir()
	path := filepath.Join(plugin, "hooks", "claude-hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	source := `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"sh","args":["${CLAUDE_PLUGIN_ROOT}/core/hooks/legion-hook","claude","stop"],"timeout":12},{"type":"command","command":"node","args":["x.js"]}]}]}}`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := assembleWindowsClaudeHooks(plugin); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string
				Args    []string
				Timeout int
			}
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	got := doc.Hooks["Stop"][0].Hooks
	want := []string{"/d", "/c", `${CLAUDE_PLUGIN_ROOT}\core\hooks\legion-hook.cmd`, "claude", "stop"}
	if got[0].Command != "cmd" || strings.Join(got[0].Args, "|") != strings.Join(want, "|") || got[0].Timeout != 12 {
		t.Fatalf("the Legion hook: %+v", got[0])
	}
	if got[1].Command != "node" || len(got[1].Args) != 1 {
		t.Fatalf("a hook that is not Legion's is left alone: %+v", got[1])
	}
	if strings.Contains(string(raw), `"sh"`) {
		t.Fatalf("no hook of a Windows tree needs sh: %s", raw)
	}
}

func newCodexHooksRepo(t *testing.T) string {
	t.Helper()
	repo := newAssembleRepo(t)
	writeAssembleFile(t, repo, ".codex-plugin/plugin.json", `{"name":"legion","version":"1.0.1","hooks":"./core/hooks/codex.json"}`)
	copyRealRepoFile(t, repo, "core/hooks/codex.json")
	copyRealRepoFile(t, repo, "core/hooks/legion-hook.cmd")
	copyRealRepoFile(t, repo, "hooks.json")
	return repo
}

type codexHookDoc struct {
	Hooks map[string][]struct {
		Hooks []struct {
			Type           string
			Command        string
			CommandWindows string
		}
	}
}

func readCodexHooks(t *testing.T, root, rel string) codexHookDoc {
	t.Helper()
	var doc codexHookDoc
	if err := json.Unmarshal([]byte(readFile(t, root, rel)), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestAWindowsTreeStartsCodexHooksThroughCmd(t *testing.T) {
	repo := newCodexHooksRepo(t)
	out := filepath.Join(t.TempDir(), "payload")
	if _, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, ".exe"), Out: out, Platform: "windows", Architecture: "arm64"}); err != nil {
		t.Fatal(err)
	}
	doc := readCodexHooks(t, out, "plugin/core/hooks/codex.json")
	seen := 0
	for event, groups := range doc.Hooks {
		for _, group := range groups {
			for _, hook := range group.Hooks {
				seen++
				if !strings.HasPrefix(hook.CommandWindows, `cmd /d /s /c ""%PLUGIN_ROOT%\core\hooks\legion-hook.cmd" codex `) {
					t.Errorf("%s: commandWindows = %q", event, hook.CommandWindows)
				}
				if strings.Contains(hook.CommandWindows, "sh ") || strings.Contains(hook.CommandWindows, "$PLUGIN_ROOT") {
					t.Errorf("%s: a Windows hook needs no sh and no Unix variable: %q", event, hook.CommandWindows)
				}
			}
		}
	}
	if seen != 7 {
		t.Fatalf("checked %d Codex hooks, want 7", seen)
	}
	if !exists(out, "plugin/core/hooks/legion-hook.cmd") {
		t.Fatal("the Windows tree lacks the launcher its Codex hooks name")
	}
}

func TestAUnixTreeKeepsItsCodexHooksAsWritten(t *testing.T) {
	repo := newCodexHooksRepo(t)
	out := filepath.Join(t.TempDir(), "payload")
	if _, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, ""), Out: out, Platform: "linux", Architecture: "arm64"}); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, out, "plugin/core/hooks/codex.json"), readFile(t, repo, "core/hooks/codex.json"); got != want {
		t.Fatal("a Unix tree must carry the Codex hook file byte for byte")
	}
	for event, groups := range readCodexHooks(t, out, "plugin/core/hooks/codex.json").Hooks {
		for _, group := range groups {
			for _, hook := range group.Hooks {
				if !strings.HasPrefix(hook.Command, `sh "$PLUGIN_ROOT/core/hooks/legion-hook" codex `) {
					t.Errorf("%s: command = %q", event, hook.Command)
				}
			}
		}
	}
}

func windowsAssemble(t *testing.T, repo string) (string, error) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "payload")
	_, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, ".exe"), Out: out, Platform: "windows", Architecture: "arm64"})
	return out, err
}

func TestAWindowsTreeAcceptsTheQuotedCodexLauncher(t *testing.T) {
	repo := newCodexHooksRepo(t)
	writeAssembleFile(t, repo, "core/hooks/codex.json", `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"sh x","commandWindows":"cmd /d /s /c \"\"%PLUGIN_ROOT%\\core\\hooks\\legion-hook.cmd\" codex stop\""}]}]}}`)
	if _, err := windowsAssemble(t, repo); err != nil {
		t.Fatal(err)
	}
}

func agyHookCommands(t *testing.T, root, rel string) map[string][]string {
	t.Helper()
	var doc struct {
		Legion map[string]json.RawMessage `json:"legion"`
	}
	if err := json.Unmarshal([]byte(readFile(t, root, rel)), &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for event, raw := range doc.Legion {
		var list []struct {
			Command string
			Hooks   []struct{ Command string }
		}
		if json.Unmarshal(raw, &list) != nil {
			continue
		}
		for _, entry := range list {
			if entry.Command != "" {
				out[event] = append(out[event], entry.Command)
			}
			for _, h := range entry.Hooks {
				out[event] = append(out[event], h.Command)
			}
		}
	}
	return out
}

func TestAWindowsTreeStartsAntigravityHooksThroughCmd(t *testing.T) {
	repo := newCodexHooksRepo(t)
	out, err := windowsAssemble(t, repo)
	if err != nil {
		t.Fatal(err)
	}
	commands := agyHookCommands(t, out, "plugin/hooks.json")
	if len(commands) != 5 {
		t.Fatalf("events = %v, want 5", commands)
	}
	want := map[string]string{"SessionStart": "session_start", "PreInvocation": "pre_invocation", "PreToolUse": "pre_tool", "PostToolUse": "post_tool", "Stop": "stop"}
	for event, slug := range want {
		if got := commands[event]; len(got) != 1 || got[0] != `cmd /d /c core\hooks\legion-hook.cmd agy `+slug {
			t.Errorf("%s: %q", event, got)
		}
	}
	raw := readFile(t, out, "plugin/hooks.json")
	if strings.Contains(raw, "exec sh") || !strings.Contains(raw, `"run_command|write_file|edit_file"`) || !strings.Contains(raw, `"enabled": true`) {
		t.Errorf("a Windows tree keeps the matchers and the switch and drops sh: %s", raw)
	}
}

func TestAUnixTreeKeepsItsAntigravityHooksAsWritten(t *testing.T) {
	repo := newCodexHooksRepo(t)
	out := filepath.Join(t.TempDir(), "payload")
	if _, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, ""), Out: out, Platform: "linux", Architecture: "arm64"}); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, out, "plugin/hooks.json"), readFile(t, repo, "hooks.json"); got != want {
		t.Fatal("a Unix tree must carry hooks.json byte for byte")
	}
}

func TestAWindowsTreeRefusesAntigravityHooksThatCannotRun(t *testing.T) {
	t.Run("a command that is not Legion's launcher", func(t *testing.T) {
		repo := newCodexHooksRepo(t)
		writeAssembleFile(t, repo, "hooks.json", `{"legion":{"Stop":[{"type":"command","command":"sh ./other.sh"}]}}`)
		if _, err := windowsAssemble(t, repo); err == nil || !strings.Contains(err.Error(), "cannot run on Windows") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a launcher the tree lacks", func(t *testing.T) {
		repo := newCodexHooksRepo(t)
		writeAssembleFile(t, repo, ".codex-plugin/plugin.json", `{"name":"legion","version":"1.0.1"}`)
		if err := os.Remove(filepath.Join(repo, "core", "hooks", "legion-hook.cmd")); err != nil {
			t.Fatal(err)
		}
		if _, err := windowsAssemble(t, repo); err == nil || !strings.Contains(err.Error(), "which the plugin does not contain") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestAWindowsTreeRefusesCodexHooksThatNeedAUnixShell(t *testing.T) {
	hook := func(windows string) string {
		return `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"sh \"$PLUGIN_ROOT/core/hooks/legion-hook\" codex stop","commandWindows":` + windows + `}]}]}}`
	}
	tests := []struct {
		name, hooks, want string
	}{
		{"no commandWindows", `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"sh x"}]}]}}`, "needs a commandWindows"},
		{"sh launcher", hook(`"sh \"%PLUGIN_ROOT%/core/hooks/legion-hook\" codex stop"`), "needs a commandWindows"},
		{"PLUGIN_ROOT left unquoted", hook(`"cmd /d /c %PLUGIN_ROOT%\\core\\hooks\\legion-hook.cmd codex stop"`), "needs a commandWindows"},
		{"the old unquoted launcher under /s", hook(`"cmd /d /s /c %PLUGIN_ROOT%\\core\\hooks\\legion-hook.cmd codex stop"`), "needs a commandWindows"},
		{"a launcher outside the plugin root", hook(`"cmd /d /s /c \"\"C:\\tools\\legion-hook.cmd\" codex stop\""`), "must run a quoted .cmd launcher"},
		{"a launcher that is not .cmd", hook(`"cmd /d /s /c \"\"%PLUGIN_ROOT%\\core\\hooks\\legion-hook\" codex stop\""`), "must run a quoted .cmd launcher"},
		{"a launcher the tree lacks", hook(`"cmd /d /s /c \"\"%PLUGIN_ROOT%\\core\\hooks\\missing.cmd\" codex stop\""`), "does not contain"},
		{"no command hooks", `{"hooks":{}}`, "declares no command hooks"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newCodexHooksRepo(t)
			writeAssembleFile(t, repo, "core/hooks/codex.json", tc.hooks)
			_, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, ".exe"), Out: filepath.Join(t.TempDir(), "payload"), Platform: "windows", Architecture: "arm64"})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// Flattening drops the domain folder, so a reference that climbs out of a
// library skill has to be rewritten in the runtime copy as in the plugin.
func TestBothPackagedTreesKeepLibraryReferencesResolving(t *testing.T) {
	repo := newAssembleRepo(t)
	writeAssembleFile(t, repo, "skill-library/library/engineering/plan/references/manual.md", "Read `../../../_shared/shared.md`.\n")
	out := filepath.Join(t.TempDir(), "payload")
	if _, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: newAssembleBins(t, hostSuffix()), Out: out}); err != nil {
		t.Fatal(err)
	}
	for _, tree := range []string{"plugin/skills", "share/legion/assets/skills"} {
		if got := readFile(t, out, tree+"/plan/references/manual.md"); got != "Read `../../_shared/shared.md`.\n" {
			t.Errorf("%s: %q", tree, got)
		}
	}
}
