package ladder

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/state"
)

// Expensive are the default patterns of commands that compile or run suites.
var Expensive = []string{
	`\bcargo\s+(build|test|check|clippy|run|nextest)\b`,
	`\b(npm|pnpm|yarn|bun)\s+(run\s+)?(build|test|typecheck|lint|e2e)\b`,
	`\bnpx\s+(tsc|jest|vitest|playwright|cypress)\b`,
	`(^|[;&|]\s*|\s)(pytest|tox|nox)\b|\bpython3?\s+-m\s+pytest\b`,
	`\b(mvn|gradle|gradlew|bazel|buck2?|xcodebuild|dotnet\s+(build|test))\b`,
	`\bswift\s+(build|test)\b`,
	`\bdocker\s+(build|compose\s+build)\b`,
	`\bmake\b`,
}

var codeExt = regexp.MustCompile(`(?i)\.(py|pyi|js|jsx|ts|tsx|mjs|cjs|go|rs|java|kt|kts|swift|rb|php|cs|c|cc|cpp|h|hpp|m|mm|scala|sql|sh|bash|zsh|vue|svelte|dart|ex|exs|erl|hs|ml|clj|lua|r|jl|tf|proto|graphql|json|ya?ml|toml|ini|cfg|gradle|cmake|mk)$|(^|/)(Makefile|Dockerfile|Justfile)$`)

// DefaultCritical are the glob patterns that force depth 3.
var DefaultCritical = []string{
	"**/migrations/**", "**/auth/**", "**/signing/**", "**/entitlements/**", "**/*.entitlements",
	"**/payments/**", "**/billing/**",
}

var manifests = []string{"Cargo.toml", "package.json", "pyproject.toml", "Package.swift", "go.mod", "Gemfile"}

var (
	depLines = []*regexp.Regexp{
		regexp.MustCompile(`^\+\s*([A-Za-z0-9_\-]+)\s*=\s*["{]`),
		regexp.MustCompile(`^\+\s*"(@?[A-Za-z0-9_\-/.]+)"\s*:\s*"[\^~<>=*0-9a-zA-Z.\-:/ ]+"`),
		regexp.MustCompile(`^\+\s*(\.package\(.*)$`),
		regexp.MustCompile(`^\+\s*([a-z0-9.\-/]+)\s+v[0-9]`),
	}
	removedDep   = regexp.MustCompile(`^-\s*"?([A-Za-z0-9_@\-/.]+)"?\s*[=:\s]`)
	requirement  = regexp.MustCompile(`^\+([A-Za-z0-9_.\-]+)\s*[=<>~]`)
	requirements = regexp.MustCompile(`^requirements[^/]*\.txt$`)
)

// IsManaged reports whether the ladder runs in managed mode.
func IsManaged(cfg map[string]any) bool { return GString(cfg, "ladder.mode", "local") == "managed" }

