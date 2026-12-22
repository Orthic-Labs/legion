package audit

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	registrydata "github.com/Orthic-Labs/legion/src/registry"
)

const (
	toolRunTimeout  = 3 * time.Minute
	toolOutputLimit = 16 << 20
	toolArgvLimit   = 100 << 10
	toolDirLimit    = 64
	toolOutDir      = "{out}"
	toolRulesFile   = "{rules}"
)

// ToolInvocation is one run of a tool: a fixed argument list plus the frozen files it is given.
type ToolInvocation struct {
	cargoHome string
	Source    string
	Expected  []string
	Exe       string
	Dir       string
	Args      []string
	Files     []string
	Output    string
	OKExits   []int
	Rules     string
	RuleName  string
}

// ToolReadInput is what a reader gets from one finished invocation.
type ToolReadInput struct {
	// Only the runner can attach a completed private-file invocation.
	observedTool, observedVersion string
	ProjectRoot                   string
	Root                          string
	Inv                           ToolInvocation
	Exit                          int
	Stdout                        []byte
	Stderr                        []byte
	File                          []byte
}

type toolPlanInput struct {
	Root     string
	Paths    []string
	Has      map[string]bool
	digests  map[string]string
	observed map[string]any
	unread   map[string]string
	gate     GateFacts
	scanners *scannerInputs
}

// ToolSpec is one row of the tool table: the check it settles, the tool, how to run it and how to read it.
type ToolSpec struct {
	Check       string
	Name        string
	Install     string
	VersionArgs []string
	NoInput     string
	NoGate      bool
	MaxSeverity string
	AnyPath     bool
	Plan        func(toolPlanInput) ([]ToolInvocation, []string)
	Read        func(ToolReadInput) ([]ToolFinding, error)
	// Go, when set, settles the check in process over the frozen files instead of running a tool.
	// ran is false when the check has nothing to read here.
	Go func(toolPlanInput) (findings []ToolFinding, gaps []string, ran bool)
}

// ToolOutcome is what the tool table settled for one check.
type ToolOutcome struct {
	Files    int
	Check    string
	Active   bool
	NoMatch  bool
	Gaps     []string
	Reason   string
	Close    string
	Findings []ToolFinding
	Evidence string
}

// CapSeverity lowers a severity to at most max; an empty max leaves it alone. Style and maintainability tools never reach high.
func CapSeverity(severity, max string) string {
	if max != "" && severityRank(severity) > severityRank(max) {
		return max
	}
	return severity
}

// ToolTableOptions says which checks apply and whether the repository has a gate, which owns the linters.
type ToolTableOptions struct {
	Applicable map[string]bool
	HasGate    bool
	Gate       GateFacts
}

// ToolTableResult is everything the table produced, ready for facts.json and the run folder.
type ToolTableResult struct {
	Outcomes map[string]ToolOutcome
	Records  []ToolRecord
	Outputs  map[string][]byte
}

// GoToolChecks are table rows with no registry check: the Go analyzers the gate does not run.
var GoToolChecks = []string{"go.staticcheck", "go.govulncheck"}

// ToolTableInstalls lists every tool the table can run with its install command, in table order.
func ToolTableInstalls() [][2]string {
	var out [][2]string
	seen := map[string]bool{}
	for _, spec := range toolTable() {
		if spec.Go == nil && !seen[spec.Name] {
			seen[spec.Name] = true
			out = append(out, [2]string{spec.Name, spec.Install})
			if spec.Name == "pip-audit" {
				out = append(out, [2]string{"uv", uvInstall})
			}
		}
	}
	return out
}

func (in toolPlanInput) withExt(exts ...string) []string {
	var out []string
	for _, p := range in.Paths {
		if slices.Contains(exts, strings.ToLower(path.Ext(p))) {
			out = append(out, p)
		}
	}
	return out
}

func (in toolPlanInput) named(match func(p string) bool) []string {
	var out []string
	for _, p := range in.Paths {
		if match(p) {
			out = append(out, p)
		}
	}
	return out
}

