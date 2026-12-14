package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

// compactInstructions is precompact.INSTRUCTIONS.
const compactInstructions = "Compaction rules (legion):\n" +
	"- Keep verbatim: the user's original request and every explicit constraint or preference they stated.\n" +
	"- Keep: decisions made and WHY; approaches that failed and why (so they are not retried); exact file paths, function names and commands that worked; the current plan step and remaining steps; open questions.\n" +
	"- Keep the latest lifecycle state and evidence status (`lg-verify --status`) and the uncommitted-work state.\n" +
	"- Drop: file contents that can be re-read, raw tool output, exploratory dead-end reading, pleasantries.\n" +
	"- End with a 'Next action' line."

const handoffTemplate = "## Goal\n## Done\n## In progress\n## Decisions (and why)\n## Dead ends (do not retry)\n## Next steps (ordered, each with what proves it)\n## Open questions\n"

// livePreCompact writes the resumable handoff with the default configuration.
func livePreCompact(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	return livePreCompactCfg(ctx, db, env, DefaultHookConfig())
}

// livePreCompactCfg ports precompact.handle. A failed snapshot never blocks
// compaction: it is reported as an error for the hook-error log and the
// instructions are still returned.
func livePreCompactCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if env.ProjectRoot == "" || !liveCompactGit(env.ProjectRoot) {
		return HookResult{}, nil
	}
	path := ""
	var snapErr error
	if cfgBool(cfg, "compact.auto_handoff", true) {
		path, snapErr = compactSnapshot(ctx, db, env, cfg)
		if snapErr != nil {
			path = ""
		}
	}
	if env.Host != HostClaude {
		return HookResult{}, snapErr
	}
	text := compactInstructions
	if path != "" {
		text += fmt.Sprintf("\n- A resumable snapshot was saved to %s; mention it in the summary.", path)
	}
	return HookResult{Context: text}, snapErr
}

// livePostCompact summarises the durable state with the default configuration.
func livePostCompact(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	return livePostCompactCfg(ctx, db, env, DefaultHookConfig())
}

// livePostCompactCfg ports postcompact.handle.
func livePostCompactCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	proj := env.ProjectRoot
	if proj == "" || !liveCompactGit(proj) {
		return HookResult{}, nil
	}
	task, life, status := compactLifecycle(ctx, db, hgLadderEnvFor(cfg), cfg, proj)
	lines := []string{fmt.Sprintf("legion: context was compacted. Lifecycle: %s; %s.", life, status)}
	if task != nil {
		line := fmt.Sprintf("active task %s: %s", task.ID, task.Title)
		if len(task.Scope) > 0 {
			scope := task.Scope
			if len(scope) > 8 {
				scope = scope[:8]
			}
			line += "; scope: " + strings.Join(scope, ", ")
		}
		lines = append(lines, line)
	}
	freeze, plan, lane := compactGuard(ctx, db, "freeze"), compactGuard(ctx, db, "plan"), compactGuard(ctx, db, "lane")
	if freeze != "" || plan != "" || lane != "" {
		lines = append(lines, fmt.Sprintf("guards: freeze=%s active-plan=%s lane=%s", compactOr(freeze, "off"), compactOr(plan, "none"), compactOr(lane, "off")))
	}
	if h := latestHandoff(proj); h != "" {
		lines = append(lines, "latest handoff: "+h+" (read it first if the summary is thin)")
	}
	lines = append(lines, cognitionCarry(ctx, db, env, cfg)...)
	return HookResult{Context: strings.Join(lines, "\n")}, nil
}

func compactOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// compactLifecycle is the active task, its lifecycle state ("none" without
// one) and the evidence status text against the required rungs
// (checks.status_text of evidence_view and required_rungs).
func compactLifecycle(ctx context.Context, db *sql.DB, lenv ladder.Env, cfg map[string]any, proj string) (*lifecycle.Task, string, string) {
	view := hgEvidenceView(ctx, db, lenv, proj, cfg)
	depth := hgDepthValue(lenv, cfg, lenv.ChangedPaths(proj, "HEAD"), lenv.ChangedLines(proj, "HEAD"))
	if view.Task != nil {
		depth = max(depth, view.Task.Depth)
	}
	required := ladder.RequiredRungs(max(depth, view.Plan.Depth), cfg, "completion", view.Plan.App, view.Plan.Legacy)
	life := view.State
	if life == "" {
		life = "none"
	}
	return view.Task, life, view.statusText(required)
}

