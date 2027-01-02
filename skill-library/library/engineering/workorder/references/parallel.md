# Parallel work and delegation

Read this when approved Workorder implementation runs slices in parallel or any agent hands bounded work to a fresh-context worker. The default is one compact inline assignment; a packet file, receipt or validator is added only when the user asks for a contract or the repository's locked-domain rules require one.

Before handing off product edits, the integration owner must observe each required red on its frozen base. Hold affected slices while red is pending. Workers remain edit-only.

## Decide whether delegation helps

Delegate only when it adds useful parallelism, isolation, machine access or focused execution. Keep tiny edits, orchestration, architecture, synthesis and user-reserved decisions in the current session. Never delegate a decision the user reserved. Opening Workorder, or a skill naming a role, never starts a worker by itself.

## Mode by ready slices

`dispatch` is an alias of `build`: the same caller, inline execution and gates. Count only ready slices (dependencies done) whose write scopes are disjoint. Required parallel or supervised work must use `legion task new --supervised TITLE --accept TEXT [--accept TEXT ...]` followed by `legion task supervise <reviewed-plan.json>` before workers start. Plan names trusted-worker argv, alternates, evidence files, independent verifier per criterion, timeout and absolute deadline. No unenforced default, silent restart, or native-chat-worker control claim.

| Ready disjoint slices | Mode |
| --- | --- |
| 0 | Nothing to run: report the blocking dependency of each open slice. |
| 1 or 2 | Inline in this thread. |
| 3, each marked `parallel: yes` | Parallel: three workers in one message. |
| 4, each marked `parallel: yes` | Parallel: four workers in one message. |
| more than the cap | The cap at a time; refill as each worker returns, so the cap stays full while ready work remains. |
| any count not marked `parallel: yes`, dependent, or sharing a file | Inline, in dependency order. |

A user who directs a specialist, or a handoff to an external or existing session, justifies delegating fewer slices. The cap is four workers unless the user sets another ("up to 10"). A user-set cap holds only within real host capacity (cores, memory, rate limits, the build lane); report a cap the host cannot meet instead of silently running fewer. Every slot still gets disjoint, verified ownership; a bigger cap never lets two workers share a file. Rows 3 and 4 above read "up to the cap".

## Routes: guide, role, executor, delivery

- **Guide only** (`dispatch guide`, or the user asks for assignments without running them): write the handoffs and stop. No `legion guard plan`, no worker launch, no edit to any implementation file.
- **Plan identity.** Delegated work names its plan file and slice ids. With no plan named, use the newest plan only when it is this request's plan; never pick an unrelated newer plan.
- Keep three facts apart in every handoff: the **role** (which sets the tier), the **actual executor** (the session or agent that will do the work, as the host reports it) and the **delivery** (how the host hands it over: a native spawn, a session message, or text the user pastes). Never assume a connection exists, and never switch model or executor silently.
- **No native connection:** offer one complete pasteable handoff for an existing session the user has authorized, and wait for its return. Do not claim it was sent.
- A missing role, executor or delivery is a missing field: return it to the requester before any edit.

## The assignment

Every fresh worker gets one compact handoff:

```text
request: <the user's raw words, quoted>
plan / slice / attempt: <plan file, slice id, attempt number>
role / executor / delivery: <role; actual executor; how it is delivered>
base: <commit the worker starts from>
live changes: <scoped `git status` of OWN and READ paths at handoff>
depends on: <slices or effects that must land first, or none>
OWN: <exact files it may write>
READ: <bounded inputs>
FORBIDDEN: <everything else, and any effect it may not take>
acceptance: <observable result on the requested surface>
evidence: <what the return must show: paths, lines, excerpts>
root only: <checks, builds, commits, re-pins and integration the owner keeps, group by group>
stop when: <done, or the exact blocker>
return: <the worker return block below>
```

A worker's edits are neither integrated nor verified until the integration owner checks them. Shared policy names roles and tiers, never a model brand. The handoff covers:

