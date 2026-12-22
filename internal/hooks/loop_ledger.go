package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// The failure ledger counts one failure per task across sessions, so a problem
// retried in a new chat keeps its history. loop_calls holds one session only.

const (
	ledgerSessionsMax = 10
	ledgerAttemptsMax = 8
	ledgerLinesMax    = 12
)

var (
	// A line that only reports an exit code names no failure.
	ledgerBareExit = regexp.MustCompile(`(?i)^\s*(?:error:?\s*)?(?:command |process )?(?:failed |exited |exit )?(?:with )?(?:exit )?(?:code|status):?\s*\d+\s*\.?\s*$`)
	// A compiler diagnostic: file.ext:line[:column]: text.
	ledgerDiagnostic = regexp.MustCompile(`^\s*[^\s:]+\.\w+:\d+(?::\d+)?:\s+\S`)
)

// ledgerCall is one call's part in the ledger: a failure (sig set) or a pass of
// a command (attempt set, passed true).
type ledgerCall struct {
	sig, sample, attempt string
	passed               bool
}

// ledgerEvidence is the lines that name a failure, normalized, and the first of
// them as printed. An exit code or a bare package summary is no evidence: every
// failing command has one, and unrelated failures would count as one.
func ledgerEvidence(output string) (lines []string, sample string) {
	text := output
	if r := []rune(text); len(r) > goSignatureTextCap {
		text = string(r[:goSignatureTextCap])
	}
	seen := map[string]bool{}
	add := func(raw, norm string) {
		if seen[norm] || len(lines) >= ledgerLinesMax {
			return
		}
		seen[norm] = true
		lines = append(lines, norm)
		if sample == "" {
			sample = liveLoopSample(strings.TrimSpace(raw))
		}
	}
	for _, line := range GoFailureSignatures(output) {
		if !strings.HasPrefix(line, "go-package ") {
			add(line, line)
		}
	}
	for _, line := range strings.Split(loopANSI.ReplaceAllString(text, ""), "\n") {
		line = strings.TrimRight(line, "\r")
		if ledgerBareExit.MatchString(line) || loopEntSummary.MatchString(line) || loopGoFail.MatchString(line) {
			continue
		}
		if loopEntErrLine.MatchString(line) || ledgerDiagnostic.MatchString(line) {
			add(line, loopNorm(line))
		}
	}
	return lines, sample
}

// ledgerOf reads a call for the ledger. Only shell commands that do something
// count: a refused call never ran, and a failed read is not an attempt.
func ledgerOf(call liveLoopCall) (ledgerCall, bool) {
	if call.kind != "shell" || call.interrupted {
		return ledgerCall{}, false
	}
	command := strings.TrimSpace(loopFamLead.ReplaceAllString(liveLoopRawCommand(call.input), ""))
	if command == "" || loopFamReadOnly.MatchString(command) {
		return ledgerCall{}, false
	}
	if _, refused := RefusalSignature(call.output); refused {
		return ledgerCall{}, false
	}
	command = strings.Join(strings.Fields(command), " ")
	if r := []rune(command); len(r) > liveLoopCommandN {
		command = string(r[:liveLoopCommandN])
	}
	lines, sample := ledgerEvidence(call.output)
	if (call.isError != nil && !*call.isError) || (call.exitCode != nil && *call.exitCode == 0) {
		// `build | tail` exits 0 for a failed build: neither a pass nor a failure.
		return ledgerCall{attempt: command, passed: true}, len(lines) == 0
	}
	if len(lines) == 0 {
		return ledgerCall{}, false
	}
	sort.Strings(lines)
	return ledgerCall{sig: "task-" + loopEntSHA(strings.Join(lines, "\n"), 12), sample: sample, attempt: command}, true
}

// liveTaskKey names what the ledger counts for: the active task, else the branch.
func liveTaskKey(ctx context.Context, q loopQuerier, root string, cfg map[string]any) string {
	var id string
	if q.QueryRowContext(ctx, "SELECT id FROM tasks WHERE active = 1 ORDER BY created_at DESC LIMIT 1").Scan(&id) == nil {
		return "task:" + id
	}
	return liveBranchKey(root, cfg)
}

func liveBranchKey(root string, cfg map[string]any) string {
	if root == "" {
		return ""
	}
	branch := strings.TrimSpace(hgLadderEnvFor(cfg).CurrentBranch(root))
	if branch == "" {
		branch = "detached"
	}
	return "branch:" + branch
}

// ledgerKey reads the task key before the write transaction opens (it may call
// git), and only when a call of this batch can change the ledger.
func ledgerKey(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any, calls []liveLoopCall) string {
	failed, passed := false, false
	for _, call := range calls {
		if entry, ok := ledgerOf(call); ok {
			failed = failed || !entry.passed
			passed = passed || entry.passed
		}
	}
	if !failed {
		var one int
		if !passed || db.QueryRowContext(ctx, "SELECT 1 FROM failures LIMIT 1").Scan(&one) != nil {
			return ""
		}
	}
	return liveTaskKey(ctx, db, env.ProjectRoot, cfg)
}

