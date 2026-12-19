package audit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	toolRunTimeout  = 3 * time.Minute
	toolOutputLimit = 16 << 20
	toolArgvLimit   = 100 << 10
	toolDirLimit    = 20
	toolOutDir      = "{out}"
)

// ToolInvocation is one run of a tool: a fixed argument list plus the frozen files it is given.
type ToolInvocation struct {
	Exe     string
	Dir     string
	Args    []string
	Files   []string
	Output  string
	OKExits []int
}

// ToolReadInput is what a reader gets from one finished invocation.
type ToolReadInput struct {
	Root   string
	Inv    ToolInvocation
	Exit   int
	Stdout []byte
	Stderr []byte
	File   []byte
}

type toolPlanInput struct {
	Root  string
	Paths []string
	Has   map[string]bool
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
	Plan        func(toolPlanInput) ([]ToolInvocation, []string)
	Read        func(ToolReadInput) ([]ToolFinding, error)
}

// ToolOutcome is what the tool table settled for one check.
type ToolOutcome struct {
	Check    string
	Active   bool
	Held     bool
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
}

// ToolTableResult is everything the table produced, ready for facts.json and the run folder.
type ToolTableResult struct {
	Outcomes map[string]ToolOutcome
	Records  []ToolRecord
	Outputs  map[string][]byte
}

// GoToolChecks are table rows with no registry check: the Go analyzers the gate does not run.
var GoToolChecks = []string{"go.staticcheck", "go.govulncheck"}

var toolHeld = map[string]string{
	"legacy.security.sast":        "semgrep needs a pinned local rule set and the audit fetches no mutable rules; held until step 4 pins one",
	"legacy.security.rust-unsafe": "cargo-geiger compiles the crate and the audit never builds; held",
}

// HeldTools returns the checks the table names but holds back, with the reason.
func HeldTools() map[string]string {
	out := make(map[string]string, len(toolHeld))
	for k, v := range toolHeld {
		out[k] = v
	}
	return out
}

