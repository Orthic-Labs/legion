package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// Port of core/hooks/stop_verify.py with the diff checks of checks.analyze
// (weakened tests, freeze, gates, suppressions, cleanup, drift, complexity).

var (
	stopResetStates    = []string{"verifying", "awaiting-run", "verified", "pending-acceptance", "failed", "blocked"}
	stopNoReopenStates = []string{"verified", "complete", "pending-acceptance", "blocked", "halted", "awaiting-run"}

	hgSnapshotPath   = hgRx(`(?i)(^|/)__snapshots__/|\.snap$|(^|/)(golden|goldens|expected|testdata/.*expected)[/.]|\.approved\.\w+$|\.golden$`)
	hgSharedConfig   = hgRx(`(^|/)(pyproject\.toml|package\.json|setup\.cfg|Cargo\.toml|Makefile|justfile)$`)
	hgGateKeys       = hgRx(`(?i)\b(ruff|mypy|pyright|pytest|flake8|pylint|coverage|eslint|tsc|typecheck|type-check|lint|test|strict|clippy|vet|deny|warnings|fail[_-]under|noqa|ignore)\b`)
	stopHunkHeader   = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)
	stopBlobUnusable = regexp.MustCompile(`^(deleted|unreadable.*|py:.*)?$`)
)

type stopLine struct {
	no   int
	text string
}

// hgChange is checks.file_change: the lines a path gained and lost.
type hgChange struct {
	added   []stopLine
	removed []string
	deleted bool
	isNew   bool

	// wsOnly is set when the diff changes only whitespace and blank lines;
	// beforeText is the file as it was before the turn ("" when new).
	wsOnly     bool
	beforeText string
}

// stopGit runs git and returns stdout when the exit code is one of ok.
func stopGit(ctx context.Context, dir string, ok []int, args ...string) (string, bool) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err == nil {
		return string(out), true
	}
	if exit, isExit := err.(*exec.ExitError); isExit {
		for _, code := range ok {
			if exit.ExitCode() == code {
				return string(out), true
			}
		}
	}
	return "", false
}

func stopParseUnified(diff string, res *hgChange) {
	lineno, inHunks := 0, false
	for _, ln := range strings.Split(diff, "\n") {
		if m := stopHunkHeader.FindStringSubmatch(ln); m != nil {
			lineno, _ = strconv.Atoi(m[1])
			inHunks = true
			continue
		}
		if !inHunks {
			continue
		}
		switch {
		case strings.HasPrefix(ln, "+"):
			res.added = append(res.added, stopLine{lineno, ln[1:]})
			lineno++
		case strings.HasPrefix(ln, "-"):
			res.removed = append(res.removed, ln[1:])
		case strings.HasPrefix(ln, "diff "):
			inHunks = false
		}
	}
}

// hgFileChange is checks.file_change. before is the blob hash the turn
// started from ("" when it did not exist then).
func hgFileChange(ctx context.Context, proj, base, path, before string) hgChange {
	full := filepath.Join(proj, filepath.FromSlash(path))
	_, statErr := os.Stat(full)
	res := hgChange{deleted: statErr != nil}
	var old *string
	if !stopBlobUnusable.MatchString(before) {
		if text, ok := stopGit(ctx, proj, []int{0}, "cat-file", "blob", before); ok {
			old = &text
		}
	}
	tracked := false
	if old == nil && base != "" {
		_, tracked = stopGit(ctx, proj, []int{0}, "cat-file", "-e", base+":"+path)
	}
	res.isNew = old == nil && !tracked
	switch {
	case old != nil:
		res.beforeText = *old
	case tracked:
		res.beforeText, _ = stopGit(ctx, proj, []int{0}, "show", base+":"+path)
	}
	if old != nil {
		if res.deleted {
			res.removed = strings.Split(*old, "\n")
			return res
		}
		tmp, err := os.CreateTemp("", "lg-before-")
		if err != nil {
			return res
		}
		defer os.Remove(tmp.Name())
		_, _ = tmp.WriteString(*old)
		_ = tmp.Close()
		diff, _ := stopGit(ctx, proj, []int{0, 1}, "diff", "--no-index", "--no-color", "-U0", tmp.Name(), full)
		stopParseUnified(diff, &res)
		if strings.TrimSpace(diff) != "" {
			_, res.wsOnly = stopGit(ctx, proj, []int{0}, "diff", "--no-index", "--quiet", "-w", "--ignore-blank-lines", tmp.Name(), full)
		}
		return res
	}
	if !tracked {
		info, err := os.Stat(full)
		if err != nil || info.Size() > 400000 {
			return res
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return res
		}
		head := data
		if len(head) > 4096 {
			head = head[:4096]
		}
		if strings.IndexByte(string(head), 0) >= 0 {
			return res
		}
		for i, ln := range strings.Split(strings.ToValidUTF8(string(data), "�"), "\n") {
			res.added = append(res.added, stopLine{i + 1, ln})
		}
		return res
	}
	diff, _ := stopGit(ctx, proj, []int{0}, "diff", "--no-color", "-U0", base, "--", path)
	stopParseUnified(diff, &res)
	if strings.TrimSpace(diff) != "" && !res.deleted {
		_, res.wsOnly = stopGit(ctx, proj, []int{0}, "diff", "--quiet", "-w", "--ignore-blank-lines", base, "--", path)
	}
	return res
}

