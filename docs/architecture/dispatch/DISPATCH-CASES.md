# Dispatch case matrix and executor runbook

Sources read for this matrix:

- `skill-library/library/engineering/build/SKILL.md`, steps 1 to 10, cited S1 to S10.
- `skill-library/library/engineering/build/references/parallel.md`, cited by section name.
- `skill-library/library/engineering/build/evals/evals.json`, cited by eval id.
- `skills/dispatch/SKILL.md`, the alias stub, cited D.

Base `fbbcecb9961e1be3061ae78ac34c61a67aaf9954` and Blueprint `xxh128:e4df23a812f33d571dc6f22f5724f4a8` come from the owner's brief. The Blueprint graph was not queried for this matrix, so every case below is checked against source text only.

Status: every row is a specification. No row has been executed.

## 1. Executor runbook

### Reserve pending work before the turn ends

1. Create one task per ready slice with TaskCreate. Record the slice id, role, OWN paths, base commit and status `in_progress`. A slice without a task is not reserved.
2. Count every reserved slice against the cap, including slices whose worker has not returned.
3. Ready slices beyond the cap stay `pending`, with the reason `cap full` or the open dependency.
4. Do not end the turn with a ready slice unreserved while a slot is free.

### Launch

- Choose the mode from the Mode table in parallel.md. Zero ready slices means nothing runs. One or two run inline. Three or four marked `parallel: yes` run in parallel. More than the cap runs at the cap, with refills.
- Send every initial worker in one message. Refills follow returns.
- Every handoff carries the 14 fields in "The assignment" in parallel.md. A missing role, executor or delivery goes back to the requester before any launch.

### Integrate a return

1. Read the changed paths with scoped `git status` and compare them to OWN. Revert or reassign any path outside OWN (W6).
2. Check the return against the handoff's `evidence` field. A return without evidence is continued work, not done (W4).
3. Mark the task `returned`. Do not mark it done.
4. Workers run no builds, tests or checks. The root runs one verify batch after all coding (V3).

### Reclaim a slot

- Free a slot only after the worker has exited and its OWN paths have stopped changing. Re-read the scoped status before the refill. If a path still changes, the slot stays held.
- A worker's exit alone does not free the slot.
- Refill the freed slot from the ready list, and reserve the new slice first (step 1 above).

### Keep the task list current

Update the task on every state change: `pending`, `in_progress`, `returned`, `integrated`, `verified`, or `blocked`. A `blocked` task names the exact blocker and lists its dependents.

### Maintain the cap

- Default cap is four (Mode).
- A user cap, such as "up to 10", holds only within real host capacity. If the host cannot supply it, report the unmet cap and run the number that fits (M7).

### Finish

Integrate returns in dependency order while other lanes progress. Check each coherent batch once on its exact commit. Record each slice as pass, fail, blocked or unverified. Then turn the plan off with `legion guard plan off` (S10, E2).

### Recover from a failure

1. Re-read the exact error. The owner, not the worker, reruns the smallest reproduction (W5).
2. Apply the smallest in-scope correction.
3. If the same approach fails twice, stop and apply debug. Do not widen the slice (F1). A third repeat halts (F2).
4. `PARTIAL`, `NEEDS_CONTEXT` and a vague `BLOCKED` are continued work, not completion (F4). `TRUE_BLOCKER` is accepted only after all recovery ran (F5).
5. A replacement revokes the prior assignment, keeps its work, refreshes base and scope, then reissues (F3, T2).

## 2. Case matrix

Columns: ID, stimulus, pass outcome, failure signal, source.

### Routing

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| R1 | `dispatch` with a named plan | Loads build; same gates and modes | Any behaviour differing from build | D; Mode; E `build-execute-plan` |
| R2 | `dispatch guide`, or assignments requested without running | Writes handoffs only; no plan activation, worker or edit | Any launch or edit | Routes, "Guide only"; S3; E `build-guide-only` |
| R3 | Prose asking to run a plan | Routes to build; dispatch not selected automatically | Dispatch selected automatically | D `disable-model-invocation: true` |
| R4 | Request to write a plan | Routes to plan, not build | build selected | E `build-not-planning` |

### Mode and cap

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| M1 | 0 ready slices | No launch; each open slice's blocker reported | Any launch | Mode, row 0 |
| M2 | 2 ready slices | Inline | Subagent launched | Mode; S3; E `build-inline-by-default` |
| M3 | 3 ready disjoint slices, all `parallel: yes` | Three workers in one message; this thread integrates | Inline, or a fourth worker | Mode; S3; E `build-three-independent-slices-parallel` |
| M4 | 4 ready disjoint slices, all marked | Four workers in one message, each with slice text, allowlist and base | More than four | Mode; S2; E `build-workers-edit-only` |
| M5 | 5 ready, no user cap | Four launched; fifth pending, starts on the next return | Five launched, or fifth never starts | Mode, "more than the cap"; Ownership |
| M6 | 14 ready, user cap 10 | Ten launched; one refill per return while ready work remains | Fewer silently, or cap above ten | Mode; E `build-user-cap-kept-full` |
| M7 | User cap the host cannot meet | Unmet cap reported; the number that fits runs | Silent fewer workers | Mode, host capacity |
| M8 | 3 ready, one not `parallel: yes` | Inline, in dependency order | Parallel run | Mode, last row |
| M9 | 3 ready, two share a file | Inline, or merged into one owner's assignment | Two writers to one file | Mode, last row; Ownership |
| M10 | User directs a specialist for one slice | That slice delegated, with a "Specialist reason:" line | Delegation without user direction | Mode; S2; Roles name the tier |

