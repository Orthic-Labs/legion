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

// The stop nudge (L11): a turn that did work is pushed once to finish it when
// it hands back something it should do or settle itself. A trained model judges
// the ending (stop_nudge_model.go); no phrase is matched here. The nudge grants
// no permission. It fires once for each message of the user, and again when
// later work in that message, such as a wake by a finished build or another
// chat, ends in a question. A question put to the user again before they wrote
// is nudged whatever the model says of it.

const nudgeText = "legion nudge: before you end the turn, reread what the user asked, including later corrections. " +
	"What they asked for is approved with every step it needs, merging, pushing, building, releasing and installing included: " +
	"if their words cover that action on that target, do it now and do not ask again. " +
	"Settle a choice yourself from the evidence, and put a question another chat can answer to that chat. " +
	"If something is unverified or a caveat remains and you can check or fix it within that scope, do that now. " +
	"This changes no approval rule: do nothing destructive, outward-facing or costly " +
	"that their words do not cover, and do not widen the scope. " +
	"If a real blocker or an honest limit remains, say it in one sentence, name the rule or fact behind it, and stop."

var nudgeActs = regexp.MustCompile(`(?i)^(?:bash|powershell|shell|exec_command|run_terminal_command|run_command|shell_command|local_shell|edit|multiedit|write|notebookedit|apply_patch|write_file|edit_file|str_replace)$`)

// NudgeTool says whether a tool call by this name did work: ran a command,
// edited a file or used a connected tool such as a browser. The app's own task
// list and sessions (ccd) are no work.
func NudgeTool(name string) bool {
	return strings.HasPrefix(name, "mcp__") && !strings.HasPrefix(name, "mcp__ccd_") || nudgeActs.MatchString(name)
}

// nudgeParagraphs are the last n paragraphs of a text.
func nudgeParagraphs(text string, n int) []string {
	var parts []string
	for _, part := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	return parts[max(0, len(parts)-n):]
}

func nudgeSentences(text string) (out []string) {
	start := 0
	add := func(end int) {
		if s := strings.TrimSpace(text[start:end]); s != "" {
			out = append(out, s)
		}
		start = end
	}
	for i := range len(text) {
		c := text[i]
		if c == '\n' || strings.IndexByte(".!?:", c) >= 0 && i+1 < len(text) && (text[i+1] == ' ' || text[i+1] == '\n') {
			add(i + 1)
		}
	}
	add(len(text))
	return out
}

// nudgeKey names what a reply asks, or else its last paragraph, so the same
// ending is not nudged twice.
func nudgeKey(final string) (key string, asks bool) {
	parts := nudgeParagraphs(final, 2)
	for _, sentence := range nudgeSentences(strings.Join(parts, "\n\n")) {
		if strings.Contains(sentence, "?") {
			key, asks = strings.ToLower(strings.Trim(sentence, " \t*_")), true
		}
	}
	if !asks && len(parts) > 0 {
		key = strings.ToLower(parts[len(parts)-1])
	}
	return key, asks
}

// NudgeCheck says why an ending should be pushed on ("ask" when it closes on a
// question, else "stopped"), or is empty for one that may stand. prompt is the
// user's latest message.
func NudgeCheck(prompt, final string) string {
	if !NudgeScore(prompt, final).Pushes() {
		return ""
	}
	if _, asks := nudgeKey(final); asks {
		return "ask"
	}
	return "stopped"
}

// liveNudgePrompts are the session's typed prompts, the latest first.
func liveNudgePrompts(ctx context.Context, db *sql.DB, session string) (all []string) {
	rows, err := db.QueryContext(ctx, "SELECT COALESCE(prompt,'') FROM turns WHERE session=? ORDER BY turn DESC", sanitizeSession(session))
	if err != nil {
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if rows.Scan(&p) != nil {
			return nil
		}
		all = append(all, p)
	}
	if rows.Err() != nil {
		return nil
	}
	return all
}