type ledgerRow struct {
	n                  int
	sessions, attempts []string
	sample             string
}

func ledgerRecord(ctx context.Context, tx loopTx, key, session string, entry ledgerCall, now int64) (ledgerRow, error) {
	var row ledgerRow
	var sessions, attempts string
	err := tx.QueryRowContext(ctx, "SELECT n, sessions_json, attempts_json, sample FROM failures WHERE task_key = ? AND sig = ?", key, entry.sig).Scan(&row.n, &sessions, &attempts, &row.sample)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return row, err
	}
	row.n++
	row.sessions = ledgerAppend(liveStringList(sessions), session, ledgerSessionsMax)
	row.attempts = ledgerAppend(liveStringList(attempts), entry.attempt, ledgerAttemptsMax)
	if row.sample == "" {
		row.sample = entry.sample
	}
	s, _ := json.Marshal(row.sessions)
	a, _ := json.Marshal(row.attempts)
	_, err = tx.ExecContext(ctx, `INSERT INTO failures (task_key, sig, n, sessions_json, attempts_json, sample, first_ts, last_ts) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(task_key, sig) DO UPDATE SET n = excluded.n, sessions_json = excluded.sessions_json, attempts_json = excluded.attempts_json, sample = excluded.sample, last_ts = excluded.last_ts`,
		key, entry.sig, row.n, string(s), string(a), row.sample, now, now)
	return row, err
}

// ledgerAppend keeps the newest distinct values, last one newest.
func ledgerAppend(list []string, value string, max int) []string {
	out := make([]string, 0, len(list)+1)
	for _, item := range list {
		if item != value {
			out = append(out, item)
		}
	}
	out = append(out, value)
	if len(out) > max {
		out = out[len(out)-max:]
	}
	return out
}

// ledgerPassed forgets the failures a command had hit once that command passes.
func ledgerPassed(ctx context.Context, tx loopTx, key, command string) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM failures WHERE task_key = ? AND EXISTS (SELECT 1 FROM json_each(failures.attempts_json) WHERE value = ?)", key, command)
	return err
}

// ledgerResult says what the history of one failure asks for: nothing within
// one session (the session's own count covers it), a note from task_nudge_n, a
// stop from task_halt_n. The note is given once per turn and failure.
func ledgerResult(ctx context.Context, tx loopTx, env Envelope, cfg map[string]any, session string, entry ledgerCall, row ledgerRow, now int64) (HookResult, error) {
	nudge, halt := int(cfgNumber(cfg, "loops.task_nudge_n", 5)), int(cfgNumber(cfg, "loops.task_halt_n", 8))
	stop := halt > 0 && row.n >= halt
	if len(row.sessions) < 2 || (!stop && (nudge <= 0 || row.n < nudge)) {
		return HookResult{}, nil
	}
	facts := fmt.Sprintf("this failure (`%s`) has happened %d times on this task across %d sessions. Commands that hit it: %s.", row.sample, row.n, len(row.sessions), strings.Join(row.attempts, " | "))
	turn := int64(-1)
	var raw string
	err := tx.QueryRowContext(ctx, "SELECT turn, task_nudged_json FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", session).Scan(&turn, &raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return HookResult{}, err
	}
	if !stop {
		nudged := liveStringList(raw)
		for _, sig := range nudged {
			if sig == entry.sig {
				return HookResult{}, nil
			}
		}
		list, _ := json.Marshal(append(nudged, entry.sig))
		if _, err := tx.ExecContext(ctx, "UPDATE turns SET task_nudged_json = ? WHERE session = ? AND turn = ?", string(list), session, turn); err != nil {
			return HookResult{}, err
		}
	} else if _, err := tx.ExecContext(ctx, "UPDATE turns SET halted = 1 WHERE session = ? AND turn = ?", session, turn); err != nil {
		return HookResult{}, err
	}
	loop, _ := json.Marshal(map[string]any{"reason": "task-ledger", "signature": entry.sig, "count": row.n, "sessions": len(row.sessions), "halt": stop})
	cognition, _ := json.Marshal(map[string]any{"handler": "loop_guard", "type": "correct", "trigger": "task_ledger", "signature": entry.sig})
	for kind, data := range map[string][]byte{"loop": loop, "cognition": cognition} {
		if _, err := tx.ExecContext(ctx, "INSERT INTO events(ts,kind,session,harness,data_json) VALUES(?,?,?,?,?)", now, kind, session, env.Host, string(data)); err != nil {
			return HookResult{}, err
		}
	}
	if stop {
		return HookResult{Decision: "halt", Reason: "legion stopped this run: " + facts + " Do not retry. Name the assumption those attempts share, test it with one cheap experiment, and tell the user what you found and what you would change. The count clears when one of those commands passes, or when the owner runs `legion guard reset-failures`."}, nil
	}
	return HookResult{Context: "legion loop-guard: " + facts}, nil
}
