package xtask

// assemble-native-release builds the installable payload tree that the Windows
// installer (and its macOS sibling) ship:
//
//	bin/                every cmd/* binary
//	share/legion/       release.json, composition.json, assets/**
//	plugin/             the universal plugin: one directory every harness reads
//	.claude-plugin/marketplace.json, .agents/plugins/marketplace.json
//	                    marketplaces at the payload root, pointing at ./plugin
//
// release.json is written last-but-one and verified against the files on disk
// with the same code `legion status` uses, so a payload that assembles is a
// payload that status accepts.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/productstatus"
	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

// AssembleOptions configures AssembleNativeRelease.
type AssembleOptions struct {
	RepoRoot string // repository checkout the sources are read from
	BinDir   string // built binaries; default <repo>/dist/bin
	Out      string // payload root; default <repo>/dist/native/<platform>-<arch>/legion-<version>
	Force    bool   // replace a previous assembly at Out
	// Platform and Architecture default to the host. A different value assembles
	// for another target; the on-disk self-check is then skipped.
	Platform     string
	Architecture string
	// Provenance defaults to local-build://<platform>-<arch>/<runtime sha256>.
	Provenance string
}

// AssembleResult is what the command prints.
type AssembleResult struct {
	Status         string   `json:"status"`
	Output         string   `json:"output"`
	ReleaseVersion string   `json:"releaseVersion"`
	Platform       string   `json:"platform"`
	Architecture   string   `json:"architecture"`
	RuntimeSHA256  string   `json:"runtimeSha256"`
	AssetsSHA256   string   `json:"assetsSha256"`
	SourceRevision string   `json:"sourceRevision,omitempty"`
	Binaries       []string `json:"binaries"`
	Verified       bool     `json:"verified"`
}

const (
	assembleLocalProvenance = "local-build"
	assembleMCPSchemaSource = "src/registry/mcp-tools.json"
	assemblePayloadSpecRel  = "adapters/templates/plugin-payload.json"
	assemblePolicySource    = "src/lib/guard/compat/policy/arcane-policy-v1.json"
	assembleToolExcluded    = "xtask"
	// assembleDevTool is the developer tool beside the build tool: it checks and
	// generates the repository and never ships.
	assembleDevTool = "legion-dev"
)

// AssembleNativeRelease writes the payload tree described above.
func AssembleNativeRelease(opts AssembleOptions) (AssembleResult, error) {
	repo, err := filepath.Abs(opts.RepoRoot)
	if err != nil || opts.RepoRoot == "" {
		return AssembleResult{}, fmt.Errorf("assemble: a repository root is required")
	}
	version, err := assembleReleaseVersion(repo)
	if err != nil {
		return AssembleResult{}, err
	}
	hostPlatform, hostArch := productstatus.HostRuntimeIdentity()
	platform, err := assembleNormalizePlatform(opts.Platform, hostPlatform)
	if err != nil {
		return AssembleResult{}, err
	}
	arch, err := assembleNormalizeArchitecture(opts.Architecture, platform, hostArch)
	if err != nil {
		return AssembleResult{}, err
	}
	suffix := ""
	if platform == "windows" {
		suffix = ".exe"
	}
	binDir := opts.BinDir
	if binDir == "" {
		binDir = filepath.Join(repo, "dist", "bin")
	}
	out := opts.Out
	if out == "" {
		out = filepath.Join(repo, "dist", "native", platform+"-"+arch, "legion-"+version)
	}
	if out, err = filepath.Abs(out); err != nil {
		return AssembleResult{}, err
	}
	if err := assemblePrepareOutput(repo, out, opts.Force); err != nil {
		return AssembleResult{}, err
	}

	binaries, err := assembleCopyBinaries(repo, binDir, out, suffix)
	if err != nil {
		return AssembleResult{}, err
	}

	share := filepath.Join(out, "share", "legion")
	assets := filepath.Join(share, "assets")
	catalog := filepath.Join(assets, "registry", "index.json")
	schema := filepath.Join(assets, "schemas", "mcp-tools.schema.json")
	policy, err := assembleAssets(repo, assets, schema)
	if err != nil {
		return AssembleResult{}, err
	}

	runtimePath := filepath.Join(out, "bin", "legion"+suffix)
	runtimeDigest, err := productstatus.FileDigest(runtimePath)
	if err != nil {
		return AssembleResult{}, fmt.Errorf("assemble: runtime digest: %w", err)
	}
	provenance := opts.Provenance
	if provenance == "" {
		provenance = fmt.Sprintf("%s://%s-%s/%s", assembleLocalProvenance, platform, arch, runtimeDigest)
	}
	catalogDigest, err := productstatus.FileDigest(catalog)
	if err != nil {
		return AssembleResult{}, err
	}
	schemaDigest, err := productstatus.FileDigest(schema)
	if err != nil {
		return AssembleResult{}, err
	}
	assetsDigest, err := productstatus.DirectoryDigest(assets)
	if err != nil {
		return AssembleResult{}, err
	}
	manifest := productstatus.Manifest{
		ReleaseVersion:          version,
		Runtime:                 productstatus.RuntimeIdentity{Platform: platform, Architecture: arch, SHA256: runtimeDigest, Provenance: provenance},
		CapabilityCatalogSHA256: catalogDigest,
		MCPToolSchemaSHA256:     schemaDigest,
		DeclarativeAssetsSHA256: assetsDigest,
		StateSchemaVersion:      1,
		RightKitAX:              productstatus.FrozenRightKitAX(),
	}
	if revision := assembleGitHead(repo); revision != "" {
		manifest.SourceRevision = &revision
	}
	if err := productstatus.ValidateManifest(manifest); err != nil {
		return AssembleResult{}, fmt.Errorf("assemble: %w", err)
	}
	if err := assembleWriteJSON(filepath.Join(share, "release.json"), manifest); err != nil {
		return AssembleResult{}, err
	}
	composition := map[string]any{
		"schemaVersion":       1,
		"kind":                "legion-m1-composition",
		"releaseManifestPath": "release.json",
		"catalogRoot":         "assets",
		"catalogIndexPath":    "registry/index.json",
		"providers":           []any{map[string]any{"id": "m1-native-capability"}},
		"policyPack":          json.RawMessage(policy),
		"releaseBinding": map[string]any{
			"runtimeProvenance":     provenance,
			"catalogPath":           "assets/registry/index.json",
			"aliasCatalogPath":      "assets/registry/capability-aliases.json",
			"mcpToolSchemaPath":     "assets/schemas/mcp-tools.schema.json",
			"declarativeAssetsPath": "assets",
			"declarativeAssetsKind": "directory",
		},
	}
	if err := assembleWriteJSON(filepath.Join(share, "composition.json"), composition); err != nil {
		return AssembleResult{}, err
	}

	if err := assemblePlugin(repo, out, version, platform); err != nil {
		return AssembleResult{}, err
	}

	result := AssembleResult{Status: "complete", Output: out, ReleaseVersion: version, Platform: platform, Architecture: arch,
		RuntimeSHA256: runtimeDigest, AssetsSHA256: assetsDigest, Binaries: binaries}
	if manifest.SourceRevision != nil {
		result.SourceRevision = *manifest.SourceRevision
	}
	if platform == hostPlatform && arch == hostArch {
		err := productstatus.VerifyReleaseManifest(filepath.Join(share, "release.json"), productstatus.BindingInputs{
			Version: version, Executable: runtimePath, Provenance: provenance,
			CatalogPath: catalog, SchemaPath: schema, AssetsPath: assets, AssetsKind: "directory",
		})
		if err != nil {
			return AssembleResult{}, fmt.Errorf("assemble: the assembled release does not verify: %w", err)
		}
		result.Verified = true
	}
	return result, nil
}

