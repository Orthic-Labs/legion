# Regression prevention

For each retired or replaced check keep a restore reference to the original source, revision & recovery procedure. Unproven coverage stays open.

Test owns legacy-suite disposition and the regression denominator; Audit owns read-only whole-system historical gap assessment from frozen Test evidence.

Answers one question with evidence: of the failures this project has already had, how many would its checks stop today? Test owns the existing register/replay method. Audit reads its frozen coverage evidence without executing repair or replay. The `legion regression` CLI remains supported; the separate public skill is retired. An unknown cause belongs to Debug; repairs use Test's test-first method within Workorder, and the trusted runner proves the frozen Workorder check; QA proves integrated journeys. Audit is read-only by default: inspect existing receipts and gaps, never execute replay, edit tests or wire a new check inside Audit. Steps 4–6 are the separately authorized legacy remediation/replay method, not permission to execute; only a named authorized Workorder or approved runner may perform them.

1. **Inventory.** Read issues, fix commits, reverts, release notes and incident reports. Merge reports of one cause; keep a second entry when another platform failed differently. Put what cannot be reproduced under `unknown` and what does not count under `excluded`, each with its reason.
2. **Freeze.** Write the register ([guide](guide.md), [schema](register.schema.json), [example](register.example.json)), then `legion regression check` and `legion regression freeze`. The cases are now the denominator. Freeze before you score, and never drop a case because it is hard.
3. **Baseline.** `legion regression report --register FILE --current HEAD --json` before you add a check. Keep that file for the delta.
4. **Cover the top uncovered case.** The report lists them by impact and how often they came back. Choose the lowest permitted layer that rejects the actual mistake through the real interface: a type or lint rule, a deterministic preflight check, an integration test, then a real app journey for operating-system, user-visible, packaging and wiring faults. Preserve project-specific E2E-only rules. Assert the exact named behavior and relevant positive/negative cases. Do not mock the behaviour or required boundary. Use `debug` when the cause is unclear and QA for an integrated journey on the actual declared and qualified surface. An installed app is only for the exact authorized physical proof; no alternate route when private dev qualification is unavailable.
5. **Prove it.** Run `legion regression replay` on the clean current checkout. Require a named failure on the broken revision & matching passes on the fixed and current revisions. See [the result contract](guide.md). Use Gate for Orthic Go tests. Preserve incompatible historical checks as unverified until an equivalent Go case is proven or Adrian records a per-app exception. Keep manual, installed-app & imported Gate logs as unverified history with `legion regression record`.
6. **Wire it in.** Break the named case & show the ordinary required command fails for it. Report this enforcement count separately. Put the check in the project's preflight or existing CI, run the project-required check route, and report again. Repeat from step 4 until the target is met or every remaining case has a named blocker.

## Rules

- Never invent a red or count a first-run pass on the broken revision. An import, setup or unrelated failure proves nothing; an unavailable baseline is blocked or not-run and does not count. A trusted runner must bind the same check to the frozen candidate outside worker control; reuse exact valid evidence rather than rerunning it without cause.

- Only direct cases count. A version pin (`rollback`), half a check (`partial`), a check you could not run (`blocked`) and an untested case are reported beside the number, never in it.
- No secrets, audio or user text in a register or a log. Evidence stays in `.legion/regression`, which git ignores.
- Use the real app & engine on an isolated profile. No direct live-profile access, including checksums. Read real data through product interfaces approved by the app contract or owner. Copies, real writes & external effects require exact owner approval. Keep pending recovery untouched and hold unsafe or unqualified cases. No ad hoc owner-data snapshot, inspection or restore. Open no visible windows without explicit owner approval.
- Run one replay per results folder. Bound every check with `timeout_seconds`.
- Stop and say what is missing when a case needs a device, an account or a permission you do not have.
- The score is not a release approval.

## Report

The Markdown report from `legion regression report --out FILE`: direct cases over all cases, the required count (90% by default, rounded up), the change from the baseline, the cases still open with their reasons, and where the evidence is.
