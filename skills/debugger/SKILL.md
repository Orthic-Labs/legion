---
name: debugger
description: "Use when something is broken: a build, compile, test or CI run failed, a command errored, an app crashes or hangs, output is wrong, something got slower, or a fix did not work. Finds the root cause with a reproduction and evidence before changing code, then fixes it and proves the fix. Also for \"debug this\", \"why is this failing\", \"why does X return 403\". Not for checking a command before it runs or for review of finished work."
kind: capability
capabilityClass: domain
discoverability: public
domain: engineering
operations:
  - analyze
  - diagnose
  - decide
  - execute
  - produce
effects:
  - source-read
  - process-exec
  - artifact-write
hostRequirements: []
---

# Debugger

Owns reproduction, evidence, hypotheses, root cause, the authorized routine fix, and proof that the
fix works. Sage joins only when the evidence exposes an unresolved ownership or acceptance decision.
The full method with tool tables lives in `references/manual.md`; the core below is mandatory.

## Iron law

No fix without the root cause. If the cause is not known, the next action is gathering evidence, not
changing code. One exception: during a live production incident a reversible containment step
(rollback, flag off, traffic shift) may come first, labelled "containment, not a fix"; diagnosis
continues immediately.

## 0. Classify, then pick the depth

| Class | Tell | First move |
|---|---|---|
| Trivial | nameable in one sentence, one file | fast path |
| Deterministic | fails every time | reproduce, then bisect |
| Regression | worked at a known commit | `git bisect run <test>` |
| Intermittent | fails N of 100 | stress run, never one run |
| Crash or memory | segfault, OOM, leak | sanitizer, heap diff |
| Concurrency | order- or load-dependent | race detector, not reasoning |
| Performance | slower, p95 up | baseline first |
| Data | wrong or missing rows | state the invariant, trace the write path |
| Environment or CI | works here, not there | diff the environments, not the code |
| Multi-component | crosses a process or service | instrument each boundary |

**Fast path:** when the bug is nameable in one sentence, the fix is in one file, a regression test takes
minutes and no contract changes, write the failing test, fix, go green, run the suite. Done.

Before step 1, check what is already known: `git log` and `git blame` on the failing file, recent
Audit findings, any durable memory the host has. A hit is a hypothesis seed, never a conclusion.

## 1. Build a loop that goes red on this bug

This is most of the work. Get one command you have already run that reproduces the user's exact
symptom: a failing test, a curl, a CLI call with a fixture, a headless browser script, a replayed trace,
a bisect script. Make it fast and deterministic (pin time, seed, filesystem); for a flaky bug, raise the
reproduction rate and record N of runs. Capture the failing artifact (log, input, dump) before
shrinking it. If no loop can be built, stop and say what you tried and what access you need.

## 2. Isolate

Narrow where the failure first appears and where it does not. Bisect code, time, data or environment.
Use evidence cheapest first: existing logs, traces and metrics; recorded state; a non-invasive log line
or counter; a controlled input or config change; a code change last, because it perturbs timing.

## 3. Hypothesize

Write concrete hypotheses that explain every observation, as many as the evidence supports. For each,
say what single result would disprove it. A hypothesis with no disproving test is a belief.

## 4. Test one hypothesis at a time

One change, observe, keep or reject. If every hypothesis fails, the observations are incomplete: go back
to step 1 with more instrumentation, not to step 3 with more guesses. After two failed repairs that
share a premise, name that premise and the observation that would disprove it before trying again.

## 5. Fix and prove it

A green test after a change is a patch, not proof of cause. Report each causal claim at its level:

| Level | Standard |
|---|---|
| 2 | a mechanism explains it |
| 3 | an experiment ruled out the alternatives |
| 4 | the bug appears and disappears with the mechanism (the bar for "root cause found") |
| 5 | why it was possible, and what class it belongs to |

Below level 4, say "unproven" and name the next probe. Then: make the smallest fix at the cause, not the
symptom; strengthen to a contract or type change when the bug is a recurring class; add a regression
guard (test, property test, invariant, perf budget); prove it red then green when practical; run the
wider suite. Files touched outside the mechanism are a red flag even when green.

**Three failed fixes: stop.** You are looping on your own logic. If the cause is structural, hand the
design to `architect`; if several diagnoses still fit, take the observations and live hypotheses to
`council` for a differential diagnosis.

## Never

- Change things at random and see if it worked.
- Hide the symptom with a bare try/catch, null guard or retry.
- Call a race a race without a race detector, or a speed-up a speed-up without a before-and-after number.
- Bundle several candidate fixes in one patch.
- Test a hypothesis against production data.

## Return

Class, the reproduction command, evidence, the cause and its level, the fix and the files it touched,
the regression guard, and the suite result. A gotcha a future agent would hit goes to the host's durable
memory with its scope, or into the report when there is none.

Evaluation manifest: `evals/evals.json`.
