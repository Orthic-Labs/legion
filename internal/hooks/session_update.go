package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// sessionUpdated returns the rules of this release for the first prompt a session
// sends after an update, and records that the session now runs it. Every harness
// starts the installed program for each event, so an open session needs nothing
// but the new rules to move to the new release.
func sessionUpdated(ctx context.Context, db *sql.DB, env Envelope, now HookIdentity) string {
	if db == nil || env.Event != "prompt" || env.Session == "" || env.Session == "default" || now.RuntimeSHA256 == "" {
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
	return fmt.Sprintf("[legion] Legion was updated from %s to %s while this session was open. These rules replace the earlier ones.\n%s", before.RuntimeVersion, now.RuntimeVersion, sessionRulesLine())
}

func sessionRulesLine() string {
	rules := make([]string, len(sessionRules))
	for i, r := range sessionRules {
		rules[i] = fmt.Sprintf("(%d) %s", i+1, r)
	}
	return "rules: " + strings.Join(rules, " ")
}