func assembleReleaseVersion(repo string) (string, error) {
	path := filepath.Join(repo, "release", "version.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("assemble: %w", err)
	}
	var record struct {
		SchemaVersion int    `json:"schemaVersion"`
		Kind          string `json:"kind"`
		Version       string `json:"version"`
	}
	if json.Unmarshal(raw, &record) != nil || record.SchemaVersion != 1 || record.Kind != "legion-release-version" || !stableSemver(record.Version) {
		return "", fmt.Errorf("assemble: invalid release version record: %s", path)
	}
	return record.Version, nil
}

func assembleToken(value string) bool {
	if value == "" || !(value[0] >= 'a' && value[0] <= 'z' || value[0] >= '0' && value[0] <= '9') {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-') {
			return false
		}
	}
	return true
}

func assembleNormalizePlatform(value, host string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(value))
	switch p {
	case "":
		return host, nil
	case "win", "windows":
		return "windows", nil
	case "mac", "macos", "darwin":
		return "macos", nil
	}
	if !assembleToken(p) {
		return "", fmt.Errorf("assemble: invalid release platform: %s", value)
	}
	return p, nil
}

func assembleNormalizeArchitecture(value, platform, host string) (string, error) {
	a := strings.ToLower(strings.TrimSpace(value))
	switch a {
	case "":
		return host, nil
	case "x64", "amd64", "x86_64":
		return "x86_64", nil
	case "arm64", "aarch64":
		if platform == "windows" {
			return "arm64", nil
		}
		return "aarch64", nil
	}
	if !assembleToken(a) {
		return "", fmt.Errorf("assemble: invalid release architecture: %s", value)
	}
	return a, nil
}

// assemblePrepareOutput makes out an empty directory. It replaces only a
// directory a previous assembly made, and never one that holds the repository.
func assemblePrepareOutput(repo, out string, force bool) error {
	if rel, err := filepath.Rel(out, repo); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("assemble: refusing output %s: it contains the repository", out)
	}
	info, err := os.Lstat(out)
	if os.IsNotExist(err) {
		return os.MkdirAll(out, 0o755)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("assemble: output exists and is not a directory: %s", out)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	if !force {
		return fmt.Errorf("assemble: release output exists: %s; pass --force to replace it", out)
	}
	if _, err := os.Stat(filepath.Join(out, "share", "legion", "release.json")); err != nil {
		return fmt.Errorf("assemble: refusing to replace %s: it is not a previous assembly", out)
	}
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	return os.MkdirAll(out, 0o755)
}

// assembleExpectedBinaries lists the programs of cmd/ that ship, which are not
// the build tool xtask or the developer tool legion-dev. Legion ships one
// executable, legion, and every other tool is one of its subcommands, so a
// second program in cmd/ would put a stray file into bin: it is refused.
func assembleExpectedBinaries(repo, suffix string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(repo, "cmd"))
	if err != nil {
		return nil, fmt.Errorf("assemble: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() || e.Name() == assembleToolExcluded || e.Name() == assembleDevTool {
			continue
		}
		goFiles, _ := filepath.Glob(filepath.Join(repo, "cmd", e.Name(), "*.go"))
		if len(goFiles) > 0 {
			names = append(names, e.Name()+suffix)
		}
	}
	sort.Strings(names)
	if len(names) > 1 || (len(names) == 1 && names[0] != "legion"+suffix) {
		return nil, fmt.Errorf("assemble: cmd/ defines %s besides legion; Legion ships one executable, and every other tool is a legion subcommand", strings.Join(names, ", "))
	}
	return names, nil
}

// assembleBuiltTools lists the programs the build produces that are not part of
// a release: the build tool, and the developer tool when cmd/ has it.
func assembleBuiltTools(repo, suffix string) []string {
	var tools []string
	if goFiles, _ := filepath.Glob(filepath.Join(repo, "cmd", assembleDevTool, "*.go")); len(goFiles) > 0 {
		tools = append(tools, assembleDevTool+suffix)
	}
	return append(tools, assembleToolExcluded+suffix)
}

