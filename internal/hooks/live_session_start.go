package hooks

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// sessionRules is session_start.RULES, injected at every session start.
var sessionRules = []string{
	"Smallest diff that solves it; delete before adding; no drive-by edits, new dependencies or abstraction layers the task does not need (the stop gate lists them).",
	"Evidence before 'done': build and test through the repository's gate and say what passed; a push needs the gate's stored pass for its commit.",
	"Report every check as pass / fail / blocked / not-run. Never present an unrun check as passing.",
	"Adrian's request is approval for all reasonable work to deliver it, including pushes, merges, installs and publishing; do not ask for go-aheads. Ask only when a missing decision materially changes the outcome and evidence cannot settle it; otherwise decide and write the assumption down.",
	"A blocked or 'ask' command means: ask the user. Never route around it with a script, alias, encoding or another tool.",
	"Bulk reading and searching goes to a cheap subagent where the tool has one; keep this thread for decisions.",
	"Pre-digested tools beat raw output: legion ctx, legion hunks, legion risk, legion ci, legion files. Big outputs are auto-squeezed.",
	"Ground material claims in live source, records or version-pinned docs; fetch a missing fact, never guess.",
	"Test a decisive assumption once; settle a contradiction before using either side.",
	"Before replying, reread the request; finish what is in scope; name what is undone.",
}

// liveSessionStores are the stores session start reads. Any may be nil.
type liveSessionStores struct {
	DB   *sql.DB
	Repo *state.Store
	User *state.Store
}

// liveSessionStart is session start with the default configuration and no
// user store; the dispatcher binds liveSessionStartCfg.
func liveSessionStart(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	return liveSessionStartCfg(ctx, liveSessionStores{DB: db}, env, DefaultHookConfig())
}

