package audit

import (
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// fixturePathRe matches a path inside a test-fixture folder; testCodePathRe also matches test source.
var (
	// testdata and __fixtures__ mean one thing. The other names can also be a product's own package, so they count only
	// at the top level or under a folder that holds tests, benchmarks or evaluations.
	fixturePathRe  = regexp.MustCompile(`(?:^|/)(?:testdata|__fixtures__)/|^fixtures?/|(?:^|/)(?:tests?|__tests__|testing|specs?|e2e|qa|bench|benches|benchmarks?|evals?)/(?:.*/)?(?:fixtures?|corpora|corpus)/`)
	testCodePathRe = regexp.MustCompile(`(?:^|/)(?:tests?|__tests__)/|(?:_test|\.test|\.spec|(?:^|[-_/.])fixtures?)\.[A-Za-z0-9]+(?::\d+)?$`)
)

// fixturePath reports a file kept only as test input. A manifest there describes a sample, not a project of this
// repository: nobody installs, builds or ships it.
func fixturePath(p string) bool { return fixturePathRe.MatchString(filepath.ToSlash(p)) }

// secretChecks keep their severity everywhere: a real key leaks from a test file as well as from shipped code.
// A planted value is acknowledged in .gitleaksignore instead.
var secretChecks = []string{"secrets.current-history", "legacy.security.secrets", "security.credentials"}

// capTestFinding lowers a blocking finding in a fixture or test file to medium and says so in its message.
func capTestFinding(f ToolFinding) ToolFinding {
	loc := filepath.ToSlash(f.Location)
	if !blocksVerdict(f.Severity) || slices.Contains(secretChecks, f.Check) || !fixturePath(loc) && !testCodePathRe.MatchString(loc) {
		return f
	}
	f.Message = strings.TrimSpace(f.Message + " (rated " + f.Severity + " by the check; medium here because it is in test code or a fixture)")
	f.Severity = "medium"
	return f
}

// A metadata-only package (for example a skill catalogue with just a name and
// version) owns no dependency graph. An unreadable manifest stays in scope.
func (in toolPlanInput) dependencyDirs() []string {
	var dirs []string
	for _, dir := range in.dirsHolding("package.json") {
		raw, ok := in.text(path.Join(dir, "package.json"))
		var pkg map[string]json.RawMessage
		skip := ok && json.Unmarshal([]byte(raw), &pkg) == nil && pkg != nil && !in.Has[path.Join(dir, "pnpm-lock.yaml")] && !in.Has[path.Join(dir, "package-lock.json")] && !in.Has[path.Join(dir, "yarn.lock")]
		for _, k := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies", "bundledDependencies", "bundleDependencies", "workspaces"} {
			if x, present := pkg[k]; present {
				var entries map[string]json.RawMessage
				if json.Unmarshal(x, &entries) != nil || entries == nil || len(entries) > 0 {
					skip = false
				}
			}
		}
		if !skip {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// shipsDependencies reports whether a package installs anything for its users. An unreadable manifest counts as yes.
func (in toolPlanInput) shipsDependencies(dir string) bool {
	raw, ok := in.text(path.Join(dir, "package.json"))
	var pkg map[string]json.RawMessage
	if !ok || json.Unmarshal([]byte(raw), &pkg) != nil {
		return true
	}
	for _, k := range []string{"dependencies", "optionalDependencies", "peerDependencies", "bundledDependencies", "bundleDependencies", "workspaces"} {
		if x := strings.Join(strings.Fields(string(pkg[k])), ""); x != "" && x != "{}" && x != "[]" && x != "null" {
			return true
		}
	}
	return false
}

// Run each TypeScript project with its own compiler settings. Listing the
// compiler inputs lets the reader distinguish exclusion from a clean result.
func planTypescript(in toolPlanInput) ([]ToolInvocation, []string) {
	owners := map[string][]string{}
	var orphan []string
	for _, p := range in.withExt(".ts", ".tsx", ".mts", ".cts") {
		dir := path.Dir(p)
		for {
			if in.Has[path.Join(dir, "tsconfig.json")] {
				if dir == "." {
					dir = ""
				}
				owners[dir] = append(owners[dir], p)
				break
			}
			if dir == "." {
				orphan = append(orphan, p)
				break
			}
			dir = path.Dir(dir)
		}
	}
	var dirs []string
	for d := range owners {
		dirs = append(dirs, d)
	}
	slices.Sort(dirs)
	dirs, gaps := capDirs(dirs)
	var invs []ToolInvocation
	for _, d := range dirs {
		args := []string{"--noEmit", "--pretty", "false", "--listFiles", "--incremental", "--tsBuildInfoFile", toolOutDir + "/check.tsbuildinfo", "-p", "."}
		invs = append(invs, ToolInvocation{Dir: d, Args: args, Expected: owners[d], OKExits: []int{0, 1, 2}})
	}
	if len(orphan) > 0 {
		args := []string{"--noEmit", "--pretty", "false", "--skipLibCheck", "--strict", "--jsx", "react-jsx"}
		more, missing := withFiles(args, orphan, 0, 1, 2)
		invs = append(invs, more...)
		gaps = append(gaps, missing...)
	}
	return invs, gaps
}

func missingTSInputs(in ToolReadInput) []string {
	seen := map[string]bool{}
	for _, line := range strings.Split(string(in.Stdout), "\n") {
		p := strings.TrimSpace(line)
		if p != "" && !strings.Contains(p, "node_modules") && !strings.Contains(p, "error TS") {
			seen[in.relative(p)] = true
		}
	}
	var missing []string
	for _, p := range in.Inv.Expected {
		if !seen[p] {
			missing = append(missing, p)
		}
	}
	return missing
}

func typescriptCoverage(in ToolReadInput, findings []ToolFinding) ([]ToolFinding, []string) {
	if len(in.Inv.Expected) == 0 {
		return findings, nil
	}
	var gaps []string
	if missing := missingTSInputs(in); len(missing) > 0 {
		gaps = append(gaps, fmt.Sprintf("tsc-unexamined-files:%d/%d:%s", len(missing), len(in.Inv.Expected), in.Inv.Dir))
	}
	for _, f := range findings {
		if slices.Contains([]string{"TS2307", "TS2688", "TS2792", "TS2875", "TS7016"}, f.Title) {
			gaps = append(gaps, "tsc-dependencies-unresolved:"+in.Inv.Dir)
			break
		}
	}
	return findings, gaps
}

// An application may exclude tooling such as vite.config.ts. Check the
// omitted files separately with the same compiler settings, then verify the
// compiler's second list. The original tsconfig and build info stay untouched.
func extraTSProject(in ToolReadInput, missing []string) ToolInvocation {
	dir := filepath.Join(in.Root, filepath.FromSlash(in.Inv.Dir))
	paths := make([]string, len(missing))
	for i, p := range missing {
		paths[i] = filepath.Join(in.Root, filepath.FromSlash(p))
	}
	config := map[string]any{"extends": filepath.Join(dir, "tsconfig.json"), "include": []string{}, "exclude": []string{}, "files": paths,
		"compilerOptions": map[string]any{"typeRoots": []string{filepath.Join(dir, "node_modules", "@types"), filepath.Join(in.Root, "node_modules", "@types")}}}
	raw, _ := json.Marshal(config)
	out := in.Inv
	out.Expected = missing
	out.Args = slices.Clone(in.Inv.Args)
	out.Args[len(out.Args)-1] = toolRulesFile
	out.Rules = string(raw)
	out.RuleName = "tsconfig.json"
	return out
}

// Never ask pip to resolve a range or follow a project-supplied include, URL,
// local path or index directive. A range is not an installed version.
func planPipAudit(in toolPlanInput) ([]ToolInvocation, []string) {
	var out []ToolInvocation
	var gaps []string
	for _, p := range in.named(func(p string) bool {
		base := path.Base(p)
		return strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt")
	}) {
		text, ok := in.text(p)
		if !ok {
			gaps = append(gaps, "python-requirements-unreadable:"+p)
			continue
		}
		pins, err := ParsePythonRequirementPins(text)
		if err != nil || len(pins) == 0 {
			gaps = append(gaps, "python-exact-pins-required:"+p)
			continue
		}
		var expected []string
		for pkg, v := range pins {
			expected = append(expected, pkg+"=="+v)
		}
		slices.Sort(expected)
		out = append(out, ToolInvocation{Args: []string{"--requirement", p, "--no-deps", "--disable-pip", "--format", "json", "--progress-spinner", "off"}, Expected: expected, OKExits: []int{0, 1}})
	}
	return out, gaps
}
