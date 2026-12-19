package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

// META_CHURN is a warning, never a block: it fires when work piles up without a
// fresh, passing check. It ships warn-only so each firing is recorded in the
// events table (kind META_CHURN, data = the counts) and the thresholds can be
// calibrated from real use before anything blocks.
const (
	metaChurnEvent = "META_CHURN"
	// metaChurnBaselineEvent is written by `lg-task new` (internal/lgtask,
	// meta_churn_criteria.go): the tree and HEAD the task started from, so edits
	// that already sat in the working tree are not counted as the task's churn.
	metaChurnBaselineEvent = "task_baseline"
	// metaChurnStopKind is the StopResult kind of the warning; it never reopens.
	metaChurnStopKind = "meta_churn"
	// metaChurnMaxLines: more than this many changed lines outside the declared
	// scope warns (300 does not, 301 does).
	metaChurnMaxLines = 300
	// metaChurnMaxCommits: this many commits, or more, without fresh evidence
	// between them warns.
	metaChurnMaxCommits = 2
	metaChurnFileLimit  = 8
)

// metaChurnRef is the point churn is counted from: the tree and HEAD of the last
// fresh evidence, else of the task's start.
type metaChurnRef struct {
	tree, rev, since string
}

// metaChurnFacts are the counts behind one verdict.
type metaChurnFacts struct {
	Lines   int      // changed lines outside the scope, generated files excluded
	Commits int      // commits since the reference
	Files   []string // the outside-scope files behind Lines, sorted
	Since   string
}

// metaChurnReference finds the last fresh evidence of the task: its newest
// evidence record with a passing rung or a passing criterion check. With none, it
// falls back to the baseline recorded when the task started. Neither means the
// task cannot be measured and the check stays silent.
func metaChurnReference(ctx context.Context, db *sql.DB, taskID string) (metaChurnRef, bool) {
	var id int64
	var tree, rev string
	err := db.QueryRowContext(ctx, `
		SELECT e.id, e.tree, e.revision FROM evidence e
		WHERE e.task_id = ? AND (e.highest_rung >= 0 OR EXISTS (
			SELECT 1 FROM evidence_entries n WHERE n.evidence_id = e.id AND n.result = 'pass' AND n.phase = 'verify'))
		ORDER BY e.id DESC LIMIT 1`, taskID).Scan(&id, &tree, &rev)
	if err == nil {
		return metaChurnRef{tree: tree, rev: rev, since: "evidence " + strconv.FormatInt(id, 10)}, true
	}
	var raw string
	if db.QueryRowContext(ctx, `SELECT data_json FROM events WHERE kind = ? AND task_id = ? ORDER BY id DESC LIMIT 1`,
		metaChurnBaselineEvent, taskID).Scan(&raw) != nil {
		return metaChurnRef{}, false
	}
	var base struct {
		Tree string `json:"tree"`
		Head string `json:"head"`
	}
	if json.Unmarshal([]byte(raw), &base) != nil {
		return metaChurnRef{}, false
	}
	return metaChurnRef{tree: base.Tree, rev: base.Head, since: "task start"}, true
}

// metaChurnExcluded reports a path that never counts: state files, build output,
// lock files, and every file the repository lists as generated in frozen-paths.json.
func metaChurnExcluded(proj, path string) bool {
	if strings.HasPrefix(path, ".legion/") || promptGenerated.MatchString(path) || hgLockfile.MatchString(path) {
		return true
	}
	rule, frozen := hgFrozenFor(path, proj)
	return frozen && rule.Kind == "generated"
}

// metaChurnMeasure counts the commits since the reference, and, for a task that
// declares a scope, the changed lines outside it. The lines are the diff between
// the reference tree and the working tree, so edits already present at the
// reference (the baseline) are not in it.
func metaChurnMeasure(ctx context.Context, proj string, cfg map[string]any, lenv ladder.Env, task *lifecycle.Task, ref metaChurnRef) metaChurnFacts {
	f := metaChurnFacts{Since: ref.since}
	if ref.rev != "" {
		if out, ok := stopGit(ctx, proj, []int{0}, "rev-list", "--count", ref.rev+"..HEAD"); ok {
			f.Commits, _ = strconv.Atoi(strings.TrimSpace(out))
		}
	}
	// With no declared scope, nothing is outside it.
	if len(task.Scope) == 0 || ref.tree == "" {
		return f
	}
	cur := lenv.WorktreeTree(proj, ladder.IgnoreList(cfg))
	if cur == "" || cur == ref.tree {
		return f
	}
	out, ok := stopGit(ctx, proj, []int{0}, "diff", "--numstat", "-z", "--no-renames", ref.tree, cur)
	if !ok {
		return f
	}
	for _, rec := range strings.Split(out, "\x00") {
		parts := strings.SplitN(rec, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		added, errA := strconv.Atoi(parts[0])
		removed, errR := strconv.Atoi(parts[1])
		if errA != nil || errR != nil { // a binary file reads "-"
			continue
		}
		path := parts[2]
		if metaChurnExcluded(proj, path) || hgInTaskScope(path, task.Scope) {
			continue
		}
		f.Lines += added + removed
		f.Files = append(f.Files, path)
	}
	sort.Strings(f.Files)
	return f
}

// metaChurnMessage is the warning text, or "" when neither threshold is crossed.
func metaChurnMessage(f metaChurnFacts) string {
	var parts []string
	if f.Lines > metaChurnMaxLines {
		parts = append(parts, fmt.Sprintf("%d changed lines outside the task scope (limit %d)", f.Lines, metaChurnMaxLines))
	}
	if f.Commits >= metaChurnMaxCommits {
		parts = append(parts, fmt.Sprintf("%d commits without fresh evidence between them", f.Commits))
	}
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf("%s: %s since %s. Run legion verify to record a passing check, or amend the task scope. This is a warning; nothing is blocked.",
		metaChurnEvent, strings.Join(parts, " and "), f.Since)
}

// metaChurnRecord stores one warning in the events table for later calibration.
func metaChurnRecord(ctx context.Context, db *sql.DB, env Envelope, taskID string, f metaChurnFacts) {
	files := stopCap(f.Files, metaChurnFileLimit)
	payload, err := json.Marshal(map[string]any{
		"lines": f.Lines, "commits": f.Commits, "since": f.Since, "files": files,
		"limit_lines": metaChurnMaxLines, "limit_commits": metaChurnMaxCommits,
	})
	if err != nil {
		return
	}
	session := env.Session
	if session == "" {
		session = "default"
	}
	_, _ = db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, ?, ?, ?, ?, ?)",
		time.Now().Unix(), metaChurnEvent, session, env.Host, taskID, string(payload))
}

// metaChurnItems is the META_CHURN check of the stop gate. It returns at most one
// non-reopening item, so it can warn and can never block.
func metaChurnItems(ctx context.Context, db *sql.DB, env Envelope, proj string, cfg map[string]any, lenv ladder.Env, task *lifecycle.Task) []StopResult {
	if db == nil || task == nil {
		return nil
	}
	ref, ok := metaChurnReference(ctx, db, task.ID)
	if !ok {
		return nil
	}
	f := metaChurnMeasure(ctx, proj, cfg, lenv, task, ref)
	msg := metaChurnMessage(f)
	if msg == "" {
		return nil
	}
	metaChurnRecord(ctx, db, env, task.ID, f)
	return []StopResult{{Module: "stop_verify", Reopen: false, Reason: msg, Kind: metaChurnStopKind}}
}
