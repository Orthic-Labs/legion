package lgtask

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

const doctorUsage = "legion doctor [--json]   check the runtime, git, hook wiring, git hooks, config, signer, hook errors and optional tools\n" + qualifyUsage

var (
	doctorOptionalTools = []string{"legion", "mobilebuildmcp", "node"}
	doctorClaudeEvents  = []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse", "PostToolUseFailure", "PostToolBatch", "Stop", "PreCompact", "PostCompact", "SubagentStart", "PreModelSwitch"}
)

// doctorRow is one line of the lg-doctor report.
type doctorRow struct {
	Level, Area, Text string
}

type doctorReport struct{ rows []doctorRow }

func (r *doctorReport) add(level, area, text string) {
	r.rows = append(r.rows, doctorRow{level, area, text})
}

func (r *doctorReport) errors() int {
	n := 0
	for _, row := range r.rows {
		if row.Level == "error" {
			n++
		}
	}
	return n
}

func (r *doctorReport) has(area string) bool {
	for _, row := range r.rows {
		if row.Area == area {
			return true
		}
	}
	return false
}

// RunDoctor is lg-doctor. The Python launcher and interpreter checks have no
// Go counterpart: the binary is the runtime.
func RunDoctor(env *Env, args []string) int {
	if len(args) > 0 && args[0] == "qualify" {
		return env.runQualify(args[1:])
	}
	asJSON := false
	for _, a := range args {
		switch a {
		case "--help", "-h":
			fmt.Fprint(env.Stdout, doctorUsage)
			return 0
		case "--json":
			asJSON = true
		}
	}
	proj := env.Project()
	cfg, problems := env.LoadConfig(proj)
	rep := &doctorReport{}
	env.doctorRuntime(rep)
	isGit := env.doctorGit(rep, proj)
	env.doctorWiring(rep)
	if isGit {
		env.doctorGitHooks(rep, proj)
		env.doctorStore(rep, proj)
	}
	doctorConfig(rep, problems)
	env.doctorSigner(rep, proj, cfg)
	if isGit {
		env.doctorTasks(rep, proj)
	}
	env.doctorErrors(rep)
	doctorTools(rep)
	doctorCodexHooks(rep)
	doctorGate(rep, proj)
	if asJSON {
		checks := make([]any, 0, len(rep.rows))
		for _, row := range rep.rows {
			checks = append(checks, state.OMap{{Key: "level", Value: row.Level}, {Key: "area", Value: row.Area}, {Key: "text", Value: row.Text}})
		}
		env.outln(state.PyJSON(state.OMap{{Key: "ok", Value: rep.errors() == 0}, {Key: "checks", Value: checks}}, state.DefaultStyle))
	} else {
		for _, row := range rep.rows {
			env.out("%-5s %-11s %s\n", row.Level, row.Area, row.Text)
		}
		env.out("\nlg-doctor: %d error(s)\n", rep.errors())
	}
	if rep.errors() > 0 {
		return 1
	}
	return 0
}

func (e *Env) doctorRuntime(rep *doctorReport) {
	rep.add("ok", "runtime", fmt.Sprintf("native Go binary (%s/%s, %s); no interpreter is needed", runtime.GOOS, runtime.GOARCH, runtime.Version()))
}

func (e *Env) doctorGit(rep *doctorReport, proj string) bool {
	path, err := exec.LookPath("git")
	if err != nil {
		rep.add("error", "git", "git is not on PATH")
		return false
	}
	out, _ := state.Git(proj, 5*time.Second, "--version")
	out = strings.TrimSpace(out)
	if out == "" {
		out = path
	}
	rep.add("ok", "git", out)
	if _, ok := state.Git(proj, 5*time.Second, "rev-parse", "--is-inside-work-tree"); !ok {
		rep.add("warn", "git", proj+" is not a git repository: the stop gate, diff checks and git hooks are off")
		return false
	}
	return true
}