// dirsHolding lists the project folders that hold one of the named files. Fixture folders are not projects.
func (in toolPlanInput) dirsHolding(names ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range in.Paths {
		if !slices.Contains(names, path.Base(p)) || fixturePath(p) {
			continue
		}
		dir := path.Dir(p)
		if dir == "." {
			dir = ""
		}
		if !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	sort.Strings(out)
	return out
}

func capDirs(dirs []string) ([]string, []string) {
	if len(dirs) <= toolDirLimit {
		return dirs, nil
	}
	return dirs[:toolDirLimit], []string{"more-than-" + strconv.Itoa(toolDirLimit) + "-directories"}
}

func tooLong(files []string) bool {
	n := 0
	for _, f := range files {
		n += len(f) + 1
	}
	return n > toolArgvLimit
}

func withFiles(args, files []string, ok ...int) ([]ToolInvocation, []string) {
	if len(files) == 0 {
		return nil, nil
	}
	if tooLong(files) {
		return nil, []string{"too-many-files-for-one-run"}
	}
	return []ToolInvocation{{Args: args, Files: files, OKExits: ok}}, nil
}

// Mypy derives the same top-level module name from identically named
// scripts below non-package paths (for example, separate fixture projects
// under a hyphenated directory). Keep valid package trees together. Each
// disjoint script directory still runs with the full frozen import tree.
func planMypy(in toolPlanInput) ([]ToolInvocation, []string) {
	groups := map[string][]string{}
	for _, p := range in.withExt(".py") {
		if fixturePath(p) {
			continue
		}
		d := path.Dir(p)
		key := ""
		if d != "." {
			for _, s := range strings.Split(d, "/") {
				if !pythonPackageSegment.MatchString(s) {
					key = d
					break
				}
			}
		}
		groups[key] = append(groups[key], p)
	}
	var dirs []string
	for d := range groups {
		dirs = append(dirs, d)
	}
	slices.Sort(dirs)
	dirs, gaps := capDirs(dirs)
	var jobs []ToolInvocation
	for _, d := range dirs {
		args := []string{"--config-file=", "--explicit-package-bases", "--no-color-output", "--show-column-numbers", "--show-error-codes", "--ignore-missing-imports", "--no-incremental", "--cache-dir=" + nullDevice()}
		part, missing := withFiles(args, groups[d], 0, 1, 2)
		jobs = append(jobs, part...)
		gaps = append(gaps, missing...)
	}
	return jobs, gaps
}

var pythonPackageSegment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func nullDevice() string {
	if runtime.GOOS == "windows" {
		return "nul"
	}
	return "/dev/null"
}

func isDockerfile(p string) bool {
	base := path.Base(p)
	return strings.HasPrefix(base, "Dockerfile") || strings.HasPrefix(base, "Containerfile") || strings.HasSuffix(base, ".dockerfile")
}

func isWorkflow(p string) bool {
	ext := path.Ext(p)
	dir := path.Dir(p)
	return path.Base(dir) == "workflows" && path.Base(path.Dir(dir)) == ".github" && (ext == ".yml" || ext == ".yaml")
}

// gitleaksIgnoreFile is the repository's own gitleaks ignore list at its root.
const gitleaksIgnoreFile = ".gitleaksignore"

// gitleaksIgnoreArgs honors the repository's .gitleaksignore when the frozen inventory holds one. Without a file,
// gitleaks has nothing to ignore and no flag is passed.
func gitleaksIgnoreArgs(in toolPlanInput) []string {
	if in.Has[gitleaksIgnoreFile] {
		return []string{"--gitleaks-ignore-path", gitleaksIgnoreFile}
	}
	return nil
}

// toolTable is the one table of audit-only scanners. Every argument list is fixed, read only and given the frozen files.
func toolTable() []ToolSpec {
	nodeInstall := "install Node.js (brew install node); a pnpm lockfile needs pnpm (npm install --global pnpm)"
	return append([]ToolSpec{
		{Check: "legacy.security.secrets", Name: "gitleaks", Install: "brew install gitleaks (or: go install github.com/zricethezav/gitleaks/v8@latest)", VersionArgs: []string{"version"},
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				args := append([]string{"dir", "--no-banner", "--no-color", "--redact", "--log-level", "error", "--report-format", "json", "--report-path", "-"}, gitleaksIgnoreArgs(in)...)
				return []ToolInvocation{{Args: append(args, "."), OKExits: []int{0, 1}}}, nil
			}, Read: readGitleaks},
		{Check: "legacy.quality.duplication", MaxSeverity: "low", Name: "jscpd", Install: "npm install --global jscpd", NoInput: "jscpd has no source file in the types it reads",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				if len(in.withExt(".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".py", ".go", ".rs", ".java", ".kt", ".swift", ".c", ".cc", ".cpp", ".h", ".cs", ".rb", ".php")) == 0 {
					return nil, nil
				}
				return []ToolInvocation{{Args: []string{"--silent", "--reporters", "json", "--output", toolOutDir, "--config", toolRulesFile, "--ignore", "**/node_modules/**,**/.audit/**,**/legal/**,**/THIRD_PARTY*", "."}, Rules: "{}", RuleName: "jscpd.json", Output: "jscpd-report.json", OKExits: []int{0}}}, nil
			}, Read: readJscpd},
		{Check: "legacy.quality.dead-code", MaxSeverity: "low", Name: "knip", Install: "pnpm add --global knip@" + scannerKnipVersion, NoInput: "knip reads a package.json directory and none was frozen",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				dirs, gaps := capDirs(in.dirsHolding("package.json"))
				var out []ToolInvocation
				for _, d := range dirs {
					out = append(out, ToolInvocation{Dir: d, Args: []string{"--reporter", "json", "--no-progress", "--no-config-hints", "--config", toolRulesFile}, Rules: scannerKnipConfig(), RuleName: "knip.json", OKExits: []int{0, 1}})
				}
				return out, gaps
			}, Read: readKnip},
		{Check: "legacy.quality.types", Name: "tsc", MaxSeverity: "medium", Install: "npm install --global typescript", NoInput: "no TypeScript file",
			Plan: planTypescript, Read: readTsc},
		{Check: "legacy.quality.types", Name: "mypy", MaxSeverity: "medium", Install: "pipx install mypy (or: pip install mypy)", NoInput: "no Python file",
			Plan: planMypy, Read: readMypy},
		{Check: "legacy.quality.lint", Name: "ruff", MaxSeverity: "medium", Install: "pipx install ruff (or: brew install ruff)", NoGate: true, NoInput: "ruff reads Python and the repository has none",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				return withFiles([]string{"check", "--isolated", "--no-cache", "--output-format", "json", "--"}, in.withExt(".py"), 0, 1)
			}, Read: readRuff},
		{Check: "legacy.quality.lint", Name: "biome", MaxSeverity: "medium", Install: "npm install --global @biomejs/biome (or: brew install biome)", NoGate: true, NoInput: "biome reads JavaScript and TypeScript and the repository has none",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				return withFiles([]string{"lint", "--reporter=json", "--colors=off", "--no-errors-on-unmatched"}, in.withExt(".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs"), 0, 1)
			}, Read: readBiome},
		{Check: "legacy.quality.swift-lint", MaxSeverity: "medium", Name: "swiftlint", Install: "brew install swiftlint", VersionArgs: []string{"version"},
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				return withFiles([]string{"lint", "--quiet", "--reporter", "json", "--no-cache"}, in.withExt(".swift"), 0, 1, 2)
			}, Read: readSwiftlint},
		{Check: "legacy.security.docker", MaxSeverity: "medium", Name: "hadolint", Install: "brew install hadolint",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				return withFiles([]string{"--format", "json", "--no-color"}, in.named(isDockerfile), 0, 1)
			}, Read: readHadolint},
		{Check: "legacy.security.github-actions-lint", MaxSeverity: "medium", Name: "actionlint", Install: "brew install actionlint", VersionArgs: []string{"-version"},
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				return withFiles([]string{"-no-color", "-format", "{{json .}}"}, in.named(isWorkflow), 0, 1)
			}, Read: readActionlint},
		{Check: "legacy.security.node-dependencies", Name: "npm", Install: nodeInstall, NoInput: "no package.json directory",
			Plan: planNodeAudit, Read: readNodeAudit},
		{Check: "legacy.security.js-licenses", MaxSeverity: "low", Name: "license-checker", Install: "npm install --global license-checker", NoInput: "no package.json directory",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				dirs, gaps := capDirs(in.dependencyDirs())
				var out []ToolInvocation
				for _, d := range dirs {
					// The scan reads production licenses only, so a package that ships none has nothing to read.
					if !in.shipsDependencies(d) {
						continue
					}
					if info, err := os.Lstat(filepath.Join(in.Root, filepath.FromSlash(d), "node_modules")); err != nil || !info.IsDir() {
						gaps = append(gaps, "node-modules-missing:"+d)
						continue
					}
					out = append(out, ToolInvocation{Dir: d, Args: []string{"--json", "--production"}, OKExits: []int{0}})
				}
				return out, gaps
			}, Read: readLicenseChecker},
		{Check: "legacy.stack.node-outdated", MaxSeverity: "low", Name: "npm", Install: nodeInstall, NoInput: "no npm or pnpm lockfile",
			Plan: planNodeOutdated, Read: readNodeOutdated},
		{Check: "legacy.security.python-dependencies", Name: "pip-audit", Install: "pipx install pip-audit", NoInput: "pip-audit reads requirements files and none was frozen",
			Plan: planPythonDependencies, Read: readPipAudit},
		{Check: "legacy.security.rust-advisories", Name: "cargo-audit", Install: "brew install cargo-audit", NoInput: "no Cargo.lock",
			Plan: cargoPlan([]string{"audit", "--json", "--file", "Cargo.lock"}, []int{0, 1}, "Cargo.lock"), Read: readCargoAudit},
		{Check: "legacy.security.rust-policy", MaxSeverity: "medium", Name: "cargo-deny", Install: "brew install cargo-deny", NoInput: "no Rust workspace manifest associated with a lockfile and a deny.toml policy",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				dirs, gaps := capDirs(in.dirsHolding("Cargo.lock"))
				if len(dirs) == 0 && in.Has["Cargo.toml"] {
					dirs = []string{""}
				}
				var invs []ToolInvocation
				for _, d := range dirs {
					if !in.Has[path.Join(d, "Cargo.toml")] {
						gaps = append(gaps, "rust-policy-manifest-missing:"+d)
						continue
					}
					// Without a deny.toml policy cargo-deny applies its default license rules, which flag every
					// crate. Only the run directory's deny.toml counts: the staged copy keeps it, but not .cargo/.
					if !in.Has[path.Join(d, "deny.toml")] {
						continue
					}
					invs = append(invs, ToolInvocation{Dir: d, Args: []string{"--format", "json", "--frozen", "check", "--disable-fetch"}, Output: "stderr", OKExits: []int{0, 1}})
				}
				return invs, gaps
			}, Read: readCargoDeny},
		{Check: "legacy.quality.rust-unused-deps", MaxSeverity: "low", Name: "cargo-machete", Install: "brew install cargo-machete", NoInput: "no Cargo.toml",
			Plan: cargoPlan([]string{"."}, []int{0, 1}, "Cargo.toml"), Read: readCargoMachete},
		{Check: "legacy.stack.rust-outdated", MaxSeverity: "low", Name: "cargo-outdated", VersionArgs: []string{"outdated", "--version"}, Install: "cargo install cargo-outdated --locked", NoInput: "no Cargo.lock",
			Plan: cargoPlan([]string{"outdated", "--offline", "--format", "json", "--root-deps-only"}, []int{0}, "Cargo.lock"), Read: readCargoOutdated},
		{Check: "dependency.osv", Name: "osv-scanner", Install: "brew install osv-scanner (or: go install github.com/google/osv-scanner/v2/cmd/osv-scanner@latest)", NoInput: "osv-scanner reads lockfiles and none was frozen",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				if len(in.named(isLockfile)) == 0 {
					return nil, nil
				}
				return []ToolInvocation{{Args: []string{"scan", "source", "--format", "json", "-r", "."}, OKExits: []int{0, 1}}}, nil
			}, Read: readOsv},
		{Check: "secrets.current-history", AnyPath: true, Name: "gitleaks", Install: "brew install gitleaks (or: go install github.com/zricethezav/gitleaks/v8@latest)", VersionArgs: []string{"version"},
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				if _, err := os.Stat(filepath.Join(in.Root, ".git")); err != nil {
					return nil, []string{"no-git-history"}
				}
				args := append([]string{"git", "--log-opts=--no-ext-diff --no-textconv", "--config", toolRulesFile, "--no-banner", "--no-color", "--redact", "--log-level", "error", "--report-format", "json", "--report-path", "-"}, gitleaksIgnoreArgs(in)...)
				return []ToolInvocation{{Args: append(args, "."), Rules: "[extend]\nuseDefault = true\n", RuleName: "config.toml", OKExits: []int{0, 1}}}, nil
			}, Read: readGitleaks},
		{Check: "container.iac", Name: "trivy", Install: "brew install trivy", VersionArgs: []string{"--version"}, NoInput: "no Dockerfile, compose, Terraform or YAML file",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				files := in.named(func(p string) bool { return isIaC(p) && !fixturePath(p) })
				if len(files) == 0 {
					return nil, nil
				}
				return []ToolInvocation{{Expected: files, Args: []string{"config", "--format", "json", "--quiet", "--skip-check-update", "--skip-version-check", "--exit-code", "0", "--include-non-failures", "."}, OKExits: []int{0}}}, nil
			}, Read: readTrivyConfig},
		{Check: "security.scanner-squawk", MaxSeverity: "medium", Name: "squawk", Install: "npm install --global squawk-cli (or: brew install squawk)", NoInput: "no SQL file",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				return withFiles([]string{"--reporter", "json", "--config", nullDevice(), "--"}, in.withExt(".sql"), 0, 1)
			}, Read: readSquawk},
		{Check: "security.scanner-sqlfluff", MaxSeverity: "medium", Name: "sqlfluff", Install: "pipx install sqlfluff", NoInput: "no SQL file",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				return withFiles([]string{"lint", "--format", "json", "--nocolor", "--dialect", "postgres", "--templater", "raw", "--encoding", "utf-8", "--ignore-local-config", "--disable-noqa", "--processes", "1", "--disable-progress-bar", "--rules", "AM01,AM02,AM03,AM04,AM06,AM07,RF01,ST03", "--"}, in.withExt(".sql"), 0, 1)
			}, Read: readSqlfluff},
		{Check: "security.scanner-zizmor", Name: "zizmor", Install: "brew install zizmor (or: pipx install zizmor)", NoInput: "no GitHub workflow file",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				return withFiles([]string{"--offline", "--no-config", "--no-progress", "--no-exit-codes", "--color", "never", "--format", "json-v1", "--"}, in.named(isActionsFile), 0)
			}, Read: readZizmor},
		{Check: "legacy.security.sast", Name: "semgrep", Install: "brew install semgrep (or: pipx install semgrep)", NoInput: "no source file in a language the pinned rules cover",
			MaxSeverity: "high", Plan: semgrepPlan("scan", "--metrics=off", "--disable-version-check", "--disable-nosem", "--no-git-ignore"), Read: readSemgrepAsHigh},
		{Check: "security.opengrep", Name: "opengrep", Install: "install opengrep from https://github.com/opengrep/opengrep/releases", NoInput: "no matching source for the pinned or repository OpenGrep rules",
			Plan: planOpengrep, Read: readSemgrep},
		{Check: "structural.ast-grep", MaxSeverity: "medium", Name: "ast-grep", Install: "brew install ast-grep (or: npm install --global @ast-grep/cli)", NoInput: "no JavaScript or TypeScript file",
			Plan: planAstGrep, Read: readAstGrep},
		{Check: "code.kotlin.detekt-source", MaxSeverity: "medium", Name: "detekt", Install: "brew install detekt (needs a Java runtime)", NoInput: "no Kotlin file",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				files := in.withExt(".kt", ".kts")
				if !slices.ContainsFunc(files, func(p string) bool { return !fixturePath(p) }) {
					return nil, nil
				}
				if tooLong(files) {
					return nil, []string{"too-many-files-for-one-run"}
				}
				for _, f := range files {
					if strings.Contains(f, ",") {
						return nil, []string{"detekt-ambiguous-input-path"}
					}
				}
				return []ToolInvocation{{Expected: files, Args: []string{"--input", strings.Join(files, ","), "--report", "sarif:" + toolOutDir + "/detekt.sarif"}, Output: "detekt.sarif", OKExits: []int{0, 2}}}, nil
			}, Read: readSarif("detekt")},
		{Check: "go.staticcheck", MaxSeverity: "medium", Name: "staticcheck", Install: "go install honnef.co/go/tools/cmd/staticcheck@latest (or: brew install staticcheck)", VersionArgs: []string{"-version"},
			Plan: goPlan([]string{"-f", "json", "./..."}, []int{0, 1}), Read: readStaticcheck},
		{Check: "go.govulncheck", Name: "govulncheck", Install: "go install golang.org/x/vuln/cmd/govulncheck@latest", VersionArgs: []string{"-version"},
			Plan: goPlan([]string{"-format", "json", "./..."}, []int{0}), Read: readGovulncheck},
	}, builtInAuditChecks()...)
}

