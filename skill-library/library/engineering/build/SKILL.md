---
name: build
description: Execute an approved plan slice by slice, test first, one commit per slice; parallel Alchemists only for independent slices.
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

Start with `lg-ctx`.

1. Load the plan `$ARGUMENTS` names; with none, the latest `.legion/plans/*.md` only if it is this request's plan, else ask. Delegated work always names its plan file. Make a task list from its slices and activate it: `lg-guard plan <plan file>`. The stop gate flags any changed file the plan never mentions, so add a file to the plan with a one-line reason before touching it.
2. **Executor.** No subagent launches just because a skill mentions one.

| Work | Default executor |
| --- | --- |
| Locate or inspect code | `rg`, `lg-files`, bounded read |
| Errors from a large log | `lg-squeeze` |
| Unfamiliar subsystem | Scout, after two direct searches failed |
| Small implementation | main thread |
| Independent parallel slices | Alchemist, at most 4 |
| High-risk slice | Alchemist-specialist |
| Independent assurance | Oracle by depth |
| Unresolved design choice | Sage |

3. **Mode.** Inline (default) for up to two ready slices, dependent slices or slices sharing a file. Parallel when three or more disjoint ready slices are marked `parallel: yes`, or the user directs a specialist or external handoff: this thread integrates; at most 4 `legion:alchemist` workers (or the user's cap) in ONE message, each with a full handoff. `dispatch guide` only writes handoffs: no plan activation, workers or source edits. Details: `references/parallel.md`.
4. **Worker rule.** Workers edit only inside their allowlist, may read bounded excerpts, and run no builds, tests, installs, generators or re-pins; no commits, pushes, worktrees or branches. One writer per file across the change. The integration owner alone checks: after all coding, one `lg-verify` batch on the primary checkout, then integration in dependency order. A worker's edit is neither integrated nor verified until then.
5. **Inline loop per slice** (`legion:tdd`): failing test, minimal code, refactor, `lg-verify --rung 1` then `--rung 2` while iterating, full `lg-verify`, then commit (`legion:commit`). Tick the slice in the plan file. In a managed repository nothing compiles per slice. Class A is static only; a queued, running or testing job is pending.
6. **Thrash guard.** A slice that fails twice on the same approach stops: apply `legion:debug` and attack the shared assumption; never widen the slice. The loop guard halts a third repeat of the same failure.
7. **Scope.** New work found becomes a new plan item.
8. **Contract.** With a task active (`lg-task show`), every slice serves its acceptance criteria. A wrong or impossible criterion: stop and ask the user; never weaken a check to get green.
9. **Ask or assume.** Ask only before an irreversible choice (data, public API, money, deletes) or a self-contradicting plan; otherwise take the simpler option, recorded under `## Assumptions`.
10. Done when every slice is committed and a full `lg-verify` is green, including the task's acceptance checks. Report each slice and gate as pass, fail, blocked or not-run; `lg-guard plan off`. Next: `legion:review`, then `legion:commit`.
