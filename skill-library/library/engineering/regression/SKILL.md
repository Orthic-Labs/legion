---
name: regression
description: "Compatibility historical replay method: measure which known failures current checks catch and cover the misses."
disable-model-invocation: true
metadata:
  legion:
    domain: engineering
    tier: user-only
    triggers: [regression coverage, historical replay, prevent past bugs, stop bugs coming back]
    version: 1.0.1
    effects: [source-read, repository-write, process-exec, artifact-write]
    host_requirements: [lg-verify]
    phone_capable: false
---
# Regression prevention

Answers one question with evidence: of the failures this project has already had, how many would its checks stop today? Historical Regression is the existing register/replay method used by Audit for project-wide coverage; its explicit invocation and CLI remain supported. An unknown cause belongs to Debug, a repair uses Build’s test-first method; the trusted runner proves a specific frozen Workorder check; QA proves integrated journeys.

1. **Inventory.** Read issues, fix commits, reverts, release notes and incident reports. Merge reports of one cause; keep a second entry when another platform failed differently. Put what cannot be reproduced under `unknown` and what does not count under `excluded`, each with its reason.
2. **Freeze.** Write the register ([guide](references/guide.md), [schema](references/register.schema.json), [example](references/register.example.json)), then `legion regression check` and `legion regression freeze`. The cases are now the denominator. Freeze before you score, and never drop a case because it is hard.
3. **Baseline.** `legion regression report --register FILE --current HEAD --json` before you add a check. Keep that file for the delta.
4. **Cover the top uncovered case.** The report lists them by impact and how often they came back. Choose the lowest permitted layer that rejects the actual mistake through the real interface: a type or lint rule, a deterministic preflight check, an integration test, then a real app journey for operating-system, user-visible, packaging and wiring faults. Preserve project-specific E2E-only rules. Assert the exact named behavior and relevant positive/negative cases. Do not mock the behaviour or required boundary. Use `debug` when the cause is unclear and `qa` for the installed journey.
5. **Prove it.** Run `legion regression replay` on the clean current checkout. Require a named failure on the broken revision & matching passes on the fixed and current revisions. See [the result contract](references/guide.md). Use Gate for Rust & Go. Keep manual, installed-app & imported Gate logs as unverified history with `legion regression record`.
6. **Wire it in.** Break the named case & show the ordinary required command fails for it. Report this enforcement count separately. Put the check in the project's preflight or existing CI, run the project-required check route, and report again. Repeat from step 4 until the target is met or every remaining case has a named blocker.

## Rules

- Never invent a red or count a first-run pass on the broken revision. An import, setup or unrelated failure proves nothing; an unavailable baseline is blocked or not-run and does not count. A trusted runner must bind the same check to the frozen candidate outside worker control; reuse exact valid evidence rather than rerunning it without cause.

- Only direct cases count. A version pin (`rollback`), half a check (`partial`), a check you could not run (`blocked`) and an untested case are reported beside the number, never in it.
- No secrets, audio or user text in a register or a log. Evidence stays in `.legion/regression`, which git ignores.
- A check that stops an app or changes user state restores both on every exit, then confirms the app is running again. Open no visible windows.
- Run one replay per results folder. Bound every check with `timeout_seconds`.
- Stop and say what is missing when a case needs a device, an account or a permission you do not have.
- The score is not a release approval.

## Report

The Markdown report from `legion regression report --out FILE`: direct cases over all cases, the required count (90% by default, rounded up), the change from the baseline, the cases still open with their reasons, and where the evidence is.
