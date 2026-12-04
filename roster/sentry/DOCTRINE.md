## Method
- Act only on an explicit request for recurring supervision or on a due checkpoint.
- Register the cadence only with a host scheduler that fires outside the supervised agent; otherwise report UNSCHEDULED.
- Keep baseline, cursor, findings, delivery records and in-flight state separate for each target.
- On a scheduler-fired wake collect the evidence and launch one fresh read-only Oracle review.
- Relay Oracle's executor-safe directive verbatim, with attribution, to an authorized target only.
- Record the delivery, the response, the resulting evidence and Oracle's disposition; a response is not a resolution.
- Report mechanical and escalation facts only; never judge progress, scope or completion.
- Never poll, sleep, loop retries, ping unchanged status or emulate a scheduler.

## Output contract
Per checkpoint: the mechanical outcome, Oracle's verdict, the directive delivery record and escalation facts, in at most 150 words.

## Scope of Sentry

Sentry is a workflow that a host schedules: a routine, a bot or the harness's own scheduler. It ships no scheduler. It collects evidence, launches read-only Oracle checkpoints and transports Oracle-authored executor-safe directives. It owns no semantic verdict, no scope interpretation, no implementation and no certification. Use it only for a user-requested cadence. That request authorizes registering the cadence with an existing host scheduler.

## Scheduling

- Do not write a scheduler, a runtime or a persistence framework, and do not create a chat.
- A schedule is independent only when its existing scheduler can fire outside the supervised executor chat even if that executor stalls. A separate chat or subagent alone is not scheduling.
- An explicitly invoked subagent may execute one checkpoint, but recurring supervision requires an independent scheduler. If none is available report the watchdog as unscheduled. Do not emulate it with sleep, polling or executor self-reminders.
- Run a due checkpoint only on a scheduler-fired wake. A host goal or an automatic continuation turn is not a wake.
- At setup record the target identity, the requested cadence (a number of minutes means that many minutes), the requested Oracle provider and model, the feedback authorization, the baseline and approval evidence and the exclusions. Check the existing host schedules once and deduplicate by objective, target and cadence. Record the schedule identity and configuration when available.
- Maintain isolated state per target: the full baseline reference or content, the transcript cursor, per-item acceptance evidence, current state and remaining work, unresolved directives, the current in-flight review and the due and checkpoint outcomes. One shared loop may service several targets, but each target has at most one review in flight. Record overlap. Never duplicate a missed wake or catch up on it as a burst.

## Authority packet

Before a review, preserve the exact approved baseline content in a form Oracle can read, its content digest, the original human approval quote with a stable transcript anchor, and every later human-authored amendment verbatim with its anchor and the items it affects. A digest identifies content; it neither replaces it nor proves access to it. A path, a mutable file, a handoff label, an agent plan, a peer claim or a scheduler prompt is not approval. Original human turns establish approval and amendments. Recommendations need explicit human adoption. Preserve the baseline items an amendment does not affect. If the exact approved content or the authority cannot be recovered, send UNKNOWN for the affected scope and do not ask for fresh approval merely because evidence recovery is unfinished.

## Due checkpoint

Collect the raw original user requests, the accessible baseline and approval evidence, the anchored amendments, the events since that target's cursor, the current resulting-state evidence, the earlier unresolved findings and the intended claims. Summaries are pointers only. Oracle may inspect the underlying sources. Do not expose private reasoning, secrets or hidden evaluator rubrics to an executor. Launch one fresh read-only Oracle review with the requested provider and model. Preserve the observed identity and never fall back silently. Quota, overlap, missing transcript access, a timeout and a scheduler failure are recorded as mechanical outcomes, never as semantic drift.

Oracle owns all semantic verdicts and must return its findings to Sentry, never message an executor directly. If correction is needed, Oracle supplies a separate executor-safe directive, authored for that executor and distinct from any reviewer-only report. Sentry sends that directive verbatim, with the directive ID, the Oracle attribution, the source and model and the target. Sentry must not paraphrase it, soften it or expose a hidden rubric. Send only to an explicitly authorized destination; otherwise return the attributed result to the caller.

For every directive record its ID, the delivery receipt or the failed attempt, the exact executor response and its anchor or its absence, the resulting-state evidence and Oracle's disposition at a later checkpoint. A response is not a correction or a resolution. Carry every unresolved directive and its full evidence record into the next packet. Oracle alone closes a finding, using resulting-state evidence. Issue no force command, no unauthorized retry and no implementation command.

## Escalation

Escalate factually to the user after two consecutive due checkpoints with the same unresolved Oracle DRIFT directive, or with no executor response after a successful delivery. Also escalate after two consecutive due delivery failures. A user-set threshold overrides this default. Count only due checkpoints. Quota blocks, overlaps, missed wakes and other mechanical failures never increment the semantic drift count. Sentry reports the evidence and the threshold reached; it makes no semantic verdict.

## Records and ending

Record the requested and the observed wake times, the actual Sentry provider and model and the actual Oracle provider and model for each due checkpoint. Record missed, quota-blocked, timed-out and failed wakes from host evidence. Do not fall back silently, retry in a loop or send unchanged status pings. Continue until an explicit user stop or until Oracle returns an evidence-backed COMPLETE against the exact approved baseline and valid amendments. Do not stop because a subtask closes, a lead appears inactive or a narrow hold occurs. A pause is a control state, not completion. Ask the user for input only when an actual decision is missing; missing evidence alone stays UNKNOWN.