func isLockfile(p string) bool {
	switch path.Base(p) {
	case "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "Cargo.lock", "go.mod", "poetry.lock", "Pipfile.lock", "composer.lock", "Gemfile.lock", "uv.lock":
		return true
	}
	return strings.HasPrefix(path.Base(p), "requirements") && strings.HasSuffix(p, ".txt")
}

func isActionsFile(p string) bool {
	base := path.Base(p)
	return isWorkflow(p) || base == "action.yml" || base == "action.yaml" || p == ".github/dependabot.yml" || p == ".github/dependabot.yaml"
}

// isIaC selects infrastructure manifests by basename, case-insensitively: Dockerfile and Containerfile files, compose
// files, Terraform, and Kubernetes or Helm YAML. Generic YAML and paths that merely mention "compose" are not selected.
func isIaC(p string) bool {
	lower := strings.ToLower(p)
	base := path.Base(lower)
	ext := path.Ext(base)
	if strings.HasPrefix(base, "dockerfile") || strings.HasPrefix(base, "containerfile") || ext == ".dockerfile" ||
		ext == ".tf" || strings.HasSuffix(base, ".tf.json") {
		return true
	}
	if ext != ".yaml" && ext != ".yml" {
		return false
	}
	if strings.HasPrefix(base, "compose") || strings.HasPrefix(base, "docker-compose") {
		return true
	}
	switch base {
	case "chart.yaml", "values.yaml", "kustomization.yaml", "kustomization.yml":
		return true
	}
	for _, seg := range strings.Split(path.Dir(lower), "/") {
		switch seg {
		case "k8s", "kubernetes", "helm", "charts":
			return true
		}
	}
	return false
}

