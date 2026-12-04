---
name: wake
description: Request one bounded later inspection of an active job or review where the host has a scheduler or event wait; never poll.
disable-model-invocation: true
metadata:
  legion:
    domain: core
    tier: user-only
---

# Wake

`/wake` requests one bounded later inspection through the harness's scheduler or an event wait. It is not polling, a retry loop or permission to continue stopped work.

Use it for an active job, external review or goal-alignment check. `wake N` means `N` minutes; bare `/wake` is five. Do not schedule when the target is missing or terminal, or after the user stops, pauses or revokes it. Narrowed scope cancels only work outside the remaining authorization; continue the rest.

## Choose

1. Prefer an existing completion or event wait where the host can notify on a state change.
2. Else, with a scheduler, schedule a time-based follow-up; with none, schedule nothing and report `next_check: none`.
3. Create or update exactly one next check, bound to one target and one question: what changed toward the requested outcome, and what authorized action remains?
4. Report the scheduler-observed next occurrence; never claim timing, execution or enforcement the host has not exposed.

Before calling a check placeable, name its mechanism, target, owner, trigger or interval, and question; general scheduler availability is not a fit. A dry run reports that route as proposed and unregistered. Reuse an existing wake for the same target. Never emulate scheduling with sleep or short polls, encode a relative wake as a timezone-less daily rule, or treat an `ACTIVE` status or card as proof of a future occurrence. A hard stop needs a host-enforced timeout, not heartbeat prose.

## Inspection

Inspect only the evidence the next acceptance outcome or blocker needs, compared with the prior wake. Take one authorized action and stop; never poll again in the same wake. If nothing changed, stay quiet where the host allows.

| Observed state | Action |
| --- | --- |
| Still running | Event wait or one bounded wake while unresolved; suppress unchanged notices |
| Completed successfully | Verify acceptance, continue authorized work, cancel the wake when terminal |
| Completed with failure | Retry only if transient, safe, idempotent and in budget; else report the blocker |
| Missing, stale or ambiguous | Preserve evidence; one bounded recheck if useful |
| Stopped, paused or revoked | Cancel |

Completion means observed success, not elapsed time, quota progress or worker silence. Never retry destructive or non-idempotent work without an explicit safe-retry rule, or silently replace an exhausted budget. Notify only for completion, failure, divergence, a blocker or an action-requiring change.

For an external review check that the work stays active, bounded and aligned; for goal alignment compare the plan with the latest instructions and exclusions, correct or cancel divergent continuation and invent no scope.

## Result

```text
observed_at: <timestamp>
change: <material observed change or none>
action: <useful authorized action taken or none>
blocker: <remaining blocker or none>
next_check: <scheduler-observed time, event wait, cancelled, or none>
```

A heartbeat is a continuation mechanism, not evidence; do not claim a future check happened.
