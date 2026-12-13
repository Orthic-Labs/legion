package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

func liveModelSwitch(_ context.Context, _ *sql.DB, env Envelope) (HookResult, error) {
	if env.Extra == nil {
		return HookResult{}, nil
	}
	var warm bool
	_ = json.Unmarshal(env.Extra["prompt_cache_warm"], &warm)
	var usd float64
	_ = json.Unmarshal(env.Extra["estimated_cache_write_usd"], &usd)
	if !warm || usd < 0.5 || string(env.Extra["source"]) == `"sdk"` {
		return HookResult{}, nil
	}
	var tokens int
	_ = json.Unmarshal(env.Extra["context_tokens"], &tokens)
	msg := fmt.Sprintf("Switching models re-sends about %dk tokens uncached (about $%.2f). Consider a handoff to a fresh session instead.", tokens/1000, usd)
	return HookResult{Decision: "allow", Context: "legion: " + msg, UserMessage: msg}, nil
}