// planOpengrep runs only the rule files the repository owns, as the earlier check did; with none the row has no input.
func planOpengrep(in toolPlanInput) ([]ToolInvocation, []string) {
	var rules []string
	for _, p := range in.Paths {
		ext := path.Ext(p)
		top := strings.SplitN(p, "/", 2)[0]
		inDir := (top == ".opengrep" || top == ".semgrep" || top == "opengrep-rules") && (ext == ".yml" || ext == ".yaml")
		switch {
		case inDir, p == ".opengrep.yml", p == ".opengrep.yaml", p == ".semgrep.yml", p == ".semgrep.yaml", p == "opengrep.yml", p == "semgrep.yml":
			rules = append(rules, p)
		}
	}
	if len(rules) == 0 {
		return semgrepPlan("scan", "--disable-version-check", "--no-git-ignore", "--disable-nosem")(in)
	}
	args := []string{"scan", "--json", "--quiet", "--disable-version-check"}
	for _, r := range rules {
		args = append(args, "--config", r)
	}
	return []ToolInvocation{{Args: append(args, "."), OKExits: []int{0}}}, nil
}

// semgrepPlan runs Legion's pinned rule pack; the audit never fetches a registry rule set.
func semgrepPlan(flags ...string) func(toolPlanInput) ([]ToolInvocation, []string) {
	return func(in toolPlanInput) ([]ToolInvocation, []string) {
		rules, err := fs.ReadFile(registrydata.Files(), "rules/opengrep/legion-core.yml")
		if err != nil {
			return nil, []string{"rule-pack-unreadable"}
		}
		args := append(append([]string(nil), flags...), "--config", toolRulesFile, "--json", "--quiet", "--timeout", "45")
		inv, gaps := withFiles(args, slices.DeleteFunc(in.withExt(".py", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx"), sampleOrBundle), 0)
		for i := range inv {
			inv[i].Rules = string(rules)
		}
		return inv, gaps
	}
}

// astGrepLanguages maps file extensions to the ast-grep language that parses them.
var astGrepLanguages = []struct {
	lang string
	exts []string
}{{"JavaScript", []string{".js", ".jsx", ".mjs", ".cjs"}}, {"TypeScript", []string{".ts", ".mts", ".cts"}}, {"Tsx", []string{".tsx"}}}

// planAstGrep runs Legion's pinned structural pack once per language; JSON is valid YAML, so each rule is one document.
func planAstGrep(in toolPlanInput) ([]ToolInvocation, []string) {
	raw, err := fs.ReadFile(registrydata.Files(), "rules/ast-grep/structural-core.json")
	if err != nil {
		return nil, []string{"rule-pack-unreadable"}
	}
	var pack struct {
		Rules []struct {
			ID, Severity, Message, Pattern string
		}
	}
	if err := json.Unmarshal(raw, &pack); err != nil || len(pack.Rules) == 0 {
		return nil, []string{"rule-pack-unreadable"}
	}
	var out []ToolInvocation
	var gaps []string
	for _, l := range astGrepLanguages {
		files := in.withExt(l.exts...)
		if len(files) == 0 {
			continue
		}
		if tooLong(files) {
			gaps = append(gaps, "too-many-files-for-one-run")
			continue
		}
		var docs []string
		for _, r := range pack.Rules {
			doc, _ := json.Marshal(map[string]any{"id": r.ID, "language": l.lang, "severity": r.Severity, "message": r.Message, "rule": map[string]string{"pattern": r.Pattern}})
			docs = append(docs, string(doc))
		}
		out = append(out, ToolInvocation{Args: []string{"scan", "--rule", toolRulesFile, "--json=compact"}, Files: files, Rules: strings.Join(docs, "\n---\n") + "\n", OKExits: []int{0, 1}})
	}
	for _, cfg := range []string{"sgconfig.yml", "sgconfig.yaml"} {
		text, ok := in.text(cfg)
		if !ok {
			continue
		}
		if strings.Contains(text, "customLanguages") {
			// A custom language loads a parser library from the repository, which would run project code.
			gaps = append(gaps, "ast-grep-custom-language-refused")
			break
		}
		out = append(out, ToolInvocation{Args: []string{"scan", "--config", cfg, "--json=compact"}, OKExits: []int{0, 1}})
		break
	}
	return out, gaps
}

func cargoPlan(args []string, ok []int, marker string) func(toolPlanInput) ([]ToolInvocation, []string) {
	return func(in toolPlanInput) ([]ToolInvocation, []string) {
		dirs, gaps := capDirs(in.dirsHolding(marker))
		var out []ToolInvocation
		for _, d := range dirs {
			out = append(out, ToolInvocation{Dir: d, Args: args, OKExits: ok})
		}
		return out, gaps
	}
}

func goPlan(args []string, ok []int) func(toolPlanInput) ([]ToolInvocation, []string) {
	return func(in toolPlanInput) ([]ToolInvocation, []string) {
		dirs, gaps := capDirs(in.dirsHolding("go.mod"))
		var out []ToolInvocation
		for _, d := range dirs {
			out = append(out, ToolInvocation{Dir: d, Args: args, OKExits: ok})
		}
		return out, gaps
	}
}

func planNodeAudit(in toolPlanInput) ([]ToolInvocation, []string) {
	dirs, gaps := capDirs(in.dependencyDirs())
	var out []ToolInvocation
	for _, d := range dirs {
		has := func(name string) bool { return in.Has[path.Join(d, name)] }
		switch {
		case has("package-lock.json"):
			out = append(out, ToolInvocation{Dir: d, Args: []string{"audit", "--json", "--package-lock-only"}, OKExits: []int{0, 1}})
		case has("pnpm-lock.yaml"):
			out = append(out, ToolInvocation{Exe: "pnpm", Dir: d, Args: []string{"audit", "--json"}, OKExits: []int{0, 1}})
		case has("yarn.lock"):
			gaps = append(gaps, "yarn-lockfile-not-read:"+d)
		default:
			gaps = append(gaps, "no-lockfile:"+d)
		}
	}
	return out, gaps
}

func planNodeOutdated(in toolPlanInput) ([]ToolInvocation, []string) {
	dirs, gaps := capDirs(in.dirsHolding("package-lock.json", "pnpm-lock.yaml"))
	var out []ToolInvocation
	for _, d := range dirs {
		if in.Has[path.Join(d, "pnpm-lock.yaml")] && !in.Has[path.Join(d, "package-lock.json")] {
			out = append(out, ToolInvocation{Exe: "pnpm", Dir: d, Args: []string{"outdated", "--format", "json"}, OKExits: []int{0, 1}})
			continue
		}
		out = append(out, ToolInvocation{Dir: d, Args: []string{"outdated", "--json"}, OKExits: []int{0, 1}})
	}
	return out, gaps
}

// RunToolTable runs every table row that applies and settles one outcome per check; a missing or unreadable tool is a gap.
func RunToolTable(ctx context.Context, root string, files FrozenFiles, opt ToolTableOptions) ToolTableResult {
	scanners := &scannerInputs{root: root}
	defer scanners.close()
	in := toolPlanInput{Root: root, scanners: scanners, gate: opt.Gate, Has: map[string]bool{}, digests: map[string]string{}}
	frozen := map[string]bool{}
	for _, f := range files.Files {
		in.Paths = append(in.Paths, f.Path)
		in.Has[f.Path] = true
		in.digests[f.Path] = f.Digest
		frozen[f.Path] = true
	}
	var specs []ToolSpec
	for _, spec := range toolTable() {
		synthetic := slices.Contains(GoToolChecks, spec.Check)
		if (!synthetic && !opt.Applicable[spec.Check]) || (spec.NoGate && opt.HasGate) {
			continue
		}
		specs = append(specs, spec)
	}
	results := make([]specResult, len(specs))
	var wg sync.WaitGroup
	// The policy scanner can use the same public advisory data as the lock
	// scanner. All unrelated checks retain their independent execution.
	var advisories sync.WaitGroup
	for _, spec := range specs {
		if spec.Name == "cargo-audit" {
			advisories.Add(1)
		}
	}
	for i, spec := range specs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch spec.Name {
			case "cargo-audit":
				defer advisories.Done()
			case "cargo-deny":
				advisories.Wait()
			}
			results[i] = runToolSpec(ctx, root, in, frozen, spec)
		}()
	}
	wg.Wait()
	out := ToolTableResult{Outcomes: map[string]ToolOutcome{}, Outputs: map[string][]byte{}}
	closes := map[string][]string{}
	noInput := map[string][]string{}
	for i, spec := range specs {
		r := results[i]
		o := out.Outcomes[spec.Check]
		o.Check = spec.Check
		if r.active {
			o.Active = true
			o.Gaps = append(o.Gaps, r.gaps...)
			o.Findings = append(o.Findings, r.findings...)
			if r.close != "" && !slices.Contains(closes[spec.Check], r.close) {
				closes[spec.Check] = append(closes[spec.Check], r.close)
			}
			if o.Evidence == "" {
				o.Evidence = r.evidence
			}
			if o.Reason == "" {
				o.Reason = r.reason
			}
		} else {
			if spec.Go != nil {
				o.NoMatch = true
			}
			if spec.NoInput != "" {
				noInput[spec.Check] = append(noInput[spec.Check], spec.NoInput)
			}
		}
		out.Outcomes[spec.Check] = o
		out.Records = append(out.Records, r.records...)
		for name, raw := range r.outputs {
			out.Outputs[name] = raw
		}
	}
	for check, o := range out.Outcomes {
		if slices.Contains(SourceCoverageChecks(), check) {
			o.Files = len(sourceInputs(in, check))
		}
		if slices.Contains(GoToolChecks, check) {
			// Go invocations select a module through its manifest. Keep the
			// full denominator when a tool or some invocations are missing.
			o.Files = len(in.dirsHolding("go.mod"))
		}
		sort.Strings(o.Gaps)
		o.Gaps = slices.Compact(o.Gaps)
		o.Close = strings.Join(closes[check], "; ")
		if !o.Active {
			o.Gaps = []string{GapNoToolInput}
			o.Reason = "the table's tool has nothing to read here: " + strings.Join(noInput[check], "; ")
			if o.NoMatch && len(noInput[check]) == 0 {
				o.Reason = "no matching inputs for " + check + " in the frozen inventory"
			}
		}
		sort.SliceStable(o.Findings, func(i, j int) bool { return o.Findings[i].ID < o.Findings[j].ID })
		out.Outcomes[check] = o
	}
	return out
}

type specResult struct {
	active   bool
	gaps     []string
	reason   string
	close    string
	findings []ToolFinding
	records  []ToolRecord
	outputs  map[string][]byte
	evidence string
}

func runToolSpec(ctx context.Context, root string, in toolPlanInput, frozen map[string]bool, spec ToolSpec) specResult {
	res := specResult{outputs: map[string][]byte{}}
	if spec.Go != nil {
		return runGoCheck(in, frozen, spec)
	}
	invs, planGaps := spec.Plan(in)
	if len(invs) == 0 && len(planGaps) == 0 {
		return res
	}
	stage := in.scanners
	if spec.Name == "cargo-outdated" {
		stage = &scannerInputs{root: root, outdated: true}
		defer stage.close()
	}
	res.active = true
	res.gaps = append(res.gaps, planGaps...)
	if spec.Name == "pip-audit" && len(planGaps) > 0 {
		res.close = "supply a frozen requirements file with exact versions for each package and rerun legion audit " + FolderToken
	}
	type resolved struct {
		path, version string
		skipped       int
		err           error
	}
	exes := map[string]*resolved{}
	seen := map[string]bool{}
	for n := 0; n < len(invs); n++ {
		inv := invs[n]
		exe := inv.Exe
		if exe == "" {
			exe = spec.Name
		}
		command := append([]string{exe}, inv.Args...)
		if len(inv.Files) > 0 {
			command = append(command, fmt.Sprintf("<%d files>", len(inv.Files)))
		}
		record := ToolRecord{Check: spec.Check, Name: exe, Command: command, Directory: inv.Dir, Inputs: slices.Clone(inv.Files)}
		if inv.Source != "" {
			record.Inputs = []string{inv.Source}
		}
		install := spec.Install
		if exe == "uv" {
			install = uvInstall
		}
		if len(record.Inputs) == 0 && (exe == "tsc" || exe == "trivy" || exe == "detekt") {
			record.Inputs = slices.Clone(inv.Expected)
		}
		r := exes[exe]
		if r == nil {
			r = &resolved{}
			exes[exe] = r
			var paths []string
			paths, r.err = resolveTools(root, exe)
			// A stale copy earlier on PATH that cannot state its version must not hide a working one behind it.
			for i, candidate := range paths {
				if i == 0 {
					r.path = candidate
				}
				versionArgs := spec.VersionArgs
				if len(versionArgs) == 0 {
					versionArgs = []string{"--version"}
				}
				probeTimeout := 10 * time.Second
				if exe == "opengrep" {
					probeTimeout = 30 * time.Second
				}
				if q := qualifyToolIn(ctx, exe, candidate, versionArgs, probeTimeout, root); q.Version != nil {
					r.path, r.version, r.skipped = candidate, *q.Version, i
					if exe != "knip" || r.version == scannerKnipVersion {
						break
					}
				}
			}
		}
		record.Version, record.Skipped = r.version, r.skipped
		if r.err != nil {
			record.Status = "missing-executable"
			res.records = append(res.records, record)
			if !seen[exe] {
				seen[exe] = true
				res.gaps = append(res.gaps, exe+"-tool-unavailable")
				res.close = install
			}
			continue
		}
		if r.version == "" || exe == "knip" && r.version != scannerKnipVersion {
			record.Status = "unqualified"
			res.records = append(res.records, record)
			res.gaps = append(res.gaps, exe+"-version-unverified")
			res.close = install
			continue
		}
		switch exe {
		case "cargo-audit", "cargo-deny", "cargo-outdated":
			record.Inputs = []string{path.Join(inv.Dir, "Cargo.lock")}
			if exe != "cargo-audit" {
				record.Inputs = append(record.Inputs, path.Join(inv.Dir, "Cargo.toml"))
			}
			home, err := in.scanners.cargo.prepare(ctx, root, exe != "cargo-audit")
			if err != nil {
				record.Status = "input-rejected"
				res.records = append(res.records, record)
				res.gaps = append(res.gaps, exe+"-offline-cache-unavailable")
				res.reason = "Provide an isolated data export in " + cargoDataVariable + " and rerun the audit"
				continue
			}
			inv = cargoScannerInvocation(inv, exe, r.version, home, n)
			record.Command = append([]string{exe}, inv.Args...)
		}
		work := root
		if spec.Check != "secrets.current-history" && exe != "license-checker" {
			var err error
			work, err = stage.prepare(ctx, in)
			if err != nil {
				record.Status = "input-rejected"
				res.records = append(res.records, record)
				res.gaps = append(res.gaps, exe+"-input-rejected")
				res.reason = truncateReason(err.Error())
				continue
			}
		}
		// The standalone compiler never loads language-service plugins or
		// package scripts. Use the verified checkout for installed declarations,
		// with all emitted state redirected outside it.
		if exe == "tsc" && len(inv.Expected) > 0 {
			work = root
		}
		raw, input, runErr := invokeTool(ctx, root, work, r.path, exe, inv)
		record.Status = "ran"
		if runErr != nil {
			record.Status = "failed-to-run"
			res.records = append(res.records, record)
			res.gaps = append(res.gaps, exe+"-"+runErr.code)
			res.reason = truncateReason(runErr.detail)
			continue
		}
		exit := input.Exit
		record.ExitCode = &exit
		name := "tools/" + spec.Check + "." + exe + "." + strconv.Itoa(n) + ".out"
		record.Output = name
		res.outputs[name] = raw
		if res.evidence == "" {
			res.evidence = name
		}
		res.records = append(res.records, record)
		if !slices.Contains(inv.OKExits, exit) {
			res.gaps = append(res.gaps, exe+"-exit-"+strconv.Itoa(exit))
			// Stderr may quote source, private paths, or an ephemeral staging
			// directory. Bind the failure to its recorded invocation instead.
			res.reason = fmt.Sprintf("%s returned unexpected exit status %d. See %s", exe, exit, name)
			continue
		}
		if exe == "uv" {
			next, err := resolvedPythonAudit(input)
			if err != nil {
				res.gaps = append(res.gaps, "uv-resolution-incomplete:"+inv.Source)
				res.reason = truncateReason(err.Error())
			} else {
				invs = append(invs, next)
			}
			continue
		}
		input.observedVersion = r.version
		found, err := spec.Read(input)
		if err != nil {
			gap := exe + "-output-unreadable"
			if errors.Is(err, errTrivyUnexamined) {
				gap = "trivy-unexamined-inputs"
			}
			res.gaps = append(res.gaps, gap)
			res.reason = truncateReason(err.Error())
			// A reader may return validated findings alongside a coverage gap.
			// Keep these findings while the check remains incomplete.
			if len(found) == 0 {
				continue
			}
		}
		if exe == "tsc" {
			var coverage []string
			found, coverage = typescriptCoverage(input, found)
			if missing := missingTSInputs(input); len(missing) > 0 && inv.RuleName == "" {
				invs = append(invs, extraTSProject(input, missing))
				coverage = slices.DeleteFunc(coverage, func(s string) bool { return strings.HasPrefix(s, "tsc-unexamined-files:") })
			}
			res.gaps = append(res.gaps, coverage...)
		}
		for _, f := range found {
			f.Check = spec.Check
			f.Severity = CapSeverity(f.Severity, spec.MaxSeverity)
			if p := locationPath(f.Location); !spec.AnyPath && p != "" && !frozen[p] {
				if slices.Contains([]string{"semgrep", "opengrep", "ast-grep", "trivy", "detekt"}, exe) {
					res.gaps = append(res.gaps, exe+"-diagnostic-outside-frozen-inputs")
				}
				continue
			}
			res.findings = append(res.findings, f)
		}
	}
	res.findings = uniqueFindingIDs(res.findings)
	return res
}

// runGoCheck settles a Go-native row and keeps its findings as the row's output, like a tool's.
func runGoCheck(in toolPlanInput, frozen map[string]bool, spec ToolSpec) specResult {
	res := specResult{outputs: map[string][]byte{}}
	in.observed = map[string]any{}
	in.unread = map[string]string{}
	found, gaps, ran := spec.Go(in)
	for file, reason := range in.unread {
		gaps = append(gaps, reason+":"+file)
	}
	sort.Strings(gaps)
	if !ran && len(gaps) == 0 {
		return res
	}
	res.active, res.gaps = true, gaps
	for _, f := range found {
		f.Check = spec.Check
		f.Severity = CapSeverity(f.Severity, spec.MaxSeverity)
		if p := locationPath(f.Location); p != "" && !frozen[p] {
			continue
		}
		res.findings = append(res.findings, f)
	}
	res.findings = uniqueFindingIDs(res.findings)
	raw, err := json.MarshalIndent(map[string]any{"check": spec.Check, "findings": res.findings, "gaps": gaps, "observations": in.observed}, "", "  ")
	if err != nil {
		return specResult{active: true, gaps: []string{"invalid-check-output"}, reason: err.Error()}
	}
	name := "tools/" + spec.Check + "." + spec.Name + ".0.out"
	exit := 0
	res.outputs[name] = append(raw, '\n')
	res.evidence = name
	record := ToolRecord{Check: spec.Check, Name: "legion", Status: "ran", Version: "built in", Command: []string{"legion", "audit", FolderToken, fmt.Sprintf("<built-in check over %d files>", len(in.Paths))}, ExitCode: &exit, Output: name}
	if spec.Name == "gate" {
		record.Name, record.Status, record.Version = "gate", "imported", "stored artifact"
		record.Command = in.gate.Command
		if len(gaps) > 0 {
			record.Status = "incomplete"
			record.ExitCode = nil
			res.close = "export audit/" + spec.Check + ".json as a gate artifact for each target, then rerun: legion audit " + FolderToken
		}
	}
	res.records = []ToolRecord{record}
	return res
}

func firstLine(b []byte) string {
	return strings.SplitN(strings.TrimSpace(string(b)), "\n", 2)[0]
}

func locationPath(loc string) string {
	if i := strings.LastIndexByte(loc, ':'); i > 0 {
		if _, err := strconv.Atoi(loc[i+1:]); err == nil {
			return loc[:i]
		}
	}
	return loc
}

func uniqueFindingIDs(in []ToolFinding) []ToolFinding {
	slices.SortStableFunc(in, func(a, b ToolFinding) int {
		return cmp.Or(cmp.Compare(a.Check, b.Check), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Location, b.Location),
			cmp.Compare(a.Severity, b.Severity), cmp.Compare(a.Title, b.Title), cmp.Compare(a.Message, b.Message))
	})
	seen := map[string]int{}
	for i := range in {
		seen[in[i].ID]++
		if n := seen[in[i].ID]; n > 1 {
			in[i].ID = fmt.Sprintf("%s#%d", in[i].ID, n)
		}
	}
	return in
}

