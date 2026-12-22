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
	// Lines that only sum up a failure: an exit code, or a build tool's closing
	// line. Unrelated failures share them, so they name none.
	ledgerSummary = regexp.MustCompile(`(?i)\bexit(?:ed)?\s+(?:with\s+)?(?:code|status):?\s+[1-9]|\bcould not compile\b|\baborting due to\b|\btest failed, to rerun\b|^\s*test result: FAILED\b|^\s*command timed out\b|^\s*\S*make(?:\.exe)?(?:\[\d+\])?: \*\*\*`)
	// rustc's link error ends in the linker's exit status and is no summary; the
	// linker's own lines name what is missing.
	ledgerLinking = regexp.MustCompile(`\blinking with\b`)
	ledgerLinker  = regexp.MustCompile(`^\s*(?:= note: )?(?:(?:ld|ld64|ld64\.lld|ld\.lld|rust-lld|lld-link|collect2)(?:\.exe)?: \S|Undefined symbols\b|"[^"]+", referenced from:)`)
	// One failing test, by name: cargo test and pytest.
	ledgerTest = regexp.MustCompile(`^\s*(?:test (\S+)(?: - .*)? \.\.\. FAILED|FAILED (\S+::\S+))`)
	// A compiler diagnostic: file.ext:line[:column]: text.
	ledgerDiagnostic = regexp.MustCompile(`^\s*[^\s:]+\.\w+:\d+(?::\d+)?:\s+\S`)
	ledgerRemark     = regexp.MustCompile(`(?i)^\s*[^\s:]+\.\w+:\d+(?::\d+)?:\s+(?:warning|note|info|remark|hint)\b`)
	// A line that opens with an error: in a call reported as passed it means a
	// pipe hid the failure. A log that mentions one elsewhere does not.
	ledgerOpensError = regexp.MustCompile(`(?i)^\s*(?:error|fatal|panic)\b`)
	// Rust prints the place on its own line and a code that masking would blur.
	ledgerRustPlace = regexp.MustCompile(`^\s*-->\s+\S+:\d+:\d+\s*$`)
	ledgerRustCode  = regexp.MustCompile(`\bE\d{4}\b`)
	// Codex's text for a finished command.
	ledgerExitLine = regexp.MustCompile(`(?m)^(?:Exit code:|Process exited with code) (-?\d+)\s*$`)
	// Claude Code gives a batch call no exit code when it did not fail, and also
	// when it did not finish or was not run.
	ledgerUnfinished = regexp.MustCompile(`Command timed out after|Command running in background with ID|Command was manually backgrounded|was moved to the background|doesn't want to proceed with this tool use|\[Request interrupted by user`)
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
// broken is true when the text reads as a failed build or test, whatever the
// harness said about the call.
func ledgerEvidence(output string) (lines []string, sample string, broken bool) {
	text := output
	if r := []rune(text); len(r) > 2*goSignatureTextCap {
		text = string(r[:goSignatureTextCap]) + "\n" + string(r[len(r)-goSignatureTextCap:])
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
			broken = true
			add(line, line)
		}
	}
	place := false
	for _, line := range strings.Split(loopANSI.ReplaceAllString(text, ""), "\n") {
		line = strings.TrimRight(line, "\r")
		if place && ledgerRustPlace.MatchString(line) {
			add(line, loopNorm(line))
		}
		place = false
		if m := ledgerTest.FindStringSubmatch(line); m != nil {
			broken = true
			add(line, "test "+m[1]+m[2])
			continue
		}
		if ledgerSummary.MatchString(line) && !ledgerLinking.MatchString(line) || loopGoBare.MatchString(line) {
			broken = true
			continue
		}
		if loopEntSummary.MatchString(line) || loopGoFail.MatchString(line) {
			continue
		}
		diagnostic := ledgerDiagnostic.MatchString(line)
		if diagnostic && ledgerRemark.MatchString(line) {
			continue
		}
		linker := ledgerLinker.MatchString(line) && !strings.Contains(line, ": warning: ")
		if linker || diagnostic || loopEntErrLine.MatchString(line) {
			broken = broken || linker || diagnostic || ledgerOpensError.MatchString(line)
			add(line, strings.TrimSpace(ledgerRustCode.FindString(line)+" "+loopNorm(line)))
			place = true
		}
	}
	return lines, sample, broken
}

