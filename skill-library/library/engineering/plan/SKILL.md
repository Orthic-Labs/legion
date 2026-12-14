---
name: plan
description: Turn a spec or goal into a phased plan of small vertical slices, each with a test-first step; also task lists and run preflights.
argument-hint: "[spec/brief path or goal]"
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [plan, task list, implementation plan, preflight]
    roles: [scout, sage]
    version: 1.0.1
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [lg-ctx, lg-guard, lg-task, lg-files]
    phone_capable: false
---
# plan: research, then plan, context kept small

Start with `lg-ctx`. Modes compose: **plan** (default), **task list**, and **preflight** or **automation** before a nontrivial command or recurring work (`references/modes.md`). Plans only; no implementation.

For every mode: settle required inputs, setup and decisions before the work that depends on them; mark conditional dependencies on the steps they can change; trace each output into its downstream input; put final checks after every step that feeds them. Dependencies come from consumed outputs, shared write ownership or required effect order; step order adds no permission gate. Independent ready work proceeds within capacity, budget, ownership and safety limits. Delegated workers are edit-only inside exact OWN/READ/FORBIDDEN scopes (`legion:build`); the integration owner alone verifies each group of slices as it lands, never once at the end.

## Plan mode

1. **Inputs**: `$ARGUMENTS` (spec or brief path, or a goal), else the latest `.legion/specs` or `.legion/briefs` file.
2. **Research**: search directly first (`rg`, `lg-files`). Only when two direct searches did not answer a question, send 2 to 4 `legion:scout` subagents in ONE message, each with one narrow question.
3. Anything crossing a module boundary: apply the `legion:architect` checklist (caller first, types, depth, blast radius). Unresolved target design goes to Architect first.
4. **Write** `.legion/plans/<YYYY-MM-DD>-<slug>.md`: Context (at most 10 lines, path:line refs); Approach and rejected alternatives (one line each); **Slices**, vertical and independently verifiable, each with an `S<n>` id, at most one commit, goal, files, the test that proves it (an existing journey first), acceptance check, verify command, depends-on and `parallel: yes/no`; **Assumptions** (reversible calls made instead of asking, and facts not yet checked, each with the check that would show it wrong: `references/modes.md`); blast radius (callers, data, config, migrations); out of scope; risks.
5. **Check the plan** before showing it: every slice ends in a checkable state; dependencies are explicit and acyclic; slices that can run together share no file; every acceptance criterion maps to a slice; every file a slice touches is named (`lg-guard plan <file>` makes the stop gate check the diff against this list); no slice touches more than about 5 files without reason; no new dependency, service, abstraction layer or config option without a named requirement (the minimize ladder, `references/modes.md`); no placeholder steps or incompatible interfaces.
6. Show the slice table and go on to `legion:build`; wait for approval only for an irreversible choice, a conflict with the request or a plan-only request.

## Task-list mode

Same-agent work: freeze the outcome, scope and a completion check, then give concise numbered actions, each with its dependency (`START` or a prior step), an observable check where useful and exact paths; start the first step when execution was requested. Keep the list in chat; no packet, receipt or ETA for ordinary work (`references/modes.md`).

Past about 50% context during research: write the plan from what you have and recommend `legion:handoff` before building.