// hgFindings is the result of checks.analyze.
type hgFindings struct {
	weakening, freeze, gates, suppressions, cleanup, drift, complexity []string
	plan, freezeDir                                                    string
}

func stopCap(items []string, limit int) []string {
	if len(items) > limit {
		return append(append([]string(nil), items[:limit]...), fmt.Sprintf("… and %d more", len(items)-limit))
	}
	return items
}

func stopTrim(s string, n int) string { return compactCut(strings.TrimSpace(s), n) }

// hgAnalyze is checks.analyze.
func hgAnalyze(ctx context.Context, db *sql.DB, proj, base string, touched []string, cfg map[string]any, before map[string]string, task *lifecycle.Task) hgFindings {
	var f hgFindings
	limit := int(ladder.GInt(cfg, "checks.max_items", 8))
	fz := hgGuardValue(ctx, db, "freeze")
	planPath := hgGuardValue(ctx, db, "plan")
	planText := ""
	if planPath != "" {
		full := planPath
		if !filepath.IsAbs(full) {
			full = filepath.Join(proj, filepath.FromSlash(planPath))
		}
		if raw, err := os.ReadFile(full); err == nil {
			planText = string(raw)
		}
	}
	var scope []string
	if task != nil {
		scope = task.Scope
	}
	justify := planText + "\n" + stopTaskJustify(task)
	var changes []hgPathChange
	for _, path := range touched {
		if strings.HasPrefix(path, ".legion/logs/") || strings.HasPrefix(path, ".legion/handoff/") {
			continue
		}
		isTest := hgTestPath.MatchString(path)
		if fz != "" && !(path == fz || strings.HasPrefix(path, strings.TrimRight(fz, "/")+"/")) {
			f.freeze = append(f.freeze, path)
		}
		ch := hgFileChange(ctx, proj, base, path, before[path])
		changes = append(changes, hgPathChange{path, ch})
		var addedText []string
		for _, l := range ch.added {
			addedText = append(addedText, l.text)
		}
		joined := strings.Join(addedText, "\n")
		if isTest {
			nRm := 0
			for _, t := range ch.removed {
				nRm += len(hgAssertRx.FindAllStringIndex(t, -1))
			}
			nAdd := len(hgAssertRx.FindAllStringIndex(joined, -1))
			if ch.deleted && nRm > 0 {
				f.weakening = append(f.weakening, fmt.Sprintf("%s: test file deleted (%d assertion(s))", path, nRm))
			} else if nRm > nAdd {
				f.weakening = append(f.weakening, fmt.Sprintf("%s: %d fewer assertion(s) than before", path, nRm-nAdd))
			}
			for _, l := range ch.added {
				if hgSkipRx.MatchString(l.text) {
					f.weakening = append(f.weakening, fmt.Sprintf("%s:%d: adds a skip/only marker: %s", path, l.no, stopTrim(l.text, 70)))
				} else if hgIsTautology(l.text) {
					repeated := false
					for _, r := range ch.removed {
						if hgIsTautology(r) && strings.TrimSpace(r) == strings.TrimSpace(l.text) {
							repeated = true
						}
					}
					if !repeated {
						f.weakening = append(f.weakening, fmt.Sprintf("%s:%d: assertion that can't fail: %s", path, l.no, stopTrim(l.text, 70)))
					}
				}
			}
		}
		switch {
		case hgGatePath.MatchString(path):
			f.gates = append(f.gates, path+": quality-gate / CI config changed")
		case hgSnapshotPath.MatchString(path):
			f.gates = append(f.gates, path+": expected-output / snapshot file changed")
		case hgSharedConfig.MatchString(path):
			var hits []string
			for _, l := range ch.added {
				if hgGateKeys.MatchString(l.text) {
					hits = append(hits, l.text)
				}
			}
			for _, t := range ch.removed {
				if hgGateKeys.MatchString(t) {
					hits = append(hits, t)
				}
			}
			if len(hits) > 0 {
				f.gates = append(f.gates, fmt.Sprintf("%s: gate settings changed (%s)", path, stopTrim(hits[0], 60)))
			}
		}
		for _, l := range ch.added {
			if hgSuppress.MatchString(l.text) {
				f.suppressions = append(f.suppressions, fmt.Sprintf("%s:%d: %s", path, l.no, stopTrim(l.text, 70)))
			}
		}
		if !isTest {
			f.cleanup = append(f.cleanup, hgCleanup(path, ch.added, ch)...)
		}
		if !isTest && !hgLockfile.MatchString(path) {
			if planPath != "" && planText != "" && !hgMentioned(path, planText) {
				f.drift = append(f.drift, path)
			} else if len(scope) > 0 && !hgInTaskScope(path, scope) {
				f.drift = append(f.drift, path+" (outside task scope)")
			}
		}
	}
	if cfgBool(cfg, "checks.complexity", true) {
		f.complexity = hgComplexity(changes, justify, int(ladder.GInt(cfg, "checks.max_new_files", 3)), proj)
	}
	f.weakening, f.freeze, f.gates = stopCap(f.weakening, limit), stopCap(f.freeze, limit), stopCap(f.gates, limit)
	f.suppressions, f.cleanup = stopCap(f.suppressions, limit), stopCap(f.cleanup, limit)
	f.drift, f.complexity = stopCap(f.drift, limit), stopCap(f.complexity, limit)
	f.plan = planPath
	if f.plan == "" && task != nil && len(scope) > 0 {
		f.plan = "task " + task.ID
	}
	f.freezeDir = fz
	return f
}

