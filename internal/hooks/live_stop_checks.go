package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// arbitrateLiveStop applies the stop re-entry and blocked-condition rules. A
// turn is reopened at most once for a recorded finding, and at most once by the
// stop nudge (L11).
func arbitrateLiveStop(ctx context.Context, db *sql.DB, env Envelope, results []StopResult) (HookResult, error) {
	return arbitrateConfiguredStop(ctx, db, env, results)
}

func arbitrateConfiguredStop(ctx context.Context, db *sql.DB, env Envelope, results []StopResult) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return HookResult{}, err
	}
	warning := stopUserNotes(ctx, db, env, results)
	// No second reopen in one human turn.
	reopened := liveTurnReopened(ctx, db, env.Session)
	// The stop that follows a nudge may still reopen for a finding.
	reentry := env.StopReentry && !(reopened == 0 && liveTurnNudged(ctx, db, env.Session))
	if !reentry && reopened >= 1 {
		// A nudge is not a finding: work done since may end in a new question.
		for _, result := range results {
			if result.Reopen && result.Kind == "nudge" && liveRecordNudge(ctx, db, env, result.Why) {
				return HookResult{Decision: "deny", Reason: result.Reason}, nil
			}
		}
	}
	if reentry || reopened >= 1 {
		if reopened >= 1 && db != nil {
			var reasons []string
			for _, result := range results {
				if result.Reopen {
					reasons = append(reasons, truncateRunes(result.Reason, 120))
				}
			}
			if len(reasons) > 0 {
				_ = logEvent(ctx, db, time.Now().Unix(), "stop_unverified", env.Session, env.Host, map[string]any{"reasons": reasons, "count": len(reasons)})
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
	finding := false
	kept := items[:0]
	for _, item := range items {
		if item.Kind == "nudge" && !liveRecordNudge(ctx, db, env, item.Why) {
			continue
		}
		finding = finding || item.Kind != "nudge"
		kept = append(kept, item)
	}
	items = kept
	if len(items) == 0 {
		return HookResult{Decision: "allow", UserMessage: warning}, nil
	}
	if finding && db != nil && env.Session != "" {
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

// stopUserNotes returns the notes for the person: only the supervision they
// asked for. A host shows this text to the person and never to the agent, so
// every other note goes to the stop_note event instead.
func stopUserNotes(ctx context.Context, db *sql.DB, env Envelope, results []StopResult) string {
	var shown, recorded []string
	for _, result := range results {
		switch {
		case result.Reopen || result.Reason == "":
		case result.Kind == "supervision":
			shown = append(shown, result.Reason)
		default:
			recorded = append(recorded, result.Reason)
		}
	}
	if len(recorded) > 0 && db != nil {
		_ = logEvent(ctx, db, time.Now().Unix(), "stop_note", env.Session, env.Host, map[string]any{"notes": recorded})
	}
	return strings.Join(shown, " ")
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

// liveTurnReopened is how many times this human turn was already reopened. A
// missing store or row reads as zero.
func liveTurnReopened(ctx context.Context, db *sql.DB, session string) (reopened int64) {
	if db != nil && session != "" {
		_ = db.QueryRowContext(ctx, `SELECT COALESCE(reopened, 0) FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1`, session).Scan(&reopened)
	}
	return reopened
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