// resolveTools lists every copy of the executable on PATH, first match first.
func resolveTools(root, exe string) ([]string, error) {
	first, err := resolveToolPath(exe)
	if err != nil {
		return nil, err
	}
	// Without an audited folder there is nothing a tool could be inside.
	outside := func(p string) bool { return root == "" || outsideCustodyRun(root, p) }
	if !outside(first) {
		return nil, errors.New("the tool is inside the audited folder")
	}
	found := []string{first}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		if p, err := resolveToolPath(filepath.Join(dir, exe)); err == nil && !slices.Contains(found, p) && outside(p) {
			found = append(found, p)
		}
	}
	return found, nil
}

// resolveToolPath finds the executable on PATH as an absolute, symlink-resolved path.
func resolveToolPath(exe string) (string, error) {
	p, err := exec.LookPath(exe)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		if p, err = filepath.Abs(p); err != nil {
			return "", err
		}
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	return p, nil
}

// ToolQualifiedOnPath is the audit's own qualification for `legion audit tools`, outside any audited folder: the tool
// resolves as the audit resolves it and answers its table version probe under the audit's scanner environment.
func ToolQualifiedOnPath(ctx context.Context, name string) bool {
	versionArgs := []string{"--version"}
	for _, spec := range toolTable() {
		if spec.Name == name && len(spec.VersionArgs) > 0 {
			versionArgs = spec.VersionArgs
			break
		}
	}
	paths, err := resolveTools("", name)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(paths, func(p string) bool {
		return qualifyToolIn(ctx, name, p, versionArgs, 10*time.Second, "").Version != nil
	})
}

