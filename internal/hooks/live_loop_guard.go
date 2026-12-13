package hooks

import (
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
}

// liveLoopGuard records post-tool calls and returns a nudge or halt when the
// same call/failure repeats. It only uses caller-owned DB state.
func liveLoopGuard(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	if db == nil || env.ProjectRoot == "" {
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
	session := env.Session
	if session == "" {
		session = "default"
	}
	fingerprint := env.ProjectRoot
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return HookResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var seq int64
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq),0) FROM loop_calls WHERE session = ?", session).Scan(&seq); err != nil {
		return HookResult{}, err
	}
	seenBatch := map[string]bool{}
	for _, call := range calls {
		seq++
		inputHash := liveLoopHash(call.input)
		resultHash := liveLoopHash(call.output + "|" + fingerprint)
		base, passed, family := liveLoopSignature(call, fingerprint)
		errSig := ""
		if base != "" {
			errSig = TagErrSig(base, family, seenBatch[base])
			seenBatch[base] = true
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO loop_calls(session,seq,tool,input_hash,result_hash,err_sig,descr,ts) VALUES(?,?,?,?,?,?,?,?)", session, seq, call.name, inputHash, resultHash, nullString(errSig), liveLoopDescription(call), now); err != nil {
			return HookResult{}, err
		}
		if passed && family != "" {
			if _, err = tx.ExecContext(ctx, "UPDATE loop_calls SET err_sig = err_sig || '~resolved' WHERE session = ? AND seq < ? AND err_sig LIKE ?", session, seq, "%~f"+family+"%"); err != nil {
				return HookResult{}, err
			}
		}
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM loop_calls WHERE session = ? AND seq <= ?", session, seq-liveLoopKeep); err != nil {
		return HookResult{}, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT tool,input_hash,result_hash,err_sig,descr FROM loop_calls WHERE session = ? ORDER BY seq DESC LIMIT ?", session, liveLoopWindow)
	if err != nil {
		return HookResult{}, err
	}
	defer rows.Close()
	type key struct{ tool, input, result string }
	var recent []struct{ tool, input, result, sig, descr string }
	counts := map[key]int{}
	for rows.Next() {
		var r struct{ tool, input, result, sig, descr sql.NullString }
		if err = rows.Scan(&r.tool, &r.input, &r.result, &r.sig, &r.descr); err != nil {
			return HookResult{}, err
		}
		item := struct{ tool, input, result, sig, descr string }{r.tool.String, r.input.String, r.result.String, r.sig.String, r.descr.String}
		if strings.HasSuffix(item.sig, "~same-batch") || strings.HasSuffix(item.sig, "~resolved") {
			continue
		}
		recent = append(recent, item)
		counts[key{item.tool, item.input, item.result}]++
	}
	if err = rows.Err(); err != nil {
		return HookResult{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE turns SET turn_calls=turn_calls+? WHERE session=? AND turn=(SELECT MAX(turn) FROM turns WHERE session=?)", len(calls), session, session); err != nil {
		return HookResult{}, err
	}
	for k, n := range counts {
		if n >= liveLoopRepeatN {
			return liveLoopRecord(ctx, tx, session, now, fmt.Sprintf("%s called %d times with the same input and the same result", k.tool, n), false)
		}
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
			return liveLoopRecord(ctx, tx, session, now, fmt.Sprintf("%d attempts hit the same failure (error signature %s)", n, sig), false)
		}
	}
	if len(signatures) >= 4 && signatures[0] == signatures[2] && signatures[1] == signatures[3] && signatures[0] != signatures[1] {
		return liveLoopRecord(ctx, tx, session, now, "oscillating between two failures", false)
	}
	if len(recent) >= 6 {
		k := func(i int) key { r := recent[i]; return key{r.tool, r.input, r.result} }
		if k(0) == k(2) && k(2) == k(4) && k(1) == k(3) && k(3) == k(5) && k(0) != k(1) {
			return liveLoopRecord(ctx, tx, session, now, "ping-pong between two tool calls", false)
		}
	}
	if err = tx.Commit(); err != nil {
		return HookResult{}, err
	}
	return HookResult{}, nil
}

func liveLoopCalls(env Envelope) []liveLoopCall {
	if len(env.Calls) > 0 {
		out := make([]liveLoopCall, 0, len(env.Calls))
		for _, c := range env.Calls {
			out = append(out, liveLoopCall{name: c.Name, kind: c.Kind, input: string(c.Input), output: c.Output, exitCode: c.ExitCode, isError: c.IsError})
		}
		return out
	}
	if env.Tool == nil || env.Event == "post_tool" {
		if env.Tool == nil {
			return nil
		}
		input, _ := json.Marshal(env.Tool.Input)
		return []liveLoopCall{{name: env.Tool.Name, kind: env.Tool.Kind, input: string(input), output: stringValue(env.Tool.Output), exitCode: env.Tool.ExitCode}}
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

func liveLoopRecord(ctx context.Context, tx *sql.Tx, session string, now int64, reason string, halted bool) (HookResult, error) {
	var turn, nudges, last, seq, priorHalt int
	err := tx.QueryRowContext(ctx, "SELECT turn,nudges,last_nudge_seq,halted,(SELECT COALESCE(MAX(seq),0) FROM loop_calls WHERE session=?) FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1", session, session).Scan(&turn, &nudges, &last, &priorHalt, &seq)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return HookResult{}, err
	}
	if err == nil {
		if seq-last < liveLoopNudgeGap {
			return HookResult{}, tx.Commit()
		}
		nudges++
		halted = halted || priorHalt != 0 || nudges >= 3
		if _, err := tx.ExecContext(ctx, "UPDATE turns SET nudges=?,last_nudge_seq=?,halted=? WHERE session=? AND turn=?", nudges, seq, boolInt(halted), session, turn); err != nil {
			return HookResult{}, err
		}
	}
	payload, _ := json.Marshal(map[string]any{"reason": reason, "nudge": nudges, "halt": halted})
	if _, err := tx.ExecContext(ctx, "INSERT INTO events(ts,kind,session,data_json) VALUES(?,'loop',?,?)", now, session, string(payload)); err != nil {
		return HookResult{}, err
	}
	if halted {
		return HookResult{Decision: "halt", Reason: reason}, tx.Commit()
	}
	return HookResult{Context: "legion loop-guard: " + reason + ". Stop repeating and test one shared assumption."}, tx.Commit()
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
func liveLoopDescription(c liveLoopCall) string { return c.name + " #" + liveLoopHash(c.input) }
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
