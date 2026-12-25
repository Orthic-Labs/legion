package hooks

import (
	"context"
	"fmt"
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

// hookRun says which run a hook call is.
func hookRun(host, hook string, env Envelope) telemetry.Who {
	who := telemetry.Who{Source: "hook", Name: hook, Harness: host, Session: env.Session, Agent: env.Agent, Repo: env.ProjectRoot}
	if env.Tool != nil {
		who.Tool, who.ToolCallID = env.Tool.Name, env.Tool.ToolUseID
	}
	return who
}
