---
name: build
description: Execute a settled plan slice by slice, test first, one commit per slice; parallel Alchemists only for independent slices.
argument-hint: "[plan path]"
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [build, implement, execute plan]
    roles: [alchemist, alchemist-specialist]
    version: 1.1.0
    effects: [source-read, repository-write, process-exec]
    host_requirements: [lg-ctx, lg-guard, lg-verify, lg-task, lg-files, lg-squeeze]
    phone_capable: false
---
# build: plan to verified commits

Start with `legion ctx`.

1. Load `$ARGUMENTS` or latest `.legion/plans/*.md` matching this request. Ask if unclear. Always name delegated plans. List slices, activate `legion guard plan <plan file>` & add missing paths with reasons before edits or stop flags them.
2. **Executor.** No subagent launches just because a skill mentions one.

| Work | Default executor |
| --- | --- |
| Locate or inspect code | `rg`, `legion files`, bounded read |
| Errors from a large log | `legion squeeze` |
| Unfamiliar subsystem | Scout, after two direct searches failed |
| Small implementation | main thread |
| Independent parallel slices | Alchemist, at most 4 |
| High-risk slice | Alchemist-specialist |
| Independent assurance | Oracle by depth |
| Unresolved design choice | Sage |

3. Inline by default for ≤2 ready slices, dependencies or shared files. For ≥3 disjoint ready slices marked `parallel: yes` or user-directed specialist/external handoffs, integrate here. Send full handoffs together to ≤4 `legion:alchemist` workers or user's cap. `dispatch guide` writes handoffs only, without activation, workers or edits.
   For dispatch, required parallel work or supervision follow `references/parallel.md`. Require `legion task new --supervised` & `legion task supervise` before execution. On revoke or pause use `legion task supervision --pause`.
4. One implementation owner per repository-relative file across the whole execution graph. Workers read bounded excerpts and edit allowlisted files only. An ordered dependency never permits a second worker to take over the same file. Consolidate all known edits to one file under its owner, and keep a one-touch ledger. No builds, tests, installs, generators, re-pins, commits, pushes, branches or worktrees. The integration owner alone runs `legion verify` on primary checkout after each group of slices, then integrates in dependency order. Until then edits remain unverified.
5. **Inline loop per slice** (`legion:tdd`): failing test, minimal code, refactor, `legion verify --rung 1` then `--rung 2` while iterating, full `legion verify`, then commit (`legion:commit`). Tick the slice in the plan file. `legion verify --slice <id>` records a slice's proof and `legion guard plan status` lists which are proven, ready or waiting: an edit to a file of a waiting slice is refused until its prerequisite passes. Slices that share one compile command are proven by one run at the end of the group. Checks by language and moment: `references/checks.md`. In a managed repository no Rust build runs per slice: Class A is static only, and a queued, running or testing job is pending, never a pass.
6. **Thrash guard.** A slice that fails twice on the same approach stops: apply `legion:debug` and attack the shared assumption; never widen the slice. The loop guard halts a third repeat of the same failure.
7. **Scope.** New work found becomes a new plan item. Debt that blocks the result is fixed in scope; other debt is recorded.

**Retire a superseded path** (old code, flag, script, interface) only after three checks. Parity: the new path gives the same result on the same inputs, shown by a test or run. Consumers: `rg` for every caller and reader of the old one; do not assume there are none. Rollback: the slice states the way back. Add no shim unless asked, and never break a supported interface or stored-state format silently.
8. **Contract.** With a task active (`legion task show`), every slice serves its acceptance criteria. A wrong or impossible criterion: stop and ask the user; never weaken a check to get green.
9. **Ask or assume.** Ask only before an irreversible choice (data, public API, money, deletes) or a self-contradicting plan; otherwise take the simpler option, recorded under `## Assumptions`. Check a fact the slice rests on at its source (`legion:plan`).
10. Require committed slices, full green `legion verify` including acceptance & for supervised tasks zero exit from `legion task supervision`. Report each slice & gate as pass, fail, blocked or not-run. Run `legion guard plan off`, then `legion:review` & `legion:commit`.