// liveStopNudge is the nudge for this stop, if one is due. Telemetry gets the
// reason of a stop that is let through.
func liveStopNudge(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (StopResult, bool) {
	why, left := liveNudgeWhy(ctx, db, env, cfg)
	liveRecordAsk(ctx, db, env)
	if why == "" {
		telemetry.From(ctx).Act(telemetry.StopQuiet, map[string]string{"code": left})
		return StopResult{}, false
	}
	return StopResult{Module: "nudge", Kind: "nudge", Reason: nudgeText, Reopen: true, Why: why}, true
}

// nudgeTurn is what a stop knows of the user's message and the work done since.
type nudgeTurn struct {
	prompts []string // The latest first.
	calls   int64
	acted   bool
	asked   []string         // The questions earlier endings closed on, nudged or not.
	nudged  map[string]int64 // Each question nudged, with the calls made by then.
}

// liveNudgeWhy says why this stop is nudged, or else what kept it quiet.
func liveNudgeWhy(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (why, left string) {
	if env.FinalMessage == nil && env.Host == HostAgy {
		env.FinalMessage = agyFinalMessage(env.TranscriptPath)
	}
	switch {
	case !cfgBool(cfg, "stop_nudge.enabled", true):
		return "", "off"
	case env.Session == "" || env.FinalMessage == nil:
		return "", "no-record"
	case env.StopReentry:
		return "", "second-stop"
	}
	turn, ok := liveNudgeTurn(ctx, db, env)
	if !ok {
		turn, ok = transcriptNudgeTurn(env)
	}
	switch {
	case !ok:
		return "", "no-record"
	case turn.calls <= 0 || !turn.acted:
		return "", "no-work"
	}
	why = NudgeCheck(turn.prompts[0], *env.FinalMessage)
	key, asks := nudgeKey(*env.FinalMessage)
	if asks && slices.ContainsFunc(turn.asked, func(old string) bool { return sameAsk(old, key) }) {
		why = "ask"
	}
	switch {
	case why == "":
		return "", "no-match"
	case why != "ask" && (env.StopPending || env.StopScheduled):
		return "", "pending"
	case !turn.fresh(why):
		return "", "already-nudged"
	case env.StopScheduled && liveScheduleNudged(ctx, db, env.Session, turn.prompts[0]):
		return "", "already-nudged"
	}
	return why, ""
}

// fresh says whether this ending may be nudged: the first of a message may, and
// after it only a question, with new work since the last nudge.
func (t nudgeTurn) fresh(why string) bool {
	if len(t.nudged) == 0 {
		return true
	}
	if why != "ask" {
		return false
	}
	for _, calls := range t.nudged {
		if calls >= t.calls {
			return false
		}
	}
	return true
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

// liveAsked are the questions this session's endings already put to the user
// since their latest message.
func liveAsked(ctx context.Context, db *sql.DB, session string) (asked []string) {
	rows, err := db.QueryContext(ctx, `SELECT COALESCE(json_extract(data_json,'$.ask'),'') FROM events WHERE kind='stop_ask' AND session=? AND json_extract(data_json,'$.turn') = (SELECT MAX(turn) FROM turns WHERE session=?)`, session, sanitizeSession(session))
	if err != nil {
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var ask string
		if rows.Scan(&ask) == nil {
			asked = append(asked, ask)
		}
	}
	return asked
}

// liveRecordAsk keeps the question an ending closes on.
func liveRecordAsk(ctx context.Context, db *sql.DB, env Envelope) {
	if db == nil || env.Session == "" || env.FinalMessage == nil {
		return
	}
	var turn int64
	ask, asks := nudgeKey(*env.FinalMessage)
	if !asks || db.QueryRowContext(ctx, `SELECT turn FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1`, sanitizeSession(env.Session)).Scan(&turn) != nil {
		return
	}
	_ = logEvent(ctx, db, time.Now().Unix(), "stop_ask", env.Session, env.Host, map[string]any{"turn": turn, "ask": ask})
}

// liveNudgeTurn reads the turn from the repository's store.
func liveNudgeTurn(ctx context.Context, db *sql.DB, env Envelope) (turn nudgeTurn, ok bool) {
	if db == nil || db.QueryRowContext(ctx, "SELECT COALESCE(turn_calls,0) FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1", sanitizeSession(env.Session)).Scan(&turn.calls) != nil {
		return turn, false
	}
	if turn.prompts = liveNudgePrompts(ctx, db, env.Session); len(turn.prompts) == 0 {
		return turn, false
	}
	rows, err := db.QueryContext(ctx, "SELECT tool FROM loop_calls WHERE session=? ORDER BY seq DESC LIMIT ?", liveLoopSessionOf(env), turn.calls)
	if err != nil {
		return turn, false
	}
	defer rows.Close()
	for rows.Next() {
		var tool sql.NullString
		if rows.Scan(&tool) != nil {
			return turn, false
		}
		turn.acted = turn.acted || NudgeTool(tool.String)
	}
	if rows.Err() != nil {
		return turn, false
	}
	turn.asked = liveAsked(ctx, db, env.Session)
	turn.nudged, ok = liveTurnNudges(ctx, db, env.Session)
	return turn, ok
}

// liveScheduleNudged says whether a turn was nudged since this prompt began to
// repeat: a schedule asks the same thing again and is no new message of the user.
func liveScheduleNudged(ctx context.Context, db *sql.DB, session, prompt string) bool {
	if db == nil {
		return false
	}
	var n int64
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM events WHERE kind='stop_nudge' AND session=? AND json_extract(data_json,'$.turn') > (SELECT COALESCE(MAX(turn),0) FROM turns WHERE session=? AND COALESCE(prompt,'')<>?)`, session, sanitizeSession(session), prompt).Scan(&n)
	return err != nil || n > 0
}

// liveTurnNudges are the nudges this human turn already got.
func liveTurnNudges(ctx context.Context, db *sql.DB, session string) (map[string]int64, bool) {
	rows, err := db.QueryContext(ctx, `SELECT COALESCE(json_extract(data_json,'$.ask'),''), COALESCE(json_extract(data_json,'$.calls'),0) FROM events WHERE kind='stop_nudge' AND session=? AND json_extract(data_json,'$.turn') = (SELECT MAX(turn) FROM turns WHERE session=?)`, session, sanitizeSession(session))
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	nudged := map[string]int64{}
	for rows.Next() {
		var ask string
		var calls int64
		if rows.Scan(&ask, &calls) != nil {
			return nil, false
		}
		nudged[ask] = calls
	}
	return nudged, rows.Err() == nil
}

// liveTurnNudged says whether this human turn already got its nudge.
func liveTurnNudged(ctx context.Context, db *sql.DB, session string) bool {
	if db == nil || session == "" {
		return false
	}
	nudged, ok := liveTurnNudges(ctx, db, session)
	return ok && len(nudged) > 0
}

// liveRecordNudge keeps the nudge of this turn. It reports whether it was kept:
// one that cannot be counted is not sent. Where the store has no turn, the
// transcript that supplied it also keeps the nudge.
func liveRecordNudge(ctx context.Context, db *sql.DB, env Envelope, why string) bool {
	if env.Session == "" {
		return false
	}
	var turn, calls int64
	if db == nil || db.QueryRowContext(ctx, `SELECT turn, COALESCE(turn_calls,0) FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1`, sanitizeSession(env.Session)).Scan(&turn, &calls) != nil {
		_, ok := transcriptNudgeTurn(env)
		return ok
	}
	ask := ""
	if env.FinalMessage != nil {
		ask, _ = nudgeKey(*env.FinalMessage)
	}
	return logEvent(ctx, db, time.Now().Unix(), "stop_nudge", env.Session, env.Host, map[string]any{"turn": turn, "why": why, "ask": ask, "calls": calls}) == nil
}