func (e *Env) doctorWiring(rep *doctorReport) {
	if e.PluginRoot == "" {
		rep.add("warn", "wiring", "the plugin root is unknown (set LEGION_PLUGIN_ROOT); hook wiring was not checked")
		return
	}
	shown := doctorHooksFile(e.PluginRoot)
	raw, err := os.ReadFile(filepath.Join(e.PluginRoot, filepath.FromSlash(shown)))
	var data map[string]any
	if err == nil {
		err = json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), &data)
	}
	if err != nil {
		rep.add("error", "wiring", shown+": "+err.Error())
		return
	}
	hooks, _ := data["hooks"].(map[string]any)
	for _, name := range doctorClaudeEvents {
		entry, ok := hooks[name]
		if !ok {
			rep.add("error", "wiring", shown+" has no "+name+" entry")
			continue
		}
		text, _ := json.Marshal(entry)
		if !strings.Contains(string(text), "legion-hook") {
			rep.add("error", "wiring", name+" does not call legion-hook")
		}
	}
	if !rep.has("wiring") {
		rep.add("ok", "wiring", fmt.Sprintf("%s wires %d events through legion-hook", shown, len(doctorClaudeEvents)))
	}
}

// doctorHooksFile names, relative to the plugin root, the file that holds
// Claude's hook wiring. The installed plugin carries it as hooks/claude-hooks.json
// (the release build moves it there so agy does not auto-load it); a checkout
// holds it as hooks/hooks.json. The installed name is read first. When neither
// exists the checkout name is returned, so the error names the file a checkout
// is missing.
func doctorHooksFile(root string) string {
	for _, rel := range []string{"hooks/claude-hooks.json", "hooks/hooks.json"} {
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil && !st.IsDir() {
			return rel
		}
	}
	return "hooks/hooks.json"
}

func (e *Env) doctorGitHooks(rep *doctorReport, proj string) {
	common := state.GitCommonDir(proj)
	if common == "" {
		return
	}
	ours := filepath.Join(common, "legion", "hooks")
	chain := filepath.Join(ours, "chain.json")
	if _, err := os.Stat(chain); err != nil {
		rep.add("warn", "git-hooks", "Legion's git hooks are not installed here (`legion install git`)")
		return
	}
	cur, _ := state.Git(proj, 5*time.Second, "config", "--get", "core.hooksPath")
	cur = strings.TrimSpace(cur)
	base := ""
	if cur != "" {
		base = cur
		if !filepath.IsAbs(cur) {
			base = filepath.Join(proj, cur)
		}
	}
	if base == "" || !samePath(base, ours) {
		shown := cur
		if shown == "" {
			shown = "unset"
		}
		rep.add("error", "git-hooks", fmt.Sprintf("core.hooksPath is %s, not Legion's directory %s (`legion install git --repair`)", shown, ours))
		return
	}
	for _, name := range []string{"pre-commit", "pre-push"} {
		if st, err := os.Stat(filepath.Join(ours, name)); err != nil || st.IsDir() {
			rep.add("error", "git-hooks", fmt.Sprintf("%s is missing from %s", name, ours))
		}
	}
	// A hook an earlier release wrote runs the lg-guard or lg-decide program of
	// that release. Those programs are gone: such a hook finds nothing to run and
	// lets the commit or the push go unchecked.
	for _, name := range []string{"pre-commit", "pre-push", "post-commit"} {
		if text, err := os.ReadFile(filepath.Join(ours, name)); err == nil && (strings.Contains(string(text), "LG_GUARD=") || strings.Contains(string(text), "LG_DECIDE=")) {
			rep.add("error", "git-hooks", fmt.Sprintf("%s still runs a program of an earlier release, which no longer exists, so it checks nothing (`legion install git --repair`)", name))
		}
	}
	raw, err := os.ReadFile(chain)
	var data map[string]any
	if err == nil {
		err = json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), &data)
	}
	if err != nil {
		rep.add("error", "git-hooks", "chain.json is unreadable")
		return
	}
	prev, _ := data["previous_effective"].(string)
	if prev == "" {
		prev = "none"
	}
	rep.add("ok", "git-hooks", "installed; previous hooks path: "+prev)
}

