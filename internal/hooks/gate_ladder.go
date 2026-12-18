package hooks

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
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

// hgUnpushed is checks.unpushed_commits, newest first.
func hgUnpushed(lenv ladder.Env, proj, commit string) []string {
	return ladder.Unpushed(lenv, proj, commit)
}

// hgRangeDepth is checks.range_depth.
func hgRangeDepth(lenv ladder.Env, cfg map[string]any, proj string, commits []string) int {
	return ladder.RangeDepth(lenv, cfg, proj, commits)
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
var hgDeliveryRunner = delivery.DefaultRunner

// hgPrePushInstalled reports whether git's own pre-push hook in proj is
// Legion's. That hook decides with the refs git really pushes, so the shell
// rule leaves the push to it.
func hgPrePushInstalled(ctx context.Context, proj string) bool {
	path := strings.TrimSpace(hgGit(ctx, proj, 5*time.Second, "rev-parse", "--git-path", "hooks/pre-push"))
	if path == "" {
		return false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(proj, path)
	}
	raw, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(raw), "LG_HOOK=pre-push")
}

func hgBackupOnly(t hgPushTarget) bool {
	if len(t.refspecs) == 0 {
		return false
	}
	for _, spec := range t.refspecs {
		i := strings.LastIndex(spec, ":")
		if i < 0 {
			return false
		}
		dst := strings.TrimPrefix(spec[i+1:], "refs/heads/")
		if !strings.HasPrefix(dst, "backup/") {
			return false
		}
	}
	return true
}

// hgPushProblem judges one `git push` entry in a checkout whose own pre-push
// hook is not Legion's, by the decision that hook makes (internal/delivery).
func hgPushProblem(ctx context.Context, proj string, cfg map[string]any, e ShellEntry) (hgPolicyProblem, bool) {
	target := hgPushTargetOf(e)
	if target.del || (target.tags && target.src == "") || hgBackupOnly(target) || hgPrePushInstalled(ctx, proj) {
		return hgPolicyProblem{}, false
	}
	src := target.src
	if src == "" {
		src = "HEAD"
	}
	r := hgDeliveryRunner()
	sha, ok := r.Git(proj, "rev-parse", "--verify", "--quiet", src+"^{commit}")
	if !ok || strings.TrimSpace(sha) == "" {
		return hgPolicyProblem{}, false
	}
	ignore := ladder.IgnoreList(cfg)
	v := delivery.DecidePush(r, proj, []delivery.Ref{{LocalRef: src, LocalSHA: strings.TrimSpace(sha)}}, delivery.Options{
		Qualification: ladder.GString(cfg, "push.qualification", "local"),
		Ignored:       func(p string) bool { return ladder.Ignored(p, ignore) },
	})
	if v.Allow {
		return hgPolicyProblem{}, false
	}
	return hgPolicyProblem{Reason: fmt.Sprintf("push refused: %s. Remedy: %s, then push again.", v.Reason, v.Remedy), Code: "push_policy"}, true
}

// hgDeliveryAndPushRules runs the push rule for every `git push` in the
// command, each in the checkout it acts on.
func hgDeliveryAndPushRules(ctx context.Context, db *sql.DB, env Envelope, proj string, cfg map[string]any, entries []ShellEntry) (HookResult, bool) {
	if !cfgBool(cfg, "gate.require_verified_delivery", true) || proj == "" {
		return HookResult{}, false
	}
	cwd := proj
	for _, e := range entries {
		if e.Exe == "cd" && len(e.Argv) == 1 {
			cwd = hgJoinDir(cwd, e.Argv[0])
			continue
		}
		if g := hgGitPartsOf(e); g.ok && g.sub == "push" {
			if result, denied := hgTargetRule(ctx, db, env, proj, cfg, e, hgEntryDir(cwd, e)); denied {
				return result, true
			}
		}
	}
	return HookResult{}, false
}

// hgTargetRule runs the push rule in the checkout the command acts on, which
// may not be the session's own.
func hgTargetRule(ctx context.Context, db *sql.DB, env Envelope, proj string, cfg map[string]any, e ShellEntry, dir string) (HookResult, bool) {
	tcfg, tproj := cfg, proj
	if !hgSameDir(dir, proj) {
		t := hgCheckoutOf(ctx, dir)
		if t.proj == "" {
			return HookResult{}, false
		}
		if !hgSameDir(t.proj, proj) {
			if hgTargetOpener == nil {
				return HookResult{}, false
			}
			_, ocfg, closeFn := hgTargetOpener(ctx, t.proj)
			defer closeFn()
			tcfg, tproj = ocfg, t.proj
			if !cfgBool(tcfg, "gate.require_verified_delivery", true) {
				return HookResult{}, false
			}
		}
	}
	p, bad := hgPushProblem(ctx, tproj, tcfg, e)
	if !bad {
		return HookResult{}, false
	}
	if tproj != proj {
		p.Reason = strings.TrimSuffix(p.Reason, ".") + " (in " + filepath.ToSlash(tproj) + ")."
	}
	return hgGateDeny(ctx, db, env, p.Reason, p.Code, ""), true
}