func assembleCopyBinaries(repo, binDir, out, suffix string) ([]string, error) {
	want, err := assembleExpectedBinaries(repo, suffix)
	if err != nil {
		return nil, err
	}
	hasLegion := false
	var missing []string
	for _, name := range want {
		if name == "legion"+suffix {
			hasLegion = true
		}
		info, err := os.Lstat(filepath.Join(binDir, name))
		if err != nil || !info.Mode().IsRegular() {
			missing = append(missing, name)
		}
	}
	if !hasLegion {
		return nil, fmt.Errorf("assemble: cmd/legion is missing from the repository")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("assemble: built binaries missing from %s: %s (run build-binaries first)", binDir, strings.Join(missing, ", "))
	}
	for _, name := range want {
		if err := assembleCopyFile(filepath.Join(binDir, name), filepath.Join(out, "bin", name), 0o755); err != nil {
			return nil, err
		}
	}
	return want, nil
}

// assembleAssets writes share/legion/assets and returns the policy pack JSON.
func assembleAssets(repo, assets, schemaPath string) ([]byte, error) {
	for _, c := range []struct{ from, to string }{
		{"src/config/capability-aliases.json", "registry/capability-aliases.json"},
		{"src/registry/providers.json", "registry/providers.json"},
		{"src/lib/minimize/POLICY.md", "lib/minimize/POLICY.md"},
		{"packs/native/manifest.v1.json", "packs/native/manifest.v1.json"},
	} {
		if err := assembleCopyFile(filepath.Join(repo, filepath.FromSlash(c.from)), filepath.Join(assets, filepath.FromSlash(c.to)), 0o644); err != nil {
			return nil, err
		}
	}
	catalog, err := assembleCatalog(repo)
	if err != nil {
		return nil, err
	}
	if err := assembleWriteJSON(filepath.Join(assets, "registry", "index.json"), catalog); err != nil {
		return nil, err
	}
	if err := assembleCopyTree(filepath.Join(repo, "skills"), filepath.Join(assets, "skills"), assembleDefaultFilter()); err != nil {
		return nil, err
	}
	// The skill library keeps skills under <domain>/<name>; the catalog and the
	// Pi projection address them as skills/<name>, so they are flattened.
	if err := assembleLibrarySkills(repo, filepath.Join(assets, "skills"), assembleDefaultFilter()); err != nil {
		return nil, err
	}
	// `legion designer` runs the designer scripts from here: the files in
	// assembleDesignerFiles, which are the scripts of its dispatch table and every
	// module they import. Nothing else of the designer tree ships.
	for _, rel := range assembleDesignerFiles {
		if err := assembleCopyFile(filepath.Join(repo, "tools", "designer", filepath.FromSlash(rel)), filepath.Join(assets, "tools", "designer", filepath.FromSlash(rel)), 0o644); err != nil {
			return nil, err
		}
	}
	schemaRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(assembleMCPSchemaSource)))
	if err != nil {
		return nil, fmt.Errorf("assemble: %w", err)
	}
	if err := assembleValidateMCPSchema(schemaRaw); err != nil {
		return nil, err
	}
	if err := assembleWriteBytes(schemaPath, schemaRaw, 0o644); err != nil {
		return nil, err
	}
	policy, err := assemblePolicyPack(repo)
	if err != nil {
		return nil, err
	}
	if err := assembleWriteBytes(filepath.Join(assets, "policy", "arcane-m1-policy.json"), append(append([]byte(nil), policy...), '\n'), 0o644); err != nil {
		return nil, err
	}
	return policy, nil
}

// assembleDesignerFiles are the files of tools/designer that the release ships:
// the entry scripts of the `legion designer` dispatch table (detect, context,
// live-commit-manual-edits) and their static import closure. The closure is
// checked by TestDesignerFilesAreClosed; a file added to an entry's imports
// must be added here.
var assembleDesignerFiles = []string{
	"engine/scripts/context.mjs",
	"engine/scripts/detector/cli/main.mjs",
	"engine/scripts/detector/design-system.mjs",
	"engine/scripts/detector/engines/browser/detect-url-cdp.mjs",
	"engine/scripts/detector/engines/browser/detect-url.mjs",
	"engine/scripts/detector/engines/regex/detect-text.mjs",
	"engine/scripts/detector/engines/site/sweep.mjs",
	"engine/scripts/detector/engines/static-html/css-cascade.mjs",
	"engine/scripts/detector/engines/static-html/detect-html.mjs",
	"engine/scripts/detector/engines/visual/screenshot-contrast.mjs",
	"engine/scripts/detector/findings.mjs",
	"engine/scripts/detector/node/file-system.mjs",
	"engine/scripts/detector/profile/profiler.mjs",
	"engine/scripts/detector/registry/antipatterns.mjs",
	"engine/scripts/detector/rules/checks.mjs",
	"engine/scripts/detector/shared/color.mjs",
	"engine/scripts/detector/shared/constants.mjs",
	"engine/scripts/detector/shared/page.mjs",
	"engine/scripts/live-commit-manual-edits.mjs",
	"engine/scripts/live-copy-edit-agent.mjs",
	"engine/scripts/live-manual-edit-evidence.mjs",
	"engine/scripts/live/manual-edits-buffer.mjs",
	"engine/scripts/lib/impeccable-config.mjs",
	"engine/scripts/lib/impeccable-paths.mjs",
	"engine/scripts/lib/is-generated.mjs",
	"engine/scripts/lib/target-args.mjs",
}

