package hooks

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/delivery"
	"github.com/Orthic-Labs/legion/internal/evidence"
	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// Ports of checks.evidence_view, range_depth, push_problem and
// delivery_problem (core/lib/checks.py) onto the Go ladder, evidence and
// lifecycle packages. The hook only reads: it never records evidence.

// hgBaseBranch is the branch changes are measured against. ladder.Env does not
// carry it; GitEnv does. An environment without it measures against HEAD, as
// lgtask's handoff does.
func hgBaseBranch(lenv ladder.Env, proj string) string {
	if b, ok := lenv.(interface{ BaseBranch(proj string) string }); ok {
		return b.BaseBranch(proj)
	}
	return "HEAD"
}

// hgLadderEnvFor builds the production ladder environment for one hook call.
// Tests replace it to point the ladder at a scratch home.
var hgLadderEnvFor = func(cfg map[string]any) ladder.Env {
	return ladder.GitEnv{
		Config:  func(string) map[string]any { return cfg },
		Timeout: 8 * time.Second,
	}
}

// hgView is checks.evidence_view: the active task, its lifecycle state, the
// latest evidence and whether that evidence still holds for this tree.
type hgView struct {
	Task  *lifecycle.Task
	State string
	Rec   *evidence.Record
	Valid bool
	Plan  evidence.Plan
	st    *lifecycle.Store
}

// hgEvidenceView reads the evidence view. A missing store gives the empty
// view (no evidence), as Python did when the repository store was absent.
func hgEvidenceView(ctx context.Context, db *sql.DB, lenv ladder.Env, proj string, cfg map[string]any) hgView {
	var v hgView
	tree := lenv.WorktreeTree(proj, ladder.IgnoreList(cfg))
	if db != nil {
		v.st = lifecycle.Wrap(ctx, &state.Store{DB: db, Kind: "repo"}, "pre_tool")
		v.st.Proj = proj
		if task, err := v.st.ActiveTask(); err == nil {
			v.Task = task
		}
	}
	v.Plan = evidence.BuildPlan(lenv, proj, cfg, v.Task, "completion", tree, nil)
	if v.st == nil {
		return v
	}
	var candidates []*evidence.Record
	if v.Task != nil {
		if life, err := v.st.StateOf(v.Task.ID); err == nil {
			v.State = life
		}
		if rec, err := evidence.Latest(v.st, v.Task.ID, ""); err == nil && rec != nil {
			candidates = append(candidates, rec)
		}
	}
	if tree != "" {
		if rec, err := evidence.Latest(v.st, "", tree); err == nil && rec != nil {
			candidates = append(candidates, rec)
		}
	}
	for _, cand := range candidates {
		owner, _ := v.st.GetTask(cand.TaskID)
		valid := len(evidence.InvalidReasons(*cand, evidence.CurrentValues(lenv, proj, cfg, owner, tree), 0)) == 0
		if v.Rec == nil {
			v.Rec, v.Valid = cand, valid
		}
		if valid {
			v.Rec, v.Valid = cand, true
			break
		}
	}
	return v
}

// passes is checks.rung_passes.
func (v hgView) passes(rung string, needVerified bool) bool {
	if !v.Valid || v.Rec == nil {
		return false
	}
	row, ok := v.Rec.Rungs[rung]
	if !ok || row.Result != "pass" {
		return false
	}
	return !needVerified || row.IssuerVerified
}

// statusText is checks.status_text.
func (v hgView) statusText(required []string) string {
	passed := map[string]bool{}
	if v.Valid && v.Rec != nil {
		for name, row := range v.Rec.Rungs {
			if row.Result == "pass" {
				passed[name] = true
			}
		}
	}
	highest := -1
	for i, name := range ladder.Rungs {
		if passed[name] {
			highest = i
		}
	}
	var missing []string
	for _, name := range required {
		if !passed[name] {
			missing = append(missing, name)
		}
	}
	return ladder.StatusText(highest, missing)
}

// lifecyclePhrase is checks.lifecycle_phrase.
func (v hgView) lifecyclePhrase(required []string) string {
	life := v.State
	if life == "" {
		life = "none"
	}
	return fmt.Sprintf("lifecycle: %s (%s)", life, v.statusText(required))
}

// hgPolicyProblem is the {"reason", "code", "depth"} dict of push_problem and
// delivery_problem. Reason carries no "[legion rule] " prefix (hgGateOut adds it).
type hgPolicyProblem struct {
	Reason string
	Code   string
	Depth  int
}

