package lgtask

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/evidence"
	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/repoctx"
	"github.com/Orthic-Labs/legion/internal/route"
	"github.com/Orthic-Labs/legion/internal/state"
)

// lg-ctx, ported from bin/lg-ctx: a one-screen view of the repository, the
// active task and the evidence state.

// ctxLadderEnv is the ladder environment of lg-ctx: git facts from GitEnv plus
// the router's depth classifier (checks.depth_value), which GitEnv lacks. It is
// the same classifier wiring as the hooks' hgLadderEnv.
type ctxLadderEnv struct{ ladder.GitEnv }

// DepthFromDiff is classify.depth_from_diff over the paths' own signals when
// the seam supplied none.
func (c ctxLadderEnv) DepthFromDiff(paths []string, changedLines int, packages []string, newDep, publicAPI bool, cfg map[string]any) (int, bool) {
	sig := route.DepthSignals(paths)
	if len(packages) == 0 {
		packages = sig.Packages
	}
	critical, _ := state.AsStrings(ladder.G(cfg, "depth.critical_paths", nil))
	ignore, _ := state.AsStrings(ladder.G(cfg, "verify.ignore", nil))
	level := route.DepthFromDiff(paths, changedLines, packages, newDep || sig.NewDependency, publicAPI || sig.PublicAPI,
		route.Config{CriticalPaths: critical, VerifyIgnore: ignore})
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

// ctxNumstat is checks.numstat_lines.
func ctxNumstat(text string) int {
	total := 0
	for _, ln := range splitLines(text) {
		parts := strings.Split(ln, "\t")
		if len(parts) >= 3 {
			for _, p := range parts[:2] {
				if p == "" {
					continue
				}
				digits := true
				for _, r := range p {
					if r < '0' || r > '9' {
						digits = false
						break
					}
				}
				if digits {
					n := 0
					for _, r := range p {
						n = n*10 + int(r-'0')
					}
					total += n
				}
			}
		}
	}
	return total
}

// ctxWorktreeDepth is checks.worktree_depth without its cache: the depth of the
// working tree against HEAD, untracked files included in the paths only.
func ctxWorktreeDepth(lenv ladder.Env, proj string, cfg map[string]any) int {
	names := map[string]bool{}
	for _, n := range splitLines(lenv.Git(proj, "diff", "--name-only", "HEAD")) {
		names[n] = true
	}
	for _, n := range splitLines(lenv.Git(proj, "ls-files", "--others", "--exclude-standard")) {
		names[n] = true
	}
	var paths []string
	for n := range names {
		if n != "" && !strings.HasPrefix(n, ".legion/logs/") && !strings.HasPrefix(n, ".legion/handoff/") {
			paths = append(paths, n)
		}
	}
	sort.Strings(paths)
	lines := ctxNumstat(lenv.Git(proj, "diff", "--numstat", "HEAD"))
	return ladder.DepthOf(lenv, cfg, ladder.Facts{Paths: paths, ChangedLines: lines}, 0)
}

// ctxGuard is checks.guard_value: nil when the store, the table or the key is
// missing.
func (e *Env) ctxGuard(proj, key string) *string {
	st := e.existingRepo(proj)
	if st == nil {
		return nil
	}
	defer st.Close()
	row, err := st.One(e.ctx(), "SELECT value FROM guards WHERE key = ?", key)
	if err != nil || row == nil {
		return nil
	}
	v := row.Str("value")
	return &v
}

// ctxEvidence is checks.status_text(checks.evidence_view(...), required_rungs(
// cfg, depth, proj=proj)) for the active open task, plus the task's lifecycle
// state ("" for none).
func (e *Env) ctxEvidence(lenv ladder.Env, proj string, cfg map[string]any) (life, status string) {
	tree := lenv.WorktreeTree(proj, ladder.IgnoreList(cfg))
	var task *lifecycle.Task
	passed := map[string]bool{}
	if st := e.openExistingLifecycle(proj); st != nil {
		defer st.Close()
		if t, err := st.ActiveTask(); err == nil && t != nil && t.Status == "open" {
			task = t
			life, _ = st.StateOf(t.ID)
			if rec, lerr := evidence.Latest(st, t.ID, ""); lerr == nil && rec != nil {
				cur := evidence.CurrentValues(lenv, proj, cfg, t, tree)
				if len(evidence.InvalidReasons(*rec, cur, 0)) == 0 {
					for name, r := range rec.Rungs {
						if r.Result == "pass" {
							passed[name] = true
						}
					}
				}
			}
		}
	}
	depth := ctxWorktreeDepth(lenv, proj, cfg)
	if task != nil && task.Depth > depth {
		depth = task.Depth
	}
	plan := evidence.BuildPlan(lenv, proj, cfg, task, "completion", tree, nil)
	required := ladder.RequiredRungs(max(depth, plan.Depth), cfg, "completion", plan.App, plan.Legacy)
	return life, handoffStatusText(passed, required)
}

func ctxHas(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func ctxSortedDir(path string) []string {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, en := range entries {
		names = append(names, en.Name())
	}
	sort.Strings(names)
	return names
}

func ctxRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

func ctxBase(p string) string {
	if i := strings.LastIndexAny(p, "/\\"); i >= 0 {
		return p[i+1:]
	}
	return p
}

// ctxPR runs `gh pr view` like lg-ctx --pr; nil on any failure.
func (e *Env) ctxPR(proj string) state.OMap {
	ctx, cancel := context.WithTimeout(e.ctx(), 8*time.Second)
	defer cancel()
	cmd := state.Command(ctx, proj, "gh", "pr", "view", "--json", "number,state,title,isDraft,statusCheckRollup,reviewDecision")
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	v, err := state.DecodeOrdered(strings.ToValidUTF8(string(raw), "\uFFFD"))
	if err != nil {
		return nil
	}
	data, ok := v.(state.OMap)
	if !ok {
		return nil
	}
	number, ok1 := data.Get("number")
	st, ok2 := data.Get("state")
	title, ok3 := data.Get("title")
	if !ok1 || !ok2 || !ok3 {
		return nil
	}
	draft, _ := data.Get("isDraft")
	review, _ := data.Get("reviewDecision")
	counted := state.OMap{}
	rollup, _ := data.Get("statusCheckRollup")
	if list, isList := rollup.([]any); isList {
		for _, item := range list {
			c, isMap := item.(state.OMap)
			if !isMap {
				continue
			}
			k := "?"
			for _, field := range []string{"conclusion", "state", "status"} {
				if fv, _ := c.Get(field); truthyAny(fv) {
					k = pyStr(fv)
					break
				}
			}
			k = strings.ToLower(k)
			n := 0
			if cur, found := counted.Get(k); found {
				n = cur.(int)
			}
			counted = counted.Set(k, n+1)
		}
	}
	return state.OMap{{Key: "number", Value: number}, {Key: "state", Value: st}, {Key: "title", Value: title},
		{Key: "draft", Value: draft}, {Key: "review", Value: review}, {Key: "checks", Value: counted}}
}

// pyDictRepr is str(dict) for the string-to-int check counts.
func pyDictRepr(m state.OMap) string {
	parts := make([]string, len(m))
	for i, kv := range m {
		parts[i] = "'" + kv.Key + "': " + pyStr(kv.Value)
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// RunCtx is bin/lg-ctx.
func RunCtx(e *Env, args []string) int {
	asJSON := ctxHas(args, "--json")
	proj := e.Project()
	if !repoctx.IsGit(proj) {
		e.outln("lg-ctx: not a git repository")
		return 0
	}
	cfg, _ := e.LoadConfig(proj)
	lenv := ctxLadderEnv{ladder.GitEnv{
		HomeDir: e.Home,
		Config:  func(string) map[string]any { return cfg },
		Timeout: 8 * time.Second,
	}}
	git := func(a ...string) string { return repoctx.Git(proj, 5*time.Second, a...) }
	branch := repoctx.CurrentBranch(proj)
	base := repoctx.BaseBranch(proj)
	counts := strings.Fields(git("rev-list", "--left-right", "--count", base+"...HEAD"))
	counts = append(counts, "?", "?")
	behind, ahead := counts[0], counts[1]
	upstream := strings.TrimSpace(git("rev-parse", "--abbrev-ref", "@{u}"))
	if upstream == "" {
		upstream = "none"
	}
	var modified, untracked, codeDirty []string
	for _, s := range splitLines(git("status", "--porcelain")) {
		name := ""
		if len(s) > 3 {
			name = s[3:]
		}
		if strings.HasPrefix(s, "??") {
			untracked = append(untracked, name)
		} else {
			modified = append(modified, name)
		}
	}
	for _, f := range append(append([]string{}, modified...), untracked...) {
		if repoctx.CodeExt.MatchString(f) {
			codeDirty = append(codeDirty, f)
		}
	}
	life, evid := e.ctxEvidence(lenv, proj, cfg)
	chain, _ := ladder.DetectEntries(proj, cfg)
	mb := strings.TrimSpace(git("merge-base", base, "HEAD"))
	if mb == "" {
		mb = base
	}
	stat := strings.TrimSpace(git("diff", "--shortstat", mb))
	recent := splitLines(strings.TrimSpace(git("log", "--oneline", "-5", "--no-decorate")))
	freeze := e.ctxGuard(proj, "freeze")
	planGuard := e.ctxGuard(proj, "plan")
	handoffs := ctxSortedDir(filepath.Join(proj, ".legion", "handoff"))
	plans := ctxSortedDir(filepath.Join(proj, ".legion", "plans"))
	var pr state.OMap
	if ctxHas(args, "--pr") {
		pr = e.ctxPR(proj)
	}
	var plan, handoff any
	switch {
	case planGuard != nil && *planGuard != "":
		plan = *planGuard
	case len(plans) > 0:
		plan = ".legion/plans/" + plans[len(plans)-1]
	}
	if len(handoffs) > 0 {
		handoff = ".legion/handoff/" + handoffs[len(handoffs)-1]
	}
	if asJSON {
		var lifeVal, freezeVal, prVal any
		if life != "" {
			lifeVal = life
		}
		if freeze != nil {
			freezeVal = *freeze
		}
		if pr != nil {
			prVal = pr
		}
		first := func(items []string, n int) []string {
			out := []string{}
			for i, it := range items {
				if i >= n {
					break
				}
				out = append(out, it)
			}
			return out
		}
		info := state.OMap{
			{Key: "repo", Value: ctxBase(proj)}, {Key: "branch", Value: branch}, {Key: "base", Value: base},
			{Key: "ahead", Value: ahead}, {Key: "behind", Value: behind}, {Key: "upstream", Value: upstream},
			{Key: "modified", Value: len(modified)}, {Key: "untracked", Value: len(untracked)},
			{Key: "code_dirty", Value: first(codeDirty, 15)}, {Key: "lifecycle", Value: lifeVal},
			{Key: "evidence", Value: evid}, {Key: "toolchain", Value: chain}, {Key: "diff_vs_base", Value: stat},
			{Key: "recent", Value: first(recent, len(recent))}, {Key: "freeze", Value: freezeVal}, {Key: "plan", Value: plan},
			{Key: "handoff", Value: handoff}, {Key: "pr", Value: prVal},
		}
		e.outln(state.PyJSON(info, state.DefaultStyle))
		return 0
	}
	e.out("repo: %s  branch: %s  base: %s  ahead %s / behind %s  upstream: %s\n", ctxBase(proj), branch, base, ahead, behind, upstream)
	tail := ""
	if len(codeDirty) > 0 {
		shown := codeDirty
		if len(shown) > 6 {
			shown = shown[:6]
		}
		tail = "  -> " + strings.Join(shown, ", ")
	}
	e.out("dirty: %d modified, %d untracked (code: %d)%s\n", len(modified), len(untracked), len(codeDirty), tail)
	lifeText, freezeText := life, "off"
	if lifeText == "" {
		lifeText = "none"
	}
	if freeze != nil && *freeze != "" {
		freezeText = *freeze
	}
	e.out("lifecycle: %s   evidence: %s   freeze: %s\n", lifeText, evid, freezeText)
	e.out("toolchain: %s\n", chain)
	if stat != "" {
		e.outln("vs base: " + stat)
	}
	if len(recent) > 0 {
		shown := recent
		if len(shown) > 4 {
			shown = shown[:4]
		}
		cut := make([]string, len(shown))
		for i, r := range shown {
			cut[i] = ctxRunes(r, 60)
		}
		e.outln("recent: " + strings.Join(cut, " | "))
	}
	if pr != nil {
		number, _ := pr.Get("number")
		prState, _ := pr.Get("state")
		draft, _ := pr.Get("draft")
		title, _ := pr.Get("title")
		review, _ := pr.Get("review")
		checks, _ := pr.Get("checks")
		isDraft := ""
		if truthyAny(draft) {
			isDraft = " draft"
		}
		e.out("pr: #%s %s%s \"%s\" review=%s checks=%s\n", pyStr(number), pyStr(prState), isDraft,
			ctxRunes(pyStr(title), 60), pyStr(review), pyDictRepr(checks.(state.OMap)))
	}
	if plan != nil {
		e.outln("plan: " + plan.(string))
	}
	if handoff != nil {
		e.outln("handoff: " + handoff.(string))
	}
	return 0
}
