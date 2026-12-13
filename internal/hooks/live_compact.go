package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const compactInstructions = "Compaction rules (legion):\n- Keep verbatim: the user's original request and every explicit constraint or preference they stated.\n- Keep: decisions made and WHY; approaches that failed and why; exact file paths, function names and commands that worked; current plan step, remaining steps and open questions.\n- Keep latest lifecycle state, evidence status and uncommitted-work state.\n- Drop file contents, raw tool output, exploratory dead ends and pleasantries.\n- End with a 'Next action' line."

// livePreCompact writes the durable, resumable handoff used by precompact.py.
// Snapshot failures are deliberately fail-soft: compaction itself must proceed.
func livePreCompact(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if env.ProjectRoot == "" || !liveCompactGit(env.ProjectRoot) {
		return HookResult{}, nil
	}
	path := ""
	if db != nil {
		if p, err := compactSnapshot(ctx, db, env); err == nil {
			path = p
		}
	}
	if env.Host == HostClaude {
		text := compactInstructions
		if path != "" {
			text += fmt.Sprintf("\n- A resumable snapshot was saved to %s; mention it in the summary.", path)
		}
		return HookResult{Context: text}, nil
	}
	return HookResult{}, nil
}

// livePostCompact emits the durable lifecycle/evidence summary after compaction.
func livePostCompact(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if env.ProjectRoot == "" || !liveCompactGit(env.ProjectRoot) {
		return HookResult{}, nil
	}
	state, status, taskID, title, scope, err := compactState(ctx, db)
	if err != nil {
		state, status = "none", "no-evidence"
	}
	lines := []string{fmt.Sprintf("legion: context was compacted. Lifecycle: %s; %s.", state, status)}
	if taskID != "" {
		line := fmt.Sprintf("active task %s: %s", taskID, title)
		if len(scope) > 0 {
			line += "; scope: " + strings.Join(scope, ", ")
		}
		lines = append(lines, line)
	}
	for _, key := range []string{"freeze", "plan", "lane"} {
		_ = key
	}
	if db != nil {
		if g := compactGuards(ctx, db); g != "" {
			lines = append(lines, "guards: "+g)
		}
	}
	if h := latestHandoff(env.ProjectRoot); h != "" {
		lines = append(lines, "latest handoff: "+h+" (read it first if the summary is thin)")
	}
	return HookResult{Context: strings.Join(lines, "\n")}, nil
}

func compactSnapshot(ctx context.Context, db *sql.DB, env Envelope) (string, error) {
	state, status, taskID, title, scope, _ := compactState(ctx, db)
	guards := compactGuards(ctx, db)
	prompt := ""
	if env.Session != "" {
		_ = db.QueryRowContext(ctx, "SELECT prompt FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", env.Session).Scan(&prompt)
	}
	parts := []string{"## Snapshot (written automatically before context compaction; no model involved)", "- trigger: " + env.Trigger, fmt.Sprintf("- lifecycle: %s", state), "- evidence: " + status}
	if taskID != "" {
		parts = append(parts, fmt.Sprintf("- task %s: %s", taskID, title))
		if len(scope) > 0 {
			parts = append(parts, "- scope: "+strings.Join(scope, ", "))
		}
	}
	if prompt != "" {
		parts = append(parts, "- last user request: "+prompt)
	}
	if guards != "" {
		parts = append(parts, "- guards: "+guards)
	}
	parts = append(parts, "## Next action\nRe-read the plan and this file, check `lg-verify --status`, then continue with first open item.")
	dir := filepath.Join(env.ProjectRoot, ".legion", "handoff")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	name := "auto-compact-" + fmt.Sprint(time.Now().UnixNano()) + ".md"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("# Handoff: auto-compact\n\n"+strings.Join(parts, "\n")+"\n"), 0644); err != nil {
		return "", err
	}
	_, _ = db.ExecContext(ctx, "INSERT INTO events (ts,kind,session,harness,data_json) VALUES (?,?,?,?,?)", time.Now().Unix(), "auto_handoff", env.Session, env.Host, `{"method":"snapshot"}`)
	return filepath.ToSlash(filepath.Join(".legion", "handoff", name)), nil
}

func compactState(ctx context.Context, db *sql.DB) (state, status, id, title string, scope []string, err error) {
	if db == nil {
		return "none", "no-evidence", "", "", nil, errors.New("nil database")
	}
	var criteria string
	err = db.QueryRowContext(ctx, `SELECT t.id,t.title,COALESCE(l.to_state,''),t.scope_json FROM tasks t LEFT JOIN lifecycle_now l ON l.task_id=t.id WHERE t.active=1 AND t.status='open' LIMIT 1`).Scan(&id, &title, &state, &criteria)
	if err != nil {
		return "none", "no-evidence", "", "", nil, err
	}
	_ = json.Unmarshal([]byte(criteria), &scope)
	status = "no-evidence"
	var s string
	if db.QueryRowContext(ctx, "SELECT status FROM evidence WHERE task_id=? ORDER BY id DESC LIMIT 1", id).Scan(&s) == nil && s != "" {
		status = s
	}
	return
}

func compactGuards(ctx context.Context, db *sql.DB) string {
	if db == nil {
		return ""
	}
	rows, e := db.QueryContext(ctx, "SELECT key,value FROM guards WHERE key IN ('freeze','plan','lane') ORDER BY key")
	if e != nil {
		return ""
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			out = append(out, fmt.Sprintf("%s=%s", k, v))
		}
	}
	return strings.Join(out, " ")
}
func liveCompactGit(root string) bool { _, e := os.Stat(filepath.Join(root, ".git")); return e == nil }
func latestHandoff(root string) string {
	entries, e := os.ReadDir(filepath.Join(root, ".legion", "handoff"))
	if e != nil || len(entries) == 0 {
		return ""
	}
	return filepath.ToSlash(filepath.Join(".legion", "handoff", entries[len(entries)-1].Name()))
}
