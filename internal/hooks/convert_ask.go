package hooks

import (
	"context"
	"database/sql"

	"fmt"

	"strings"
)

// ConvertAsk applies run.py's ask conversion, including one-shot approval consumption.
func ConvertAsk(ctx context.Context, db *sql.DB, event Envelope, projectRoot string, now int64, cfg map[string]any, merged HookResult) (HookResult, error) {
	if merged.Decision != "ask" {
		return merged, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return denyAsk(merged, "approval conversion canceled: "+err.Error()), err
	}
	policy := "minimal"
	if interrupt, ok := cfg["interrupt"].(map[string]any); ok {
		if value, ok := interrupt["policy"].(string); ok && value != "" {
			policy = value
		}
	}
	if canAsk(event.Host) && policy != "none" {
		return merged, nil
	}
	paths, err := NormalizedEditPaths(event, projectRoot)
	if err != nil {
		return denyAsk(merged, "unable to identify exact edit paths: "+err.Error()), err
	}
	what := askWhat(event, paths)
	if what == "edit:" || what == "shell:" {
		err := fmt.Errorf("hooks: missing action identity")
		return denyAsk(merged, err.Error()), err
	}
	approved, err := RequestOrConsume(ctx, db, event, what, merged.Reason, now)
	if err != nil {
		return denyAsk(merged, "approval state unavailable: "+err.Error()), err
	}
	if approved {
		out := HookResult{Decision: "allow", Context: merged.Context, UserMessage: merged.UserMessage}
		if out.Context != "" {
			out.Context += "\n"
		}
		out.Context += fmt.Sprintf("legion: running with the owner's approval (%s).", approvalDigestKey(what).key)
		return out, nil
	}
	ttl := approvalTTL(cfg)
	minutes := ttl / 60
	if minutes < 1 {
		minutes = 1
	}
	key := approvalDigestKey(what).key
	reason := merged.Reason
	if reason == "" {
		reason = "Needs the owner's OK."
	}
	reason = fmt.Sprintf("%s\nlegion: this needs the owner's OK. Ask the owner. If they agree, THEY run `legion guard approve %s` in their own terminal (it is blocked for you), then you retry the exact same call within %d min. Do not work around this with a different command.", reason, key, minutes)
	return HookResult{Decision: "deny", Reason: reason, Context: merged.Context, UserMessage: merged.UserMessage, Code: merged.Code}, nil
}

func denyAsk(merged HookResult, reason string) HookResult {
	return HookResult{Decision: "deny", Reason: reason, Context: merged.Context, UserMessage: merged.UserMessage, Code: merged.Code}
}

func approvalTTL(cfg map[string]any) int {
	if approvals, ok := cfg["approvals"].(map[string]any); ok {
		switch value := approvals["ttl_s"].(type) {
		case int:
			if value > 0 {
				return value
			}
		case float64:
			if value > 0 {
				return int(value)
			}
		}
	}
	return 900
}

func canAsk(host string) bool {
	switch host {
	case HostClaude, HostMuse, HostCodeRight:
		return true
	default:
		return false
	}
}

func askWhat(event Envelope, paths []string) string {
	if event.Tool != nil && event.Tool.Kind == "shell" {
		if event.Tool.Command == nil {
			return "shell:"
		}
		return "shell:" + strings.TrimSpace(*event.Tool.Command)
	}
	return "edit:" + strings.Join(paths, "|")
}