// stopItem is the {"reopen", "reason", "kind"} dict of stop_verify.
func stopItem(reason, kind string, reopen bool) StopResult {
	return StopResult{Module: "stop_verify", Reopen: reopen, Reason: reason, Kind: kind}
}

func stopSection(label string, entries []string, tail string) string {
	return fmt.Sprintf("%s: %s. %s", label, strings.Join(entries, "; "), tail)
}

// stopTaskNamesPath is checks.task_names_path: a task that names a path in
// its criteria or scope has accepted that path's change.
func stopTaskNamesPath(task *lifecycle.Task, rel string) bool {
	if task == nil {
		return false
	}
	raw, _ := json.Marshal(task.Criteria)
	if strings.Contains(string(raw), rel) {
		return true
	}
	for _, g := range task.Scope {
		if hgInTaskScope(rel, []string{g}) {
			return true
		}
	}
	return false
}

func stopIntegrityItems(f hgFindings, cfg map[string]any, task *lifecycle.Task) []StopResult {
	var items []StopResult
	var weak []string
	for _, w := range f.weakening {
		if !stopTaskNamesPath(task, strings.SplitN(w, ":", 2)[0]) {
			weak = append(weak, w)
		}
	}
	if cfgBool(cfg, "checks.weakening", true) && len(weak) > 0 {
		items = append(items, stopItem(stopSection("Tests weakened", weak, "Restore them, or have the task name each change."), "integrity", true))
	}
	if cfgBool(cfg, "checks.freeze", true) && len(f.freeze) > 0 {
		items = append(items, stopItem(fmt.Sprintf("Changed outside the frozen area `%s/`: %s. Revert those, or ask the owner to widen the freeze.", f.freezeDir, strings.Join(f.freeze, ", ")), "integrity", true))
	}
	if cfgBool(cfg, "checks.gates", true) && len(f.gates) > 0 {
		items = append(items, stopItem(stopSection("Quality gates or expected outputs changed", f.gates, "Say why each change is right, not just convenient."), "integrity", true))
	}
	if cfgBool(cfg, "checks.suppressions", true) && len(f.suppressions) > 0 {
		items = append(items, stopItem(stopSection("Suppressions added", f.suppressions, "Fix the cause or justify each."), "integrity", true))
	}
	return items
}

