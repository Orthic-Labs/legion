package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

var liveStopNoReopenStates = map[string]bool{
	"verified": true, "complete": true, "pending-acceptance": true,
	"blocked": true, "halted": true, "awaiting-run": true,
}

// arbitrateLiveStop applies the stop re-entry and blocked-condition rules. A
// turn is reopened at most once, and only for a recorded finding.
func arbitrateLiveStop(ctx context.Context, db *sql.DB, env Envelope, results []StopResult) (HookResult, error) {
	return arbitrateConfiguredStop(ctx, db, env, results, false)
}

func arbitrateConfiguredStop(ctx context.Context, db *sql.DB, env Envelope, results []StopResult, managed bool) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return HookResult{}, err
	}
	warning := stopVerificationWarning(results)
	// stop_arbiter.py: no second reopen in one human turn, and no reopen while
	// the lifecycle is already in a state that holds the stop.
	reopened, state := liveArbiterFacts(ctx, db, env.Session)
	if env.StopReentry || reopened >= 1 || liveStopNoReopenStates[state] {
		if reopened >= 1 && db != nil {
			var reasons []string
			for _, result := range results {
				if result.Reopen {
					reasons = append(reasons, truncateRunes(result.Reason, 120))
				}
			}
			if len(reasons) > 0 {
				payload, _ := json.Marshal(map[string]any{"state": state, "reasons": reasons})
				_, _ = db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (strftime('%s','now'), 'stop_unverified', ?, ?, NULL, ?)", env.Session, env.Host, string(payload))
			}
		}
		return HookResult{Decision: "allow", UserMessage: warning}, nil
	}
	blocked := blockedStopConditions(env)

	items := make([]StopResult, 0, len(results))
	for _, result := range results {
		if !result.Reopen || (result.BPCondition != nil && blocked[fmt.Sprint(result.BPCondition)]) {
			continue
		}
		items = append(items, result)
	}
	if len(items) == 0 {
		return HookResult{Decision: "allow", UserMessage: warning}, nil
	}
	if db != nil && env.Session != "" {
		var turn int64
		if err := db.QueryRowContext(ctx, `SELECT turn FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1`, env.Session).Scan(&turn); err == nil {
			_, _ = db.ExecContext(ctx, `UPDATE turns SET reopened = 1 WHERE session = ? AND turn = ?`, env.Session, turn)
		}
	}
	reasons := make([]string, 0, len(items))
	for _, item := range items {
		if item.Reason != "" {
			reasons = append(reasons, item.Reason)
		}
	}
	return HookResult{Decision: "deny", Reason: strings.Join(reasons, " ")}, nil
}

func stopVerificationWarning(results []StopResult) string {
	var notes []string
	for _, result := range results {
		if !result.Reopen && result.Reason != "" {
			notes = append(notes, result.Reason)
		}
	}
	return strings.Join(notes, " ")
}

func blockedStopConditions(env Envelope) map[string]bool {
	blocked := map[string]bool{}
	raw := env.Extra["bp"]
	var bp struct {
		BlockedConditions []string `json:"blocked_conditions"`
	}
	if json.Unmarshal(raw, &bp) == nil {
		for _, condition := range bp.BlockedConditions {
			blocked[condition] = true
		}
	}
	return blocked
}

// liveArbiterFacts reads what stop_arbiter._read reads: how many times this
// human turn was already reopened and the active task's lifecycle state. A
// missing store or row reads as zero and no state.
func liveArbiterFacts(ctx context.Context, db *sql.DB, session string) (reopened int64, state string) {
	if db == nil {
		return 0, ""
	}
	if session != "" {
		_ = db.QueryRowContext(ctx, `SELECT COALESCE(reopened, 0) FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1`, session).Scan(&reopened)
	}
	var s sql.NullString
	_ = db.QueryRowContext(ctx, `SELECT l.to_state FROM tasks t LEFT JOIN lifecycle_now l ON l.task_id = t.id WHERE t.active = 1 AND t.status = 'open' LIMIT 1`).Scan(&s)
	if s.Valid {
		state = s.String
	}
	return reopened, state
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