// samePath compares two paths the way os.path.normcase(normpath()) does:
// case-insensitively on Windows.
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.ToSlash(a), filepath.ToSlash(b))
	}
	return a == b
}

func doctorConfig(rep *doctorReport, p Problems) {
	for _, path := range p.InvalidFiles {
		rep.add("error", "config", path+" is not valid JSON and is ignored")
	}
	for _, key := range p.InvalidKeys {
		rep.add("error", "config", "invalid value for "+key+" (ignored)")
	}
	for _, key := range p.UnknownKeys {
		rep.add("warn", "config", "unknown key "+key+" (ignored)")
	}
	for _, setting := range p.NoEffect {
		rep.add("warn", "config", setting)
	}
	if p.ManagedInvalid {
		rep.add("error", "config", "ladder.mode managed needs R0 source verdict with a verdict_file, and receipt as the source of R2 and R3")
	}
	if !rep.has("config") {
		rep.add("ok", "config", "config is valid")
	}
}

func (e *Env) doctorSigner(rep *doctorReport, proj string, cfg map[string]any) {
	if signerMode(cfg) == "unsigned" {
		rep.add("warn", "signer", lifecycle.UnsignedNotice)
		return
	}
	if cmdList, _ := state.AsStrings(state.CfgGet(cfg, "signer.command", nil)); len(cmdList) == 0 {
		rep.add("error", "signer", "signer.mode is signed but signer.command is empty: every rule change is refused")
		return
	}
	rep.add("ok", "signer", "signed mode; signer.command is set")
	st := e.existingRepo(proj)
	if st == nil {
		return
	}
	row, err := st.One(e.ctx(), "SELECT value FROM guards WHERE key = 'config_digest'")
	st.Close()
	if err != nil || row == nil {
		return
	}
	if row.Str("value") != lifecycle.ConfigDigest(RepoConfigPath(proj)) {
		rep.add("error", "signer", "the repository config changed outside the signer (digest mismatch)")
	}
}

func (e *Env) doctorTasks(rep *doctorReport, proj string) {
	st := e.existingRepo(proj)
	if st == nil {
		return
	}
	rows, err := st.Rows(e.ctx(), "SELECT id, criteria_digest FROM tasks WHERE implicit = 0 AND status = 'open'")
	st.Close()
	if err != nil {
		return
	}
	bad := 0
	for _, row := range rows {
		path := filepath.Join(proj, ".legion", "tasks", row.Str("id")+".json")
		if _, err := os.Stat(path); err != nil {
			continue
		}
		raw, err := os.ReadFile(path)
		var data map[string]any
		if err == nil {
			err = json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), &data)
		}
		if err != nil {
			rep.add("error", "tasks", path+" is unreadable")
			bad++
			continue
		}
		digest, _ := data["criteria_digest"].(string)
		if digest != "" && digest != row.Str("criteria_digest") {
			rep.add("error", "tasks", fmt.Sprintf("task %s: the committed contract differs from the store", row.Str("id")))
			bad++
		}
	}
	if len(rows) > 0 && bad == 0 {
		rep.add("ok", "tasks", fmt.Sprintf("%d open task contract(s) match their projections", len(rows)))
	}
}

func (e *Env) doctorErrors(rep *doctorReport) {
	logPath := filepath.Join(e.Home, ".legion", "hook-errors.log")
	user, err := state.OpenUser(e.ctx(), e.Driver, e.Home)
	if err != nil || user == nil {
		rep.add("warn", "hook-errors", "the user store cannot be opened; errors go to "+logPath)
		return
	}
	since := e.now().Unix() - 86400
	total, terr := user.ScalarInt(e.ctx(), 0, "SELECT COUNT(*) FROM hook_errors WHERE ts >= ?", since)
	rows, rerr := user.Rows(e.ctx(), "SELECT ts, event, module, op_class, error, outcome FROM hook_errors WHERE ts >= ? ORDER BY id DESC LIMIT 5", since)
	user.Close()
	if terr != nil || rerr != nil {
		return
	}
	if total == 0 {
		rep.add("ok", "hook-errors", "no hook errors in the last 24 hours")
		return
	}
	level := "warn"
	for _, r := range rows {
		if o := r.Str("outcome"); o == "denied" || o == "unverified" {
			level = "error"
			break
		}
	}
	rep.add(level, "hook-errors", fmt.Sprintf("%d hook error(s) in the last 24 hours", total))
	for _, r := range rows {
		msg := []rune(r.Str("error"))
		if len(msg) > 160 {
			msg = msg[:160]
		}
		rep.add("info", "hook-errors", fmt.Sprintf("%s %s/%s [%s] %s: %s",
			time.Unix(r.Int("ts"), 0).Local().Format("01-02 15:04"), r.Str("event"), r.Str("module"), r.Str("op_class"), r.Str("outcome"), string(msg)))
	}
	if _, err := os.Stat(logPath); err == nil {
		rep.add("warn", "hook-errors", logPath+" holds errors that could not reach the store")
	}
}

