package hooks

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// LoadedEnv is set by Claude's hook commands to the release they were written
// for. It is not an argument: a release before 1.0.17 refuses an extra argument
// with exit 2, which Claude Code takes as a block, so after a rollback every
// tool call of an open session would be refused.
const LoadedEnv = "LEGION_HOOK_LOADED"

// updateWaitingNotice tells a Claude session that still runs an older release
// how to take the installed one. It is given once per session and release.
func updateWaitingNotice(ctx context.Context, db *sql.DB, env Envelope, pin SessionPin) string {
	if env.Host != HostClaude || env.Event != "prompt" {
		return ""
	}
	var seen int
	if db.QueryRowContext(ctx, "SELECT 1 FROM events WHERE kind='update_waiting' AND session=? AND json_extract(data_json,'$.version')=? LIMIT 1", env.Session, pin.Current).Scan(&seen) == nil {
		return ""
	}
	if liveEmit(ctx, db, env, "update_waiting", map[string]string{"version": pin.Current}) != nil {
		return ""
	}
	return fmt.Sprintf("[legion] Legion %s is installed; this session still runs %s. Type /reload-plugins to switch, no restart needed.", pin.Current, pin.Version)
}

// withSystemMessage adds a message for the user to a Claude hook answer. An
// answer that is not a JSON object is passed on unchanged.
func withSystemMessage(answer []byte, message string) []byte {
	doc := map[string]any{}
	if len(bytes.TrimSpace(answer)) > 0 && (json.Unmarshal(answer, &doc) != nil || doc == nil) {
		return answer
	}
	if own, _ := doc["systemMessage"].(string); own != "" {
		message = own + "\n" + message
	}
	doc["systemMessage"] = message
	out, err := dumpHook(doc)
	if err != nil {
		return answer
	}
	return []byte(out + "\n")
}

// sessionReloaded returns the rules of this release for the first prompt after a
// session has loaded its hooks, and records that the session now runs it. A
// reload starts no session, so nothing else would replace the older rules.
func sessionReloaded(ctx context.Context, db *sql.DB, env Envelope, now HookIdentity) string {
	if db == nil || env.Event != "prompt" || env.Session == "" || env.Session == "default" || env.LoadedRelease == "" || env.LoadedRelease != now.RuntimeVersion {
		return ""
	}
	var raw string
	if db.QueryRowContext(ctx, "SELECT data_json FROM events WHERE kind='hook_identity' AND session=? ORDER BY ts DESC, id DESC LIMIT 1", env.Session).Scan(&raw) != nil {
		return ""
	}
	var before HookIdentity
	if json.Unmarshal([]byte(raw), &before) != nil || before.RuntimeSHA256 == "" || (before.RuntimeSHA256 == now.RuntimeSHA256 && before.AssetsSHA256 == now.AssetsSHA256) {
		return ""
	}
	if liveEmit(ctx, db, env, "hook_identity", now) != nil {
		return ""
	}
	return fmt.Sprintf("[legion] This session now runs Legion %s (it started on %s). These rules replace the earlier ones.\n%s", now.RuntimeVersion, before.RuntimeVersion, sessionRulesLine())
}

func sessionRulesLine() string {
	rules := make([]string, len(sessionRules))
	for i, r := range sessionRules {
		rules[i] = fmt.Sprintf("(%d) %s", i+1, r)
	}
	return "rules: " + strings.Join(rules, " ")
}