func hgSplitLines(text string) []string { return ladder.SplitLines(text) }

// hgNumstatLines is checks.numstat_lines.
func hgNumstatLines(text string) int { return ladder.NumstatLines(text) }

// hgDepthValue is checks.depth_value.
func hgDepthValue(lenv ladder.Env, cfg map[string]any, paths []string, changedLines int) int {
	return ladder.DepthOf(lenv, cfg, ladder.Facts{Paths: paths, ChangedLines: changedLines}, 0)
}

func hgContains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// hgDeliveryRunner is replaced in tests.
var hgDeliveryRunner = delivery.RunnerWithin

// hgPushBudget bounds the whole shell push check. The shell hook is cut off at
// 8 s (plan.go); the rest is left for the other rules and for rendering the
// verdict, so a slow gate ends as a visible "not checked", never as a hook the
// host killed.
const hgPushBudget = 6 * time.Second

// hgGitHookMark is install.GitHookMark: the line every hook `legion install
// git` writes carries it (internal/install cannot be imported from here).
const hgGitHookMark = "LG_GIT_HOOK=legion"

// hgPrePushInstalled reports whether the pre-push hook git will really run in
// proj is a working Legion hook: core.hooksPath is honoured, the file is an
// executable Legion hook, and the legion program it calls exists. A marker
// alone, or a hook in another checkout, proves nothing.
func hgPrePushInstalled(ctx context.Context, proj string) bool {
	var path string
	if dir := strings.TrimSpace(hgGit(ctx, proj, 5*time.Second, "config", "--path", "--get", "core.hooksPath")); dir != "" {
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(proj, dir)
		}
		path = filepath.Join(dir, "pre-push")
	} else {
		path = strings.TrimSpace(hgGit(ctx, proj, 5*time.Second, "rev-parse", "--git-path", "hooks/pre-push"))
		if path == "" {
			return false
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(proj, path)
		}
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0) {
		return false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	text := string(raw)
	if !strings.Contains(text, "LG_HOOK=pre-push") || !strings.Contains(text, hgGitHookMark) {
		return false
	}
	legion := hgHookValue(text, "LG_LEGION")
	if legion == "" {
		return false
	}
	exe, err := os.Stat(filepath.FromSlash(legion))
	return err == nil && exe.Mode().IsRegular()
}

// hgHookValue reads NAME='value' from a hook Legion wrote.
func hgHookValue(text, name string) string {
	for _, line := range strings.Split(text, "\n") {
		v, ok := strings.CutPrefix(strings.TrimSpace(line), name+"=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
			return strings.ReplaceAll(v[1:len(v)-1], `'\''`, "'")
		}
		return v
	}
	return ""
}

