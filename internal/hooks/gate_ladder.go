package hooks

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/evidence"
	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/route"
	"github.com/Orthic-Labs/legion/internal/state"
)

// Ports of checks.evidence_view, range_depth, push_problem and
// delivery_problem (core/lib/checks.py) onto the Go ladder, evidence and
// lifecycle packages. The hook only reads: it never records evidence.

// hgLadderEnv is the ladder environment of a hook: git facts from GitEnv plus
// the router's depth classifier (checks.depth_value), which GitEnv lacks.
type hgLadderEnv struct{ ladder.GitEnv }

// hgBaseBranch is the branch changes are measured against. ladder.Env does not
// carry it; GitEnv does. An environment without it measures against HEAD, as
// lgtask's handoff does.
func hgBaseBranch(lenv ladder.Env, proj string) string {
	if b, ok := lenv.(interface{ BaseBranch(proj string) string }); ok {
		return b.BaseBranch(proj)
	}
	return "HEAD"
}

// DepthFromDiff is classify.depth_from_diff over the paths' own signals when
// the seam supplied none, like checks.depth_value.
func (e hgLadderEnv) DepthFromDiff(paths []string, changedLines int, packages []string, newDep, publicAPI bool, cfg map[string]any) (int, bool) {
	sig := route.DepthSignals(paths)
	if len(packages) == 0 {
		packages = sig.Packages
	}
	level := route.DepthFromDiff(paths, changedLines, packages, newDep || sig.NewDependency, publicAPI || sig.PublicAPI,
		route.Config{CriticalPaths: cfgStrings(cfg, "depth.critical_paths"), VerifyIgnore: cfgStrings(cfg, "verify.ignore")})
	switch level {
	case "L0":
		return 0, true
	case "L1":
		return 1, true
	case "L2":
		return 2, true
	case "L3":
		return 3, true
	}
	return 0, false
}

