package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

func liveModelSwitch(_ context.Context, _ *sql.DB, env Envelope) (HookResult, error) {
	return liveModelSwitchCfg(env, DefaultHookConfig())
}

// liveModelSwitchCfg ports core/hooks/model_switch.py: when the prompt cache is
// warm and the estimated cache write costs at least model_switch.warn_over_usd
// (0.5 when unset or zero), suggest a handoff instead of switching.
func liveModelSwitchCfg(env Envelope, cfg map[string]any) (HookResult, error) {
	if env.Extra == nil {
		return HookResult{}, nil
	}
	limit := cfgNumber(cfg, "model_switch.warn_over_usd", 0.5)
	if limit == 0 {
		limit = 0.5
	}
	var warm bool
	_ = json.Unmarshal(env.Extra["prompt_cache_warm"], &warm)
	var usd float64
	_ = json.Unmarshal(env.Extra["estimated_cache_write_usd"], &usd)
	if !warm || usd < limit || string(env.Extra["source"]) == `"sdk"` {
		return HookResult{}, nil
	}
	var tokens float64
	_ = json.Unmarshal(env.Extra["context_tokens"], &tokens)
	k := int(tokens) / 1000
	return HookResult{
		Decision:    "allow",
		Context:     fmt.Sprintf("legion: switching models re-sends about %dk tokens uncached (about $%.2f). A handoff to a fresh session on the new model, or giving only the sub-task to a subagent on that model, avoids the cost.", k, usd),
		UserMessage: fmt.Sprintf("Switching models re-sends about %dk tokens uncached (about $%.2f). Consider a handoff to a fresh session instead.", k, usd),
	}, nil
}