// doctorGate shows the gate pushes are judged by and the home it keeps results
// in, as the gate itself reports them (gate doctor), here and in a login shell.
// Two homes mean results stored from one are invisible to the other.
func doctorGate(rep *doctorReport, proj string) {
	path, err := exec.LookPath("gate")
	if err != nil {
		rep.add("warn", "gate", "gate is not on PATH: pushes go out unchecked")
		return
	}
	here := gateHome(proj, path)
	rep.add("ok", "gate", "executable "+path+", home "+orUnknown(here))
	shell := os.Getenv("SHELL")
	if runtime.GOOS == "windows" || shell == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// The login shell's profile may print anything: the gate's path is read from
	// its own marked line, and stdin is closed so the profile cannot wait on it.
	cmd := exec.CommandContext(ctx, shell, "-l", "-c", `p=$(command -v gate) || exit 3; printf 'legion-gate-path %s\n' "$p"; "$p" doctor .`)
	cmd.Dir = proj
	cmd.WaitDelay = 2 * time.Second
	out, _ := cmd.Output()
	var loginPath string
	for _, line := range strings.Split(string(out), "\n") {
		if p, ok := strings.CutPrefix(line, "legion-gate-path "); ok {
			loginPath = strings.TrimSpace(p)
		}
	}
	if loginPath == "" {
		rep.add("info", "gate", "a login shell ("+shell+") did not report its gate, so the two were not compared")
		return
	}
	loginHome := homeFrom(string(out))
	if loginPath != path || loginHome != here {
		rep.add("warn", "gate", fmt.Sprintf("a login shell uses gate %s with home %s, this process gate %s with home %s: results stored by one are not seen by the other", loginPath, orUnknown(loginHome), path, orUnknown(here)))
	}
}

func gateHome(proj, path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "doctor", ".")
	cmd.Dir = proj
	cmd.WaitDelay = 2 * time.Second
	out, _ := cmd.Output()
	return homeFrom(string(out))
}

// homeFrom reads the gate doctor line "ok    home <path> is writable"; the
// path may hold spaces.
func homeFrom(out string) string {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || f[1] != "home" {
			continue
		}
		_, rest, _ := strings.Cut(line, " home ")
		rest = strings.TrimSpace(rest)
		if i := strings.LastIndex(rest, " is "); i > 0 {
			rest = rest[:i]
		}
		return rest
	}
	return ""
}

func orUnknown(s string) string {
	if s == "" {
		return "(not reported)"
	}
	return s
}

func doctorTools(rep *doctorReport) {
	for _, name := range doctorOptionalTools {
		path, err := exec.LookPath(name)
		if err != nil {
			rep.add("info", "tools", name+": not found (optional)")
			continue
		}
		rep.add("ok", "tools", name+": "+path)
	}
}

func (e *Env) doctorStore(rep *doctorReport, proj string) {
	st, err := state.OpenRepo(e.ctx(), e.Driver, e.Home, proj)
	if err != nil {
		rep.add("error", "store", "cannot open the repository store: "+err.Error())
		return
	}
	defer st.Close()
	if st.Newer {
		rep.add("error", "store", "the repository store is newer than this code (read-only): "+st.Path)
		return
	}
	rep.add("ok", "store", st.Path)
}