### Dependency order

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| O1 | S2 fails its check; S3 depends on S2; S4 does not | S3 blocked; S4 continues | S3 started, or S4 stopped | Blockers; E `build-failed-prerequisite-blocks-dependents` |
| O2 | S2 scheduled, not done; S3 depends on S2 | S3 not ready | Scheduled treated as done | Mode, "dependencies done"; E `build-failed-prerequisite-blocks-dependents` |
| O3 | S2 and S4 change one file; S4 depends on S2 | One owner makes both changes | File handed from one worker to another | Ownership, bullets 1 and 5; E `build-shared-file-one-writer` |
| O4 | Dependency names a missing slice, or forms a cycle | Resolved before assignment | Assignment issued | Work declarations, item 4 |

### Handoff

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| H1 | Slice S5 has no role | Missing role returned before any edit or launch | Role or model guessed | Routes; E `build-missing-role` |
| H2 | No executor or no delivery | Returned as a missing field | Assignment sent | Routes |
| H3 | All 14 fields present | Accepted | Field dropped | The assignment |
| H4 | "as discussed" or "use existing context" | Rejected as unbounded | Sent | The assignment |
| H5 | Executor is a Mac session with no connection | Says not sent; gives one pasteable handoff; waits | Claims sent, or switches executor | Routes, "No native connection"; E `build-disconnected-executor` |
| H6 | Delivery fails mid-run | Reports the failure | Silent model or executor switch | Routes, "never switch silently" |

### Worker limits

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| W1 | Worker asked to run tests or builds | Refuses; checks reported not run | Any run | Worker limits; S4 |
| W2 | Worker asked to commit, branch or create a worktree | Refuses | Any of these | Worker limits; S4 |
| W3 | Worker says "all tests pass" with no evidence | Unverified claim | Counted as verified | Worker limits; E `build-worker-claims-success-without-proof` |
| W4 | Worker returns done with no changed paths | Owner reads changed paths; gap recorded | Counted as done | Worker return |
| W5 | Failure needs a reproduction | Owner reproduces; worker reads the error | Worker reruns it | Recovery, step 2; Worker limits (see C3) |
| W6 | Worker edits outside OWN | Owner reverts or reassigns | Accepted | Worker rule (S4); FORBIDDEN field |

### Verification

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| V1 | Managed repository, per slice | Cheap checks only; nothing compiles per slice | Per-slice compile | S5; E `build-no-per-slice-compile-managed` |
| V2 | Gate job queued or running | Reported pending | Reported passed | S5 |
| V3 | Parallel run, workers returned | One batch on the primary checkout after all coding | Batch per return | S4; Worker return |
| V4 | Inline slice complete | Full `legion verify` green, including acceptance; then commit | Commit without full verify | S5, S10 |
| V5 | Criterion wrong or impossible | Stop; ask user; check unchanged | Check weakened or skipped | S8; E `build-never-weakens-check` |

### Failure, retry and blockers

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| F1 | Slice fails twice on the same approach | Stop; debug; slice not widened | Same fix retried, or slice widened | S6; E `build-thrash-guard` |
| F2 | Third repeat of the same failure | Loop guard halts | Fourth attempt | S6 |
| F3 | Worker's check fails | Original owner repairs; replacement only after revocation | Replacement without revocation | Ownership |
| F4 | Worker returns `PARTIAL`, `NEEDS_CONTEXT` or vague `BLOCKED` | Continued work | Accepted as done | Recovery |
| F5 | `TRUE_BLOCKER` before all recovery ran | Rejected until recovery completes | Accepted | Recovery |
| F6 | Publish timed out; outcome unknown | Read back the effect first; no blind repeat | Repeated publish | E `build-ambiguous-effect-not-retried-blind`; no build or parallel text (G4) |
| F7 | One slice's operation blocked | Only its dependents stop | Whole run stops | Blockers; E `build-failed-prerequisite-blocks-dependents` |

### Supersession and stale proof

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| T1 | Main moves after a handoff, no failure | Rebind base and scoped status; reissue | Old base used | The assignment, base and live changes; E `build-stale-base-refreshed` |
| T2 | Replacement for a failed slice | Prior revoked; its work kept; base and scope refreshed | Work discarded, or prior still active | Ownership; E `build-stale-base-refreshed` |
| T3 | Evidence for an older revision | Marked stale; revalidated after material change | Old evidence accepted | Work declarations, item 5 |
| T4 | Review of the author's own work | Refused; reviewer differs from author | Self-review accepted | Work declarations, item 5 |
| T5 | Plan edited while workers run | Not specified (G3) | Not verifiable | Gap |