func assembleFlattenLibraryFiltered(library, skills string, filter assembleFilter) error {
	domains, err := os.ReadDir(library)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, d := range domains {
		if !d.IsDir() {
			continue
		}
		domainDir := filepath.Join(library, d.Name())
		if d.Name() == "_shared" {
			if err := assembleCopyTree(domainDir, filepath.Join(skills, "_shared"), filter); err != nil {
				return err
			}
			continue
		}
		members, err := os.ReadDir(domainDir)
		if err != nil {
			return err
		}
		for _, m := range members {
			if !m.IsDir() {
				continue
			}
			target := filepath.Join(skills, m.Name())
			if _, err := os.Lstat(filepath.Join(target, "SKILL.md")); os.IsNotExist(err) {
				if err := os.RemoveAll(target); err != nil {
					return err
				}
			} else {
				return fmt.Errorf("assemble: skill name collision: library skill %s/%s has the name of a skill already in the release; rename one", d.Name(), m.Name())
			}
			if err := assembleCopyTree(filepath.Join(domainDir, m.Name()), target, filter); err != nil {
				return err
			}
		}
	}
	return nil
}

func assembleValidateMCPSchema(raw []byte) error {
	var schema struct {
		SchemaVersion int    `json:"schemaVersion"`
		Kind          string `json:"kind"`
		Tools         []struct {
			Name        string          `json:"name"`
			InputSchema json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		return fmt.Errorf("assemble: invalid %s: %w", assembleMCPSchemaSource, err)
	}
	if schema.SchemaVersion != 1 || schema.Kind != "legion-mcp-tool-schema" {
		return fmt.Errorf("assemble: %s must be a legion-mcp-tool-schema with schemaVersion 1", assembleMCPSchemaSource)
	}
	if len(schema.Tools) == 0 {
		return fmt.Errorf("assemble: %s must declare at least one tool", assembleMCPSchemaSource)
	}
	seen := map[string]bool{}
	for _, tool := range schema.Tools {
		if strings.TrimSpace(tool.Name) == "" {
			return fmt.Errorf("assemble: %s tool name must be non-empty", assembleMCPSchemaSource)
		}
		if seen[tool.Name] {
			return fmt.Errorf("assemble: %s duplicates tool %s", assembleMCPSchemaSource, tool.Name)
		}
		seen[tool.Name] = true
		if !bytes.HasPrefix(bytes.TrimSpace(tool.InputSchema), []byte("{")) {
			return fmt.Errorf("assemble: %s tool %s lacks inputSchema", assembleMCPSchemaSource, tool.Name)
		}
	}
	return nil
}

// assemblePolicyPack derives the installed deny-by-default policy pack from
// Arcane's policy bundle and checks it with status' own validator.
func assemblePolicyPack(repo string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(assemblePolicySource)))
	if err != nil {
		return nil, fmt.Errorf("assemble: %w", err)
	}
	var source struct {
		EffectRules []struct {
			EffectClass         string  `json:"effectClass"`
			Rule                string  `json:"rule"`
			ApprovalRequired    bool    `json:"approvalRequired"`
			TrustMinimum        string  `json:"trustMinimum"`
			RequiredEnforcement string  `json:"requiredEnforcement"`
			ReceiptRequired     *bool   `json:"receiptRequired"`
			ExceptionCapable    bool    `json:"exceptionCapable"`
			Note                *string `json:"note"`
		} `json:"effectRules"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		return nil, fmt.Errorf("assemble: invalid %s: %w", assemblePolicySource, err)
	}
	rules := make([]any, 0, len(source.EffectRules))
	for _, r := range source.EffectRules {
		receipt := true
		if r.ReceiptRequired != nil {
			receipt = *r.ReceiptRequired
		}
		trust, enforcement := r.TrustMinimum, r.RequiredEnforcement
		if trust == "" {
			trust = "capability-signature"
		}
		if enforcement == "" {
			enforcement = "strong"
		}
		rules = append(rules, map[string]any{
			"schema_version":       1,
			"id":                   "installed-m1-" + strings.ReplaceAll(strings.ToLower(r.EffectClass), "_", "-"),
			"effect_class":         r.EffectClass,
			"rule":                 r.Rule,
			"predicate":            map[string]any{"effect_class": r.EffectClass},
			"approval_required":    r.ApprovalRequired,
			"trust_minimum":        trust,
			"required_enforcement": enforcement,
			"receipt_required":     receipt,
			"exception_capable":    r.ExceptionCapable,
			"note":                 r.Note,
		})
	}
	pack := map[string]any{
		"schema_version":       1,
		"kind":                 "arcane-policy-pack",
		"policy_id":            "legion-installed-m1",
		"version":              1,
		"contract_versions":    []any{map[string]any{"name": "m1", "major": 1, "minor": 0}},
		"unclassified_effect":  "deny",
		"effect_rules":         rules,
		"capability":           map[string]any{"effects": []any{}, "operations": []any{}, "targets": []any{}, "max_ttl_seconds": 60, "max_uses": 1, "delegable": false, "trust": "unauthenticated"},
		"leases":               map[string]any{"max_ttl_seconds": 60, "max_uses": 1, "delegable": false},
		"trust_minima":         map[string]any{"mutation": "capability-signature", "read_only": "unauthenticated", "claim_release": "capability-signature", "legacy_import": "capability-signature"},
		"host_enforcement":     map[string]any{"required_for_mutation": "strong", "required_for_read_only": "read_only"},
		"receipt_requirements": map[string]any{"effect_receipt": true, "bind_policy_digest": true, "bind_capability_id": true},
	}
	encoded, err := assembleMarshal(pack)
	if err != nil {
		return nil, err
	}
	encoded = bytes.TrimRight(encoded, "\n")
	if err := productstatus.ValidatePolicyPack(encoded); err != nil {
		return nil, fmt.Errorf("assemble: derived policy pack is invalid: %w", err)
	}
	return encoded, nil
}

// ---- plugin ----------------------------------------------------------------

type assemblePayloadSpec struct {
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
	Copy          []struct {
		From     string `json:"from"`
		To       string `json:"to"`
		Optional bool   `json:"optional"`
	} `json:"copy"`
	Rules           assemblePayloadFile `json:"rules"`
	Logo            assemblePayloadFile `json:"logo"`
	Exclude         []string            `json:"exclude"`
	ExcludeSuffixes []string            `json:"excludeSuffixes"`
	ManifestFields  []struct {
		Path string         `json:"path"`
		Set  map[string]any `json:"set"`
	} `json:"manifestFields"`
	MarketplaceDescription string `json:"marketplaceDescription"`
}

type assemblePayloadFile struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// assemblePluginManifests are the per-harness manifests the plugin must carry,
// each declaring the release version.
var assemblePluginManifests = []string{
	".claude-plugin/plugin.json",
	".codex-plugin/plugin.json",
	".antigravity-plugin/plugin.json",
	".muse-plugin/plugin.json",
}

const assemblePluginIdentity = "legion-release.json"

const assembleClaudeHooksRel = "hooks/claude-hooks.json"

var assembleSkillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// assembleProjectSkill checks one plugin skill against the Agent Skills
// frontmatter rules and rewrites Legion's nested metadata as the flat
// string-to-string map the specification allows. The structured form stays in
// the source and in share/legion/assets/skills, which is what Legion reads.
func assembleProjectSkill(dir, name string) error {
	projected, err := assembleProjectedSkill(dir, name)
	if err != nil {
		return err
	}
	return assembleWriteBytes(filepath.Join(dir, "SKILL.md"), projected, 0o644)
}

func assembleProjectedSkill(dir, name string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return nil, fmt.Errorf("assemble: plugin skill %s has no SKILL.md: %w", name, err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	end := strings.Index(text, "\n---\n")
	if !strings.HasPrefix(text, "---\n") || end < 0 {
		return nil, fmt.Errorf("assemble: plugin skill %s has no frontmatter", name)
	}
	var out []string
	declared, description, inMetadata := "", "", false
	for _, line := range strings.Split(text[4:end], "\n") {
		switch {
		case strings.HasPrefix(line, "name:"):
			declared = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "name:")), `"'`)
		case strings.HasPrefix(line, "description:"):
			description = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "description:")), `"'`)
		}
		if line == "metadata:" {
			inMetadata = true
			out = append(out, line)
			continue
		}
		if inMetadata && strings.HasPrefix(line, " ") {
			if strings.TrimSpace(line) == "legion:" {
				continue
			}
			key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
			if !ok || !strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "     ") {
				return nil, fmt.Errorf("assemble: plugin skill %s: metadata line %q is not `key: value` under legion", name, line)
			}
			out = append(out, fmt.Sprintf("  legion-%s: %s", strings.ReplaceAll(key, "_", "-"), strconv.Quote(assembleFlatValue(strings.TrimSpace(value)))))
			continue
		}
		inMetadata = false
		out = append(out, line)
	}
	switch {
	case declared != name:
		return nil, fmt.Errorf("assemble: plugin skill %s declares the name %q; the name must be the directory name", name, declared)
	case !assembleSkillName.MatchString(name) || len(name) > 64:
		return nil, fmt.Errorf("assemble: plugin skill name %q must be lowercase letters, digits and single hyphens, at most 64 characters", name)
	case description == "" || len([]rune(description)) > 1024:
		return nil, fmt.Errorf("assemble: plugin skill %s needs a description of 1 to 1024 characters (it has %d)", name, len([]rune(description)))
	}
	return []byte("---\n" + strings.Join(out, "\n") + text[end:]), nil
}

