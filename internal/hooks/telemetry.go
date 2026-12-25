package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// timed is awaitHandler with the check's time and answer kept for telemetry.
func timed[T any](ctx context.Context, name string, invoke func() (T, error), answer func(T) (decision, code string, acted bool)) (T, error) {
	run := telemetry.From(ctx)
	if run == nil {
		return awaitHandler(ctx, invoke)
	}
	began := time.Now()
	out, err := awaitHandler(ctx, invoke)
	decision, code, acted := answer(out)
	run.Step(name, time.Since(began), decision, code, acted, err)
	return out, err
}

func resultAnswer(r HookResult) (string, string, bool) {
	decision := decisionOf(r)
	return decision, codeOf(r.Code), decision != telemetry.None && decision != telemetry.Allow || r.Code != nil || r.ReplaceOutput != nil
}

func stopAnswer(found []StopResult) (string, string, bool) {
	for _, r := range found {
		if r.Reopen {
			return telemetry.Deny, r.Kind, true
		}
	}
	if len(found) > 0 {
		return telemetry.Nudge, found[0].Kind, true
	}
	return telemetry.None, "", false
}

// decisionOf says what a result answers. An ask holds the call back until the
// person agrees, so it is no allow.
func decisionOf(r HookResult) string {
	switch {
	case r.Decision == "deny" || r.Decision == "halt" || r.Decision == "ask":
		return telemetry.Deny
	case r.Context != "" || r.UserMessage != "":
		return telemetry.Nudge
	case r.Decision == "allow":
		return telemetry.Allow
	}
	return telemetry.None
}

func codeOf(code any) string {
	if code == nil {
		return ""
	}
	return fmt.Sprint(code)
}

// execer is a database, a connection or a transaction.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// logEvent keeps an event in the repository's store and as an action in
// telemetry. Without a store only telemetry has it.
func logEvent(ctx context.Context, db execer, at int64, kind string, session, harness, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if d, ok := db.(*sql.DB); !ok || d != nil {
		if _, err := db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, ?, ?, ?, NULL, ?)", at, kind, session, harness, string(raw)); err != nil {
			return err
		}
	}
	switch kind {
	case "debug_nudged", "commit_nudged": // the hint itself is recorded once it was sent
	case "skill_call":
		telemetry.From(ctx).Act(telemetry.SkillCalled, data)
	default:
		telemetry.From(ctx).Act(kind, data)
	}
	return nil
}

func skillAct(ctx context.Context, kind, skill, reason string) {
	telemetry.From(ctx).Act(kind, map[string]string{"skill": skill, "reason": reason})
}

// suggested records the skill hints that are in an answer the harness got.
func suggested(run *telemetry.Run, output string) {
	for skill, hint := range map[string]string{"legion:debug": liveDebuggerNudge, "legion:commit": liveCommitNudge} {
		if strings.Contains(output, hint) {
			run.Act(telemetry.SkillSuggested, map[string]string{"skill": skill})
		}
	}
}

// hookRun says which run a hook call is.
func hookRun(host, hook string, env Envelope) telemetry.Who {
	who := telemetry.Who{Source: "hook", Name: hook, Harness: host, Session: env.Session, Agent: env.Agent, Repo: env.ProjectRoot}
	if env.Tool != nil {
		who.Tool, who.ToolCallID, who.GateRun = env.Tool.Name, env.Tool.ToolUseID, gateRunOf(env.Tool)
	}
	return who
}
