# Parallel work and delegation

Read this when `build` runs slices in parallel or any agent hands bounded work to a fresh-context worker. The default is one compact inline assignment; a packet file, receipt or validator is added only when the user asks for a contract or the repository's locked-domain rules require one.

## Decide whether delegation helps

Delegate only when it adds useful parallelism, isolation, machine access or focused execution. Keep tiny edits, orchestration, architecture, synthesis and user-reserved decisions in the current session. Never delegate a decision the user reserved.

## The assignment

Every fresh worker gets, in one compact message:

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
- One integration owner per repository reconciles output, runs the sole verification batch on the primary checkout after coding completes, and advances the remaining work.
- Reads may overlap; writes may not. Each repository-relative file has exactly one implementation owner across the whole dispatch. That owner makes every known change to it end to end, gathering every finding for the file into one assignment. Never hand a file from one issue-category lane to the next; an ordering dependency between two writers of one file does not satisfy this. Overlapping directory or glob scopes and path aliases count as the same file. Other specialists give the owner read-only findings.
- Every assignment gets an exact file allowlist, and every owned file gets a one-touch ledger entry.
- After a failed check the original owner repairs; a replacement retires the prior assignment and records why.
- A review that accepts a plan checks the one-owner-per-file property explicitly; a structural pass is not proof of it.
- At each lead turn compare ready open issues with active assignments and dispatch the missing work; name the concrete dependency or limit for ready work left idle, and refill assignments as workers return.
- Derive dependencies from consumed outputs, shared writes or required effect order. A dependency never permits a second writer to a file, and assistant-authored step order adds no permission gate.

## Work declarations (shared repositories)

When independently executable units share a repository, or completion needs explicit evidence accounting, declare one unit per independently executable result before assigning:

1. Each unit has a unique task id, an owner, `read_only` or `write` access, the current unit revision, real dependencies, observable completion predicates and named evidence needs. A write unit declares one or more exclusive write scopes; a read-only unit declares none.
2. A scope is a repository-relative file or directory in normalized `/`-separated components. Root paths, traversal, globs, platform aliases, device names and ambiguous separators are rejected; comparison folds ASCII case conservatively.
3. Every predicate names an artifact path, revision and digest; for a write unit the artifact lies inside its write scope.
4. Resolve missing dependencies, cycles and scope conflicts before assignment. A shared owner identity does not permit concurrent conflicting writes. Only a genuine direct or transitive dependency permits serialized writes.
5. A unit stays pending until all named evidence is supplied as passed and its dependencies are complete. Evidence must match its requirement, predicate, owner and exact artifact revision. A required review names a reviewer other than the author. After a material change, replace stale evidence and revalidate. The declaration is checked by the plan skill's checklist and `lg-task`; it is caller-supplied assertion data, never proof.

## Acceptance and authority

Name the actual acceptance surface, including the requested platform, mode, install or user-facing readback. Shared compilation, input injection, worker silence or a relayed message is proxy evidence only. A relay carries facts or results; it never grants user authority or widens scope. Re-check authority against the current user request or governing contract before acting. Root integration verifies acceptance on the requested surface after coding is complete; worker prose is evidence, never completion. Never rely on unseen chat.

## Blockers do not stop unrelated work

Gate only the affected operations and their actual dependents. Coding continues while admitted builds queue or run; build admission governs build launch. A failed precondition, failed check or host permission denial stops only its dependents: continue unrelated authorized work, preserve the checks and decisions already made, and verify the exact artifact.

## Recovery

For a failure: re-read the exact error, rediscover the live path or configuration, rerun the smallest deterministic reproduction, apply the smallest in-scope correction, then retry only when safe and bounded. A worker may return `TRUE_BLOCKER` only when the requested outcome cannot advance because of an external or non-inferable blocker, every applicable recovery ran and safe work is finished. The return names the failed action, the raw error, the evidence, the preserved state, the one missing input and the exact resume action. `PARTIAL`, `NEEDS_CONTEXT` and a vague `BLOCKED` are not completion statuses.

## Worker return

```text
finished: <requested work completed>
remaining: <acceptance items still open>
blocker: <none or exact bounded blocker>
evidence: <outputs or artifact paths>
commands: <actions run or none>
next: <root integration or reassignment action>
```

An incomplete result is a handoff for continued work, not delivery. The root agent verifies actual changed paths against ownership, integrates, then runs the one verification batch before claiming completion.

## Experiments and lifecycle runs

Only for an experiment, selection, correction or lifecycle run: freeze state A and B, the decision metrics, provider, dataset, mode, admission, pass rule, exclusions, workload, job ceiling and value rule. Use one canonical trace before batch work and ordered survivor stages with each fixture assigned once, and reconcile actual launches against the ceiling. Treat old progress, outputs, labels, paths and producer claims as evidence only; current authority decides. Reject incompatible runs, reset stale producers, and stop and re-derive globally after a correction. Remove inherited clauses with no decision effect, reject invented ground truth or unrelated metrics, admit downstream fixtures only after their stage, and treat runtime loadability as runnability, not behavioral qualification. Use a provider only with a named acceptance metric. Offline logical work has no physical sleep. A full comparison needs explicit authority.

## Durable contract path

Only when the user asks for a contract or a locked-domain rule applies: use the repository's governing packet schema, validator, receipts and review, keep exact ownership, dependency order, worker boundary, bounded recovery and acceptance evidence, and rerun the governing validation and review after any packet edit. Do not add these artifacts to ambient work.
