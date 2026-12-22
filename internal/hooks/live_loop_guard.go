package hooks

import (
	"bytes"
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	liveLoopWindow   = 12
	liveLoopKeep     = 24
	liveLoopRepeatN  = 3
	liveLoopTaskTTL  = 72 * time.Hour
	liveLoopNudgeGap = 3
)

var liveLoopError = regexp.MustCompile(`(?im)^\s*(?:error|fatal|panic|traceback|exception|failed|failure)\b|\b(?:Error|Exception):|^(?:FAIL|FAILED|ERROR)\b|exit (?:code|status) [1-9]|command not found|no such file or directory|permission denied|undefined reference|assertion failed|timed out`)

type liveLoopCall struct {
	name, kind, input, output string
	exitCode                  *int
	isError                   *bool
	id                        string
	interrupted               bool
}

// liveLoopGuard runs liveLoopGuardCfg with the default configuration.
func liveLoopGuard(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	return liveLoopGuardCfg(ctx, db, env, DefaultHookConfig())
}

// liveLoopGuardCfg records post-tool calls and returns a nudge or halt when the
// same call/failure repeats, in this session or on this task across sessions.
// It only uses caller-owned DB state.
func liveLoopGuardCfg(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (HookResult, error) {
	if db == nil || env.ProjectRoot == "" || !cfgBool(cfg, "loops.enabled", true) {
		return HookResult{}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	calls := liveLoopCalls(env)
	if len(calls) == 0 {
		return HookResult{}, nil
	}
	now := time.Now().Unix()
	session := liveLoopSessionOf(env)
	// One immediate write transaction: the read of the sequence and every update
	// that follows it are serialized with any other writer. A deferred
	// transaction that reads first and writes later fails with
	// SQLITE_BUSY_SNAPSHOT when another process wrote in between, and its
	// counter updates would be lost. Contention is bounded by the store's busy
	// timeout; nothing inside the transaction calls out of the process.
	readIdentity := liveLoopPrefetchIdentity(ctx, db, env, calls, session)
	ledger, entries := ledgerCalls(ctx, db, env, cfg, calls)
	// Parallel subagents read the same files; each keeps its own call history.
	if env.Agent != "" {
		session += "~" + env.Agent
	}
	var result HookResult
	err := withImmediateWrite(ctx, db, func(conn *sql.Conn) error {
		var runErr error
		result, runErr = liveLoopGuardTx(ctx, conn, env, cfg, calls, session, ledger, entries, now, readIdentity)
		return runErr
	})
	if err != nil {
		return HookResult{}, err
	}
	return result, nil
}

// liveLoopSessionOf is the user's session; the subagents of one session share it.
func liveLoopSessionOf(env Envelope) string {
	if env.Session == "" {
		return "default"
	}
	return env.Session
}

// loopTx is the statement surface of the open write transaction. Commit and
// rollback belong to withImmediateWrite.
type loopTx interface {
	loopQuerier
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// liveLoopPrefetchIdentity reads the run identity (git calls) before the write
// transaction opens, and only when a failing shell call in this batch could be
// matched against a submitted run. The returned reader never calls out.
func liveLoopPrefetchIdentity(ctx context.Context, db *sql.DB, env Envelope, calls []liveLoopCall, session string) func() (liveRunIdentity, error) {
	missing := func() (liveRunIdentity, error) { return liveRunIdentity{}, errors.New("run identity not read") }
	candidate := false
	for _, call := range calls {
		if call.interrupted || call.kind != "shell" {
			continue
		}
		if base, _, _ := liveLoopSignature(call, env.ProjectRoot); base != "" && !strings.HasPrefix(base, "refusal-") {
			candidate = true
			break
		}
	}
	if !candidate {
		return missing
	}
	var one int
	if db.QueryRowContext(ctx, "SELECT 1 FROM runs WHERE session = ? LIMIT 1", session).Scan(&one) != nil {
		return missing
	}
	identity, err := readLiveRunIdentity(ctx, env.ProjectRoot)
	return func() (liveRunIdentity, error) { return identity, err }
}

func liveLoopGuardTx(ctx context.Context, tx loopTx, env Envelope, cfg map[string]any, calls []liveLoopCall, session, ledger string, entries []*ledgerCall, now int64, readIdentity func() (liveRunIdentity, error)) (HookResult, error) {
	fingerprint := env.ProjectRoot
	var err error
	var seq int64
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq),0) FROM loop_calls WHERE session = ?", session).Scan(&seq); err != nil {
		return HookResult{}, err
	}
	seenBatch := map[string]bool{}
	seenID := map[string]bool{}
	recorded := 0
	var latest *liveLoopCall
	var onTask HookResult
	if ledger != "" {
		ttl := int64(cfgNumber(cfg, "loops.task_ttl_h", 72) * 3600)
		if _, err = tx.ExecContext(ctx, "DELETE FROM failures WHERE last_ts < ?", now-ttl); err != nil {
			return HookResult{}, err
		}
	}
	for i, call := range calls {
		if call.interrupted {
			continue
		}
		if call.id != "" {
			if seenID[call.id] {
				continue
			}
			seenID[call.id] = true
			dup, dupErr := liveLoopSeen(ctx, tx, session, call.id)
			if dupErr != nil {
				return HookResult{}, dupErr
			}
			if dup {
				continue
			}
		}
		base, passed, family := liveLoopSignature(call, fingerprint)
		infrastructure := false
		if base != "" && !strings.HasPrefix(base, "refusal-") {
			class := classifyLoopFailureWith(ctx, tx, session, call, readIdentity)
			if class == loopFailureExpected || class == loopFailurePending {
				continue
			}
			if class == loopFailureInfrastructure {
				base, infrastructure = loopInfraPrefix+base, true
			}
		}
		seq++
		recorded++
		if base != "" {
			failed := call
			latest = &failed
		}
		inputHash := liveLoopHash(call.input)
		resultHash := liveLoopHash(call.output + "|" + fingerprint)
		errSig := ""
		if base != "" {
			errSig = TagErrSig(base, family, seenBatch[base])
			seenBatch[base] = true
		}
		descr := liveLoopDescription(call, env.ProjectRoot)
		if passed && base == "" {
			descr += liveLoopPassMark
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO loop_calls(session,seq,tool,input_hash,result_hash,err_sig,descr,ts) VALUES(?,?,?,?,?,?,?,?)", session, seq, call.name, inputHash, resultHash, nullString(errSig), descr, now); err != nil {
			return HookResult{}, err
		}
		if entry := entries[i]; entry != nil && ledger != "" && !infrastructure {
			if entry.passed {
				if err = ledgerPassed(ctx, tx, ledger, entry.attempt); err != nil {
					return HookResult{}, err
				}
			} else if !seenBatch[entry.sig] {
				seenBatch[entry.sig] = true
				row, ledgerErr := ledgerRecord(ctx, tx, ledger, liveLoopSessionOf(env), *entry, now)
				if ledgerErr != nil {
					return HookResult{}, ledgerErr
				}
				got, ledgerErr := ledgerResult(ctx, tx, env, cfg, *entry, row, now)
				if ledgerErr != nil {
					return HookResult{}, ledgerErr
				}
				if got.Decision != "" || onTask.Decision == "" && got.Context != "" {
					onTask = got
				}
			}
		}
		if passed && family != "" {
			if _, err = tx.ExecContext(ctx, "UPDATE loop_calls SET err_sig = err_sig || '~resolved' WHERE session = ? AND seq < ? AND err_sig LIKE ?", session, seq, "%~f"+family+"%"); err != nil {
				return HookResult{}, err
			}
		}
	}
	if recorded == 0 {
		return HookResult{}, nil
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM loop_calls WHERE session = ? AND seq <= ?", session, seq-liveLoopKeep); err != nil {
		return HookResult{}, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT seq,tool,input_hash,result_hash,err_sig,descr FROM loop_calls WHERE session = ? ORDER BY seq DESC LIMIT ?", session, liveLoopWindow)
	if err != nil {
		return HookResult{}, err
	}
	defer rows.Close()
	type key struct{ tool, input, result string }
	var recent []liveLoopRow
	counts := map[key]int{}
	scanned := 0
	for rows.Next() {
		var r struct{ tool, input, result, sig, descr sql.NullString }
		var rowSeq int64
		if err = rows.Scan(&rowSeq, &r.tool, &r.input, &r.result, &r.sig, &r.descr); err != nil {
			return HookResult{}, err
		}
		scanned++
		item := liveLoopRow{seq: rowSeq, tool: r.tool.String, input: r.input.String, result: r.result.String, sig: r.sig.String, descr: r.descr.String}
		if strings.HasSuffix(item.sig, "~same-batch") || strings.HasSuffix(item.sig, "~resolved") {
			continue
		}
		recent = append(recent, item)
		counts[key{item.tool, item.input, item.result}]++
	}
	if err = rows.Err(); err != nil {
		return HookResult{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE turns SET turn_calls=turn_calls+? WHERE session=? AND turn=(SELECT MAX(turn) FROM turns WHERE session=?)", recorded, session, session); err != nil {
		return HookResult{}, err
	}
	if onTask.Decision != "" || onTask.Context != "" {
		return onTask, nil
	}
	turnFloor := int64(-1)
	var turnCalls int64
	if err := tx.QueryRowContext(ctx, "SELECT turn_calls FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1", session).Scan(&turnCalls); err == nil {
		turnFloor = seq - turnCalls
	} else if !errors.Is(err, sql.ErrNoRows) {
		return HookResult{}, err
	}
	bySig := map[string]int{}
	var signatures []string
	success := map[string]bool{}
	for _, r := range recent {
		if r.sig == "" {
			success[r.tool] = true
			continue
		}
		{
			base, _, _ := ParseErrSig(r.sig)
			if strings.HasPrefix(base, "refusal-") && success[r.tool] {
				continue
			}
			signatures = append(signatures, base)
			bySig[base]++
		}
	}
	for sig, n := range bySig {
		if n >= liveLoopRepeatN {
			note, noteErr := liveLoopFailureNote(ctx, tx, session, sig, n, recent, scanned, turnFloor, latest)
			if noteErr != nil {
				return HookResult{}, noteErr
			}
			if note.reason == "" {
				continue
			}
			return liveLoopRecord(ctx, tx, session, env.Host, now, note, false)
		}
	}
	for k, n := range counts {
		if n >= liveLoopRepeatN {
			return liveLoopRecord(ctx, tx, session, env.Host, now, liveLoopNote{reason: fmt.Sprintf("%s called %d times with the same input and the same result", k.tool, n), trigger: "repeat_call"}, false)
		}
	}
	if len(signatures) >= 4 && signatures[0] == signatures[2] && signatures[1] == signatures[3] && signatures[0] != signatures[1] {
		return liveLoopRecord(ctx, tx, session, env.Host, now, liveLoopNote{reason: "oscillating between two failures: " + signatures[0] + " and " + signatures[1], trigger: "oscillation"}, false)
	}
	if len(recent) >= 6 {
		k := func(i int) key { r := recent[i]; return key{r.tool, r.input, r.result} }
		if k(0) == k(2) && k(2) == k(4) && k(1) == k(3) && k(3) == k(5) && k(0) != k(1) {
			return liveLoopRecord(ctx, tx, session, env.Host, now, liveLoopNote{reason: fmt.Sprintf("alternating between %s and %s with the same inputs and results", recent[0].tool, recent[1].tool), trigger: "ping_pong"}, false)
		}
	}
	return HookResult{}, nil
}

func liveLoopCalls(env Envelope) []liveLoopCall {
	if len(env.Calls) > 0 {
		out := make([]liveLoopCall, 0, len(env.Calls))
		for _, c := range env.Calls {
			out = append(out, liveLoopCall{name: c.Name, kind: c.Kind, input: string(c.Input), output: c.Output, exitCode: c.ExitCode, isError: c.IsError, id: c.ToolUseID, interrupted: c.Interrupted})
		}
		return out
	}
	if env.Tool == nil || env.Event == "post_tool" {
		if env.Tool == nil {
			return nil
		}
		input, _ := json.Marshal(env.Tool.Input)
		interrupted := env.Tool.Interrupted
		if obj, ok := asObject(env.Tool.OutputObj); ok && string(bytes.TrimSpace(obj["interrupted"])) == "true" {
			interrupted = true
		}
		return []liveLoopCall{{name: env.Tool.Name, kind: env.Tool.Kind, input: string(input), output: stringValue(env.Tool.Output), exitCode: env.Tool.ExitCode, isError: env.Tool.IsError, id: env.Tool.ToolUseID, interrupted: interrupted}}
	}
	return nil
}

func liveLoopSignature(c liveLoopCall, scope string) (base string, passed bool, family string) {
	passed = (c.isError != nil && !*c.isError) || (c.exitCode != nil && *c.exitCode == 0)
	if refusal, ok := RefusalSignature(c.output); ok {
		return refusal, false, ""
	}
	if c.kind == "shell" && strings.Contains(strings.ToLower(c.input), "go test") {
		if sig, ok := GoErrorSignature(c.output, scope); ok {
			f := ComputeFamily(FamilyCall{Command: c.input, Output: c.output, Passed: passed, ExitCode: c.exitCode, IsError: c.isError})
			family = f.Scope
			if family != "" && strings.HasPrefix(family, "go") {
				sig = loopHash([]string{sig, family})
			}
			return sig, false, family
		}
	}
	if passed || !liveLoopError.MatchString(c.output) {
		return "", passed, ""
	}
	return liveLoopHash(strings.ToLower(strings.TrimSpace(c.output))), false, ""
}

type liveLoopRow struct {
	seq                             int64
	tool, input, result, sig, descr string
}

type liveLoopNote struct {
	reason, facts, trigger, signature string
}

func liveLoopRecord(ctx context.Context, tx loopTx, session, harness string, now int64, note liveLoopNote, halted bool) (HookResult, error) {
	var turn, nudges, last, seq, priorHalt int
	err := tx.QueryRowContext(ctx, "SELECT turn,nudges,last_nudge_seq,halted,(SELECT COALESCE(MAX(seq),0) FROM loop_calls WHERE session=?) FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1", session, session).Scan(&turn, &nudges, &last, &priorHalt, &seq)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return HookResult{}, err
	}
	if err == nil {
		if seq-last < liveLoopNudgeGap {
			return HookResult{}, nil
		}
		nudges++
		halted = halted || priorHalt != 0 || nudges >= 3
		if _, err := tx.ExecContext(ctx, "UPDATE turns SET nudges=?,last_nudge_seq=?,halted=? WHERE session=? AND turn=?", nudges, seq, boolInt(halted), session, turn); err != nil {
			return HookResult{}, err
		}
	}
	payload, _ := json.Marshal(map[string]any{"reason": note.reason, "nudge": nudges, "halt": halted})
	if _, err := tx.ExecContext(ctx, "INSERT INTO events(ts,kind,session,harness,data_json) VALUES(?,'loop',?,?,?)", now, session, harness, string(payload)); err != nil {
		return HookResult{}, err
	}
	cognition := map[string]any{"handler": "loop_guard", "type": "correct", "trigger": note.trigger}
	if note.signature != "" {
		cognition["signature"] = note.signature
	}
	cognitionPayload, _ := json.Marshal(cognition)
	if _, err := tx.ExecContext(ctx, "INSERT INTO events(ts,kind,session,harness,data_json) VALUES(?,'cognition',?,?,?)", now, session, harness, string(cognitionPayload)); err != nil {
		return HookResult{}, err
	}
	if halted {
		return HookResult{Decision: "halt", Reason: note.reason}, nil
	}
	return HookResult{Context: "legion loop-guard: " + note.reason + "." + note.facts}, nil
}

func liveLoopHash(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])[:10]
}
func liveLoopSample(s string) string {
	if len(s) > 240 {
		return s[:240]
	}
	return s
}
func liveLoopDescription(c liveLoopCall, root string) string {
	body := c.name + " #" + liveLoopHash(c.input)
	switch c.kind {
	case "shell":
		if command := liveLoopCommand(c.input); command != "" {
			body = "$ " + command
		}
	case "edit", "write", "patch":
		if paths := liveLoopEditPaths(c, root); len(paths) > 0 {
			body = "edit " + strings.Join(paths, "\t")
		}
	}
	if c.id != "" {
		body += liveLoopIDMark + c.id
	}
	return body
}
func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