// compactGuard is checks.guard_value; a missing store or key is "".
func compactGuard(ctx context.Context, db *sql.DB, key string) string {
	if db == nil {
		return ""
	}
	var value string
	if db.QueryRowContext(ctx, "SELECT value FROM guards WHERE key = ?", key).Scan(&value) != nil {
		return ""
	}
	return value
}

// hgPyStr renders a decoded JSON value like Python's str().
func hgPyStr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprint(t)
	case bool:
		if t {
			return "True"
		}
		return "False"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func compactCut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func compactJoin(v any) string {
	items, _ := v.([]any)
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, hgPyStr(item))
	}
	return strings.Join(parts, ", ")
}

// compactRecentEvents is precompact.recent_events: dead ends and pushbacks of
// the last hours, oldest first, at most limit.
func compactRecentEvents(ctx context.Context, db *sql.DB, hours int64, limit int) []string {
	if db == nil {
		return nil
	}
	rows, err := db.QueryContext(ctx, "SELECT kind, data_json FROM events WHERE ts >= ? ORDER BY id DESC LIMIT 400", time.Now().Unix()-hours*3600)
	if err != nil {
		return nil
	}
	defer rows.Close()
	type event struct{ kind, data string }
	var newest []event
	for rows.Next() {
		var e event
		if rows.Scan(&e.kind, &e.data) == nil {
			newest = append(newest, e)
		}
	}
	var out []string
	for i := len(newest) - 1; i >= 0; i-- {
		var d map[string]any
		if json.Unmarshal([]byte(newest[i].data), &d) != nil || d == nil {
			d = map[string]any{}
		}
		switch newest[i].kind {
		case "loop":
			out = append(out, fmt.Sprintf("loop-guard trip #%s: %s", hgPyStr(d["nudge"]), hgPyStr(d["reason"])))
		case "gate":
			if dec, _ := d["decision"].(string); dec == "deny" || dec == "ask" {
				out = append(out, fmt.Sprintf("command %s: %s", dec, compactCut(hgPyStr(d["cmd"]), 100)))
			}
		case "stop_unverified":
			out = append(out, "stop-gate pushed back: "+compactJoin(d["reasons"]))
		case "run_halt_deny":
			why := hgPyStr(d["reason"])
			if d["reason"] == nil || why == "" {
				why = hgPyStr(d["code"])
				if d["code"] == nil {
					why = ""
				}
			}
			out = append(out, "run refused: "+compactCut(why, 100))
		case "edit":
			if d["decision"] != nil {
				if dec := hgPyStr(d["decision"]); dec != "ok" && dec != "allow" {
					out = append(out, fmt.Sprintf("edit %s: %s", dec, compactCut(compactJoin(d["paths"]), 100)))
				}
			}
		}
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// compactHandoffFacts is checks.handoff_facts.
func compactHandoffFacts(ctx context.Context, db *sql.DB, lenv ladder.Env, cfg map[string]any, proj string) string {
	base := hgBaseBranch(lenv, proj)
	mb := strings.TrimSpace(lenv.Git(proj, "merge-base", base, "HEAD"))
	if mb == "" {
		mb = base
	}
	commits := hgSplitLines(lenv.Git(proj, "log", "--oneline", "--no-decorate", mb+"..HEAD"))
	dirty := hgSplitLines(lenv.Git(proj, "status", "--porcelain"))
	_, life, status := compactLifecycle(ctx, db, lenv, cfg, proj)
	plan := compactGuard(ctx, db, "plan")
	planLine := "- plan: none"
	if plan != "" {
		planLine = "- plan: `" + plan + "`"
	}
	list := func(label string, items []string, max int) string {
		if len(items) == 0 {
			return "- " + label + ": none"
		}
		if len(items) > max {
			items = items[:max]
		}
		return "- " + label + ":\n  - " + strings.Join(items, "\n  - ")
	}
	return strings.Join([]string{
		fmt.Sprintf("- branch: `%s` (base `%s`)", lenv.CurrentBranch(proj), base),
		planLine,
		"- lifecycle: " + life,
		"- evidence: " + status,
		list("commits on branch", commits, 20),
		list("uncommitted", dirty, 25),
	}, "\n")
}

var handoffSlugBad = regexp.MustCompile(`[^a-z0-9-]+`)

// compactWriteHandoff is checks.write_handoff: it writes
// .legion/handoff/<stamp>-<slug>.md and records a handoff event.
func compactWriteHandoff(ctx context.Context, db *sql.DB, lenv ladder.Env, cfg map[string]any, proj, slug, narrative string) (string, error) {
	dir, err := ladder.LegionDir(proj, "handoff")
	if err != nil {
		return "", err
	}
	slug = strings.Trim(handoffSlugBad.ReplaceAllString(strings.ToLower(slug), "-"), "-")
	if len(slug) > 40 {
		slug = slug[:40]
	}
	if slug == "" {
		slug = "session"
	}
	name := time.Now().Format("2006-01-02-1504") + "-" + slug + ".md"
	if strings.TrimSpace(narrative) == "" {
		narrative = handoffTemplate
	}
	body := fmt.Sprintf("# Handoff: %s\n\n## Facts (auto)\n%s\n\n%s\n", slug, compactHandoffFacts(ctx, db, lenv, cfg, proj), strings.TrimSpace(narrative))
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		return "", err
	}
	rel := ".legion/handoff/" + name
	compactEvent(ctx, db, "handoff", map[string]any{"path": rel}, "", "")
	return rel, nil
}

func compactEvent(ctx context.Context, db *sql.DB, kind string, data map[string]any, session, harness string) {
	if db == nil {
		return
	}
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	var sess, har any
	if session != "" {
		sess = session
	}
	if harness != "" {
		har = harness
	}
	_, _ = db.ExecContext(ctx, "INSERT INTO events (ts,kind,session,harness,task_id,data_json) VALUES (?,?,?,?,NULL,?)", time.Now().Unix(), kind, sess, har, string(b))
}

// compactSnapshot is precompact.snapshot: the resumable, model-free handoff.
func compactSnapshot(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (string, error) {
	proj := env.ProjectRoot
	lenv := hgLadderEnvFor(cfg)
	freeze, plan, careful := compactGuard(ctx, db, "freeze"), compactGuard(ctx, db, "plan"), compactGuard(ctx, db, "careful")
	var open []string
	if plan != "" {
		if raw, err := os.ReadFile(filepath.Join(proj, filepath.FromSlash(plan))); err == nil {
			for _, ln := range strings.Split(strings.ToValidUTF8(string(raw), "�"), "\n") {
				if strings.Contains(ln, "[ ]") {
					open = append(open, strings.TrimSpace(ln))
					if len(open) == 12 {
						break
					}
				}
			}
		}
	}
	prompt := ""
	if db != nil {
		session := env.Session
		if session == "" {
			session = "default"
		}
		_ = db.QueryRowContext(ctx, "SELECT prompt FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", session).Scan(&prompt)
	}
	task, life, _ := compactLifecycle(ctx, db, lenv, cfg, proj)
	trigger := env.Trigger
	if trigger == "" {
		trigger = "auto"
	}
	carefulText := "off"
	if careful != "" {
		carefulText = "on"
	}
	parts := []string{
		"## Snapshot (written automatically before context compaction; no model involved)",
		"- trigger: " + trigger,
		fmt.Sprintf("- guards: freeze=%s careful=%s active plan=%s", compactOr(freeze, "off"), carefulText, compactOr(plan, "none")),
	}
	if task != nil {
		parts = append(parts, fmt.Sprintf("- task %s: %s (lifecycle: %s)", task.ID, task.Title, life))
	}
	if prompt != "" {
		parts = append(parts, "- last user request: "+compactCut(prompt, 300))
	}
	if carried := cognitionCarry(ctx, db, env, cfg); len(carried) > 0 {
		parts = append(parts, "## Open at compaction\n- "+strings.Join(carried, "\n- "))
	}
	if len(open) > 0 {
		parts = append(parts, "## Open plan items\n- "+strings.Join(open, "\n- "))
	}
	if events := compactRecentEvents(ctx, db, 6, 15); len(events) > 0 {
		parts = append(parts, "## Recent legion events (dead ends and pushbacks: do not repeat them)\n- "+strings.Join(events, "\n- "))
	}
	parts = append(parts, "## Next action\nRe-read the plan and this file, check `lg-verify --status`, then continue with the first open item. Fill in Goal / Decisions / Dead ends with `lg-handoff <slug>` at the next boundary.")
	path, err := compactWriteHandoff(ctx, db, lenv, cfg, proj, "auto-compact", strings.Join(parts, "\n"))
	if err != nil {
		return "", err
	}
	compactEvent(ctx, db, "auto_handoff", map[string]any{"path": path, "method": "snapshot"}, env.Session, env.Host)
	return path, nil
}

func liveCompactGit(root string) bool { _, e := os.Stat(filepath.Join(root, ".git")); return e == nil }

// latestHandoff is the newest .md handoff by modification time.
func latestHandoff(root string) string {
	entries, err := os.ReadDir(filepath.Join(root, ".legion", "handoff"))
	if err != nil {
		return ""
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
		return ""
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	return ".legion/handoff/" + files[len(files)-1].name
}
