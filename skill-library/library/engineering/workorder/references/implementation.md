# build: plan to verified commits

Internal implementation procedure for Workorder; retired public callers route to Workorder and are not compatibility entry points.
If starting new work, prepare and review the Workorder ledger first. Existing procedure below
remains for settled implementation selected by Workorder; never auto-start delivery.

**Execution modes:** The legacy supervised delegation below is edit-only. For an explicitly authorized Arcane Delivery work order, the assigned Alchemist implements the frozen scope and may create its branch, commit, push and open its PR only under the approved delivery authority and repository policy. A patch-only scratch worker has none of that authority. Review owns the integration decision; authorized merge follows exact Gate and applicable QA evidence. Neither a skill nor the scheduler grants permission.

Start with `legion ctx`.

1. Load `$ARGUMENTS` or latest `.legion/plans/*.md` matching this request. Ask if unclear. Always name delegated plans. List slices. Use an already-approved plan guard only if explicitly required; otherwise treat its checks as planning advice. Reserve additional paths with owner and reasons before edits.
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

3. Before either inline or delegated implementation the integration owner observes required red on the frozen base. Pending or unobserved red holds the affected slice. Inline by default for ≤2 ready slices, dependencies or shared files. For ≥3 disjoint ready slices marked `parallel: yes` or user-directed specialist/external handoffs, integrate here. Send full handoffs together to ≤4 `legion:alchemist` workers or user's cap. `dispatch guide` writes handoffs only, without activation, workers or edits.
   For dispatch, required parallel work or supervision follow `parallel.md`. Require `legion task new --supervised` & `legion task supervise` before execution. On revoke or pause use `legion task supervision --pause`.
4. One implementation owner per repository-relative file across the whole execution graph. Workers read bounded excerpts and edit allowlisted files only. An ordered dependency never permits a second worker to take over the same file. Consolidate all known edits to one file under its owner, and keep a one-touch ledger. Legacy edit-only delegated workers: no builds, tests, installs, generators, re-pins, commits, pushes, branches or worktrees. The integration owner alone runs `legion verify` on primary checkout after each group of slices, then integrates in dependency order. Until then edits remain unverified.
5. **Inline loop per slice** (test-first method: `internal/test/procedure.md` alongside this file in a compact projection, sibling Test SKILL.md in the installed library): an authorized test author freezes the test hash, base revision, expected failure & observed red receipt before the implementer edits product code. If Gate defers execution, record not-run with reason & hold implementation until the expected behavioral failure is observed for test-first work. The implementer then makes the minimal change & refactors. The integration owner runs the actual project checks and Gate admission as appropriate, then commit (`legion:commit`). Optional `legion verify` is run explicitly, not a mandatory rung ladder. Tick the slice in the plan file. `legion verify --slice <id>` records a slice's proof and `legion guard plan status` lists which are proven, ready or waiting: an edit to a file of a waiting slice is refused until its prerequisite passes. Slices that share one compile command are proven by one run at the end of the group. Checks by language and moment: `checks.md`. In a managed repository no Rust build runs per slice: Class A is static only, and a queued, running or testing job is pending, never a pass.
6. **Thrash guard.** A slice that fails twice on the same approach stops: apply `legion:debug` and attack the shared assumption; never widen the slice. The loop guard halts a third repeat of the same failure.
7. **Scope.** New work found becomes a new plan item. Debt that blocks the result is fixed in scope; other debt is recorded.

**Retire a superseded path** (old code, flag, script, interface) only after three checks. Parity: the new path gives the same result on the same inputs, shown by a test or run. Consumers: `rg` for every caller and reader of the old one; do not assume there are none. Rollback: the slice states the way back. Add no shim unless asked, and never break a supported interface or stored-state format silently.
8. **Contract.** With a task active (`legion task show`), every slice serves its acceptance criteria. A wrong or impossible criterion: stop and ask the user; never weaken a check to get green.
9. **Ask or assume.** Ask only before an irreversible choice (data, public API, money, deletes) or a self-contradicting plan; otherwise take the simpler option, recorded under `## Assumptions`. Check a fact the slice rests on at its source (Workorder planning method).
10. Require independently verified committed slices, actual project acceptance and Gate evidence; for explicitly supervised tasks require the applicable supervision receipt. Optional `legion verify` is invoked only when appropriate. Report each slice & gate as pass, fail, blocked or not-run. Then `legion:review` & `legion:commit`.