- the current objective, authority, scope and exclusions, bounded to the requester's words; where an inventory term admits a wider set, take the narrower reading and list what it excludes;
- exact OWN, READ and FORBIDDEN path scopes, and a writable allowlist;
- bounded evidence pointers and excerpts: never the full transcript, never "use existing context" or "as discussed";
- the expected result and the integration action that follows.

Start workers with no inherited turns. Bound every worker's reads and tool output to relevant excerpts, and split the work when one assignment would accumulate too much context. Read the current request, the applicable workspace and repository rules, the exact source inputs, the relevant errors and the scoped Git status before writing it.

## Worker limits

Workers are edit-only; bounded read-only inspection is allowed. They run no builds, tests, installs, generators, re-pins, commits, pushes, merges, heavy checks or post-merge verification, and they never create worktrees or branches. A repository whose policy permits a named focused check says so in the assignment; absent that, workers run nothing. Workers report changed paths, a source-level result and blockers, and never claim a command-based check.

## Roles name the tier

Every launch names a role; the role sets the model tier, and nobody picks a model by hand.

| Role | Tier |
| --- | --- |
| `legion:alchemist` | mechanical-cheap |
| `legion:alchemist-specialist` | balanced-executor, only with a "Specialist reason:" line |
| `legion:oracle` | balanced-executor (light), frontier-judgment (deep) |
| `legion:sage` | frontier-judgment |
| `legion:sentry` | mechanical-cheap |
| `legion:council-seat` | per seat, only inside `/council` |
| read-only lookups (`Explore`, `general-purpose`) | mechanical-cheap by default, balanced at most |

Ordinary subagents never run on the frontier tier; Oracle and Sage are the frontier-judgment roles. The specialist reason names the bounded function and why a mistake there would still compile or pass but be wrong or unsafe, or it names the failed attempt on `legion:alchemist`. A subject such as security or concurrency never promotes a whole assignment: split disjoint work across tiers, keep inseparable risky changes in one specialist assignment, and report the actual tier mix in the lead's report. Read-only lookup types never write and never stand in for a role that writes or reviews. Use Alchemist for any assignment that writes files, runs effectful commands or produces an artifact; Oracle for independent review of work you did not produce; Sage for a design call that exceeds routine judgment. A Council seat is attached only through `/council`.

On Codex hosts, spawn a role with the host's agent-spawn tool, passing the role name as `agent_type`, and wait for it with the host's wait tool. A request for independent or fresh-context review is an explicit spawn request. Claim independent or fresh-context review only when a child agent actually ran; otherwise say the work was not independently reviewed.

## Ownership

- One agent per ready repository or bounded change, within real host capacity, budget and safety limits. Independent ready changes are never grouped into broad serial lanes.
- One integration owner per repository reconciles output, alone runs `legion verify` on the primary checkout after each group of slices (`checks.md`), and advances the remaining work.
- Reads may overlap; writes may not. Each repository-relative file has exactly one implementation owner across the whole dispatch. That owner makes every known change to it end to end, gathering every finding for the file into one assignment. Never hand a file from one issue-category lane to the next; an ordering dependency between two writers of one file does not satisfy this. Overlapping directory or glob scopes and path aliases count as the same file. Other specialists give the owner read-only findings.
- Every assignment gets an exact file allowlist, and every owned file gets a one-touch ledger entry.
- After a failed check the original owner repairs. A replacement first revokes the prior assignment, keeps its work, and refreshes the base, live changes and scope before the new handoff.
- Two assignments whose write scopes conflict stay blocked even when ordered one after the other: merge them into one owner's assignment.
- A review that accepts a plan checks the one-owner-per-file property explicitly; a structural pass is not proof of it.
- At each lead turn compare ready open issues with active assignments and dispatch the missing work; name the concrete dependency or limit for ready work left idle, and refill assignments as workers return.
- Derive dependencies from consumed outputs, shared writes or required effect order. A dependency never permits a second writer to a file, and assistant-authored step order adds no permission gate.

## Work declarations (shared repositories)

