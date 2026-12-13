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

`/wake` requests one bounded later inspection through the host scheduler or an event wait. It runs only on the user's explicit `/wake`, never implicitly, and is not polling, a retry loop or permission to continue stopped work.

Use it for an active job, external review or goal-alignment check. `wake N` means `N` minutes; bare `/wake` is five. Do not schedule for a missing or terminal target, or after a stop, pause or revoke. Narrowed scope cancels only excluded work; continue the rest.

## Choose

1. Prefer an existing completion or event wait that notifies on a state change.
2. Otherwise use the host harness's scheduler (`host-scheduler`) for one time-based follow-up. With neither, Wake is unavailable: schedule nothing and report `next_check: none`.
3. Keep exactly one next check per target, with one question: what changed toward the requested outcome, and what authorized action remains?
4. Before calling a check placeable, name its mechanism, target, owner, trigger or interval, and question; scheduler availability alone is not a fit. A dry run reports it as proposed and unregistered.
5. Report only the scheduler-observed next occurrence; never claim timing, execution or enforcement the host has not exposed.

Never emulate scheduling with sleep or short polls, encode a relative wake as a timezone-less daily rule, or treat an `ACTIVE` status or card as proof of a future occurrence. A hard stop needs a host-enforced timeout; a heartbeat is a continuation mechanism, not evidence that a check happened.

## Inspection

Make one inspection, using only the evidence the next acceptance outcome or blocker needs, compared with the prior wake. Carry corrections forward within remaining authority. Take one authorized action and stop; never poll again in the same wake.

| Observed state | Action |
| --- | --- |
| Still running | One event wait or bounded wake; suppress unchanged notices |
| Completed successfully | Verify acceptance, continue authorized work, cancel the wake |
| Completed with failure | Retry only if transient, safe/idempotent and within retry budget; else report the blocker |
| Missing, stale or ambiguous | Preserve evidence; one bounded recheck if useful |
| Stopped, paused or revoked | Cancel continuation |

Completion means observed success, not elapsed time, quota progress or worker silence. Never retry destructive or non-idempotent work without an explicit safe-retry rule, or silently replace an exhausted budget. Notify only for completion, failure, divergence, a blocker or an action-requiring change.

External review: check it remains active, bounded, and aligned. Goal alignment: compare the plan with the latest instructions and exclusions, correct or cancel divergent continuation and invent no scope.

## Result

```text
observed_at: <timestamp>
change: <material observed change or none>
action: <useful authorized action taken or none>
blocker: <remaining blocker or none>
next_check: <scheduler-observed time, event wait, cancelled, or none>
```
