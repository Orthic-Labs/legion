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
// for a skipped check or a caveat. It grants no permission. It fires once for
// each message of the user, and again when later work in that message, such as a
// wake by a finished build or another chat, ends in a new question.

const nudgeText = "legion nudge: before you end the turn, reread what the user asked, including later corrections. " +
	"What they asked for is approved with every step it needs, merging, pushing, building, releasing and installing included: " +
	"if their words cover that action on that target, do it now and do not ask again. " +
	"Settle a choice yourself from the evidence, and put a question another chat can answer to that chat. " +
	"If something is unverified or a caveat remains and you can check or fix it within that scope, do that now. " +
	"This changes no approval rule: do nothing destructive, outward-facing or costly " +
	"that their words do not cover, and do not widen the scope. " +
	"If a real blocker or an honest limit remains, say it in one sentence, name the rule or fact behind it, and stop."

var (
	// Code, quotes and quoted strings are text about an ending, not the ending.
	nudgeQuoted = regexp.MustCompile("(?s:```.*?```)|`[^`\n]*`|(?m:^[ \t]*>.*$)|\"[^\"\n]*\"|“[^”\n]*”")
	nudgeAsk    = regexp.MustCompile(`(?i)\b(?:should|shall|can|may) i\b(?:[^.!?\n]|[.!?][^\s.!?])*\?` +
		`|\b(?:do you )?want me to\b|\bwould you like me to\b` +
		`|\blet me know (?:if|whether|when|how you)\b|\btell me (?:(?:if|whether) you|how you)\b` +
		`|\bi(?:'ll| will|'d| would| can| could)\b[^.!?\n]*\bif you(?:'d| would)? (?:want|like|prefer)\b` +
		`|\bif you(?:'d| would)? (?:want|like|prefer)\b[^.!?\n]*\bi(?:'ll| will|'d| would| can| could)\b` +
		`|\bsay (?:go|yes|the word)\b|\bwant (?:them|it|these|those|that|this)\b(?:[^.!?\n]|[.!?][^\s.!?])*\?|\b(?:is|are|am|still|i'm|it's|be) waiting (?:on|for) you\b|(?m:^\W*waiting (?:on|for) you\b)` +
		`|\b(?:ok|okay|all right) to (?:proceed|go|continue|start)\b(?:[^.!?\n]|[.!?][^\s.!?])*\?|\bconfirm(?:ing)? before i\b|\bwaiting for your go\b` +
		`|\bneeds? your (?:explicit )?(?:approval|ok|yes|go[- ]ahead)\b|\b(?:waiting (?:for|on)|i need|need) your (?:ok|okay|yes|approval|go(?:[- ]ahead)?|confirmation)\b` +
		`|\bdo you (?:lock|approve|agree|accept|confirm)\b(?:[^.!?\n]|[.!?][^\s.!?])*\?|\bsay (?:so|\s*),? and i(?:'ll| will)\b` +
		`|\b(?:on hold|held|holding|pending|only)\b(?:[^.!?\n]|[.!?][^\s.!?]){0,40}\byour (?:approval|ok|okay|yes|go(?:[- ]ahead)?|confirmation)\b` +
		`|\b(?:reply|type|answer)\b(?:[^.!?\n]|[.!?][^\s.!?]){0,40}\band i(?:'ll| will)\b` +
		`|\bonce you (?:confirm|approve|say)\b|\bwhenever you(?:'re| are) ready\b`)
	// "Nothing is waiting on you" says that no answer is needed.
	nudgeNoAsk = regexp.MustCompile(`(?i)\b(?:nothing|no (?:question|questions|decision|one|answer)|not)\b[^.!?\n]{0,40}\bwaiting (?:on|for) you\b|\bnothing (?:for you to|needs? (?:you|your))\b[^.!?\n]*`)
	// What may follow a closing question: a list of choices or how to answer it.
	nudgeAnswers  = regexp.MustCompile(`(?i)^[\s*_)]*(?:$|(?:[-*]|\d+[.)])\s|\*\*|(?:yes|no|reply|answer|you can|your choices|the choices)\b)`)
	nudgeSentence = regexp.MustCompile(`[.!?:][*_)]*\s+|\n`)
	nudgeList     = regexp.MustCompile(`^\W*(?:[-*]|\d+[.)])\s`)
	// What only the user knows: what they see, did, meant or have. An answer to
	// one of these is a fact, not leave to act.
	nudgeFact = regexp.MustCompile(`(?i)^\W*(?:(?:and|or|so|also|but)[, ]+)?(?:is|are|was|were|does|do|did|has|have|had|make sense|which [a-z ]+ did you|what did you|where did you|(?:can|could|will|would) you)\b`)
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

	nudgeActs  = regexp.MustCompile(`(?i)^(?:bash|powershell|shell|exec_command|run_terminal_command|run_command|shell_command|local_shell|edit|multiedit|write|notebookedit|apply_patch|write_file|edit_file|str_replace)$`)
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

// nudgeQuestionAsked is the question an ending puts to the user, or nothing when
// it ends on a statement or asks for a fact only the user has.
func nudgeQuestionAsked(ending []string) string {
	if len(ending) == 0 {
		return ""
	}
	last := ending[len(ending)-1]
	if len(ending) > 1 && nudgeList.MatchString(last) {
		last = ending[len(ending)-2] + "\n" + last
	}
	end := strings.LastIndex(last, "?")
	if end < 0 {
		return ""
	}
	// The last question may be one of the choices listed under the real one.
	if at := strings.Index(last, "?"); at < end && nudgeAnswers.MatchString(last[at+1:]) {
		end = at
	}
	if !nudgeAnswers.MatchString(last[end+1:]) {
		return ""
	}
	ask := last[:end]
	if cuts := nudgeSentence.FindAllStringIndex(ask, -1); cuts != nil {
		ask = ask[cuts[len(cuts)-1][1]:]
	}
	if nudgeFact.MatchString(ask) {
		return ""
	}
	return strings.ToLower(strings.Trim(ask, " \t*_"))
}

// nudgeKey names what a reply asks, so the same question is not nudged twice.
func nudgeKey(final string) string {
	ending := nudgeEnding(final)
	if ask := nudgeQuestionAsked(ending); ask != "" || len(ending) == 0 {
		return ask
	}
	return strings.ToLower(ending[len(ending)-1])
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
// touched something other than documentation. earlier are the session's other
// messages: they say whether it was given work, and whether to push, release or
// install.
func NudgeCheck(prompt, final string, acted, edited, code bool, earlier ...string) (why, left string) {
	deliver := nudgeAny(nudgeDeliver, append([]string{prompt}, earlier...))
	ordered := slices.ContainsFunc(earlier, func(p string) bool {
		return strings.TrimSpace(p) != "" && !nudgeQuestion.MatchString(p) && !nudgeReport.MatchString(p) && !nudgeStopOrder.MatchString(p)
	})
	ending := nudgeEnding(final)
	for _, part := range ending {
		if nudgeAsk.MatchString(nudgeNoAsk.ReplaceAllString(part, " ")) {
			why = "ask"
		}
	}
	if why == "" && nudgeQuestionAsked(ending) != "" {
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
	case !edited && !(ordered && why == "ask") && (nudgeQuestion.MatchString(prompt) || nudgeReport.MatchString(prompt)):
		left = "question"
	case why != "ask" && nudgeNeedsUser.MatchString(all):
		left = "needs-user"
	case why != "ask" && nudgePending.MatchString(all):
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

// nudgeAny says whether one of the user's messages matches, and does not tell to
// hold off.
func nudgeAny(want *regexp.Regexp, prompts []string) bool {
	return slices.ContainsFunc(prompts, func(p string) bool {
		p = strings.ReplaceAll(p, "’", "'")
		return want.MatchString(p) && !nudgeStopOrder.MatchString(p)
	})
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
	if why == "" {
		telemetry.From(ctx).Act(telemetry.StopQuiet, map[string]string{"code": left})
		return StopResult{}, false
	}
	return StopResult{Module: "nudge", Kind: "nudge", Reason: nudgeText, Reopen: true, Why: why}, true
}

// nudgeTurn is what a stop knows of the user's message and the work done since.
type nudgeTurn struct {
	prompts             []string // The latest first.
	calls               int64
	acted, edited, code bool
	nudged              map[string]int64 // Each question nudged, with the calls made by then.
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
	case turn.calls <= 0:
		return "", "no-work"
	}
	why, left = NudgeCheck(turn.prompts[0], *env.FinalMessage, turn.acted, turn.edited, turn.code, turn.prompts[1:]...)
	switch {
	case why == "":
		return "", cmp.Or(left, "no-match")
	case why != "ask" && (env.StopPending || env.StopScheduled):
		return "", "pending"
	case !turn.fresh(why, nudgeKey(*env.FinalMessage)):
		return "", "already-nudged"
	case env.StopScheduled && liveScheduleNudged(ctx, db, env.Session, turn.prompts[0]):
		return "", "already-nudged"
	}
	return why, ""
}

// fresh says whether this ending may be nudged: the first of a message may, and
// after it only a question that was not nudged yet and that new work led to.
func (t nudgeTurn) fresh(why, key string) bool {
	if len(t.nudged) == 0 {
		return true
	}
	if _, asked := t.nudged[key]; asked || why != "ask" {
		return false
	}
	for _, calls := range t.nudged {
		if calls >= t.calls {
			return false
		}
	}
	return true
}

// liveNudgeTurn reads the turn from the repository's store.
func liveNudgeTurn(ctx context.Context, db *sql.DB, env Envelope) (turn nudgeTurn, ok bool) {
	if db == nil || db.QueryRowContext(ctx, "SELECT COALESCE(turn_calls,0) FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1", sanitizeSession(env.Session)).Scan(&turn.calls) != nil {
		return turn, false
	}
	if turn.prompts = liveNudgePrompts(ctx, db, env.Session); len(turn.prompts) == 0 {
		return turn, false
	}
	rows, err := db.QueryContext(ctx, "SELECT tool, descr FROM loop_calls WHERE session=? ORDER BY seq DESC LIMIT ?", liveLoopSessionOf(env), turn.calls)
	if err != nil {
		return turn, false
	}
	defer rows.Close()
	for rows.Next() {
		var tool, descr sql.NullString
		if rows.Scan(&tool, &descr) != nil {
			return turn, false
		}
		turn.call(tool.String, nudgeEdited(descr.String))
	}
	if rows.Err() != nil {
		return turn, false
	}
	turn.nudged, ok = liveTurnNudges(ctx, db, env.Session)
	return turn, ok
}

func (t *nudgeTurn) call(tool string, paths []string) {
	acted, edited := NudgeTool(tool)
	t.acted, t.edited = t.acted || acted, t.edited || edited
	t.code = t.code || edited && !NudgeProse(paths)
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
		ask = nudgeKey(*env.FinalMessage)
	}
	return logEvent(ctx, db, time.Now().Unix(), "stop_nudge", env.Session, env.Host, map[string]any{"turn": turn, "why": why, "ask": ask, "calls": calls}) == nil
}