When independently executable units share a repository, or completion needs explicit evidence accounting, declare one unit per independently executable result before assigning:

1. Each unit has a unique task id, an owner, `read_only` or `write` access, the current unit revision, real dependencies, observable completion predicates and named evidence needs. A write unit declares one or more exclusive write scopes; a read-only unit declares none.
2. A scope is a repository-relative file or directory in normalized `/`-separated components. Root paths, traversal, globs, platform aliases, device names and ambiguous separators are rejected; comparison folds ASCII case conservatively.
3. Every predicate names an artifact path, revision and digest; for a write unit the artifact lies inside its write scope.
4. Resolve missing dependencies, cycles and scope conflicts before assignment. A shared owner identity does not permit concurrent conflicting writes, and a dependency never makes two units writers of one scope: a dependency orders writes to separate files only.
5. A unit stays pending until all named evidence is supplied as passed and its dependencies are complete. Evidence must match its requirement, predicate, owner and exact artifact revision. A required review names a reviewer other than the author. After a material change, replace stale evidence and revalidate. The declaration is checked by the plan skill's checklist and `legion task`; it is caller-supplied assertion data, never proof.

## Acceptance and authority

Name the actual acceptance surface, including the requested platform, mode, install or user-facing readback. Shared compilation, input injection, worker silence or a relayed message is proxy evidence only. A relay carries facts or results; it never grants user authority or widens scope. Re-check authority against the current user request or governing contract before acting. Root integration verifies each group as it lands, and acceptance on the requested surface at the end; worker prose is evidence, never completion. Never rely on unseen chat.

## Blockers do not stop unrelated work

Gate only the affected operations and their actual dependents. Coding continues while admitted builds queue or run; build admission governs build launch. A failed precondition, failed check or host permission denial stops only its dependents: continue unrelated authorized work, preserve the checks and decisions already made, and verify the exact artifact.

## Recovery

For a failure: re-read the exact error, rediscover the live path or configuration, rerun the smallest deterministic reproduction, apply the smallest in-scope correction, then retry only when safe and bounded. A worker may return `TRUE_BLOCKER` only when the requested outcome cannot advance because of an external or non-inferable blocker, every applicable recovery ran and safe work is finished. The return names the failed action, the raw error, the evidence, the preserved state, the one missing input and the exact resume action. `PARTIAL`, `NEEDS_CONTEXT` and a vague `BLOCKED` are not completion statuses.

## Worker return

A return that says done without the evidence its handoff asked for is not done: treat it as a handoff for continued work, re-read the changed paths yourself, and record the gap.

```text
finished: <requested work completed>
remaining: <acceptance items still open>
blocker: <none or exact bounded blocker>
evidence: <outputs or artifact paths>
commands: <actions run or none>
next: <root integration or reassignment action>
```

An incomplete result is a handoff for continued work, not delivery. The root agent verifies actual changed paths against ownership, integrates, then runs `legion verify` for that group before the next group starts and before claiming completion.

## Experiments and lifecycle runs

Only for an experiment, selection, correction or lifecycle run: freeze state A and B, the decision metrics, provider, dataset, mode, admission, pass rule, exclusions, workload, job ceiling and value rule. Use one canonical trace before batch work and ordered survivor stages with each fixture assigned once, and reconcile actual launches against the ceiling. Treat old progress, outputs, labels, paths and producer claims as evidence only; current authority decides. Reject incompatible runs, reset stale producers, and stop and re-derive globally after a correction. Remove inherited clauses with no decision effect, reject invented ground truth or unrelated metrics, admit downstream fixtures only after their stage, and treat runtime loadability as runnability, not behavioral qualification. Use a provider only with a named acceptance metric. Offline logical work has no physical sleep. A full comparison needs explicit authority.

## Durable contract path

Only when the user asks for a contract or a locked-domain rule applies: use the repository's governing packet schema, validator, receipts and review, keep exact ownership, dependency order, worker boundary, bounded recovery and acceptance evidence, and rerun the governing validation and review after any packet edit. Do not add these artifacts to ambient work.
