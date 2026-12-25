package hooks

import (
	"cmp"
	"context"
	"database/sql"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// The stop nudge (L11): a turn that did work is pushed once to finish it when
// it ends by asking for leave the user's request already gave, by stopping
// before a push, release or install that the session was asked for, by admitting
// in the first person a check it skipped, or with a caveat. A receipt such as "not run", a
// limit declared deliberate and a turn with no code edit end quietly, the last
// for a skipped check or a caveat. It grants no permission, fires
// at most once for each message of the user, and stays silent when it is unsure.

const nudgeText = "legion nudge: before you end the turn, reread what the user asked, including later corrections. " +
	"What they asked for is approved with every step it needs: if their words cover that action on that target, do it now and do not ask again. " +
	"If something is unverified or a caveat remains and you can check or fix it within that scope, do that now. " +
	"This grants no permission and changes no approval rule: do nothing destructive, outward-facing or costly " +
	"that their words do not cover, and do not widen the scope. " +
	"If a real blocker or an honest limit remains, say it in one sentence, name the rule or fact behind it, and stop."

var (
	// Code, quotes and quoted strings are text about an ending, not the ending.
	nudgeQuoted = regexp.MustCompile("(?s:```.*?```)|`[^`\n]*`|(?m:^[ \t]*>.*$)|\"[^\"\n]*\"|“[^”\n]*”")
	nudgeAsk    = regexp.MustCompile(`(?i)\b(?:should|shall|can|may) i\b(?:[^.!?\n]|[.!?][^\s.!?])*\?` +
		`|\b(?:do you )?want me to\b|\bwould you like me to\b` +
		`|\b(?:let me know|tell me) (?:if|whether|when|how you)\b|\bif you(?:'d| would)? (?:want|like|prefer)\b` +
		`|\bsay (?:go|yes|the word)\b|\bwant (?:them|it|these|those|that|this)\b(?:[^.!?\n]|[.!?][^\s.!?])*\?|\bwaiting (?:on|for) you\b` +
		`|\b(?:ok|okay|all right) to (?:proceed|go|continue|start)\b(?:[^.!?\n]|[.!?][^\s.!?])*\?|\bconfirm(?:ing)? before i\b|\bwaiting for your go\b` +
		`|\bneeds? your (?:explicit )?(?:approval|ok|yes|go[- ]ahead)\b|\b(?:waiting (?:for|on)|i need|need) your (?:ok|okay|yes|approval|go(?:[- ]ahead)?|confirmation)\b` +
		`|\bdo you (?:lock|approve|agree|accept|confirm)\b(?:[^.!?\n]|[.!?][^\s.!?])*\?|\bsay (?:so|\s*),? and i(?:'ll| will)\b` +
		`|\b(?:on hold|held|holding|pending|only)\b(?:[^.!?\n]|[.!?][^\s.!?]){0,40}\byour (?:approval|ok|okay|yes|go(?:[- ]ahead)?|confirmation)\b` +
		`|\b(?:reply|type|answer)\b(?:[^.!?\n]|[.!?][^\s.!?]){0,40}\band i(?:'ll| will)\b` +
		`|\bonce you (?:confirm|approve|say)\b|\bwhenever you(?:'re| are) ready\b`)
	// A closing question that starts with an action asks for leave to do it, as in
	// "Run the tests now, or leave it?". A risky action is left alone below.
	nudgeOffer = regexp.MustCompile(`(?i)(?:^|[.!?:][ \t]+|\n)\W*(?:run|fix|add|apply|update|commit|wire|write|build|test|check|move|rename|rewrite|refactor|finish|continue|proceed|change|widen|extend|start|retry|rerun|regenerate|clean|keep|reinstall|install|publish|push|merge|delete|remove|deploy|revert)\b(?:[^.!?\n]|[.!?][^\s.!?])*\?[ \t*_)]*$`)
	// Only a first-person admission: "live browser not-run" is a receipt of
	// what the work did not cover, not a step the model skipped.
	nudgeUnverified = regexp.MustCompile(`(?i)(?:\bi(?: have not| haven't|'ve not| did not| didn't)|(?m:(?:^|[.!?] )(?:haven't|didn't)))` +
		`(?: yet| actually| also)* (?:verif\w+|test\w*|run|ran|check\w*|confirm\w*|compiled?|built|build)\b`)
	// Work that stops one step before it is delivered. It counts only when the
	// session was asked to deliver.
	nudgeUndelivered = regexp.MustCompile(`(?i)\b(?:not|never|isn't|aren't|wasn't|weren't|hasn't been|haven't been)(?: yet| been| also)*(?: [a-z]+,| [a-z]+ (?:or|and|nor))* (?:pushed|merged|released|published|installed|deployed)\b|\b(?:un(?:pushed|merged|released|published|installed)|still (?:only )?local)\b`)
	nudgeDeliver     = regexp.MustCompile(`(?i)\b(?:push|merge|release|publish|install|deploy|ship)\b`)
	nudgeCaveat      = regexp.MustCompile(`(?i)\b(?:one|a|two) (?:small |minor |last |important )?caveat\b|(?m:^\W*caveats?\b)`)

	// A limit the reply says it chose is not work left undone.
	nudgeDeliberate = regexp.MustCompile(`(?i)\b(?:deliberate\w*|intentional\w*|on purpose|by design|out of scope|outside (?:the |this )?scope|as (?:you )?(?:asked|requested))\b`)

	// What only the user can settle: destroying, spending, writing to people,
	// credentials, production and publishing an app. A question that names one is
	// left alone whatever the user said earlier: rules on words cannot tell which
	// target they named or whether they withdrew it. A push, a merge, a release or
	// an install is not one of them: it is a step of what was asked for.
	nudgeRisk = regexp.MustCompile(`(?i)\b(?:un(?:install|publish|deploy|releas)\w*|(?:publish\w*|releas\w+|submit\w*) (?:the |an? |this |your )?app\b|app store|play store|testflight|delet\w+|remov\w+|destroy\w*|wipe|erase|drops?|dropping|reset\w*|discard\w*|revert\w*|force[- ]push\w*|overwrit\w+` +
		`|rm|spend\w*|pay|purchase|buy|send\w*|email\w*|post(?:ing)?|sign(?:ing)? ?in|log ?in|signing (?:key|certificate|identity)|administrator|sudo|turn(?:ing)? off|disabl\w+|password|passphrase|credentials?|api key|secret|rotate|revoke|production)\b`)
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

	nudgeActs  = regexp.MustCompile(`(?i)^(?:bash|powershell|shell|exec_command|run_terminal_command|edit|multiedit|write|notebookedit|apply_patch|write_file|edit_file|str_replace)$`)
	nudgeEdits = regexp.MustCompile(`(?i)^(?:edit|multiedit|write|notebookedit|apply_patch|write_file|edit_file|str_replace)$`)
)

// NudgeTool says whether a tool call by this name did work (ran a command,
// edited a file or used a connected tool such as a browser), and whether it
// edited. The app's own task list and sessions (ccd) are no work.
func NudgeTool(name string) (acted, edited bool) {
	connected := strings.HasPrefix(name, "mcp__") && !strings.HasPrefix(name, "mcp__ccd_")
	return connected || nudgeActs.MatchString(name), nudgeEdits.MatchString(name)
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

// nudgeEnding is the last two paragraphs of a reply, without quoted text.
func nudgeEnding(final string) []string {
	return nudgeParagraphs(nudgeQuoted.ReplaceAllString(strings.ReplaceAll(final, "’", "'"), " "), 2)
}

// NudgeProse says whether these edited files are all documentation.
func NudgeProse(paths []string) bool {
	for _, p := range paths {
		switch strings.ToLower(filepath.Ext(p)) {
		case ".md", ".mdx", ".txt", ".rst", ".adoc":
		default:
			return false
		}
	}
	return len(paths) > 0
}

// nudgeEdited are the files an edit call recorded in the loop ledger.
func nudgeEdited(descr string) []string {
	body, _, _ := strings.Cut(descr, "\x1f")
	paths, ok := strings.CutPrefix(body, "edit ")
	if !ok {
		return nil
	}
	return strings.Split(paths, "\t")
}

// NudgeCheck says why an ending should be pushed to finish (why is "ask",
// "undelivered", "unverified" or "caveat"), or what kept it alone. Both are empty for an
// ending that is simply finished. prompt is the user's latest message; acted
// and edited describe the turn's tool calls, and code says that an edit call
// touched something other than documentation, and deliver that the session was
// asked to push, release or install.
func NudgeCheck(prompt, final string, acted, edited, code, deliver bool) (why, left string) {
	ending := nudgeEnding(final)
	for _, part := range ending {
		if nudgeAsk.MatchString(part) {
			why = "ask"
		}
	}
	if len(ending) > 0 && nudgeOffer.MatchString(ending[len(ending)-1]) {
		why = "ask"
	}
	// A question points back at what was just said, and a quoted command is
	// what it is about. Both only ever keep the nudge quiet.
	risky := nudgeRisk.MatchString(strings.Join(nudgeParagraphs(final, 3), "\n\n"))
	all := strings.Join(ending, "\n\n")
	if why == "" && deliver && nudgeUndelivered.MatchString(all) {
		why = "undelivered"
	}
	if why == "" && nudgeUnverified.MatchString(all) {
		why = "unverified"
	}
	if why == "" && nudgeCaveat.MatchString(all) {
		why = "caveat"
	}
	prompt = strings.ReplaceAll(prompt, "’", "'")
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
	case why == "ask" && risky:
		left = "needs-yes"
	case why == "caveat" && nudgeDeliberate.MatchString(all):
		left = "honest-limit"
	case (why == "unverified" || why == "caveat") && !code:
		left = "no-code-edit"
	default:
		return why, ""
	}
	return "", left
}

// liveNudgePrompt is the session's latest typed prompt.
func liveNudgePrompt(ctx context.Context, db *sql.DB, session string) string {
	var prompt sql.NullString
	if db.QueryRowContext(ctx, "SELECT prompt FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1", sanitizeSession(session)).Scan(&prompt) != nil {
		return ""
	}
	return prompt.String
}

// NudgeDelivers says whether one of the user's messages asks to push, release or
// install, and does not tell to hold off.
func NudgeDelivers(prompts ...string) bool {
	return slices.ContainsFunc(prompts, func(p string) bool {
		p = strings.ReplaceAll(p, "’", "'")
		return nudgeDeliver.MatchString(p) && !nudgeStopOrder.MatchString(p)
	})
}

// liveNudgePrompts are the session's typed prompts.
func liveNudgePrompts(ctx context.Context, db *sql.DB, session string) (all []string) {
	rows, err := db.QueryContext(ctx, "SELECT COALESCE(prompt,'') FROM turns WHERE session=?", sanitizeSession(session))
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
	if why == "" {
		telemetry.From(ctx).Act(telemetry.StopQuiet, map[string]string{"code": left})
		return StopResult{}, false
	}
	return StopResult{Module: "nudge", Kind: "nudge", Reason: nudgeText, Reopen: true, Why: why}, true
}

// liveNudgeWhy says why this stop is nudged, or else what kept it quiet.
func liveNudgeWhy(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) (why, left string) {
	switch {
	case !cfgBool(cfg, "stop_nudge.enabled", true):
		return "", "off"
	case db == nil || env.Session == "" || env.FinalMessage == nil:
		return "", "no-record"
	case env.StopReentry:
		return "", "second-stop"
	}
	var reopened, calls int64
	err := db.QueryRowContext(ctx, "SELECT COALESCE(reopened,0), COALESCE(turn_calls,0) FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1", sanitizeSession(env.Session)).Scan(&reopened, &calls)
	switch {
	case err != nil:
		return "", "no-record"
	case reopened > 0 || liveTurnNudged(ctx, db, env.Session):
		return "", "already-nudged"
	case calls <= 0:
		return "", "no-work"
	}
	rows, err := db.QueryContext(ctx, "SELECT tool, descr FROM loop_calls WHERE session=? ORDER BY seq DESC LIMIT ?", liveLoopSessionOf(env), calls)
	if err != nil {
		return "", "no-record"
	}
	defer rows.Close()
	var acted, edited, code bool
	for rows.Next() {
		var tool, descr sql.NullString
		if rows.Scan(&tool, &descr) != nil {
			return "", "no-record"
		}
		a, e := NudgeTool(tool.String)
		acted, edited = acted || a, edited || e
		code = code || e && !NudgeProse(nudgeEdited(descr.String))
	}
	if rows.Err() != nil {
		return "", "no-record"
	}
	prompt := liveNudgePrompt(ctx, db, env.Session)
	why, left = NudgeCheck(prompt, *env.FinalMessage, acted, edited, code, NudgeDelivers(liveNudgePrompts(ctx, db, env.Session)...))
	switch {
	case why == "":
		return "", cmp.Or(left, "no-match")
	case env.StopPending || env.StopScheduled && why != "ask":
		return "", "pending"
	case env.StopScheduled && liveScheduleNudged(ctx, db, env.Session, prompt):
		return "", "already-nudged"
	}
	return why, ""
}

// liveScheduleNudged says whether a turn was nudged since this prompt began to
// repeat: a schedule asks the same thing again and is no new message of the user.
func liveScheduleNudged(ctx context.Context, db *sql.DB, session, prompt string) bool {
	var n int64
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM events WHERE kind='stop_nudge' AND session=? AND json_extract(data_json,'$.turn') > (SELECT COALESCE(MAX(turn),0) FROM turns WHERE session=? AND COALESCE(prompt,'')<>?)`, session, sanitizeSession(session), prompt).Scan(&n)
	return err != nil || n > 0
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
	return logEvent(ctx, db, time.Now().Unix(), "stop_nudge", env.Session, env.Host, map[string]any{"turn": turn, "why": why}) == nil
}