func stopOtherItems(f hgFindings, cfg map[string]any) []StopResult {
	var items []StopResult
	if cfgBool(cfg, "checks.cleanup", true) && len(f.cleanup) > 0 {
		items = append(items, stopItem(stopSection("Cleanup", f.cleanup, "Remove these, or say why each must stay."), "cleanup", true))
	}
	if cfgBool(cfg, "checks.drift", true) && len(f.drift) > 0 {
		items = append(items, stopItem(fmt.Sprintf("Outside the active plan or task (%s): %s. Justify each in your reply or revert it.", f.plan, strings.Join(f.drift, ", ")), "drift", true))
	}
	if cfgBool(cfg, "checks.complexity", true) && len(f.complexity) > 0 {
		items = append(items, stopItem(stopSection("Complexity added", f.complexity, "Name the requirement each one serves, or remove it."), "complexity", true))
	}
	return items
}

// stopStateCurrent is stop_verify._state_current.
func stopStateCurrent(lst *lifecycle.Store, lenv ladder.Env, cfg map[string]any, proj, taskID, life string) bool {
	tree := lenv.WorktreeTree(proj, ladder.IgnoreList(cfg))
	if tree == "" {
		return false
	}
	if row, err := lst.Row("SELECT evidence_id FROM lifecycle WHERE task_id = ? ORDER BY id DESC LIMIT 1", taskID); err == nil && row != nil && !row.Null("evidence_id") {
		if ev, err := lst.Row("SELECT tree, invalidated_at FROM evidence WHERE id = ?", row.Int("evidence_id")); err == nil && ev != nil {
			if ev.Str("tree") == tree && ev.Null("invalidated_at") {
				return true
			}
		}
	}
	if life == "blocked" {
		row, err := lst.Row("SELECT to_state, reason FROM lifecycle WHERE task_id = ? ORDER BY id DESC LIMIT 1", taskID)
		return err == nil && row != nil && row.Str("to_state") == "blocked" && row.Str("reason") == lifecycle.BlockedAtTree+tree
	}
	if life != "awaiting-run" {
		return false
	}
	run, err := lst.Row("SELECT 1 AS ok FROM runs WHERE repo_key = ? AND tree = ? AND status = 'submitted' LIMIT 1", lifecycle.RepoKey(proj), tree)
	return err == nil && run != nil
}

// stopSyncLifecycle is stop_verify._sync_lifecycle.
func stopSyncLifecycle(lst *lifecycle.Store, lenv ladder.Env, cfg map[string]any, proj string, turnDepth int) {
	task, err := lst.EnsureImplicitTask(lenv.CurrentBranch(proj), turnDepth)
	if err != nil || task == nil {
		return
	}
	life, _ := lst.StateOf(task.ID)
	if hgContains(stopResetStates, life) && !stopStateCurrent(lst, lenv, cfg, proj, task.ID, life) {
		lst.Move(task.ID, "active", "a relevant edit changed the tree")
		life = "active"
	}
	if life == "active" {
		lst.Move(task.ID, "implemented", "a turn ended with a diff against its start")
	}
	_, _ = lst.Update("tasks", map[string]any{"depth": turnDepth}, "id = ? AND depth < ?", task.ID, turnDepth)
}

type stopTurn struct {
	head, fp, filesJSON string
	reopened            int64
}

