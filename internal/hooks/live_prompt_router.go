package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/decide"
	"github.com/Orthic-Labs/legion/internal/route"
)

// routeFailureWindowS is prompt_router.FAILURE_WINDOW_S.
const routeFailureWindowS = 3600

// livePromptRouter routes a prompt with the default configuration and no
// store. The dispatcher binds livePromptRouterCfg.
func livePromptRouter(ctx context.Context, env Envelope) (HookResult, error) {
	return livePromptRouterCfg(ctx, nil, env, DefaultHookConfig())
}

// livePromptRouterCfg ports prompt_router.handle: classify a typed prompt, or
// the body of a message another chat sent (C07-R18), with
// the shipped rules (tier 0; the hook passes no model decider, as Python did),
// record the route event and inject the route line unless the route is silent.
func livePromptRouterCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
	if env.Prompt == nil || strings.TrimSpace(*env.Prompt) == "" || !cfgBool(cfg, "router.enabled", true) {
		return HookResult{}, nil
	}
	text, peer := *env.Prompt, false
	if !route.IsTyped(text) {
		body, ok := route.PeerBody(text)
		if !ok {
			return HookResult{}, nil
		}
		text, peer = body, true
	}
	got, tier1, err := routeForPrompt(ctx, db, "", env, cfg, text)
	if err != nil {
		return HookResult{}, err
	}
	hint := map[string]any{
		"role": routeRole(got.Role), "intent": got.Intent, "risk": got.Risk,
		"conditions": map[string]any{"domain": got.Conditions.Domain, "critical_path": got.Conditions.CriticalPath, "failure": got.Conditions.Failure},
		"why":        got.Why, "tier_used": got.TierUsed, "abstained": got.Abstained,
		"session": env.Session, "harness": env.Host, "peer": peer,
	}
	if method := route.MethodHint(got); method != "" {
		hint["skill"] = method
	}
	repeated := routeRepeated(ctx, db, env, hint)
	_ = liveEmit(ctx, db, env, "route", hint)
	if tier1 != nil && cfgBool(cfg, "router.shadow", true) {
		_ = liveEmit(ctx, db, env, "route_shadow", map[string]any{
			"role": routeRole(tier1.Role), "p": tier1.P, "tier0_role": routeRole(got.Role), "session": env.Session,
		})
	}
	if repeated {
		return HookResult{}, nil
	}
	if got.Role == "" && got.Risk == "L0" && !got.Conditions.CriticalPath && !got.Conditions.Failure && route.MethodHint(got) == "" {
		return HookResult{}, nil
	}
	line := route.RouteLine(got)
	if method := route.MethodHint(got); method != "" {
		// The prompt hook can request a specific method but cannot execute
		// the host's Skill tool. Only host tool evidence counts as a call.
		line += "\nLoad " + method + " through the host's skill mechanism before doing this work; if unavailable, report it. This grants no extra authority."
	}
	return HookResult{Context: line}, nil
}

// routeRepeated reports that the session's last route was the same one. The
// session has that hint already, so it is recorded and not shown again.
func routeRepeated(ctx context.Context, db *sql.DB, env Envelope, hint map[string]any) bool {
	if db == nil {
		return false
	}
	var raw string
	if db.QueryRowContext(ctx, "SELECT data_json FROM events WHERE kind = 'route' AND session = ? ORDER BY id DESC LIMIT 1", liveSession(env)).Scan(&raw) != nil {
		return false
	}
	var last map[string]any
	if json.Unmarshal([]byte(raw), &last) != nil {
		return false
	}
	key := func(m map[string]any) string {
		b, _ := json.Marshal([]any{m["role"], m["intent"], m["risk"], m["conditions"], m["skill"]})
		return string(b)
	}
	return key(last) == key(hint)
}

// RouteForProject is prompt_router.route_for: the route of a prompt under the
// project's configuration, with the task and failure facts of db when db is the
// project's repository store.
func RouteForProject(ctx context.Context, db *sql.DB, home, proj, prompt string) (route.Route, error) {
	got, _, err := routeForPrompt(ctx, db, home, Envelope{ProjectRoot: proj}, LoadHookConfig(home, proj), prompt)
	return got, err
}

// routeForPrompt classifies a prompt with the router settings of cfg: tier 0,
// then the model tier through the decision client when router.use_model is on.
// It also returns the model's answer, which shadow mode records.
func routeForPrompt(ctx context.Context, db *sql.DB, home string, env Envelope, cfg map[string]any, prompt string) (route.Route, *route.Tier1Answer, error) {
	rules, err := route.DefaultRules()
	if err != nil {
		return route.Route{}, nil, err
	}
	rcfg := route.Config{CriticalPaths: cfgStrings(cfg, "depth.critical_paths"), VerifyIgnore: cfgStrings(cfg, "verify.ignore")}
	rs := route.RouterSettings{
		Enabled: cfgBool(cfg, "router.enabled", true), UseModel: cfgBool(cfg, "router.use_model", false),
		Shadow: cfgBool(cfg, "router.shadow", true), MinP: cfgNumber(cfg, "router.min_p", 0.70),
	}
	var ask route.Decider
	scaledown := false
	if rs.Enabled && rs.UseModel {
		client := decide.New(decide.Deps{Home: home, Config: decide.FileConfig{Home: home, Project: env.ProjectRoot}})
		ask, scaledown = client.RouteDecider(ctx), client.ScaledownBackend()
	}
	return route.ClassifyModelTraced(prompt, rcfg, rules, liveRouteFacts(ctx, db, env, cfg), rs, ask, scaledown)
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
	} else {
		key = liveBranchKey(env.ProjectRoot, cfg)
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
