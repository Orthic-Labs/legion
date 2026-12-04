# Plan modes in detail

`plan` absorbs the retired tasklist skill. This file holds the modes the short skill only names.

## Task-list mode

Use for ordinary same-agent work. Freeze the requested outcome, scope, constraints and a useful completion check, then give concise numbered actions. Each action names its dependency (`START` or a prior step) and an observable check when useful. Include exact paths when known and parallelize independent work. Start the first step when execution was requested. When work is delegated, workers edit only inside exact allowlists and the integration owner runs the sole check batch on the primary checkout after coding is complete. Keep the list in chat unless persistence or a reusable record was requested. Ordinary work needs no packet, receipt, adversarial review, timing formula, line-rate estimate or invented ETA; explicit contract or locked-domain work follows the durable record below.

## Implementation-plan mode

For a plan from a spec or requirements: state the goal and the acceptance checks, map exact files to their responsibilities, then write small tasks that can be checked independently. Name real dependencies, project-native checks and expected outcomes. Avoid file ownership overlap unless an explicit integration task owns it. Assign checks to the root integration owner only, after all coding is complete. Do not save a plan unless a durable artifact was requested. Self-review it against the source for coverage, missing paths, placeholder steps, incompatible interfaces and checks that do not prove the stated behavior. Route materially unresolved target design to `legion:architect` before treating the plan as settled.

## Minimize ladder

Before any new code, dependency or file, test the rungs in order and take the first that reaches the goal safely, with a concrete reason for rejecting each earlier rung: `NOT_BUILD`, `REUSE`, `STDLIB`, `NATIVE`, `INSTALLED_DEP`, `ONE_LINE`, `MIN_CUSTOM`. Delete work that cannot change the current decision or advance the goal. Preserve understanding, trust boundaries, security, data-loss prevention, accessibility, hardware calibration and explicit user scope. Declare every new file and dependency in the plan before editing; undeclared scope is a flagged finding at stop. A material correction invalidates the decisions after it: re-derive from the latest user intent. Never present structural completeness as semantic correctness.

## Execution-preflight mode

Use before running or handing over a nontrivial command, script, batch job, runner or pipeline: anything scaled, long-running, remote, resource-intensive, paid, destructive, production-touching, or described as "smoke it". Skip it for a trivial read or a known-safe one-line local action. Inspect the exact intended environment and command path first:

1. **Inputs and environment.** Verify interpreter and tool versions, required dependencies, input existence and shape, output-directory writability, free space, GPU or remote reachability, and required secret presence without revealing values. Look for an existing lock, process or progress state before starting a competing run.
2. **Exact-path smoke.** Run the same entrypoint, working directory, environment and flags on a bounded sample, usually 2 to 5 items chosen to exercise boundaries. Show a real output example and check its content (schema, count, expected value), not mere process success. For destructive or production effects use a dry run, sandbox, test data or a bounded safe canary; never damage live data as a smoke test.
3. **Effects and cost.** State the files read, written and deleted, the network, services, accounts and datastores touched, and the expected spend. Paid or resource-heavy work needs an enforceable hard cap or bounded limit before the run. Keep secrets out of arguments and logs.
4. **Recovery and bounds.** Set a timeout or wall-clock bound and a visible progress heartbeat for long work. For interrupted work explain checkpoint and resume; make retries idempotent or say how duplicate effects are prevented; write outputs atomically where partial files could be mistaken for results; distinguish retryable failures from fatal input, auth, schema or code failures.
5. **Efficiency.** Check for avoidable duplicated work, safe overlap and bounded concurrency when scale makes them relevant. Explain deliberate limits; add no optimization ceremony to a trivial command.

For delegated source changes workers never run verification commands. Do not smoke, build, test, generate, install or otherwise check a worker's edit before coding is complete; the integration owner performs one verification batch on the primary checkout after all coding ends. If a required check cannot be performed, name the missing evidence and withhold claims for the affected execution; gate only the affected operations and their actual dependents, and continue unrelated authorized work. Build admission still governs build launch, and final checks verify their exact artifact. State only the gates relevant to the run's risk and scale.

## Automation mode

Use when wiring recurring or event-driven work. First identify the trigger, target, owner, steps and dependencies, command or pipeline, expected output, failure visibility, lifecycle evidence and the rollback or disable path. Inspect the existing scheduler, hook and pipeline owners and reuse their supported interfaces; do not invent a daemon, scheduler, CLI or state store. Before changing hook or automation configuration, read its current status through the owning status interface. Record the exact target, event or trigger, command, expected lifecycle evidence (including failure and skip state) and the rollback action. Smoke the supported path with a safe bounded input before enabling a recurring or broad effect, and apply the preflight checks to the commands the automation will run. If no supported owner or tool is available, return a concrete design or manual procedure and say that wiring was not performed.

## Durable record

Only for an explicit contract or a locked-domain or effect requirement; ordinary plans stay inline.

1. Freeze the current authority, scope, exclusions, target state, integration owner and acceptance proof. Reuse a governing route only when that contract requires it; never create a second route for an ordinary plan.
2. Create the contract-required tasklist, packet and receipt files. Each task names its exact path allowlist, action, real dependency, lane when useful, observable done check, evidence path and bounded recovery when needed. Every planned changed file belongs to exactly one task.
3. Follow the governing contract's validator, receipt and review requirements, and revalidate after any packet or scope change. Do not add Oracle ceremony to an ambient inline plan merely because work is delegated.
4. On changed user intent, stop the affected work and rederive the durable record from current authority before resuming. Prior outputs stay evidence only.

The historical tasklist validator and its legacy Markdown packet format are retired; typed packets follow the repository's own validator.