// hgPushSources lists the local refs one `git push` sends, one per refspec.
// exact is false when the shell cannot know them (--all, --mirror, --tags,
// --branches): only git's own pre-push hook sees those refs.
func hgPushSources(e ShellEntry) (srcs []string, exact bool) {
	argv := e.Argv
	i := 0
	for i < len(argv) && argv[i] != "push" {
		switch argv[i] {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace":
			i++
		}
		i++
	}
	var pos []string
	for k := i + 1; k < len(argv); k++ {
		a := argv[k]
		switch {
		case a == "--all", a == "--mirror", a == "--tags", a == "--branches":
			return nil, false
		case a == "-o", a == "--push-option", a == "--repo", a == "--receive-pack", a == "--exec":
			k++
		case strings.HasPrefix(a, "-"):
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) < 2 {
		return []string{"HEAD"}, true
	}
	for _, spec := range pos[1:] {
		spec = strings.TrimPrefix(spec, "+")
		src, dst, hasDst := strings.Cut(spec, ":")
		if !hasDst {
			dst = src
		}
		if src == "" || strings.HasPrefix(strings.TrimPrefix(dst, "refs/heads/"), "backup/") {
			continue
		}
		srcs = append(srcs, src)
	}
	return srcs, true
}

// hgPushProblem judges one `git push` entry in a checkout whose own pre-push
// hook is not Legion's, by the decision that hook makes (internal/delivery):
// every ref the command sends, under one deadline. warn says what went out
// unchecked and why.
func hgPushProblem(ctx context.Context, proj string, cfg map[string]any, e ShellEntry) (problem hgPolicyProblem, warn string, bad bool) {
	if hgIn(e.Argv, "--delete") || hgIn(e.Argv, "-d") || hgPrePushInstalled(ctx, proj) {
		return hgPolicyProblem{}, "", false
	}
	srcs, exact := hgPushSources(e)
	if !exact {
		return hgPolicyProblem{}, "this push names its refs with --all, --mirror, --tags or --branches, which only git's own pre-push hook sees, so they were not checked; run `legion install git` in " + filepath.ToSlash(proj) + " to check them", false
	}
	ctx, cancel := context.WithTimeout(ctx, hgPushBudget)
	defer cancel()
	r := hgDeliveryRunner(ctx)
	var refs []delivery.Ref
	for _, src := range srcs {
		sha, ok := r.Git(proj, "rev-parse", "--verify", "--quiet", src+"^{commit}")
		if !ok || strings.TrimSpace(sha) == "" {
			continue
		}
		refs = append(refs, delivery.Ref{LocalRef: src, LocalSHA: strings.TrimSpace(sha)})
	}
	if len(refs) == 0 {
		return hgPolicyProblem{}, "", false
	}
	ignore := ladder.IgnoreList(cfg)
	v := delivery.DecidePush(r, proj, refs, delivery.Options{
		Qualification: ladder.GString(cfg, "push.qualification", "local"),
		Ignored:       func(p string) bool { return ladder.Ignored(p, ignore) },
	})
	if v.Allow {
		if len(v.Notes) > 0 {
			warn = strings.Join(v.Notes, "; ") + "; run `legion install git` in " + filepath.ToSlash(proj) + " so git's own pre-push hook checks it without the host's time limit"
		}
		return hgPolicyProblem{}, warn, false
	}
	return hgPolicyProblem{Reason: fmt.Sprintf("push refused: %s. Remedy: %s, then push again.", v.Reason, v.Remedy), Code: "push_policy"}, "", true
}

// hgDeliveryAndPushRules runs the push rule for every `git push` in the
// command, each in the checkout it acts on. When nothing is refused, the
// result carries a warning for every push that went out unchecked.
func hgDeliveryAndPushRules(ctx context.Context, db *sql.DB, env Envelope, proj string, cfg map[string]any, entries []ShellEntry) (HookResult, bool) {
	if !cfgBool(cfg, "gate.require_verified_delivery", true) || proj == "" {
		return HookResult{}, false
	}
	var warns []string
	cwd := proj
	for _, e := range entries {
		if e.Exe == "cd" && len(e.Argv) == 1 {
			cwd = hgJoinDir(cwd, e.Argv[0])
			continue
		}
		if g := hgGitPartsOf(e); g.ok && g.sub == "push" {
			result, denied, warn := hgTargetRule(ctx, db, env, proj, cfg, e, hgEntryDir(cwd, e))
			if denied {
				return result, true
			}
			if warn != "" {
				warns = append(warns, warn)
			}
		}
	}
	if len(warns) == 0 {
		return HookResult{}, false
	}
	hgGateLog(ctx, db, env, "unchecked", "push_unchecked")
	msg := "Legion push check: not checked: " + strings.Join(warns, "; ") + "."
	return HookResult{Context: msg, UserMessage: msg}, false
}

// hgTargetRule runs the push rule in the checkout the command acts on, which
// may not be the session's own.
func hgTargetRule(ctx context.Context, db *sql.DB, env Envelope, proj string, cfg map[string]any, e ShellEntry, dir string) (HookResult, bool, string) {
	tcfg, tproj := cfg, proj
	if !hgSameDir(dir, proj) {
		t := hgCheckoutOf(ctx, dir)
		if t.proj == "" {
			return HookResult{}, false, ""
		}
		if !hgSameDir(t.proj, proj) {
			if hgTargetOpener == nil {
				return HookResult{}, false, ""
			}
			_, ocfg, closeFn := hgTargetOpener(ctx, t.proj)
			defer closeFn()
			tcfg, tproj = ocfg, t.proj
			if !cfgBool(tcfg, "gate.require_verified_delivery", true) {
				return HookResult{}, false, ""
			}
		}
	}
	p, warn, bad := hgPushProblem(ctx, tproj, tcfg, e)
	if !bad {
		return HookResult{}, false, warn
	}
	if tproj != proj {
		p.Reason = strings.TrimSuffix(p.Reason, ".") + " (in " + filepath.ToSlash(tproj) + ")."
	}
	return hgGateDeny(ctx, db, env, p.Reason, p.Code, ""), true, ""
}
