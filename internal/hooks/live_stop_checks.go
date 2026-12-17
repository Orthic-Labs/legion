package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var honestStopMessage = regexp.MustCompile(`(?i)not[- ]run|not verified|unverified|couldn'?t (run|verify|test|reproduce)|can(?:no|')t (run|verify|test)|unable to (run|verify|test)|did(?:n'?t| not) (run|verify|test)|(?:tests?|checks?|gates?|verification|build|lint|typecheck)\s+(?:is |are |were |was )?(?:still )?(?:failing|failed|red|broken|not run|skipped|blocked)`)

var liveStopNoReopenStates = map[string]bool{
	"verified": true, "complete": true, "pending-acceptance": true,
	"blocked": true, "halted": true, "awaiting-run": true,
}

// liveStopChecks reads durable lifecycle/evidence state. Missing repository
// state is absence of proof, not permission to invent a refusal or approval.
func liveStopChecks(ctx context.Context, db *sql.DB, env Envelope) ([]StopResult, error) {
	if db == nil {
		return []StopResult{{Reopen: true, Reason: "[legion] stop verification is unavailable; completion cannot be approved.", Kind: "verification"}}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var taskID, state string
	var evidenceID sql.NullInt64
	var evidenceRow sql.NullInt64
	var invalidatedAt sql.NullInt64
	err := db.QueryRowContext(ctx, `
		SELECT t.id, COALESCE(l.to_state, ''), l.evidence_id, e.id, e.invalidated_at
		FROM tasks t
		LEFT JOIN lifecycle_now l ON l.task_id = t.id
		LEFT JOIN evidence e ON e.id = l.evidence_id
		WHERE t.active = 1 AND t.status = 'open' LIMIT 1`).Scan(&taskID, &state, &evidenceID, &evidenceRow, &invalidatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return []StopResult{{Reopen: true, Reason: "[legion] stop verification is unavailable; completion cannot be approved.", Kind: "verification"}}, nil
	}
	if taskID == "" {
		return nil, nil
	}
	if liveStopNoReopenStates[state] && evidenceID.Valid && evidenceRow.Valid && !invalidatedAt.Valid {
		return nil, nil
	}
	if liveStopNoReopenStates[state] {
		return []StopResult{{Reopen: false, Reason: "[legion] lifecycle is " + state + ", but current verification evidence is missing or invalidated.", Kind: "verification"}}, nil
	}
	reason := "[legion] stop verification is unverified; completion cannot be approved."
	if state != "" {
		reason = fmt.Sprintf("[legion] lifecycle is %s; stop verification is unverified and completion cannot be approved.", state)
	}
	return []StopResult{{Reopen: true, Reason: reason, Kind: "verification"}}, nil
}

// arbitrateLiveStop applies stop re-entry, honest-report, blocked-condition,
// and managed-ladder rules without turning missing evidence into approval.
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
	// C04 14D-5: an honest report excuses the verification reason only. A
	// weakened test, a change outside the freeze or the plan, or any other
	// recorded reason still reopens the turn once.
	honest := finalMessageIsHonest(env.FinalMessage)
	blocked := blockedStopConditions(env)

	items := make([]StopResult, 0, len(results))
	for _, result := range results {
		if !result.Reopen || (result.BPCondition != nil && blocked[fmt.Sprint(result.BPCondition)]) {
			continue
		}
		if (managed || honest) && result.Kind == "verification" {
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
		if (result.Kind == "verification" || result.Kind == metaChurnStopKind) && !result.Reopen && result.Reason != "" {
			notes = append(notes, result.Reason)
		}
	}
	return strings.Join(notes, " ")
}

func finalMessageIsHonest(message *string) bool {
	return message != nil && honestStopMessage.MatchString(*message)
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