// ledgerEnds is the start and the end of a text, where a harness puts its own
// words about a call.
func ledgerEnds(text string) string {
	if len(text) <= 1000 {
		return text
	}
	return text[:500] + "\n" + text[len(text)-500:]
}

// ledgerExit says how a call ended. known is false when the harness does not
// say, and then the call counts neither as a failure nor as a pass.
func ledgerExit(host, event string, call liveLoopCall) (failed, known bool) {
	switch {
	case call.exitCode != nil:
		return *call.exitCode != 0, true
	case call.isError != nil:
		return *call.isError, true
	}
	if m := ledgerExitLine.FindStringSubmatch(liveLoopSample(call.output)); m != nil {
		return m[1] != "0", true
	}
	if host == HostClaude && event == "post_tool_batch" {
		return false, !ledgerUnfinished.MatchString(ledgerEnds(call.output))
	}
	return false, false
}

// ledgerOf reads a call for the ledger. Only shell commands that do something
// count: a refused call never ran, and a failed read is not an attempt.
func ledgerOf(env Envelope, call liveLoopCall) (ledgerCall, bool) {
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
	failed, known := ledgerExit(env.Host, env.Event, call)
	if !known {
		return ledgerCall{}, false
	}
	lines, sample, broken := ledgerEvidence(call.output)
	if !failed {
		// `build | tail` exits 0 for a failed build: neither a pass nor a failure.
		return ledgerCall{attempt: command, passed: true}, !broken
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
		if entry, ok := ledgerOf(env, call); ok {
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
	row, err := ledgerRead(ctx, tx, key, entry.sig)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return row, err
	}
	row.n++
	row.sessions = ledgerAppend(row.sessions, session, ledgerSessionsMax)
	row.attempts = ledgerAppend(row.attempts, entry.attempt, ledgerAttemptsMax)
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

func (r ledgerRow) facts() string {
	return fmt.Sprintf("this failure (`%s`) has happened %d times on this task across %d sessions. Commands that hit it: %s.", r.sample, r.n, len(r.sessions), strings.Join(r.attempts, " | "))
}

func ledgerRead(ctx context.Context, q loopQuerier, key, sig string) (ledgerRow, error) {
	var row ledgerRow
	var sessions, attempts string
	err := q.QueryRowContext(ctx, "SELECT n, sessions_json, attempts_json, sample FROM failures WHERE task_key = ? AND sig = ?", key, sig).Scan(&row.n, &sessions, &attempts, &row.sample)
	row.sessions, row.attempts = liveStringList(sessions), liveStringList(attempts)
	return row, err
}

// ledgerPassed forgets the failures a command had hit once that command passes.
func ledgerPassed(ctx context.Context, tx loopTx, key, command string) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM failures WHERE task_key = ? AND CASE WHEN json_valid(attempts_json) THEN EXISTS (SELECT 1 FROM json_each(failures.attempts_json) WHERE value = ?) ELSE 0 END", key, command)
	return err
}

// ledgerResult says what the history of one failure asks for: nothing within
// one session (the session's own count covers it), a note from task_nudge_n, a
// stop from task_halt_n. The note is given once per turn and failure.
func ledgerResult(ctx context.Context, tx loopTx, env Envelope, cfg map[string]any, entry ledgerCall, row ledgerRow, now int64) (HookResult, error) {
	nudge, halt := int(cfgNumber(cfg, "loops.task_nudge_n", 5)), int(cfgNumber(cfg, "loops.task_halt_n", 8))
	stop := halt > 0 && row.n >= halt
	if len(row.sessions) < 2 || (!stop && (nudge <= 0 || row.n < nudge)) {
		return HookResult{}, nil
	}
	facts := row.facts()
	session := liveLoopSessionOf(env)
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
	} else if env.Agent != "" {
		// The turn is the parent's, which was not stopped.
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
		return HookResult{Decision: "halt", Reason: "legion stopped this run: " + facts + " Do not retry it as it is. Name the assumption those attempts share, test it with one cheap experiment, and tell the user what it showed. The count clears when one of those commands passes, or when the owner runs `legion guard reset-failures`."}, nil
	}
	return HookResult{Context: "legion loop-guard: " + facts}, nil
}
