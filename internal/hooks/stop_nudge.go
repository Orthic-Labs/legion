package hooks

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// The stop nudge (L11): an agent that stops after a long job, or on a question,
// is asked whether it is done. The agent judges; the hook reads the fixed word
// its answer starts with, and sends one that says it is not done back to work.

const (
	nudgeLong  = 10 // Tool calls since the user's message or the last nudge.
	nudgeEarly = 3  // Times one message of the user gets nudgeKeep.

	nudgeCovers = "What they asked for is approved with every step it needs, merging, pushing, building, releasing and installing included. "
	nudgeLimits = " This changes no approval rule: do nothing destructive, outward-facing or costly that their words do not cover, and do not widen the scope."

	nudgeText = "legion nudge: are you done? Check it against everything the user asked, with later corrections and standing orders. " + nudgeCovers +
		"If you stopped early, left something unverified that you can check, or asked for what is already approved or what the evidence or another chat can settle, keep going now. " +
		"Otherwise do not repeat your report: start your reply with `Done.`, or with `Waiting:` and one sentence that says on what, and why you cannot settle it." + nudgeLimits
	nudgeAgain = "legion nudge: you already asked the user this and they have not written since. Do not ask it again. " +
		nudgeCovers + "If their words cover it, do it now. If they do not, carry on with everything that does not need it, " +
		"and then start your reply with `Done.` or `Waiting:`, without the question." + nudgeLimits
	nudgeKeep = "legion nudge: you say you are not done. Keep going until you are, or until you can start your reply with `Waiting:` and what it waits on." + nudgeLimits
)

var (
	nudgeAsks    = regexp.MustCompile(`[?？]["'”’)\]*_]*(?:\s|$)`)
	nudgeStart   = regexp.MustCompile(`[.!?:]\s|\n`)
	nudgeNotDone = regexp.MustCompile(`(?i)^[\s*_"'` + "`" + `]*(?:not (?:yet )?done|no|nope|not yet)\b`)
	nudgeWord    = regexp.MustCompile(`[\p{L}\p{N}_]+`)
)

// nudgeAsk is the last question in the last two paragraphs of a reply.
func nudgeAsk(final string) string {
	var parts []string
	for _, part := range strings.Split(strings.ReplaceAll(final, "\r\n", "\n"), "\n\n") {
		if strings.TrimSpace(part) != "" {
			parts = append(parts, part)
		}
	}
	text := strings.Join(parts[max(0, len(parts)-2):], "\n")
	ends := nudgeAsks.FindAllStringIndex(text, -1)
	if len(ends) == 0 {
		return ""
	}
	text = text[:ends[len(ends)-1][0]]
	if starts := nudgeStart.FindAllStringIndex(text, -1); len(starts) > 0 {
		text = text[starts[len(starts)-1][1]:]
	}
	return strings.ToLower(strings.Trim(text, " \t*_"))
}

// sameAsk says whether two questions are one: they share most of their words.
func sameAsk(a, b string) bool {
	x, y := nudgeWord.FindAllString(a, -1), nudgeWord.FindAllString(b, -1)
	if len(x) > len(y) {
		x, y = y, x
	}
	shared := 0
	for _, word := range x {
		if slices.Contains(y, word) {
			shared++
		}
	}
	return shared*4 >= len(y)*3
}

// liveStopNudge is the nudge for this stop, if one is due. Telemetry gets the
// reason of a stop that is let through.
func liveStopNudge(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (StopResult, bool) {
	if env.FinalMessage == nil && env.Host == HostAgy {
		env.FinalMessage = agyFinalMessage(env.TranscriptPath)
	}
	quiet := func(code string) (StopResult, bool) {
		telemetry.From(ctx).Act(telemetry.StopQuiet, map[string]string{"code": code})
		return StopResult{}, false
	}
	switch {
	case !cfgBool(cfg, "stop_nudge.enabled", true):
		return quiet("off")
	case env.Session == "" || env.FinalMessage == nil:
		return quiet("no-record")
	}
	past, ok := liveNudges(ctx, db, env.Session)
	if !ok {
		if past, ok = transcriptNudges(env); !ok {
			return quiet("no-record")
		}
	}
	nudge := StopResult{Module: "nudge", Kind: "nudge", Reopen: true}
	ask := nudgeAsk(*env.FinalMessage)
	switch {
	case env.StopReentry && past.sent > 0 && past.early < nudgeEarly && nudgeNotDone.MatchString(*env.FinalMessage):
		nudge.Reason, nudge.Why = nudgeKeep, "early"
	case env.StopReentry:
		return quiet("second-stop")
	case ask != "" && slices.ContainsFunc(past.asked, func(old string) bool { return sameAsk(old, ask) }):
		nudge.Reason, nudge.Why = nudgeAgain, "again"
	case ask != "":
		nudge.Reason, nudge.Why = nudgeText, "ask"
	case past.calls >= nudgeLong:
		nudge.Reason, nudge.Why = nudgeText, "long"
	default:
		return quiet("short")
	}
	return nudge, true
}

// nudges is what a stop knows since the user's latest message.
type nudges struct {
	sent, early int
	calls       int64    // Tool calls since the last nudge.
	asked       []string // The question of each nudged reply that had one.
}

// liveNudges reads them from the store. It is not ok where the store holds no
// message of this session.
func liveNudges(ctx context.Context, db *sql.DB, session string) (past nudges, ok bool) {
	var turn, calls, at int64
	if db == nil || session == "" || db.QueryRowContext(ctx, `SELECT turn, COALESCE(turn_calls,0) FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1`, sanitizeSession(session)).Scan(&turn, &calls) != nil {
		return past, false
	}
	rows, err := db.QueryContext(ctx, `SELECT COALESCE(json_extract(data_json,'$.ask'),''), COALESCE(json_extract(data_json,'$.why'),''), COALESCE(json_extract(data_json,'$.calls'),0) FROM events WHERE kind='stop_nudge' AND session=? AND json_extract(data_json,'$.turn')=? ORDER BY id`, session, turn)
	if err != nil {
		return past, false
	}
	defer rows.Close()
	for rows.Next() {
		var ask, why string
		if rows.Scan(&ask, &why, &at) != nil {
			return past, false
		}
		past.add(ask, why == "early")
	}
	past.calls = calls - at
	return past, rows.Err() == nil
}

func (n *nudges) add(ask string, early bool) {
	n.sent++
	if early {
		n.early++
	}
	if ask != "" {
		n.asked = append(n.asked, ask)
	}
}

// liveTurnNudged says whether this human turn already got a nudge.
func liveTurnNudged(ctx context.Context, db *sql.DB, session string) bool {
	past, _ := liveNudges(ctx, db, session)
	return past.sent > 0
}

// liveRecordNudge keeps the nudge of this turn. Where the store has no turn, the
// transcript keeps it.
func liveRecordNudge(ctx context.Context, db *sql.DB, env Envelope, why string) {
	if env.FinalMessage == nil && env.Host == HostAgy {
		env.FinalMessage = agyFinalMessage(env.TranscriptPath)
	}
	var turn, calls int64
	if db == nil || env.FinalMessage == nil || db.QueryRowContext(ctx, `SELECT turn, COALESCE(turn_calls,0) FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1`, sanitizeSession(env.Session)).Scan(&turn, &calls) != nil {
		return
	}
	_ = logEvent(ctx, db, time.Now().Unix(), "stop_nudge", env.Session, env.Host, map[string]any{"turn": turn, "why": why, "ask": nudgeAsk(*env.FinalMessage), "calls": calls})
}
