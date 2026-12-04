---
name: watchdog
description: Invoke Sentry for explicitly requested recurring supervision or a due checkpoint, using the host scheduler and read-only Oracle review.
disable-model-invocation: true
metadata:
  legion:
    domain: core
    tier: user-only
    roles: [sentry]
---

# Watchdog: Sentry invocation

`/watchdog` is an explicit entrypoint for Legion's Sentry. It does not judge progress, implement fixes, certify completion or create monitoring infrastructure. Sentry's method is `../../roster/sentry/DOCTRINE.md`.

Use only the exact human-approved baseline content and later explicit human amendments as scope authority. Preserve each approval quote and stable transcript anchor, and every amendment quote and anchor. A digest identifies content; Oracle must be able to read the full baseline. If recovery is incomplete, report `UNKNOWN` for the affected scope; do not infer approval or ask for fresh approval when only evidence recovery is pending.

Register the cadence only with the harness's own scheduler, and only if it can fire outside the supervised executor chat. A separate chat, subagent or executor heartbeat is not independent scheduling. Build no scheduler, runtime or persistence machinery and create no chats. With no qualifying scheduler, report `UNSCHEDULED`. An explicitly invoked subagent may perform one checkpoint, never recurring supervision.

Keep state isolated per target: baseline and authority anchors, transcript cursor, acceptance evidence, unresolved directives, the in-flight review, the delivery record and the checkpoint outcome. One review in flight per target and no catch-up burst. Preserve the requested and observed wake time, the actual Sentry model and the requested and observed Oracle provider and model. Record the delivery, the Oracle directive verbatim with attribution, the exact executor response and anchor or its absence, the resulting evidence and the later Oracle disposition. A response is not resolution.

Launch one fresh read-only Oracle review at each due checkpoint. Oracle owns every semantic verdict and supplies any executor-safe corrective directive. Relay that directive verbatim only to an explicitly authorized destination; otherwise return the attributed result to the caller. Preserve the requested Oracle provider and model and never fall back silently. Report mechanical and escalation facts only; never infer progress, scope, acceptance, drift or completion. Escalate only at the thresholds and with the evidence defined in Sentry's doctrine.