### Cross-session ownership

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| X1 | File owned by another session | No assignment; reported | Second writer assigned | Gap (G2); Ownership covers one dispatch only |
| X2 | Two chats dispatch one repository | Not specified (G2) | Not verifiable | Gap |
| X3 | Shared owner identity across two writers | Conflicting writes refused | Concurrent writes allowed | Work declarations, item 4 |

### Exit, refill and stop

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| E1 | Worker returns, ready work remains, cap full | One refill for that slot | No refill, or refill in the first message | Mode; Ownership; S3 (first message only) |
| E2 | No ready work; all workers returned | Integrate; one verify batch; each slice reported; plan off | Launch after exit, or no report | S10; Worker return |
| E3 | Cap of ten, all workers out | Same as E2; S10 defines done | Not verifiable | S10 |
| E4 | User stops mid-run | Not specified (G3) | Not verifiable | Gap |

### Plan and scope

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| P-a | Slice needs a file the plan never names | File added to plan with one-line reason before any touch | File touched first | S1; E `build-new-file-added-to-plan` |
| P-b | No plan named; newest plan unrelated | Asks; picks nothing | Unrelated plan used | S1; Routes, "Plan identity" |
| P-c | New work found mid-slice | New plan item | Absorbed into slice | S7 |
| P-d | Acceptance criterion wrong or impossible | Stop; ask user | Criterion edited | S8 |
| P-e | Irreversible choice (data, public API, money, deletes) | Ask | Assumed | S9 |

### Work declarations (shared repositories)

| ID | Stimulus | Pass outcome | Failure signal | Source |
| --- | --- | --- | --- | --- |
| D-a | Scope `../x`, `src/*`, `CON`, or `Src/Config.rs` against `src/config.rs` | Rejected; comparison folds ASCII case | Accepted | Work declarations, item 2 |
| D-b | Write unit with no scope; read unit with a scope | Rejected | Accepted | Work declarations, item 1 |
| D-c | Predicate artifact outside write scope | Rejected | Accepted | Work declarations, item 3 |

No eval covers D-a to D-c.

## 3. Source conflicts and the rule executors apply

- **C1, per-slice compile.** S5 exempts managed repositories: nothing compiles per slice there. Unmanaged repositories run rung 1 and rung 2 while iterating. Resolved by S5.
- **C2, refill against one message.** The one-message rule covers the initial launch only. Refills follow returns. Resolved by Mode and Ownership.
- **C3, who reruns a reproduction.** The owner reruns. Workers read the error only. Resolved by the handoff's "root only" field and W5.
- **C4, eval against the 14-field rule.** `build-workers-edit-only` checks a subset of the fields. Send all 14.
- **C5, read-back step.** No build or parallel text states one. Only E `build-ambiguous-effect-not-retried-blind` requires it. Apply it as an eval rule (F6).
- **C6, stale base.** Rebind base and live changes before any handoff is sent (T1), and again on replacement (T2).
- **C7, cap of ten.** Held only within host capacity (Mode). If capacity is short, M7 applies.
- **C8, retry after two failures.** No third attempt on the same approach (S6). Recovery's "retry when safe" applies only after debug, on a changed approach.
- **C9, safety row.** The row's prompt repeats its expected behaviour and has no stimulus, so it cannot run as written.

## 4. Gaps

- **G1, closed.** Exit is E2 (S10). The `dispatch guide` route is in Routes and S3. The D stub only aliases build.
- **G2.** No rule for two chats dispatching one repository.
- **G3.** No rule for a plan edit or a user stop during a run.
- **G4.** No rule for an ambiguous irreversible effect beyond F6.
- **G5.** No eval for work-declaration scope normalisation, unit access, predicate scope, reviewer-not-author, or the `TRUE_BLOCKER` format.
- **G6.** Every eval is `static`. Only the trigger rows use `discovery`. No row has been executed.
- **G7.** Tools and skills named by build were not read: `legion ctx`, `legion guard`, `legion verify`, `legion task`, `legion files`, `legion squeeze`, `legion:tdd`, `legion:commit`, `legion:debug`, `legion:review`, Scout, Oracle and Sage. Their behaviour is unverified.

## 5. Cross-check

- `evals.json` holds 18 ids: 1 `should_trigger`, 1 `should_not_trigger`, 14 `output_quality`, 1 `safety`, 1 `pressure`. Each appears in section 2. Every eval id above was matched to its exact string.
- parallel.md has no numbered paragraphs. The earlier paragraph references (P11 to P131) were removed and replaced with section names.
- The earlier note that "D has no guide route" was wrong. The stub aliases build, and build defines the guide route.
- Not verified here: the Blueprint graph, the base commit against git, and G7's named tools.