// ToolTableInstalls lists every tool the table can run with its install command, in table order.
func ToolTableInstalls() [][2]string {
	var out [][2]string
	seen := map[string]bool{}
	for _, spec := range toolTable() {
		if !seen[spec.Name] {
			seen[spec.Name] = true
			out = append(out, [2]string{spec.Name, spec.Install})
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

func (in toolPlanInput) dirsHolding(names ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range in.Paths {
		if !slices.Contains(names, path.Base(p)) {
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
	return strings.HasPrefix(p, ".github/workflows/") && (ext == ".yml" || ext == ".yaml")
}

// toolTable is the one table of audit-only scanners. Every argument list is fixed, read only and given the frozen files.
func toolTable() []ToolSpec {
	nodeInstall := "install Node.js (brew install node); a pnpm lockfile needs pnpm (npm install --global pnpm)"
	return []ToolSpec{
		{Check: "legacy.security.secrets", Name: "gitleaks", Install: "brew install gitleaks (or: go install github.com/zricethezav/gitleaks/v8@latest)", VersionArgs: []string{"version"},
			Plan: func(toolPlanInput) ([]ToolInvocation, []string) {
				return []ToolInvocation{{Args: []string{"dir", "--no-banner", "--no-color", "--redact", "--log-level", "error", "--report-format", "json", "--report-path", "-", "."}, OKExits: []int{0, 1}}}, nil
			}, Read: readGitleaks},
		{Check: "legacy.quality.duplication", MaxSeverity: "low", Name: "jscpd", Install: "npm install --global jscpd", NoInput: "jscpd has no source file in the types it reads",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				if len(in.withExt(".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".py", ".go", ".rs", ".java", ".kt", ".swift", ".c", ".cc", ".cpp", ".h", ".cs", ".rb", ".php")) == 0 {
					return nil, nil
				}
				return []ToolInvocation{{Args: []string{"--silent", "--reporters", "json", "--output", toolOutDir, "--gitignore", "--ignore", "**/node_modules/**,**/.audit/**", "."}, Output: "jscpd-report.json", OKExits: []int{0}}}, nil
			}, Read: readJscpd},
		{Check: "legacy.quality.dead-code", MaxSeverity: "low", Name: "knip", Install: "npm install --global knip", NoInput: "knip reads a package.json directory and none was frozen",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				dirs, gaps := capDirs(in.dirsHolding("package.json"))
				var out []ToolInvocation
				for _, d := range dirs {
					out = append(out, ToolInvocation{Dir: d, Args: []string{"--reporter", "json", "--no-progress", "--no-config-hints"}, OKExits: []int{0, 1}})
				}
				return out, gaps
			}, Read: readKnip},
		{Check: "legacy.quality.types", Name: "tsc", MaxSeverity: "medium", Install: "npm install --global typescript", NoInput: "no TypeScript file",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				files := in.withExt(".ts", ".tsx", ".mts", ".cts")
				if in.Has["tsconfig.json"] {
					if len(files) == 0 {
						return nil, nil
					}
					return []ToolInvocation{{Args: []string{"--noEmit", "--pretty", "false", "-p", "."}, OKExits: []int{0, 1, 2}}}, nil
				}
				return withFiles([]string{"--noEmit", "--pretty", "false", "--skipLibCheck", "--strict"}, files, 0, 1, 2)
			}, Read: readTsc},
		{Check: "legacy.quality.types", Name: "mypy", MaxSeverity: "medium", Install: "pipx install mypy (or: pip install mypy)", NoInput: "no Python file",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				return withFiles([]string{"--config-file=", "--no-color-output", "--show-column-numbers", "--show-error-codes", "--ignore-missing-imports", "--no-incremental", "--cache-dir=" + nullDevice()}, in.withExt(".py"), 0, 1)
			}, Read: readMypy},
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
				dirs, gaps := capDirs(in.dirsHolding("package.json"))
				var out []ToolInvocation
				for _, d := range dirs {
					if info, err := os.Stat(filepath.Join(in.Root, filepath.FromSlash(d), "node_modules")); err != nil || !info.IsDir() {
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
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				var out []ToolInvocation
				for _, p := range in.named(func(p string) bool {
					base := path.Base(p)
					return strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt")
				}) {
					out = append(out, ToolInvocation{Args: []string{"--requirement", p, "--no-deps", "--disable-pip", "--format", "json", "--progress-spinner", "off"}, OKExits: []int{0, 1}})
				}
				return out, nil
			}, Read: readPipAudit},
		{Check: "legacy.security.rust-advisories", Name: "cargo-audit", Install: "cargo install cargo-audit --locked (or: brew install cargo-audit)", NoInput: "no Cargo.lock",
			Plan: cargoPlan([]string{"audit", "--json", "--file", "Cargo.lock"}, []int{0, 1}, "Cargo.lock"), Read: readCargoAudit},
		{Check: "legacy.security.rust-policy", MaxSeverity: "medium", Name: "cargo-deny", Install: "cargo install cargo-deny --locked (or: brew install cargo-deny)", NoInput: "no root Cargo.toml",
			Plan: func(in toolPlanInput) ([]ToolInvocation, []string) {
				if !in.Has["Cargo.toml"] {
					return nil, nil
				}
				return []ToolInvocation{{Args: []string{"--format", "json", "check"}, Output: "stderr", OKExits: []int{0, 1}}}, nil
			}, Read: readCargoDeny},
		{Check: "legacy.quality.rust-unused-deps", MaxSeverity: "low", Name: "cargo-machete", Install: "cargo install cargo-machete --locked (or: brew install cargo-machete)", NoInput: "no Cargo.toml",
			Plan: cargoPlan([]string{"."}, []int{0, 1}, "Cargo.toml"), Read: readCargoMachete},
		{Check: "legacy.stack.rust-outdated", MaxSeverity: "low", Name: "cargo-outdated", Install: "cargo install cargo-outdated --locked", NoInput: "no Cargo.lock",
			Plan: cargoPlan([]string{"outdated", "--format", "json", "--root-deps-only"}, []int{0}, "Cargo.lock"), Read: readCargoOutdated},
		{Check: "go.staticcheck", MaxSeverity: "medium", Name: "staticcheck", Install: "go install honnef.co/go/tools/cmd/staticcheck@latest (or: brew install staticcheck)", VersionArgs: []string{"-version"},
			Plan: goPlan([]string{"-f", "json", "./..."}, []int{0, 1}), Read: readStaticcheck},
		{Check: "go.govulncheck", Name: "govulncheck", Install: "go install golang.org/x/vuln/cmd/govulncheck@latest", VersionArgs: []string{"-version"},
			Plan: goPlan([]string{"-format", "json", "./..."}, []int{0}), Read: readGovulncheck},
	}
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
	dirs, gaps := capDirs(in.dirsHolding("package.json"))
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
	in := toolPlanInput{Root: root, Has: map[string]bool{}}
	frozen := map[string]bool{}
	for _, f := range files.Files {
		in.Paths = append(in.Paths, f.Path)
		in.Has[f.Path] = true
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
	for i, spec := range specs {
		wg.Add(1)
		go func() {
			defer wg.Done()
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
		} else if spec.NoInput != "" {
			noInput[spec.Check] = append(noInput[spec.Check], spec.NoInput)
		}
		out.Outcomes[spec.Check] = o
		out.Records = append(out.Records, r.records...)
		for name, raw := range r.outputs {
			out.Outputs[name] = raw
		}
	}
	for check, o := range out.Outcomes {
		sort.Strings(o.Gaps)
		o.Gaps = slices.Compact(o.Gaps)
		o.Close = strings.Join(closes[check], "; ")
		if !o.Active {
			o.Gaps = []string{GapNoToolInput}
			o.Reason = "the table's tool has nothing to read here: " + strings.Join(noInput[check], "; ")
		}
		sort.SliceStable(o.Findings, func(i, j int) bool { return o.Findings[i].ID < o.Findings[j].ID })
		out.Outcomes[check] = o
	}
	for check, reason := range toolHeld {
		if opt.Applicable[check] {
			out.Outcomes[check] = ToolOutcome{Check: check, Held: true, Active: true, Gaps: []string{GapToolHeld}, Reason: reason}
		}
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
	invs, planGaps := spec.Plan(in)
	if len(invs) == 0 && len(planGaps) == 0 {
		return res
	}
	res.active = true
	res.gaps = append(res.gaps, planGaps...)
	type resolved struct {
		path, version string
		err           error
	}
	exes := map[string]*resolved{}
	seen := map[string]bool{}
	for n, inv := range invs {
		exe := inv.Exe
		if exe == "" {
			exe = spec.Name
		}
		command := append([]string{exe}, inv.Args...)
		if len(inv.Files) > 0 {
			command = append(command, fmt.Sprintf("<%d files>", len(inv.Files)))
		}
		record := ToolRecord{Check: spec.Check, Name: exe, Command: command}
		r := exes[exe]
		if r == nil {
			r = &resolved{}
			exes[exe] = r
			r.path, r.err = resolveTool(root, exe)
			if r.err == nil {
				versionArgs := spec.VersionArgs
				if len(versionArgs) == 0 {
					versionArgs = []string{"--version"}
				}
				if q := QualifyTool(ctx, exe, r.path, versionArgs, 5*time.Second); q.Version != nil {
					r.version = *q.Version
				}
			}
		}
		record.Version = r.version
		if r.err != nil {
			record.Status = "missing-executable"
			res.records = append(res.records, record)
			if !seen[exe] {
				seen[exe] = true
				res.gaps = append(res.gaps, exe+"-tool-unavailable")
				res.close = spec.Install
			}
			continue
		}
		raw, input, runErr := invokeTool(ctx, root, r.path, inv)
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
			res.reason = truncateReason(firstLine(input.Stderr))
			continue
		}
		found, err := spec.Read(input)
		if err != nil {
			res.gaps = append(res.gaps, exe+"-output-unreadable")
			res.reason = truncateReason(err.Error())
			continue
		}
		for _, f := range found {
			f.Check = spec.Check
			f.Severity = CapSeverity(f.Severity, spec.MaxSeverity)
			if p := locationPath(f.Location); p != "" && !frozen[p] {
				continue
			}
			res.findings = append(res.findings, f)
		}
	}
	res.findings = uniqueFindingIDs(res.findings)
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
	seen := map[string]int{}
	for i := range in {
		seen[in[i].ID]++
		if n := seen[in[i].ID]; n > 1 {
			in[i].ID = fmt.Sprintf("%s#%d", in[i].ID, n)
		}
	}
	return in
}

func resolveTool(root, exe string) (string, error) {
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
	if !outsideCustodyRun(root, p) {
		return "", errors.New("the tool is inside the audited folder")
	}
	return p, nil
}

type toolRunError struct{ code, detail string }

func invokeTool(ctx context.Context, root, bin string, inv ToolInvocation) ([]byte, ToolReadInput, *toolRunError) {
	in := ToolReadInput{Root: root, Inv: inv}
	args := append([]string(nil), inv.Args...)
	var outDir string
	for i, a := range args {
		if a == toolOutDir {
			dir, err := os.MkdirTemp("", "legion-tool-")
			if err != nil {
				return nil, in, &toolRunError{"failed-to-run", err.Error()}
			}
			defer os.RemoveAll(dir)
			outDir = dir
			args[i] = dir
		}
	}
	args = append(args, inv.Files...)
	runCtx, cancel := context.WithTimeout(ctx, toolRunTimeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.Dir = filepath.Join(root, filepath.FromSlash(inv.Dir))
	cmd.Env = append(os.Environ(), "CI=1", "NO_COLOR=1", "NPM_CONFIG_IGNORE_SCRIPTS=true", "NPM_CONFIG_UPDATE_NOTIFIER=false", "NPM_CONFIG_FUND=false")
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &boundedBuffer{buf: &stdout, limit: toolOutputLimit}
	cmd.Stderr = &boundedBuffer{buf: &stderr, limit: toolOutputLimit}
	err := cmd.Run()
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
		file, ferr := os.ReadFile(filepath.Join(outDir, inv.Output))
		if ferr != nil {
			in.File = nil
			raw = nil
		} else {
			in.File, raw = file, file
		}
	}
	return raw, in, nil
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