// assembleFlatValue turns one YAML scalar or flow list into plain text: a list
// becomes its items joined by ", ", and the quotes around a scalar are dropped.
func assembleFlatValue(value string) string {
	unquote := func(s string) string {
		s = strings.TrimSpace(s)
		if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
			return s[1 : len(s)-1]
		}
		return s
	}
	if !strings.HasPrefix(value, "[") || !strings.HasSuffix(value, "]") {
		return unquote(value)
	}
	var items []string
	var quote rune
	start := 0
	inner := value[1 : len(value)-1]
	for i, r := range inner {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == ',':
			items = append(items, unquote(inner[start:i]))
			start = i + 1
		}
	}
	if last := unquote(inner[start:]); last != "" || len(items) > 0 {
		items = append(items, last)
	}
	return strings.Join(items, ", ")
}

// assembleLibrarySkills flattens the skill library into a folder that already
// holds the command skills, and points the library's relative references at
// where their targets landed. Both packaged trees go through it.
func assembleLibrarySkills(repo, skills string, filter assembleFilter) error {
	library := filepath.Join(repo, "skill-library", "library")
	commands := map[string]bool{}
	if existing, err := os.ReadDir(skills); err == nil {
		for _, e := range existing {
			if _, err := os.Lstat(filepath.Join(skills, e.Name(), "SKILL.md")); err == nil {
				commands[e.Name()] = true
			}
		}
	}
	sources, err := assembleLibrarySources(library)
	if err != nil {
		return fmt.Errorf("assemble: %w", err)
	}
	if err := assembleCheckSourceReferences(library, sources); err != nil {
		return err
	}
	if err := assembleFlattenLibraryFiltered(library, skills, filter); err != nil {
		return err
	}
	return assembleRewriteFlattenedReferences(library, skills, sources, commands)
}

func assemblePluginSkills(repo, plugin string, filter assembleFilter) error {
	skills := filepath.Join(plugin, "skills")
	if err := assembleLibrarySkills(repo, skills, filter); err != nil {
		return err
	}
	if err := assemblePluginRoster(repo, plugin); err != nil {
		return err
	}
	entries, err := os.ReadDir(skills)
	if err != nil {
		return fmt.Errorf("assemble: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "_shared" {
			continue
		}
		if err := assembleProjectSkill(filepath.Join(skills, e.Name()), e.Name()); err != nil {
			return err
		}
	}
	return nil
}

