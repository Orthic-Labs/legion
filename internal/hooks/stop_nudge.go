package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"strings"
)

// The stop nudge (L11): a turn that did work is pushed once to finish it when
// it ends by asking for leave it may already have, by admitting a check it did
// not make, or with a caveat. It grants no permission, fires at most once for
// each message of the user, and stays silent when it is unsure.

const nudgeText = "legion nudge: before you end the turn, reread what the user asked, including later corrections. " +
	"If their words already cover that exact action on that exact target, do it now. " +
	"If something is unverified or a caveat remains and you can check or fix it within that scope, do that now. " +
	"This grants no permission and changes no approval rule: do nothing destructive, outward-facing or costly " +
	"that their words do not cover, and do not widen the scope. " +
	"If a real blocker or an honest limit remains, say it in one sentence and stop."

var (
	// Code, quotes and quoted strings are text about an ending, not the ending.
	nudgeQuoted = regexp.MustCompile("(?s:```.*?```)|`[^`\n]*`|(?m:^[ \t]*>.*$)|\"[^\"\n]*\"|“[^”\n]*”")
	nudgeAsk    = regexp.MustCompile(`(?i)\b(?:should|shall|can|may) i\b(?:[^.!?\n]|[.!?][^\s.!?])*\?` +
		`|\b(?:do you )?want me to\b|\bwould you like me to\b` +
		`|\b(?:let me know|tell me) (?:if|whether|when|how you)\b|\bif you(?:'d| would)? (?:want|like|prefer)\b` +
		`|\bsay (?:go|yes|the word)\b|\bwant (?:them|it|these|those|that|this)\b(?:[^.!?\n]|[.!?][^\s.!?])*\?|\bwaiting (?:on|for) you\b` +
		`|\b(?:ok|okay|all right) to (?:proceed|go|continue|start)\b(?:[^.!?\n]|[.!?][^\s.!?])*\?|\bconfirm(?:ing)? before i\b|\bwaiting for your go\b` +
		`|\bneeds? your (?:explicit )?(?:approval|ok|yes|go[- ]ahead)\b|\b(?:waiting (?:for|on)|i need|need) your (?:ok|okay|yes|approval|go[- ]ahead|confirmation)\b` +
		`|\bonce you (?:confirm|approve|say)\b|\bwhenever you(?:'re| are) ready\b`)
	nudgeUnverified = regexp.MustCompile(`(?i)\b(?:have not|haven't|has not|hasn't|did not|didn't|not yet|was not|wasn't|were not|weren't|is not|isn't|am not|i'm not)` +
		`(?: yet| been| actually)* (?:verif\w+|test\w*|run|ran|check\w*|confirm\w*|compiled|built)\b` +
		`|\bnot (?:yet )?(?:verified|tested|checked|confirmed)\b|\b(?:unverified|untested)\b|\bnot[- ]run\b`)
	nudgeCaveat = regexp.MustCompile(`(?i)\b(?:one|a|two) (?:small |minor |last |important )?caveat\b|(?m:^\W*caveats?\b)`)

	// What only the user can settle.
	nudgeRisk = regexp.MustCompile(`(?i)\b(?:publish\w*|releas\w+|deploy\w*|delet\w+|remov\w+|destroy\w*|wipe|erase|drops?|dropping|force[- ]push\w*|overwrit\w+` +
		`|spend\w*|pay|purchase|buy|send\w*|email\w*|post(?:ing)?|sign(?:ing)? ?in|log ?in|signing (?:key|certificate|identity)|administrator|sudo|turn(?:ing)? off|disabl\w+|password|passphrase|credentials?|api key|secret|rotate|revoke|production)\b`)
	nudgeNeedsUser = regexp.MustCompile(`(?i)\bblocked\b|\bonly you\b|\byou(?:'ll| will)? (?:need|have) to\b|\bneeds? you to\b|\byour (?:machine|phone|account|password)\b|\bby hand\b` +
		`|\b(?:requires?|needs?) (?:a |the )?(?:real |physical )?(?:device|hardware|phone|iphone)\b|\bno (?:device|hardware|credentials?|network access)\b`)
	nudgePending = regexp.MustCompile(`(?i)\b(?:still running|running in the background|wake[- ]?up|waiting (?:on|for) (?:the|a|that) (?:build|gate|tests?|run|agent|ci|checks?))\b` +
		`|\bi(?:'ll| will) (?:report|tell|check|update)\b[^.\n]{0,40}\bwhen\b`)

	nudgeStopOrder = regexp.MustCompile(`(?i)^\W*(?:please )?(?:stop|wait|pause|hold (?:on|off)|halt)\b` +
		`|\b(?:stop (?:all|here|work|now|everything)|hold off|wait for me|don't (?:do|change|edit|touch|run|commit|push)\b|do not (?:do|change|edit|touch|run|commit|push|proceed)\b` +
		`|read[- ]only|plan only|just (?:answer|explain|tell me)|only (?:answer|report))\b`)
	nudgeQuestion = regexp.MustCompile(`(?i)^\W*(?:why|what|how|who|when|where|which|is|are|was|were|does|do|did|can you (?:explain|tell)|could you explain)\b|\?\s*$`)

	// A request for a report: its honest limits are the answer, not unfinished work.
	nudgeReport = regexp.MustCompile(`(?i)^\W*(?:please )?(?:audit|review|investigate|research|inspect|analy[sz]e|assess|compare|summari[sz]e)\b`)

	// Actions a user's own words can already have asked for. Money, sign-ins,
	// credentials, administrator rights and production are never read that way.
	nudgeGrantable = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(?:delet\w+|remov\w+)`), regexp.MustCompile(`(?i)\b(?:publish\w*|releas\w+)`),
		regexp.MustCompile(`(?i)\bdeploy\w*`), regexp.MustCompile(`(?i)\b(?:drops?|dropping)\b`),
		regexp.MustCompile(`(?i)\bforce[- ]push\w*`), regexp.MustCompile(`(?i)\boverwrit\w+`),
		regexp.MustCompile(`(?i)\b(?:send\w*|email\w*|post(?:ing)?)\b`),
	}
	nudgeSentence = regexp.MustCompile(`(?:[^.!?;\n]|[.!?;][^\s.!?;])+[.!?;]*`)
	nudgeNegated  = regexp.MustCompile(`(?i)\b(?:don't|do not|never|not|no|without|before (?:you|i|we)|ask(?: me)?(?: first| before)?|hold off)\b`)

	nudgeActs  = regexp.MustCompile(`(?i)^(?:bash|powershell|shell|exec_command|run_terminal_command|edit|multiedit|write|notebookedit|apply_patch|write_file|edit_file|str_replace)$`)
	nudgeEdits = regexp.MustCompile(`(?i)^(?:edit|multiedit|write|notebookedit|apply_patch|write_file|edit_file|str_replace)$`)
)

// NudgeTool says whether a tool call by this name ran a command or edited a
// file, and whether it edited.
func NudgeTool(name string) (acted, edited bool) {
	return nudgeActs.MatchString(name), nudgeEdits.MatchString(name)
}

// nudgeEnding is the last two paragraphs of a reply, without quoted text.
func nudgeEnding(final string) []string {
	text := nudgeQuoted.ReplaceAllString(strings.ReplaceAll(final, "’", "'"), " ")
	var parts []string
	for _, part := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	return parts[max(0, len(parts)-2):]
}

// nudgeApproved says whether the user's own words, newest first, already ask
// for every risky action named in the question. The newest sentence that names
// an action decides, so a later "don't delete" withdraws an earlier "delete".
func nudgeApproved(prompts []string, asked string) bool {
	risks := nudgeRisk.FindAllString(asked, -1)
	for _, risk := range risks {
		var family *regexp.Regexp
		for _, f := range nudgeGrantable {
			if f.MatchString(risk) {
				family = f
			}
		}
		if family == nil || !nudgeAsked(prompts, family) {
			return false
		}
	}
	return len(risks) > 0
}

func nudgeAsked(prompts []string, action *regexp.Regexp) bool {
	for _, prompt := range prompts {
		sentences := nudgeSentence.FindAllString(strings.ReplaceAll(prompt, "’", "'"), -1)
		for i := len(sentences) - 1; i >= 0; i-- {
			at := action.FindStringIndex(sentences[i])
			if at == nil {
				continue
			}
			return !strings.HasSuffix(sentences[i], "?") && !nudgeNegated.MatchString(sentences[i][:at[0]])
		}
	}
	return false
}

// NudgeCheck says why an ending should be pushed to finish (why is "ask",
// "unverified" or "caveat"), or what kept it alone. Both are empty for an
// ending that is simply finished. prompts are the user's messages of this
// session, newest first; acted and edited describe the turn's tool calls.
func NudgeCheck(prompts []string, final string, acted, edited bool) (why, left string) {
	ending := nudgeEnding(final)
	var asked string
	for _, part := range ending {
		if nudgeAsk.MatchString(part) {
			why, asked = "ask", part
		}
	}
	all := strings.Join(ending, "\n\n")
	if why == "" && nudgeUnverified.MatchString(all) {
		why = "unverified"
	}
	if why == "" && nudgeCaveat.MatchString(all) {
		why = "caveat"
	}
	var prompt string
	if len(prompts) > 0 {
		prompt = strings.ReplaceAll(prompts[0], "’", "'")
	}
	switch {
	case why == "":
		return "", ""
	case !acted:
		left = "no-work"
	case nudgeStopOrder.MatchString(prompt):
		left = "told-to-stop"
	case !edited && (nudgeQuestion.MatchString(prompt) || nudgeReport.MatchString(prompt)):
		left = "question"
	case nudgeNeedsUser.MatchString(all):
		left = "needs-user"
	case nudgePending.MatchString(all):
		left = "pending"
	case why == "ask" && nudgeRisk.MatchString(asked) && !nudgeApproved(prompts, asked):
		left = "needs-yes"
	default:
		return why, ""
	}
	return "", left
}

// liveNudgePrompts are the session's typed prompts, newest first.
func liveNudgePrompts(ctx context.Context, db *sql.DB, session string) []string {
	rows, err := db.QueryContext(ctx, "SELECT prompt FROM turns WHERE session=? ORDER BY turn DESC LIMIT 40", sanitizeSession(session))
	if err != nil {
		return nil
	}
	defer rows.Close()
	var prompts []string
	for rows.Next() {
		var prompt sql.NullString
		if rows.Scan(&prompt) != nil {
			return nil
		}
		prompts = append(prompts, prompt.String)
	}
	if rows.Err() != nil {
		return nil
	}
	return prompts
}

// liveStopNudge is the nudge for this stop, if one is due.
func liveStopNudge(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (StopResult, bool) {
	if db == nil || env.Session == "" || env.FinalMessage == nil || env.StopReentry || env.StopPending || !cfgBool(cfg, "stop_nudge.enabled", true) {
		return StopResult{}, false
	}
	var reopened, calls int64
	err := db.QueryRowContext(ctx, "SELECT COALESCE(reopened,0), COALESCE(turn_calls,0) FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1", sanitizeSession(env.Session)).Scan(&reopened, &calls)
	if err != nil || reopened > 0 || calls <= 0 || liveTurnNudged(ctx, db, env.Session) {
		return StopResult{}, false
	}
	rows, err := db.QueryContext(ctx, "SELECT tool FROM loop_calls WHERE session=? ORDER BY seq DESC LIMIT ?", liveLoopSessionOf(env), calls)
	if err != nil {
		return StopResult{}, false
	}
	defer rows.Close()
	var acted, edited bool
	for rows.Next() {
		var tool sql.NullString
		if rows.Scan(&tool) != nil {
			return StopResult{}, false
		}
		a, e := NudgeTool(tool.String)
		acted, edited = acted || a, edited || e
	}
	why, _ := NudgeCheck(liveNudgePrompts(ctx, db, env.Session), *env.FinalMessage, acted, edited)
	if rows.Err() != nil || why == "" {
		return StopResult{}, false
	}
	return StopResult{Module: "nudge", Kind: "nudge", Reason: nudgeText, Reopen: true, Why: why}, true
}

// liveTurnNudged says whether this human turn already got its nudge.
func liveTurnNudged(ctx context.Context, db *sql.DB, session string) bool {
	if db == nil || session == "" {
		return false
	}
	var n int64
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM events WHERE kind='stop_nudge' AND session=? AND json_extract(data_json,'$.turn') = (SELECT MAX(turn) FROM turns WHERE session=?)`, session, sanitizeSession(session)).Scan(&n)
	return err == nil && n > 0
}

// liveRecordNudge keeps the nudge of this turn. It reports whether it was kept:
// one that cannot be counted is not sent.
func liveRecordNudge(ctx context.Context, db *sql.DB, env Envelope, why string) bool {
	if db == nil || env.Session == "" {
		return false
	}
	var turn int64
	if db.QueryRowContext(ctx, `SELECT turn FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1`, sanitizeSession(env.Session)).Scan(&turn) != nil {
		return false
	}
	payload, _ := json.Marshal(map[string]any{"turn": turn, "why": why})
	_, err := db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (strftime('%s','now'), 'stop_nudge', ?, ?, NULL, ?)", env.Session, env.Host, string(payload))
	return err == nil
}
