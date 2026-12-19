---
name: debug
description: "Something is broken: a build, test or CI run failed, a command errored, output is wrong, something hangs or got slower. Find the root cause with evidence, fix it, add a regression test."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [debug, why is this failing, build failed, crash, regression]
    version: 1.0.1
    effects: [source-read, repository-write, process-exec, artifact-write]
    host_requirements: [legion squeeze, legion verify, legion decide, legion files, legion ci]
    phone_capable: false
---
# debug: evidence over guesses

**Iron law.** No fix without the root cause; an unknown cause means gather evidence, not change code. One exception: in a live production incident a reversible containment step (rollback, flag off, traffic shift) may come first, labelled "containment, not a fix", and diagnosis continues at once.

1. **Classify from the saved log before rerunning.** Read the saved failure output (`legion squeeze`, or the log path a broker run or `legion ci` printed); rerun only after something relevant changed. Name the class (`references/method.md`). Fast path when the bug is nameable in one sentence, lives in one file, a regression test takes minutes and no contract changes: failing test, fix, green, run the suite.
2. **Reproduce** with one command; pipe noisy output through `legion squeeze` (`set -o pipefail`). Capture the failing artifact before shrinking it. No repro yet? Getting one is the task. Ask the user only for environment facts you cannot discover.
3. **Minimize**: the smallest test or input that still fails. Regression with a known good commit: `git bisect start <bad> <good> && git bisect run <repro-cmd>`.
4. **Hypothesize**: concrete causes that explain every observation, each with the one result that would disprove it. Bulk triage: `legion decide classify --items failures.jsonl --instructions "Why did this fail?" --class real=... --class flaky=... --class env=...`, or `legion files "<terms>" | legion decide rank --items - --query "<symptom>"`.
5. **Discriminate**: ONE experiment per step, cheapest evidence first (existing logs, recorded state, a non-invasive log line, a controlled input change; a code change last). Remove instrumentation after. If every hypothesis fails, the observations are incomplete: go back to step 2 with more instrumentation.
6. **Fix the cause**, not the symptom: no catch-and-ignore, no retries to hide it, no skipped tests, no widened timeouts without a reason, no bundled candidate fixes, no hypothesis tested against production data.
7. **Lock it in**: a regression test that fails before the fix and passes after, then `legion verify`.

**Causal claims carry a level.** 2: a mechanism explains it. 3: an experiment ruled out the alternatives. 4: the bug appears and disappears with the mechanism (the bar for "root cause found"). 5: why it was possible and what class it belongs to. Below 4, say "unproven" and name the next probe.

**Stuck.** A loop-guard halt writes `.legion/reports/stuck-*.md`; start from it. Two failed fixes sharing an assumption: stop, write the assumption down, test it directly. Three failed fixes: stop and report what each showed; a structural cause goes to `legion:architect`, several diagnoses that still fit go to `/council` for a differential diagnosis. After a halt, one Sage round.

Blueprint output, when present, narrows hypotheses; source, logs and the reproduction establish cause. Return: class, reproduction command, evidence, cause and level, fix and files, regression guard, suite result. A trap a future agent would hit goes to `legion:learn`.
