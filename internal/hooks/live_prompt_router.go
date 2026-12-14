package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/route"
)

// routeFailureWindowS is prompt_router.FAILURE_WINDOW_S.
const routeFailureWindowS = 3600

// livePromptRouter routes a prompt with the default configuration and no
// store. The dispatcher binds livePromptRouterCfg.
func livePromptRouter(ctx context.Context, env Envelope) (HookResult, error) {
	return livePromptRouterCfg(ctx, nil, env, DefaultHookConfig())
}

// livePromptRouterCfg ports prompt_router.handle: classify a typed prompt with
// the shipped rules (tier 0; the hook passes no model decider, as Python did),
// record the route event and inject the route line unless the route is silent.
func livePromptRouterCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
	if env.Prompt == nil || strings.TrimSpace(*env.Prompt) == "" || !cfgBool(cfg, "router.enabled", true) {
		return HookResult{}, nil
	}
	if !route.IsTyped(*env.Prompt) {
		return HookResult{}, nil
	}
	rules, err := route.DefaultRules()
	if err != nil {
		return HookResult{}, err
	}
	rcfg := route.Config{CriticalPaths: cfgStrings(cfg, "depth.critical_paths"), VerifyIgnore: cfgStrings(cfg, "verify.ignore")}
	got, err := route.Classify(*env.Prompt, rcfg, rules, liveRouteFacts(ctx, db, env, cfg))
	if err != nil {
		return HookResult{}, err
	}
	_ = liveEmit(ctx, db, env, "route", map[string]any{
		"role": routeRole(got.Role), "intent": got.Intent, "risk": got.Risk,
		"conditions": map[string]any{"domain": got.Conditions.Domain, "critical_path": got.Conditions.CriticalPath, "failure": got.Conditions.Failure},
		"why":        got.Why, "tier_used": got.TierUsed, "abstained": got.Abstained,
		"session": env.Session, "harness": env.Host,
	})
	if got.Role == "" && got.Risk == "L0" && !got.Conditions.CriticalPath && !got.Conditions.Failure {
		return HookResult{}, nil
	}
	return HookResult{Context: route.RouteLine(got)}, nil
}

func routeRole(role string) any {
	if role == "" {
		return nil
	}
	return role
}

// liveRouteFacts is prompt_router.facts_for: the active task's depth and
// scope, and whether a failure is recorded for the task or branch within the
// last hour. A missing store or task gives the empty facts.
func liveRouteFacts(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) route.Facts {
	var facts route.Facts
	if db == nil {
		return facts
	}
	if ctx == nil {
		ctx = context.Background()
	}
	key := ""
	var taskID string
	var depth sql.NullInt64
	var scope sql.NullString
	err := db.QueryRowContext(ctx, "SELECT id, depth, scope_json FROM tasks WHERE active = 1 ORDER BY created_at DESC LIMIT 1").Scan(&taskID, &depth, &scope)
	if err == nil {
		key = "task:" + taskID
		if depth.Valid && depth.Int64 >= 0 && depth.Int64 <= 3 {
			facts.TaskDepth = int(depth.Int64)
		}
		facts.Paths = liveStringList(scope.String)
	} else if env.ProjectRoot != "" {
		branch := strings.TrimSpace(hgLadderEnvFor(cfg).CurrentBranch(env.ProjectRoot))
		if branch == "" {
			branch = "detached"
		}
		key = "branch:" + branch
	}
	if key == "" {
		return facts
	}
	var count int
	since := time.Now().Unix() - routeFailureWindowS
	if db.QueryRowContext(ctx, "SELECT COUNT(*) FROM failures WHERE task_key = ? AND last_ts >= ?", key, since).Scan(&count) == nil {
		facts.Failure = count > 0
	}
	return facts
}

// liveStringList decodes a JSON array and keeps its string items.
func liveStringList(raw string) []string {
	var items []any
	if json.Unmarshal([]byte(raw), &items) != nil {
		return nil
	}
	var out []string
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