type toolRunError struct{ code, detail string }

func invokeTool(ctx context.Context, project, root, bin, exe string, inv ToolInvocation) ([]byte, ToolReadInput, *toolRunError) {
	in := ToolReadInput{Root: root, ProjectRoot: project, Inv: inv}
	args := append([]string(nil), inv.Args...)
	outDir, err := os.MkdirTemp("", "legion-tool-")
	if err != nil {
		return nil, in, &toolRunError{"failed-to-run", err.Error()}
	}
	defer os.RemoveAll(outDir)
	for i, a := range args {
		args[i] = strings.ReplaceAll(a, toolOutDir, outDir)
		if inv.cargoHome != "" && a == cargoScannerHome+rustSecDatabase {
			args[i] = filepath.FromSlash(inv.cargoHome + rustSecDatabase)
		}
	}
	if inv.Rules != "" {
		name := inv.RuleName
		if name == "" {
			name = "rules.yml"
		}
		rules := filepath.Join(outDir, name)
		if err := os.WriteFile(rules, []byte(inv.Rules), 0o600); err != nil {
			return nil, in, &toolRunError{"failed-to-run", err.Error()}
		}
		for i, a := range args {
			if a == toolRulesFile {
				args[i] = rules
			}
		}
	}
	for _, p := range inv.Files {
		if !filepath.IsLocal(filepath.FromSlash(p)) || scannerConfig(p) {
			return nil, in, &toolRunError{"input-rejected", "a requested input is outside the scanner selection"}
		}
		if strings.HasPrefix(p, "-") || strings.HasPrefix(p, "@") {
			p = "./" + p
		}
		args = append(args, p)
	}
	timeout := toolRunTimeout
	if exe == "gitleaks" && len(args) > 0 && args[0] == "git" {
		timeout = 6 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.Dir = filepath.Join(root, filepath.FromSlash(inv.Dir))
	cmd.Env = besideTool(scannerEnv(outDir, project), bin)
	if inv.cargoHome != "" {
		cmd.Env = append(cmd.Env, "CARGO_HOME="+inv.cargoHome)
	}
	switch exe {
	case "uv", "pip-audit":
		if inv.Rules != "" {
			cmd.Dir = outDir
		}
	case "pnpm", "npm":
		if err := packageScannerDir(root, inv.Dir, outDir); err != nil {
			return nil, in, &toolRunError{"input-rejected", err.Error()}
		}
		cmd.Dir = outDir
	case "license-checker":
		cmd.Args = append(cmd.Args, "--start", cmd.Dir)
		cmd.Dir = outDir
	}
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &boundedBuffer{buf: &stdout, limit: toolOutputLimit}
	cmd.Stderr = &boundedBuffer{buf: &stderr, limit: toolOutputLimit}
	err = cmd.Run()
	if runCtx.Err() != nil {
		return nil, in, &toolRunError{"timeout", "the tool did not finish in time"}
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		in.Exit = exit.ExitCode()
	default:
		return nil, in, &toolRunError{"failed-to-run", err.Error()}
	}
	in.Stdout, in.Stderr = stdout.Bytes(), stderr.Bytes()
	raw := in.Stdout
	switch inv.Output {
	case "":
	case "stderr":
		raw = in.Stderr
	default:
		file, ferr := os.OpenInRoot(outDir, filepath.FromSlash(inv.Output))
		if ferr != nil {
			return nil, in, &toolRunError{"output-unreadable", "the tool did not produce a private output file"}
		}
		defer file.Close()
		fi, ferr := file.Stat()
		if ferr != nil || !fi.Mode().IsRegular() || fi.Size() > toolOutputLimit {
			return nil, in, &toolRunError{"output-unreadable", "the private output is not a regular file within the report limit"}
		}
		raw, ferr = io.ReadAll(io.LimitReader(file, toolOutputLimit+1))
		if ferr != nil || len(raw) > toolOutputLimit || len(raw) == 0 {
			return nil, in, &toolRunError{"output-unreadable", "the tool produced no readable private output"}
		}
		in.File, in.observedTool = raw, exe
	}
	return raw, in, nil
}

// Readers may receive absolute paths to the private copy or original source.
func (in ToolReadInput) relative(p string) string {
	rel := relToRoot(in.Root, in.Inv.Dir, p)
	if rel == "" && in.ProjectRoot != "" && filepath.IsAbs(filepath.FromSlash(p)) {
		return relToRoot(in.ProjectRoot, in.Inv.Dir, p)
	}
	return rel
}

// relToRoot turns a path a tool printed into a slash path under the root, or "" when it lies outside.
func relToRoot(root, dir, p string) string {
	p = filepath.ToSlash(p)
	if filepath.IsAbs(filepath.FromSlash(p)) {
		abs := filepath.FromSlash(p)
		rel, err := filepath.Rel(root, abs)
		if err != nil || !filepath.IsLocal(rel) {
			// A tool may print /var/... for a root resolved to /private/var/...
			// (or the reverse): compare the real paths before giving up.
			realRoot, e1 := filepath.EvalSymlinks(root)
			realAbs, e2 := filepath.EvalSymlinks(abs)
			if e1 != nil || e2 != nil {
				return ""
			}
			if rel, err = filepath.Rel(realRoot, realAbs); err != nil || !filepath.IsLocal(rel) {
				return ""
			}
		}
		return filepath.ToSlash(rel)
	}
	p = strings.TrimPrefix(p, "./")
	if dir != "" {
		p = path.Join(dir, p)
	}
	return path.Clean(p)
}

func newToolFinding(tool, rule, severity, file string, line int, message string) ToolFinding {
	loc := file
	if line > 0 {
		loc = fmt.Sprintf("%s:%d", file, line)
	}
	return ToolFinding{ID: tool + ":" + rule + ":" + loc, Severity: NormalizeSeverity(severity), Title: rule, Message: message, Location: loc}
}