func stopLatestTurn(ctx context.Context, db *sql.DB, session string) (stopTurn, bool) {
	var t stopTurn
	var head sql.NullString
	err := db.QueryRowContext(ctx, "SELECT head, fp, files_json, reopened FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", session).Scan(&head, &t.fp, &t.filesJSON, &t.reopened)
	if err != nil {
		return t, false
	}
	t.head = head.String
	return t, true
}

// stopTouched is lg._touched_files.
func stopTouched(before, after map[string]string, proj string) []string {
	names := map[string]bool{}
	for n := range before {
		names[n] = true
	}
	for n := range after {
		names[n] = true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	var out []string
	for _, f := range sorted {
		b, hadBefore := before[f]
		a, hasAfter := after[f]
		if hasAfter && (!hadBefore || a != b) {
			out = append(out, f)
		} else if !hasAfter && hadBefore && b != "deleted" {
			if _, err := os.Stat(filepath.Join(proj, filepath.FromSlash(f))); err != nil {
				out = append(out, f)
			}
		}
	}
	return out
}

// liveStopChecksCfg ports stop_verify.handle_all. repo, when set, carries the
// newer-schema flag of the repository store.
func liveStopChecksCfg(ctx context.Context, db *sql.DB, repo *state.Store, env Envelope, cfg map[string]any) ([]StopResult, error) {
	if db == nil {
		return liveStopChecks(ctx, db, env)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if !cfgBool(cfg, "stop_verify.enabled", true) || (repo != nil && repo.Newer) {
		return nil, nil
	}
	proj := env.ProjectRoot
	if proj == "" {
		proj = env.Cwd
	}
	if proj == "" || !livePromptIsGit(ctx, proj) {
		return nil, nil
	}
	session := env.Session
	if session == "" {
		session = "default"
	}
	turn, ok := stopLatestTurn(ctx, db, session)
	if !ok {
		return nil, nil
	}
	lenv := hgLadderEnvFor(cfg)
	now := livePromptFiles(ctx, proj)
	if turn.head != "" {
		// Commits made during the turn: files that differ from the turn's head.
		for _, name := range hgSplitLines(lenv.Git(proj, "diff", "--name-only", turn.head)) {
			if _, seen := now[name]; seen || strings.HasPrefix(name, ".legion/") || promptGenerated.MatchString(name) {
				continue
			}
			if _, err := os.Stat(filepath.Join(proj, filepath.FromSlash(name))); err != nil {
				now[name] = "deleted"
			} else if h := strings.TrimSpace(livePromptGit(ctx, proj, "hash-object", "--", name)); h != "" {
				now[name] = h
			}
		}
	}
	fp := livePromptTree(ctx, proj)
	if fp == "" {
		fp = livePromptFingerprint(lenv.HeadSHA(proj), now)
	}
	before := map[string]string{}
	_ = json.Unmarshal([]byte(turn.filesJSON), &before)
	touched := stopTouched(before, now, proj)
	ignore := ladder.IgnoreList(cfg)
	var relevant []string
	for _, p := range touched {
		if !ladder.Ignored(p, ignore) {
			relevant = append(relevant, p)
		}
	}
	changed := fp != turn.fp || len(touched) > 0
	lst := lifecycle.Wrap(ctx, &state.Store{DB: db, Kind: "repo"}, "stop_verify")
	lst.Proj = proj
	if len(relevant) > 0 || (changed && len(touched) == 0) {
		depth := hgDepthValue(lenv, cfg, lenv.ChangedPaths(proj, "HEAD"), lenv.ChangedLines(proj, "HEAD"))
		stopSyncLifecycle(lst, lenv, cfg, proj, depth)
	}
	if !changed {
		return nil, nil
	}
	task, _ := lst.ActiveTask()
	var f hgFindings
	if cfgBool(cfg, "checks.enabled", true) {
		f = hgAnalyze(ctx, db, proj, turn.head, touched, cfg, before, task)
	}
	items := stopIntegrityItems(f, cfg, task)
	items = append(items, planOrderItems(ctx, db, env, proj, cfg, touched)...)
	if cfgBool(cfg, "stop_verify.require_full", true) || cfgBool(cfg, "stop_verify.require_commands", true) {
		view := hgEvidenceView(ctx, db, lenv, proj, cfg)
		life := view.State
		depth := hgDepthValue(lenv, cfg, lenv.ChangedPaths(proj, "HEAD"), lenv.ChangedLines(proj, "HEAD"))
		if view.Task != nil {
			depth = max(depth, view.Task.Depth)
		}
		required := ladder.RequiredRungs(max(depth, view.Plan.Depth), cfg, "completion", view.Plan.App, view.Plan.Legacy)
		verified := len(required) == 0
		if !verified && view.Valid {
			verified = true
			for _, r := range required {
				if !view.passes(r, false) {
					verified = false
				}
			}
		}
		tree := ""
		var open []openCriterion
		if view.Task != nil && len(view.Task.Criteria) > 0 {
			tree = lenv.WorktreeTree(proj, ladder.IgnoreList(cfg))
			open = unprovenCriteria(ctx, db, view.Task, tree)
		}
		proven := unprovenCommandCount(open) == 0
		heldByState := view.Task != nil && hgContains([]string{"verified", "complete", "pending-acceptance"}, life) && view.Valid
		if !(verified && proven) && !(heldByState && proven) {
			text := view.statusText(required)
			if tree == "" {
				tree = lenv.WorktreeTree(proj, ladder.IgnoreList(cfg))
			}
			short := tree
			if len(short) > 7 {
				short = short[:7]
			}
			shown := life
			if shown == "" {
				shown = "none"
			}
			highest := -1
			if view.Rec != nil {
				highest = view.Rec.HighestRung
			}
			var item StopResult
			if !cognitionEnabled(cfg) && (proven || !verified) {
				open = nil
			}
			if len(open) > 0 && cognitionEnabled(cfg) {
				cognitionLog(ctx, db, env, cognitionNote{Handler: "stop_verify", Type: "check", Trigger: "unproven_criteria", Criterion: criteriaIDs(open), Task: view.Task.ID})
			}
			switch {
			case len(open) > 0 && (ladder.IsManaged(cfg) || hgContains(stopNoReopenStates, life) || turn.reopened >= 1):
				item = stopItem(fmt.Sprintf("Lifecycle: %s; unproven criteria: %s.", shown, criteriaText(open)), "verification", false)
			case len(open) > 0:
				item = stopItem(fmt.Sprintf("Verification: tree %s is not verified (lifecycle: %s). Unproven criteria: %s. Prove each with lg-verify, or report each as pass, fail, blocked or not-run.", short, shown, criteriaText(open)), "verification", true)
			case ladder.IsManaged(cfg) || hgContains(stopNoReopenStates, life) || turn.reopened >= 1:
				item = stopItem(fmt.Sprintf("Lifecycle: %s; %s.", shown, text), "verification", false)
			case highest < 0:
				item = stopItem(fmt.Sprintf("Verification: tree %s is unverified; no rung has passed (lifecycle: %s). Report each check as pass, fail, blocked or not-run.", short, shown), "verification", true)
			default:
				item = stopItem(fmt.Sprintf("Verification: tree %s is not verified (lifecycle: %s). Report each check as pass, fail, blocked or not-run.", short, shown), "verification", true)
			}
			items = append([]StopResult{item}, items...)
		}
	}
	items = append(items, stopOtherItems(f, cfg)...)
	if task, _ = lst.ActiveTask(); task != nil {
		other := false
		for _, it := range items {
			if it.Kind != "verification" {
				other = true
			}
		}
		if life, _ := lst.StateOf(task.ID); other && (life == "verified" || life == "pending-acceptance") {
			lst.Move(task.ID, "active", "the diff checks found problems in this turn's edits")
			lst.Move(task.ID, "implemented", "a turn ended with a diff against its start")
		}
	}
	// META_CHURN warns only (Reopen is false) and comes last, so the diff
	// checks above never see it as a reason to reopen the task.
	items = append(items, metaChurnItems(ctx, db, env, proj, cfg, lenv, task)...)
	return items, nil
}
