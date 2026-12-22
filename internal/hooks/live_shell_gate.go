package hooks

import (
	"context"
	"database/sql"
	"strings"
)

// liveShellGate runs liveShellGateCfg with the default configuration.
func liveShellGate(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	return liveShellGateCfg(ctx, db, env, DefaultHookConfig())
}

// liveShellGateCfg protects Legion's own state, policy and git hooks from a
// shell command (gate_rules.go). Every other command is the harness's to allow,
// deny or ask about, in its own settings (owner decision L6, C04 22D-1). A
// command that cannot be undone gets one line of context.
func liveShellGateCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if env.Tool == nil || strings.ToLower(env.Tool.Kind) != "shell" || env.Tool.Command == nil {
		return HookResult{}, nil
	}
	command := strings.TrimSpace(*env.Tool.Command)
	if command == "" {
		return HookResult{}, nil
	}
	if cfg == nil {
		cfg = DefaultHookConfig()
	}
	if !cfgBool(cfg, "gate.enabled", true) {
		return HookResult{}, nil
	}
	text := strings.ReplaceAll(command, "\r", "")
	if result, handled := hgRunGateRules(ctx, db, env, cfg, ParseShellEntries(text), text); handled {
		return result, nil
	}
	return HookResult{Context: hgNoteContext(text)}, nil
}