func readJSONObject(path string) map[string]any {
	raw, err := os.ReadFile(path)
	if err != nil {
		return map[string]any{}
	}
	v, err := state.DecodeJSON(string(raw))
	if err != nil {
		return map[string]any{}
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// UserConfigPath is ~/.legion/config.json.
func UserConfigPath(env Env) string { return filepath.Join(env.Home(), ".legion", "config.json") }

// RepoConfig reads <proj>/.legion/config.json (an empty object when absent).
func RepoConfig(proj string) map[string]any {
	return readJSONObject(filepath.Join(proj, StateDir, "config.json"))
}

// LadderConfigured reports whether a user or repository config sets a ladder.
func LadderConfigured(env Env, proj string) bool {
	for _, data := range []map[string]any{RepoConfig(proj), readJSONObject(UserConfigPath(env))} {
		if m, ok := data["ladder"].(map[string]any); ok && len(m) > 0 {
			return true
		}
	}
	return false
}

// RepoSetsLocal reports whether the repository config itself selects local mode.
func RepoSetsLocal(proj string) bool {
	mode, _ := G(RepoConfig(proj), "ladder.mode", nil).(string)
	return mode == "local"
}

// IsExpensive reports whether cmd matches an expensive-command pattern.
func IsExpensive(cfg map[string]any, cmd string) bool {
	pats, ok := state.AsStrings(G(cfg, "budget.expensive", nil))
	if !ok || len(pats) == 0 {
		pats = Expensive
	}
	for _, pat := range pats {
		rx, err := regexp.Compile(pat)
		if err != nil {
			continue
		}
		if rx.MatchString(cmd) {
			return true
		}
	}
	return false
}

// CanStart reports whether the entry may run here; why names the refusal.
func CanStart(cfg map[string]any, proj string, e Entry) (ok bool, why string) {
	heavy := e.Compiles || IsExpensive(cfg, e.Cmd)
	if IsManaged(cfg) {
		if heavy {
			return false, "managed-no-compile"
		}
		return true, ""
	}
	if heavy && !RepoSetsLocal(proj) {
		return false, "local-not-enabled"
	}
	return true, ""
}

// SourceOf is where a rung's result comes from.
func SourceOf(cfg map[string]any, rung string) string {
	if rung == "R1" {
		return "seam"
	}
	if rung == "R0" {
		if GString(cfg, "ladder.R0.source", "commands") == "verdict" {
			return "verdict"
		}
		return "command"
	}
	src := GString(cfg, "ladder."+rung+".source", "commands")
	if rung == "R3" && GString(cfg, "push.qualification", "local") == "ci" && truthy(G(cfg, "ladder.R3.ci_cmd", nil)) {
		return "ci"
	}
	if src == "receipt" {
		return "receipt"
	}
	return "command"
}

// StatusText renders "verified@R2, R3 not run".
func StatusText(highest int, missing []string) string {
	head := "unverified"
	if highest >= 0 {
		head = fmt.Sprintf("verified@R%d", highest)
	}
	if len(missing) > 0 {
		head += ", " + strings.Join(missing, " ") + " not run"
	}
	return head
}

// HighestRung is the index of the highest passing rung, or -1.
func HighestRung(rungs RungSet) int {
	top := -1
	for i, name := range Rungs {
		if rungs[name].Result == "pass" {
			top = i
		}
	}
	return top
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// MissingRungs lists required rungs that are not-run or pending.
func MissingRungs(required []string, rungs RungSet) []string {
	var out []string
	for _, n := range Rungs {
		if contains(required, n) && (rungs[n].Result == "not-run" || rungs[n].Result == "pending") {
			out = append(out, n)
		}
	}
	return out
}

// Outcome decides the lifecycle target for the required rungs.
func Outcome(required []string, rungs RungSet) (target, why string) {
	var failed []string
	for _, n := range Rungs {
		if contains(required, n) && rungs[n].Result == "fail" {
			failed = append(failed, n)
		}
	}
	if len(failed) > 0 {
		return "failed", "required rung failed: " + strings.Join(failed, " ")
	}
	var other []string
	for _, n := range Rungs {
		r := rungs[n]
		if contains(required, n) && r.Result == "not-run" && (r.Reason == nil || *r.Reason != "no-receipt") {
			other = append(other, fmt.Sprintf("%s (%s)", n, r.ReasonText()))
		}
	}
	if len(other) > 0 {
		return "active", "required rung not run: " + strings.Join(other, ", ")
	}
	var waiting []string
	for _, n := range Rungs {
		if contains(required, n) && (rungs[n].Result == "pending" || rungs[n].Result == "not-run") {
			waiting = append(waiting, n)
		}
	}
	if len(waiting) > 0 {
		return "awaiting-run", "waiting on a broker run: " + strings.Join(waiting, " ")
	}
	all := true
	for _, n := range required {
		if rungs[n].Result != "pass" {
			all = false
		}
	}
	if all {
		return "verified", "every required rung passed"
	}
	return "active", "required rung has no passing result"
}

// RecordIssuer is the issuer of the highest passing rung ("self" when none).
func RecordIssuer(rungs RungSet) (string, bool) {
	top := HighestRung(rungs)
	if top < 0 {
		return "self", false
	}
	r := rungs[Rungs[top]]
	return r.Issuer, r.IssuerVerified
}

func isCode(path string, ignore []string) bool {
	return !Ignored(path, ignore) && codeExt.MatchString(path)
}

func baseName(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}

func newDependency(env Env, proj string, paths []string, base string) bool {
	for _, path := range paths {
		name := baseName(path)
		if !contains(manifests, name) && !requirements.MatchString(name) {
			continue
		}
		diff := ""
		if base != "" {
			diff = env.Git(proj, "diff", "-U0", base, "--", path)
		}
		added, removed := map[string]bool{}, map[string]bool{}
		for _, line := range strings.Split(diff, "\n") {
			switch {
			case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
				if m := removedDep.FindStringSubmatch(line); m != nil {
					removed[m[1]] = true
				}
			case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
				matched := false
				for _, rx := range depLines {
					if m := rx.FindStringSubmatch(line); m != nil {
						added[m[1]] = true
						matched = true
						break
					}
				}
				if !matched && strings.HasPrefix(name, "requirements") {
					if m := requirement.FindStringSubmatch(line); m != nil {
						added[m[1]] = true
					}
				}
			}
		}
		for k := range added {
			if !removed[k] {
				return true
			}
		}
	}
	return false
}

// DiffFacts gathers the facts of the change since base (merge-base when "").
func DiffFacts(env Env, proj string, cfg map[string]any, tree, base string) Facts {
	if base == "" {
		base = env.MergeBase(proj)
	}
	paths := env.ChangedPaths(proj, base)
	aff := env.Affected(paths, tree, proj)
	facts := Facts{
		Paths: paths, ChangedLines: env.ChangedLines(proj, base), Affected: aff,
		NewDependency: newDependency(env, proj, paths, base),
	}
	if status, _ := aff["status"].(string); status == "ok" {
		facts.Packages, _ = state.AsStrings(aff["packages"])
	}
	return facts
}

func fallbackDepth(facts Facts, cfg map[string]any) int {
	ignore := IgnoreList(cfg)
	var paths []string
	for _, p := range facts.Paths {
		if !Ignored(p, ignore) {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return 0
	}
	critical, ok := state.AsStrings(G(cfg, "depth.critical_paths", nil))
	if !ok || len(critical) == 0 {
		critical = DefaultCritical
	}
	for _, p := range paths {
		for _, c := range critical {
			if GlobMatch(p, c) {
				return 3
			}
		}
	}
	if len(facts.Packages) >= 3 {
		return 3
	}
	if len(facts.Packages) >= 2 || facts.NewDependency || facts.PublicAPI {
		return 2
	}
	code := 0
	for _, p := range paths {
		if isCode(p, ignore) {
			code++
		}
	}
	if len(paths) <= 1 && facts.ChangedLines <= 19 && code == 0 {
		return 0
	}
	return 1
}

// DepthOf classifies the change depth 0..3, never below the task's depth.
func DepthOf(env Env, cfg map[string]any, facts Facts, taskDepth int) int {
	depth, ok := 0, false
	ignore := IgnoreList(cfg)
	var kept []string
	for _, p := range facts.Paths {
		if !Ignored(p, ignore) {
			kept = append(kept, p)
		}
	}
	if d, found := env.DepthFromDiff(kept, facts.ChangedLines, facts.Packages, facts.NewDependency, facts.PublicAPI, cfg); found && d >= 0 && d <= 3 {
		depth, ok = d, true
	}
	if !ok {
		depth = fallbackDepth(facts, cfg)
	}
	if taskDepth > depth {
		depth = taskDepth
	}
	return depth
}

// LocalCommands lists the configured (or detected) commands plus the
// criteria that carry a command.
func LocalCommands(cfg map[string]any, proj string, criteria []map[string]any) []Entry {
	_, entries := DetectEntries(proj, cfg)
	return append(entries, CriteriaEntries(criteria)...)
}

// Applicability says which rungs have something to run or read.
func Applicability(cfg map[string]any, entries []Entry, diag map[string]any) map[string]bool {
	app := map[string]bool{}
	for i, name := range Rungs {
		has := false
		for _, e := range entries {
			if e.Rung == i {
				has = true
			}
		}
		src := SourceOf(cfg, name)
		switch {
		case name == "R1":
			status, _ := diag["status"].(string)
			app[name] = has || (diag != nil && status == "ok")
		case src == "verdict" || src == "receipt" || src == "ci":
			app[name] = true
		default:
			app[name] = has
		}
	}
	return app
}

// CompletionRungs are the rungs completion needs at a depth.
func CompletionRungs(depth int) []string {
	switch {
	case depth <= 0:
		return []string{"R0"}
	case depth == 1:
		return []string{"R0", "R1", "R2"}
	}
	return append([]string(nil), Rungs...)
}

// RequiredRungs are the rungs a context requires at a depth.
func RequiredRungs(depth int, cfg map[string]any, context string, app map[string]bool, legacy bool) []string {
	policy := GString(cfg, "push.policy", "by_depth")
	qual := GString(cfg, "push.qualification", "local")
	if legacy {
		if app["R0"] {
			return []string{"R0"}
		}
		return []string{}
	}
	if context == "commit" {
		if !IsManaged(cfg) && app["R0"] {
			return []string{"R0"}
		}
		return []string{}
	}
	want := map[string]bool{}
	for _, n := range CompletionRungs(depth) {
		want[n] = true
	}
	strict := depth >= 2 || policy == "r3"
	forced := map[string]bool{}
	switch context {
	case "push":
		if qual == "ci" {
			if strict {
				want = map[string]bool{"R0": true}
			}
		} else {
			if depth >= 2 {
				want = map[string]bool{"R3": true}
			}
			if policy == "r3" {
				want["R3"] = true
				forced = map[string]bool{"R3": true}
			}
		}
	case "delivery":
		if strict {
			want = map[string]bool{"R3": true}
		}
		if policy == "r3" {
			forced = map[string]bool{"R3": true}
		}
	}
	out := []string{}
	for _, n := range Rungs {
		if want[n] && (app[n] || forced[n]) {
			out = append(out, n)
		}
	}
	return out
}

// NeedVerified reports whether the context needs broker-verified issuers.
func NeedVerified(depth int, context string) bool {
	return (context == "push" || context == "delivery") && depth >= 3
}

// RunKind maps a rung command to the kind recorded for its broker run.
func RunKind(cmd string) string {
	if cmd == "" {
		return ""
	}
	if runKindGatePackage.MatchString(cmd) {
		return "gate:package"
	}
	if m := runKindGate.FindStringSubmatch(cmd); m != nil {
		return "gate:" + m[1]
	}
	if m := runKindCargo.FindStringSubmatch(cmd); m != nil {
		return "cargo:" + m[1]
	}
	if m := runKindAdapter.FindStringSubmatch(cmd); m != nil {
		return "adapter:" + m[1]
	}
	if m := runKindBatch.FindStringSubmatch(cmd); m != nil {
		return "batch:" + m[1]
	}
	if runKindCI.MatchString(cmd) {
		return "ci"
	}
	return ""
}

var (
	runKindGatePackage = regexp.MustCompile(`\bgate\s+build\b.*?--to[ =]package\b`)
	runKindGate        = regexp.MustCompile(`\bgate\s+(build|ci|remote)\b`)
	runKindCargo       = regexp.MustCompile(`\brustright\s+cargo\s+(\S+)`)
	runKindAdapter     = regexp.MustCompile(`\brustright\s+adapter\s+(\S+)`)
	runKindBatch       = regexp.MustCompile(`\brun-batch\.sh\s+(\S+)`)
	runKindCI          = regexp.MustCompile(`\bgh\s+(workflow\s+run|run\s+rerun)\b`)
)

// sortedKeys returns the keys of a string set in order.
func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// jsonObject decodes text into an object.
func jsonObject(text string) (map[string]any, bool) {
	v, err := state.DecodeJSON(text)
	if err != nil {
		return nil, false
	}
	m, ok := v.(map[string]any)
	return m, ok
}
