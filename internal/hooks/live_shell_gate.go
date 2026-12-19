package hooks

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"time"
)

// liveShellGate ports bash_gate with the default configuration. The
// dispatcher binds liveShellGateCfg with the layered configuration.
func liveShellGate(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	return liveShellGateCfg(ctx, db, env, DefaultHookConfig())
}

// liveShellGateCfg runs bash_gate's rules (gate_rules.go) in their original
// order, then build admission as the reference does it (C04-R32): a command on
// the budget.expensive list is refused where Legion owns raw builds, and only
// recorded where the build-control policy owns them. Go commands are not on
// that list and run directly (G20).
func liveShellGateCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
	if cfg == nil {
		cfg = DefaultHookConfig()
	}
	result, err := liveShellGateRun(ctx, db, env, cfg)
	// A repository rule whose pattern does not compile was left out when the
	// configuration loaded; the built-in rules ran regardless. Say so with the
	// decision, so that a rule that guards nothing is not left unnoticed.
	if warnings := cfgStrings(cfg, "gate.rule_warnings"); err == nil && len(warnings) > 0 && env.Tool != nil &&
		strings.ToLower(env.Tool.Kind) == "shell" && env.Tool.Command != nil && cfgBool(cfg, "gate.enabled", true) {
		note := "legion: " + strings.Join(warnings, " ")
		if result.UserMessage != "" {
			note = result.UserMessage + "\n" + note
		}
		result.UserMessage = note
	}
	return result, err
}

func liveShellGateRun(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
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
	parsed := ParseShellEntries(text)
	result, handled := hgRunGateRules(ctx, db, env, cfg, parsed, text)
	if handled {
		return result, nil
	}
	unchecked := result
	if hgConfiguredBuild(cfg, parsed) || hgCandidateBuild(cfg, commandCandidates(stripHookHeredocs(command))) {
		if hgRawOwner(cfg) == "legion" {
			hgGateLog(ctx, db, env, "deny", "build_admission")
			return hgGateOut("deny", hgBuildRefusal, "build_admission", ""), nil
		}
		hgRawBuildSeen(ctx, db, env)
	}
	if unchecked.Context == "" {
		return hgNoteResult(text), nil
	}
	return MergeResults([]HookResult{hgNoteResult(text), unchecked}), nil
}

const hgBuildRefusal = "A raw build or test command is refused here: it bypasses the build broker, so its result cannot be recorded. Builds go through the repository's broker, not through this shell."

// hgExpensiveText reports whether one command text starts with a
// budget.expensive pattern and is not Class A.
func hgExpensiveText(cfg map[string]any, text string) bool {
	text = strings.TrimSpace(text)
	if text == "" || hgClassARx.MatchString(text) {
		return false
	}
	if r0 := strings.TrimSpace(cfgString(cfg, "ladder.R0.cmd")); r0 != "" && text == r0 {
		return false
	}
	for _, p := range cfgStrings(cfg, "budget.expensive") {
		rx, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		if loc := rx.FindStringIndex(text); loc != nil && loc[0] == 0 {
			return true
		}
	}
	return false
}

// hgCandidateBuild applies the same list to the commands found inside
// wrappers and chains, so a wrapped build is admitted like a plain one.
func hgCandidateBuild(cfg map[string]any, candidates []string) bool {
	for _, c := range candidates {
		if hgExpensiveText(cfg, c) {
			return true
		}
	}
	return false
}

// hgRawBuildSeen records a raw build the build-control policy owns. It is
// fail-soft, like the gate log.
func hgRawBuildSeen(ctx context.Context, db *sql.DB, env Envelope) {
	if db == nil {
		return
	}
	_, _ = db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, 'raw_build_seen', ?, ?, NULL, ?)", time.Now().Unix(), env.Session, env.Host, `{"kind":"local"}`)
}

func hgNoteResult(text string) HookResult {
	if note := hgNoteContext(text); note != "" {
		return HookResult{Context: note}
	}
	return HookResult{}
}

// hgConfiguredBuild reports a budget.expensive match that is not Class A.
func hgConfiguredBuild(cfg map[string]any, entries []ShellEntry) bool {
	r0 := strings.TrimSpace(cfgString(cfg, "ladder.R0.cmd"))
	var rest []ShellEntry
	for _, e := range entries {
		if hgClassARx.MatchString(e.Text) || (r0 != "" && strings.TrimSpace(e.Text) == r0) {
			continue
		}
		rest = append(rest, e)
	}
	for _, p := range cfgStrings(cfg, "budget.expensive") {
		rx, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		for _, e := range rest {
			if loc := rx.FindStringIndex(e.Text); loc != nil && loc[0] == 0 {
				return true
			}
		}
	}
	return false
}