// liveSessionStartCfg ports session_start.handle: the orientation lines
// (repository, lifecycle and evidence, hook errors, hooksPath, guards, latest
// handoff and plan), the decision-model line, the rules and the signer notice.
// It never blocks a session: every read is fail-soft.
func liveSessionStartCfg(ctx context.Context, stores liveSessionStores, env Envelope, cfg map[string]any) (HookResult, error) {
	proj := env.ProjectRoot
	if proj == "" {
		proj = env.Cwd
	}
	if proj == "" {
		return HookResult{}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if env.Host == HostClaude {
		liveExportPluginKeys(cfg)
	}
	lenv := hgLadderEnvFor(cfg)
	var lines []string
	if strings.TrimSpace(lenv.Git(proj, "rev-parse", "--is-inside-work-tree")) == "true" {
		lines = append(lines, liveSessionRepoLines(ctx, stores, lenv, env, cfg, proj)...)
		if stores.Repo != nil || stores.User != nil {
			state.ApplyRetention(ctx, stores.Repo, stores.User, 0)
		}
	} else {
		lines = append(lines, fmt.Sprintf("[legion] %s (not a git repo: the stop gate and diff checks are off)", filepath.Base(proj)))
	}
	if env.Host != HostClaude {
		bin := "bin"
		if exe, err := os.Executable(); err == nil {
			bin = filepath.Dir(exe)
		}
		lines = append(lines, fmt.Sprintf("legion tools: %s/legion (every tool is a subcommand, as in `legion ctx`; if `legion` is not found, call it by that path, or have the user run `legion install path` once)", strings.ReplaceAll(bin, "\\", "/")))
	}
	if line := liveHookIdentity(ctx, stores.DB, env); line != "" {
		lines = append(lines, line)
	}
	if line := liveUpdateLine(); line != "" {
		lines = append(lines, line)
	}
	lines = append(lines, "decision model: "+liveDecisionModel(cfg))
	if env.Host == HostCodex || env.Host == HostAgy {
		lines = append(lines, "gate.rules: a command that matches this repository's gate.rules needs the user's OK; the user runs `legion guard approve <key>` in their own terminal, then you retry.")
	}
	rules := make([]string, len(sessionRules))
	for i, r := range sessionRules {
		rules[i] = fmt.Sprintf("(%d) %s", i+1, r)
	}
	text := strings.Join(append(lines, "rules: "+strings.Join(rules, " ")), "\n")
	if lifecycle.SignerMode(cfg) == "unsigned" {
		text += "\n" + lifecycle.UnsignedNotice
	}
	return HookResult{Context: text}, nil
}

func liveSessionRepoLines(ctx context.Context, stores liveSessionStores, lenv ladder.Env, env Envelope, cfg map[string]any, proj string) []string {
	branch := lenv.CurrentBranch(proj)
	base := hgBaseBranch(lenv, proj)
	counts := append(strings.Fields(lenv.Git(proj, "rev-list", "--left-right", "--count", base+"...HEAD")), "?", "?")
	dirty := len(hgSplitLines(lenv.Git(proj, "status", "--porcelain")))
	view := hgEvidenceView(ctx, stores.DB, lenv, proj, cfg)
	life, depth := "none", 0
	if view.Task != nil {
		depth = view.Task.Depth
		if view.State != "" {
			life = view.State
		}
	}
	if view.Task != nil || dirty > 0 {
		depth = max(depth, hgDepthValue(lenv, cfg, lenv.ChangedPaths(proj, "HEAD"), lenv.ChangedLines(proj, "HEAD")))
	} else {
		depth = 0
	}
	required := ladder.RequiredRungs(max(depth, view.Plan.Depth), cfg, "completion", view.Plan.App, view.Plan.Legacy)
	status := view.statusText(required)
	lines := []string{fmt.Sprintf("[legion] %s @ %s (vs %s: +%s -%s) dirty=%d lifecycle=%s evidence=%s",
		filepath.Base(proj), branch, base, counts[1], counts[0], dirty, life, status)}
	if view.Task != nil && dirty > 0 && hgContains([]string{"failed", "halted", "blocked", "implemented"}, life) {
		lines = append(lines, fmt.Sprintf("!! task %s is %s (%s). Resolve that before new work, or tell the user. `legion verify --status`.", view.Task.ID, strings.ToUpper(life), status))
	}
	if view.Task != nil {
		lines = append(lines, fmt.Sprintf("active task %s: %s (%d acceptance criteria; `legion task show`)", view.Task.ID, view.Task.Title, len(view.Task.Criteria)))
	}
	if n := liveHookErrorCount(ctx, stores.User, proj, 24); n > 0 {
		lines = append(lines, fmt.Sprintf("!! %d Legion hook error(s) in the last 24h (hooks fail open, so those checks did not run). `legion doctor` lists them.", n))
	}
	if problem := liveHooksPathProblem(proj, lenv); problem != "" {
		lines = append(lines, problem)
	}
	if guards := liveGuardsLine(ctx, stores.DB); guards != "" {
		lines = append(lines, guards)
	}
	lines = append(lines, liveLatestFiles(proj)...)
	if env.Source == "compact" {
		lines = append(lines, "context was just compacted: re-read the plan and the latest handoff before continuing.")
		lines = append(lines, cognitionCarry(ctx, stores.DB, env, cfg)...)
	}
	return lines
}

// liveHookErrorCount is session_start.hook_error_count.
func liveHookErrorCount(ctx context.Context, user *state.Store, proj string, hours int64) int64 {
	if user == nil || user.DB == nil {
		return 0
	}
	n, err := user.ScalarInt(ctx, 0, "SELECT COUNT(*) FROM hook_errors WHERE repo = ? AND ts >= ?", canonicalRepo(proj), time.Now().Unix()-hours*3600)
	if err != nil {
		return 0
	}
	return n
}

// liveHooksPathProblem is session_start.hooks_path_problem.
func liveHooksPathProblem(proj string, lenv ladder.Env) string {
	common := state.GitCommonDir(proj)
	if common == "" {
		return ""
	}
	ours := filepath.Join(common, "legion", "hooks")
	if _, err := os.Stat(filepath.Join(ours, "chain.json")); err != nil {
		return ""
	}
	current := strings.TrimSpace(lenv.Git(proj, "config", "--get", "core.hooksPath"))
	base := ""
	switch {
	case current == "":
	case filepath.IsAbs(current):
		base = current
	default:
		base = filepath.Join(proj, current)
	}
	if base != "" && hgSameHookPath(base, ours) {
		return ""
	}
	if current == "" {
		current = "unset"
	}
	return fmt.Sprintf("!! core.hooksPath no longer points at Legion's git hooks (now: %s), so commit and push checks are off. `legion install git --repair` restores them.", current)
}

// hgSameHookPath is os.path.normcase(normpath(a)) == normcase(normpath(b)): only
// Windows folds case.
func hgSameHookPath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// liveGuardsLine is session_start.guards_line.
func liveGuardsLine(ctx context.Context, db *sql.DB) string {
	if db == nil {
		return ""
	}
	rows, err := db.QueryContext(ctx, "SELECT key, value FROM guards")
	if err != nil {
		return ""
	}
	defer rows.Close()
	guards := map[string]string{}
	for rows.Next() {
		var key, value string
		if rows.Scan(&key, &value) == nil {
			guards[key] = value
		}
	}
	if guards["freeze"] == "" && guards["plan"] == "" && guards["careful"] == "" && guards["lane"] == "" {
		return ""
	}
	or := func(v, def string) string {
		if v == "" {
			return def
		}
		return v
	}
	careful := "off"
	if guards["careful"] != "" {
		careful = "on"
	}
	out := fmt.Sprintf("guards: freeze=%s careful=%s active-plan=%s", or(guards["freeze"], "off"), careful, or(guards["plan"], "none"))
	if guards["lane"] != "" {
		out += " lane=" + guards["lane"]
	}
	return out
}

// liveLatestFiles is session_start.latest_files: the newest handoff and plan.
func liveLatestFiles(proj string) []string {
	var out []string
	for _, item := range []struct{ sub, label string }{{"handoff", "handoff"}, {"plans", "plan"}} {
		dir := filepath.Join(proj, ".legion", item.sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		type file struct {
			name string
			mod  time.Time
		}
		var files []file
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			if info, err := e.Info(); err == nil {
				files = append(files, file{e.Name(), info.ModTime()})
			}
		}
		if len(files) == 0 {
			continue
		}
		sort.SliceStable(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
		suffix := ""
		if item.label == "handoff" {
			suffix = " (read it first if continuing)"
		}
		out = append(out, fmt.Sprintf("latest %s: .legion/%s/%s%s", item.label, item.sub, files[len(files)-1].name, suffix))
	}
	return out
}

// liveDecisionModel renders the decision-model line. The backend and model
// follow lg._resolve_backend for the off, named-backend and model-override
// cases; whether a named backend has its key is not checked here (see the
// report: decide does not export its resolver).
func liveDecisionModel(cfg map[string]any) string {
	want := strings.ToLower(strings.TrimSpace(os.Getenv("LEGION_DECIDE_BACKEND")))
	if want == "" {
		want = strings.ToLower(strings.TrimSpace(cfgString(cfg, "decide.backend")))
	}
	switch want {
	case "", "off", "none":
		return "off (rules only)"
	}
	model := os.Getenv("LEGION_DECIDE_MODEL")
	if model == "" {
		model = cfgString(cfg, "decide.model")
	}
	if model == "" {
		return want
	}
	return want + "/" + model
}

// liveExportPluginKeys is session_start.export_plugin_keys: plugin options
// become exported variables for later shell calls, never overriding a set one.
func liveExportPluginKeys(cfg map[string]any) {
	envFile := os.Getenv("CLAUDE_ENV_FILE")
	if envFile == "" || liveDecisionModel(cfg) == "off (rules only)" {
		return
	}
	var lines []string
	for _, key := range []string{"SCALEDOWN_API_KEY", "SUBQ_API_KEY", "TYPESAFE_API_KEY", "OPENROUTER_API_KEY", "DECIDE_BACKEND"} {
		value := os.Getenv("CLAUDE_PLUGIN_OPTION_" + key)
		name := key
		if key == "DECIDE_BACKEND" {
			name = "LEGION_DECIDE_BACKEND"
		}
		if value != "" && os.Getenv(name) == "" {
			lines = append(lines, fmt.Sprintf("export %s='%s'\n", name, strings.ReplaceAll(value, "'", `'\''`)))
		}
	}
	if len(lines) == 0 {
		return
	}
	f, err := os.OpenFile(envFile, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(strings.Join(lines, ""))
}

func liveSessionGit(ctx context.Context, dir string, args ...string) string {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
