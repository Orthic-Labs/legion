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
    version: 1.0.1
    effects: [source-read, repository-write, process-exec]
    host_requirements: [lg-ctx, lg-guard, lg-verify, lg-task, lg-files, lg-squeeze]
    phone_capable: false
---
# build: plan to verified commits

Start with `lg-ctx`.

1. Load the plan (`$ARGUMENTS` or the latest `.legion/plans/*.md`). Make a task list from its slices and activate it: `lg-guard plan <plan file>`. The stop gate flags any changed file the plan never mentions, so add a file to the plan with a one-line reason before touching it.
2. **Executor.** No subagent launches just because a skill mentions one.

| Work | Default executor |
| --- | --- |
| Locate a definition or symbol | `rg`, `lg-files` |
| Inspect a known file | main thread, bounded read |
| Errors from a large log | `lg-squeeze` or the saved log |
| Unfamiliar subsystem | Scout, after two direct searches failed |
| Small implementation | main thread |
| Independent parallel slices | Alchemist, at most 4 |
| High-risk slice | Alchemist-specialist |
| Independent assurance | Oracle by depth |
| Unresolved design choice | Sage |

3. **Mode.** Inline (default) for at most 3 slices or dependent slices. Parallel when 3 or more slices are marked `parallel: yes`: one integration owner (this thread), at most 4 `legion:alchemist` workers launched in ONE message, each with the full slice text, its allowlist and the base commit. Assignment, ownership and return rules: `references/parallel.md`.
4. **Worker rule.** Workers edit only inside their allowlist, may read bounded excerpts, and run no builds, tests, installs, generators or re-pins; they make no commits or pushes, and create no worktrees or branches. The integration owner is the only checker: after all coding is complete it runs one verification batch on the primary checkout (`lg-verify`), then integrates in dependency order. Worker prose is evidence, never completion.
5. **Inline loop per slice** (`legion:tdd`): failing test, minimal code, refactor, `lg-verify --rung 1` then `--rung 2` while iterating, full `lg-verify`, then commit (`legion:commit`). Tick the slice in the plan file. In a managed repository nothing compiles per slice: cheap checks per slice, then one integrated gate batch. Class A is static only; a queued, running or testing job is pending.
6. **Thrash guard.** A slice that fails twice on the same approach stops: apply `legion:debug` and attack the shared assumption; do not widen the slice. The loop guard halts a third repeat of the same failure.
7. **Scope.** New work found becomes a new plan item, not part of this slice.
8. **Contract.** With a task active (`lg-task show`), every slice serves its acceptance criteria and stays in scope. A wrong or impossible criterion: stop and ask the user to amend it; never weaken a check to get green.
9. **Ask or assume.** Ask only when a choice cannot be undone (data, public API, money, deletes) or the plan contradicts itself. Otherwise pick the simpler option and record it under `## Assumptions` in the plan.
10. Done when every slice is committed and a full `lg-verify` is green, including the task's acceptance checks. Report each slice and gate as pass, fail, blocked or not-run. Then `lg-guard plan off`. Next: `legion:review`, then `legion:commit`.