func assembleRootManifest(plugin, version string) error {
	return plugininstall.WriteRootManifest(plugin, plugininstall.BundleSpec{
		ID:          "legion",
		Description: "Legion routes work to the right role, keeps agents inside their scope and checks completion against evidence.",
		Author:      &plugininstall.BundleAuthor{Name: "Orthic Labs"},
		License:     "SEE LICENSE IN LICENSE",
		Homepage:    "https://github.com/Orthic-Labs/legion",
		Repository:  "https://github.com/Orthic-Labs/legion",
		Keywords:    []string{"legion", "agents", "verification", "hooks", "skills", "review"},
	}, version)
}

// assembleWindowsClaudeHooks rewrites Claude Code's hook registration for a
// Windows tree. The source registers `sh <launcher> <host> <event>`, and
// Claude Code starts a hook command without a shell, so on Windows that needs
// sh.exe on PATH. cmd.exe always is, and legion-hook.cmd is the same launcher.
func assembleWindowsClaudeHooks(plugin string) error {
	path := filepath.Join(plugin, filepath.FromSlash(assembleClaudeHooksRel))
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("assemble: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("assemble: %s is not JSON: %w", assembleClaudeHooksRel, err)
	}
	events, _ := doc["hooks"].(map[string]any)
	changed := false
	for _, groups := range events {
		list, _ := groups.([]any)
		for _, group := range list {
			entry, _ := group.(map[string]any)
			hooks, _ := entry["hooks"].([]any)
			for _, h := range hooks {
				hook, _ := h.(map[string]any)
				args, _ := hook["args"].([]any)
				if hook["command"] != "sh" || len(args) == 0 {
					continue
				}
				launcher, _ := args[0].(string)
				if !strings.HasSuffix(launcher, "/core/hooks/legion-hook") {
					continue
				}
				hook["command"] = "cmd"
				hook["args"] = append([]any{"/d", "/c", strings.ReplaceAll(launcher, "/", `\`) + ".cmd"}, args[1:]...)
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	return assembleWriteJSON(path, doc)
}

// assembleCheckWindowsCodexHooks refuses a Windows tree whose Codex hooks would
// still need a Unix shell. Codex runs `commandWindows` instead of `command` on
// Windows, so every command hook must name legion-hook.cmd through cmd with the
// path quoted (a user folder may hold a space), and the tree must contain that
// launcher.
func assembleCheckWindowsCodexHooks(plugin string) error {
	manifest, err := assembleReadObject(filepath.Join(plugin, ".codex-plugin", "plugin.json"))
	if err != nil {
		return err
	}
	ref, _ := manifest["hooks"].(string)
	if ref == "" {
		return nil
	}
	rel := strings.TrimPrefix(ref, "./")
	if !strings.HasPrefix(ref, "./") || !assembleSafeRel(rel) {
		return fmt.Errorf("assemble: the Codex manifest hooks path %q is not a ./ path inside the plugin", ref)
	}
	doc, err := assembleReadObject(filepath.Join(plugin, filepath.FromSlash(rel)))
	if err != nil {
		return err
	}
	events, _ := doc["hooks"].(map[string]any)
	checked := 0
	for event, groups := range events {
		list, _ := groups.([]any)
		for _, group := range list {
			entry, _ := group.(map[string]any)
			hooks, _ := entry["hooks"].([]any)
			for _, h := range hooks {
				hook, _ := h.(map[string]any)
				if hook["type"] != "command" {
					continue
				}
				checked++
				command, _ := hook["commandWindows"].(string)
				inner, started := strings.CutPrefix(command, `cmd /d /s /c "`)
				inner, closed := strings.CutSuffix(inner, `"`)
				if !started || !closed {
					return fmt.Errorf("assemble: %s %s hook needs a commandWindows that starts `cmd /d /s /c \"`, not %q", ref, event, command)
				}
				quoted, ok := strings.CutPrefix(inner, `"%PLUGIN_ROOT%\`)
				launcher, args, found := strings.Cut(quoted, `" `)
				target := strings.ReplaceAll(launcher, `\`, "/")
				if !ok || !found || strings.Contains(args, `"`) || !strings.HasSuffix(target, ".cmd") || !assembleSafeRel(target) {
					return fmt.Errorf("assemble: %s %s hook commandWindows must run a quoted .cmd launcher under %%PLUGIN_ROOT%%, not %q", ref, event, command)
				}
				if _, err := os.Stat(filepath.Join(plugin, filepath.FromSlash(target))); err != nil {
					return fmt.Errorf("assemble: %s %s hook commandWindows runs %s, which the plugin does not contain", ref, event, target)
				}
			}
		}
	}
	if checked == 0 {
		return fmt.Errorf("assemble: %s declares no command hooks", ref)
	}
	return nil
}

var assembleAgyShellHook = regexp.MustCompile(`exec sh \./core/hooks/legion-hook agy (\w+);`)

var assembleAgyCmdHook = regexp.MustCompile(`^cmd /d /c core\\hooks\\legion-hook\.cmd agy \w+$`)

// assembleWindowsAgyHooks rewrites Antigravity's hook registration for a
// Windows tree. The source runs `sh` through an `if [ -f ... ]` test, which
// needs a Unix shell. Antigravity starts a hook with the plugin folder as the
// working folder, so each command becomes `cmd /d /c core\hooks\legion-hook.cmd agy
// <event>`; every command hook that is left must have that form, and the tree
// must contain the launcher.
func assembleWindowsAgyHooks(plugin string) error {
	path := filepath.Join(plugin, "hooks.json")
	doc, err := assembleReadObject(path)
	if err != nil {
		return err
	}
	legion, _ := doc["legion"].(map[string]any)
	var hooks []map[string]any
	for _, value := range legion {
		list, _ := value.([]any)
		for _, item := range list {
			entry, _ := item.(map[string]any)
			if _, ok := entry["command"].(string); ok {
				hooks = append(hooks, entry)
			}
			nested, _ := entry["hooks"].([]any)
			for _, h := range nested {
				if hook, ok := h.(map[string]any); ok {
					hooks = append(hooks, hook)
				}
			}
		}
	}
	changed := false
	for _, hook := range hooks {
		command, _ := hook["command"].(string)
		if m := assembleAgyShellHook.FindStringSubmatch(command); m != nil {
			hook["command"] = `cmd /d /c core\hooks\legion-hook.cmd agy ` + m[1]
			changed = true
		}
	}
	for _, hook := range hooks {
		if command, _ := hook["command"].(string); !assembleAgyCmdHook.MatchString(command) {
			return fmt.Errorf("assemble: hooks.json hook %q cannot run on Windows; it must be `cmd /d /c core\\hooks\\legion-hook.cmd agy <event>`", command)
		}
	}
	if len(hooks) > 0 {
		if _, err := os.Stat(filepath.Join(plugin, "core", "hooks", "legion-hook.cmd")); err != nil {
			return fmt.Errorf("assemble: hooks.json runs core\\hooks\\legion-hook.cmd, which the plugin does not contain")
		}
	}
	if !changed {
		return nil
	}
	return assembleWriteJSON(path, doc)
}

func assemblePlugin(repo, out, version, platform string) error {
	specRaw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(assemblePayloadSpecRel)))
	if err != nil {
		return fmt.Errorf("assemble: %w", err)
	}
	var spec assemblePayloadSpec
	if err := json.Unmarshal(specRaw, &spec); err != nil || spec.SchemaVersion != 1 || spec.Kind != "legion-plugin-payload" {
		return fmt.Errorf("assemble: %s is not a legion-plugin-payload", assemblePayloadSpecRel)
	}
	plugin := filepath.Join(out, "plugin")
	filter := assembleFilter{names: spec.Exclude, suffixes: spec.ExcludeSuffixes}
	for _, c := range spec.Copy {
		if !assembleSafeRel(c.From) || !assembleSafeRel(c.To) {
			return fmt.Errorf("assemble: unsafe plugin payload path %q -> %q", c.From, c.To)
		}
		src := filepath.Join(repo, filepath.FromSlash(c.From))
		info, err := os.Lstat(src)
		if os.IsNotExist(err) && c.Optional {
			continue
		}
		if err != nil {
			return fmt.Errorf("assemble: plugin payload source %s: %w", c.From, err)
		}
		dst := filepath.Join(plugin, filepath.FromSlash(c.To))
		if info.IsDir() {
			err = assembleCopyTree(src, dst, filter)
		} else {
			err = assembleCopyFile(src, dst, 0o644)
		}
		if err != nil {
			return err
		}
	}
	for _, f := range []assemblePayloadFile{spec.Rules, spec.Logo} {
		if !assembleSafeRel(f.From) || !assembleSafeRel(f.To) {
			return fmt.Errorf("assemble: plugin payload file is not declared: %+v", f)
		}
		if err := assembleCopyFile(filepath.Join(repo, filepath.FromSlash(f.From)), filepath.Join(plugin, filepath.FromSlash(f.To)), 0o644); err != nil {
			return err
		}
	}
	for _, patch := range spec.ManifestFields {
		if !assembleSafeRel(patch.Path) {
			return fmt.Errorf("assemble: unsafe manifest path %q", patch.Path)
		}
		path := filepath.Join(plugin, filepath.FromSlash(patch.Path))
		doc, err := assembleReadObject(path)
		if err != nil {
			return err
		}
		for key, value := range patch.Set {
			if ref, ok := value.(string); ok {
				if _, err := os.Stat(filepath.Join(plugin, filepath.FromSlash(strings.TrimPrefix(ref, "./")))); err != nil {
					return fmt.Errorf("assemble: %s field %q points at %s, which the plugin does not contain", patch.Path, key, ref)
				}
			}
			doc[key] = value
		}
		if err := assembleWriteJSON(path, doc); err != nil {
			return err
		}
	}
	for _, rel := range assemblePluginManifests {
		doc, err := assembleReadObject(filepath.Join(plugin, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		if doc["name"] != "legion" || doc["version"] != version {
			return fmt.Errorf("assemble: plugin manifest %s declares %v %v, the release is legion %s; regenerate the adapters first", rel, doc["name"], doc["version"], version)
		}
	}
	identity := map[string]any{"schemaVersion": 1, "kind": "legion-plugin-release", "releaseVersion": version}
	if revision := assembleGitHead(repo); revision != "" {
		identity["sourceRevision"] = revision
	}
	if platform == "windows" {
		if err := assembleWindowsClaudeHooks(plugin); err != nil {
			return err
		}
		if err := assembleCheckWindowsCodexHooks(plugin); err != nil {
			return err
		}
		if err := assembleWindowsAgyHooks(plugin); err != nil {
			return err
		}
	}
	if err := assemblePluginSkills(repo, plugin, filter); err != nil {
		return err
	}
	if _, err := plugininstall.ProjectAntigravityAgents(plugin, plugininstall.BundleAntigravityAgents{
		SourceDir: "adapters/claude/agents",
	}); err != nil {
		return err
	}
	// The check runs once every file a skill may name is in place, the agents included.
	if err := assembleCheckPluginReferences(plugin); err != nil {
		return err
	}
	if err := plugininstall.NormalizeAntigravityManifest(plugin, plugininstall.BundleAntigravityManifest{
		DisplayName:      "Legion",
		Logo:             "assets/logo.svg",
		Homepage:         "https://github.com/Orthic-Labs/legion",
		Repository:       "https://github.com/Orthic-Labs/legion",
		Author:           &plugininstall.BundleAuthor{Name: "Orthic Labs"},
		SuggestedPrompts: []string{"Audit this repository", "Review my current branch", "Plan this feature"},
	}); err != nil {
		return err
	}
	if err := plugininstall.RewriteMuseSkillPaths(plugin); err != nil {
		return err
	}
	if err := assembleRootManifest(plugin, version); err != nil {
		return err
	}
	if err := assembleWriteJSON(filepath.Join(plugin, assemblePluginIdentity), identity); err != nil {
		return err
	}
	return assembleMarketplaces(repo, out, spec.MarketplaceDescription)
}

// assembleMarketplaces writes the marketplaces at the payload root. They are
// the repository's generated marketplaces with the plugin source moved to the
// ./plugin directory.
func assembleMarketplaces(repo, out, description string) error {
	claude, err := assembleReadObject(filepath.Join(repo, ".claude-plugin", "marketplace.json"))
	if err != nil {
		return err
	}
	if _, ok := claude["description"]; !ok && description != "" {
		claude["description"] = description
	}
	if err := assembleSetPluginSource(claude, func(entry map[string]any) { entry["source"] = "./plugin" }); err != nil {
		return err
	}
	if err := assembleWriteJSON(filepath.Join(out, ".claude-plugin", "marketplace.json"), claude); err != nil {
		return err
	}
	agents, err := assembleReadObject(filepath.Join(repo, ".agents", "plugins", "marketplace.json"))
	if err != nil {
		return err
	}
	if err := assembleSetPluginSource(agents, func(entry map[string]any) {
		source, _ := entry["source"].(map[string]any)
		if source == nil {
			source = map[string]any{"source": "local"}
		}
		source["path"] = "./plugin"
		entry["source"] = source
	}); err != nil {
		return err
	}
	return assembleWriteJSON(filepath.Join(out, ".agents", "plugins", "marketplace.json"), agents)
}

func assembleSetPluginSource(doc map[string]any, set func(map[string]any)) error {
	plugins, _ := doc["plugins"].([]any)
	found := false
	for _, p := range plugins {
		entry, _ := p.(map[string]any)
		if entry != nil && entry["name"] == "legion" {
			set(entry)
			found = true
		}
	}
	if !found {
		return fmt.Errorf("assemble: marketplace %v lists no plugin named legion", doc["name"])
	}
	return nil
}

// ---- file helpers ------------------------------------------------------------

type assembleFilter struct {
	names    []string
	suffixes []string
}

func assembleDefaultFilter() assembleFilter {
	return assembleFilter{names: []string{"__pycache__", ".audit", ".cache", ".git", ".workbuddy-ai"}, suffixes: []string{".pyc"}}
}

func (f assembleFilter) excludes(rel string) bool {
	lower := strings.ToLower(rel)
	for _, part := range strings.Split(lower, "/") {
		for _, n := range f.names {
			if part == strings.ToLower(n) {
				return true
			}
		}
	}
	for _, s := range f.suffixes {
		if strings.HasSuffix(lower, s) {
			return true
		}
	}
	return false
}

func assembleSafeRel(rel string) bool {
	if rel == "" || strings.ContainsAny(rel, "\\\x00:") || strings.HasPrefix(rel, "/") {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// assembleCopyTree copies regular files; a symlink or special file is an error.
func assembleCopyTree(src, dst string, filter assembleFilter) error {
	info, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("assemble: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("assemble: %s is not a directory", src)
	}
	return filepath.WalkDir(src, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel != "." && filter.excludes(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(filepath.Join(dst, filepath.FromSlash(rel)), 0o755)
		case d.Type().IsRegular():
			mode := os.FileMode(0o644)
			if fi, err := d.Info(); err == nil && fi.Mode()&0o111 != 0 {
				mode = 0o755
			}
			return assembleCopyFile(path, filepath.Join(dst, filepath.FromSlash(rel)), mode)
		default:
			return fmt.Errorf("assemble: %s is a symlink or special file; the payload holds regular files only", path)
		}
	})
}

func assembleCopyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("assemble: %w", err)
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("assemble: %s is not a regular file", src)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, in); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func assembleWriteBytes(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, mode)
}

// assembleMarshal indents with two spaces and leaves <, > and & as written, so
// a copied manifest keeps its text.
func assembleMarshal(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil // Encode ends the document with a newline
}

func assembleWriteJSON(path string, value any) error {
	encoded, err := assembleMarshal(value)
	if err != nil {
		return err
	}
	return assembleWriteBytes(path, encoded, 0o644)
}

func assembleReadObject(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("assemble: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return nil, fmt.Errorf("assemble: %s is not a JSON object", path)
	}
	return doc, nil
}

// assembleGitHead reads HEAD from the checkout without running git. It returns
// "" when the checkout cannot be read; the manifest field is optional.
func assembleGitHead(repo string) string {
	gitDir := filepath.Join(repo, ".git")
	info, err := os.Stat(gitDir)
	if err != nil {
		return ""
	}
	if !info.IsDir() {
		raw, err := os.ReadFile(gitDir)
		line := strings.TrimSpace(string(raw))
		if err != nil || !strings.HasPrefix(line, "gitdir:") {
			return ""
		}
		gitDir = strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(repo, gitDir)
		}
	}
	head, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return ""
	}
	value := strings.TrimSpace(string(head))
	if strings.HasPrefix(value, "ref:") {
		ref := strings.TrimSpace(strings.TrimPrefix(value, "ref:"))
		if raw, err := os.ReadFile(filepath.Join(gitDir, filepath.FromSlash(ref))); err == nil {
			value = strings.TrimSpace(string(raw))
		} else {
			value = assemblePackedRef(gitDir, ref)
		}
	}
	if len(value) != 40 || !allHex(value) {
		return ""
	}
	return value
}

func assemblePackedRef(gitDir, ref string) string {
	raw, err := os.ReadFile(filepath.Join(gitDir, "packed-refs"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == ref {
			return fields[0]
		}
	}
	return ""
}