// hgLadderEnvFor builds the production ladder environment for one hook call.
// Tests replace it to point the ladder at a scratch home.
var hgLadderEnvFor = func(cfg map[string]any) ladder.Env {
	return hgLadderEnv{ladder.GitEnv{
		Config:  func(string) map[string]any { return cfg },
		Timeout: 8 * time.Second,
	}}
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

// hgPushProblem is checks.push_problem for one `git push` entry.
func hgPushProblem(ctx context.Context, db *sql.DB, lenv ladder.Env, proj string, cfg map[string]any, e ShellEntry) (hgPolicyProblem, bool) {
	target := hgPushTargetOf(e)
	if target.del || (target.tags && target.src == "") {
		return hgPolicyProblem{}, false
	}
	src := target.src
	if src == "" {
		src = "HEAD"
	}
	head := lenv.HeadSHA(proj)
	commit := strings.TrimSpace(lenv.Git(proj, "rev-parse", "--verify", "--quiet", src+"^{commit}"))
	if commit == "" {
		commit = head
	}
	if commit == "" {
		return hgPolicyProblem{}, false
	}
	commits := hgUnpushed(lenv, proj, commit)
	if len(commits) == 0 {
		return hgPolicyProblem{}, false
	}
	depth := hgRangeDepth(lenv, cfg, proj, commits)
	view := hgEvidenceView(ctx, db, lenv, proj, cfg)
	if view.Valid && commit != head {
		view.Valid = false
	}
	var required []string
	var ok bool
	var label string
	if ladder.GString(cfg, "push.qualification", "local") == "ci" {
		required = []string{"R0"}
		ok = view.passes("R0", false)
		label = "R0 and the commit's tree identity"
	} else {
		required = ladder.RequiredRungs(max(depth, view.Plan.Depth), cfg, "push", view.Plan.App, view.Plan.Legacy)
		ok = true
		for _, r := range required {
			if !view.passes(r, r == "R3" && depth >= 3) {
				ok = false
			}
		}
		if depth >= 3 && hgContains(required, "R3") && !(view.Rec != nil && view.st != nil && evidence.OracleValidated(view.st, view.Rec.Tree)) {
			ok = false
		}
		label = strings.Join(required, " ")
	}
	if ok {
		return hgPolicyProblem{}, false
	}
	return hgPolicyProblem{
		Reason: fmt.Sprintf("push needs %s on this tree; %s.", label, view.lifecyclePhrase(required)),
		Code:   "push_policy", Depth: depth,
	}, true
}

// hgDeliveryProblem is checks.delivery_problem.
func hgDeliveryProblem(ctx context.Context, db *sql.DB, lenv ladder.Env, proj string, cfg map[string]any) (hgPolicyProblem, bool) {
	if !cfgBool(cfg, "gate.require_verified_delivery", true) {
		return hgPolicyProblem{}, false
	}
	depth := max(
		hgDepthValue(lenv, cfg, lenv.ChangedPaths(proj, "HEAD"), lenv.ChangedLines(proj, "HEAD")),
		hgRangeDepth(lenv, cfg, proj, hgUnpushed(lenv, proj, "HEAD")))
	view := hgEvidenceView(ctx, db, lenv, proj, cfg)
	var required []string
	var ok bool
	var label string
	if depth >= 2 {
		required = []string{"R3"}
		ok = view.passes("R3", depth >= 3)
		if ladder.GString(cfg, "push.qualification", "local") == "ci" {
			row := view.Rec != nil && view.Rec.Rungs["R3"].Source == "ci"
			ok = ok && row
		}
		label = "R3"
	} else {
		required = ladder.RequiredRungs(max(depth, view.Plan.Depth), cfg, "completion", view.Plan.App, view.Plan.Legacy)
		ok = true
		for _, r := range required {
			if !view.passes(r, false) {
				ok = false
			}
		}
		label = "completion evidence (" + strings.Join(required, " ") + ")"
	}
	if ok {
		return hgPolicyProblem{}, false
	}
	return hgPolicyProblem{
		Reason: fmt.Sprintf("delivery needs %s on this tree; %s.", label, view.lifecyclePhrase(required)),
		Code:   "push_policy", Depth: depth,
	}, true
}

// hgDelivery is bash_gate.DELIVERY: commands that ship work.
var hgDelivery = regexp.MustCompile(`^(?:gh\s+(?:pr\s+(?:merge|ready)|release\s+create)\b|(?:npm|pnpm|yarn|bun)\s+publish\b|cargo\s+publish\b|twine\s+upload\b|gem\s+push\b|poetry\s+publish\b)`)

// hgDeliveryAndPushRules runs the delivery and push policy of bash_gate in
// its order: every delivery command first, then every push.
func hgDeliveryAndPushRules(ctx context.Context, db *sql.DB, env Envelope, proj string, cfg map[string]any, entries []ShellEntry) (HookResult, bool) {
	if !cfgBool(cfg, "gate.require_verified_delivery", true) || proj == "" {
		return HookResult{}, false
	}
	type job struct {
		e       ShellEntry
		dir     string
		deliver bool
	}
	var jobs []job
	cwd := proj
	for _, e := range entries {
		if e.Exe == "cd" && len(e.Argv) == 1 {
			cwd = hgJoinDir(cwd, e.Argv[0])
			continue
		}
		if hgDelivery.MatchString(e.Text) {
			jobs = append(jobs, job{e, cwd, true})
		} else if g := hgGitPartsOf(e); g.ok && g.sub == "push" {
			jobs = append(jobs, job{e, hgEntryDir(cwd, e), false})
		}
	}
	delivered := false
	for _, pass := range []bool{true, false} {
		for _, j := range jobs {
			if j.deliver != pass || (pass && delivered) {
				continue
			}
			if pass {
				delivered = true
			}
			if result, denied := hgTargetRule(ctx, db, env, proj, cfg, j.e, j.dir, j.deliver); denied {
				return result, true
			}
		}
	}
	return HookResult{}, false
}

// hgTargetRule runs the delivery or push rule in the checkout the command acts
// on, which may not be the session's own.
func hgTargetRule(ctx context.Context, db *sql.DB, env Envelope, proj string, cfg map[string]any, e ShellEntry, dir string, deliver bool) (HookResult, bool) {
	tdb, tcfg, tproj := db, cfg, proj
	if !hgSameDir(dir, proj) || hgGhRepo(e) != "" {
		t := hgCheckoutOf(ctx, dir)
		if want := hgGhRepo(e); want != "" && want != t.slug {
			where := t.proj
			if where == "" {
				where = dir
			}
			return hgGateDeny(ctx, db, env, "`"+strings.TrimSpace(e.Text)+"` acts on "+want+", but it would run in "+filepath.ToSlash(where)+", which is not that repository's checkout, so its evidence cannot be read. Run it from "+want+"'s checkout: cd <that checkout> && "+strings.TrimSpace(e.Text)+".", "delivery_target", ""), true
		}
		if t.proj == "" {
			return HookResult{}, false
		}
		if !hgSameDir(t.proj, proj) {
			if hgTargetOpener == nil {
				return hgGateDeny(ctx, db, env, "`"+strings.TrimSpace(e.Text)+"` acts on "+filepath.ToSlash(t.proj)+", whose Legion state this hook cannot open. Run it from that checkout.", "delivery_target", ""), true
			}
			odb, ocfg, closeFn := hgTargetOpener(ctx, t.proj)
			defer closeFn()
			tdb, tcfg, tproj = odb, ocfg, t.proj
			if !cfgBool(tcfg, "gate.require_verified_delivery", true) {
				return HookResult{}, false
			}
		}
	}
	lenv := hgLadderEnvFor(tcfg)
	var p hgPolicyProblem
	var bad bool
	if deliver {
		p, bad = hgDeliveryProblem(ctx, tdb, lenv, tproj, tcfg)
	} else {
		p, bad = hgPushProblem(ctx, tdb, lenv, tproj, tcfg, e)
	}
	if !bad {
		return HookResult{}, false
	}
	if tproj != proj {
		p.Reason = strings.TrimSuffix(p.Reason, ".") + " (in " + filepath.ToSlash(tproj) + ")."
	}
	return hgGateDeny(ctx, db, env, p.Reason, p.Code, ""), true
}
