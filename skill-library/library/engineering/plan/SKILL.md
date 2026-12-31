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

Start with `legion ctx`. Modes compose: **plan** (default), **task list**, and **preflight** or **automation** before a nontrivial command or recurring work (`references/modes.md`). Plans only; no implementation.

For every mode: settle required inputs, setup and decisions before the work that depends on them; mark conditional dependencies on the steps they can change; trace each output into its downstream input; put final checks after every step that feeds them. For code changes, Workorder queries Blueprint and freezes the execution graph after source and Gate verification. Dependencies come from consumed outputs, shared write ownership or required effect order; step order adds no permission gate. Independent ready work proceeds within capacity, budget, ownership and safety limits. Delegated workers are edit-only inside exact OWN/READ/FORBIDDEN scopes (`legion:build`); the integration owner alone verifies each group of slices as it lands, never once at the end.

## Plan mode

1. **Inputs**: `$ARGUMENTS` (spec or brief path, or a goal), else the latest `.legion/specs` or `.legion/briefs` file.
2. **Research**: search directly first (`rg`, `legion files`). Only when two direct searches did not answer a question, send 2 to 4 `legion:scout` subagents in ONE message, each with one narrow question.
3. Anything crossing a module boundary: apply the `legion:architect` checklist (caller first, types, depth, blast radius). Unresolved target design goes to Architect first.
4. **Write** `.legion/plans/<YYYY-MM-DD>-<slug>.md`: Context (at most 10 lines, path:line refs); Approach and rejected alternatives (one line each); **Slices**, vertical and independently verifiable, at most one commit each, as one table under a `## Slices` heading with the columns `id` (`S<n>`), `goal`, `files` (every file it writes), `needs` (files it reads that it does not write), `depends` (`START` or slice ids), `parallel` (`yes`/`no`), `verify` (one command, or `manual`), `criteria` (the task's criterion ids it proves) and `final` (`yes` on the closing check); under the table, each slice's proving test (an existing journey first) and acceptance check; **Assumptions** (reversible calls made instead of asking, and facts not yet checked, each with the check that would show it wrong: `references/modes.md`); blast radius (callers, data, config, migrations); out of scope; risks.
5. **Check the plan** before showing it. Run `legion guard plan check <file>` and fix every line it prints: it refuses a missing verify command, an unknown or cyclic dependency, parallel slices that write one file, a needed file that nothing earlier writes, a final check that does not wait for every slice, and a criterion no slice proves. `legion guard plan <file>` runs the same check, activates the plan and makes the stop gate check the diff against its file list; it needs an active task with acceptance criteria, and it refuses a slice that writes outside the task's scope. Then check what the command cannot: every slice ends in a checkable state; no slice touches more than about 5 files without reason; no new dependency, service, abstraction layer or config option without a named requirement (the minimize ladder, `references/modes.md`); no placeholder steps or incompatible interfaces.
6. Show the slice table and go on to `legion:build`; wait for approval only for an irreversible choice, a conflict with the request or a plan-only request.

## Task-list mode

Same-agent work: freeze the outcome, scope and a completion check, then give concise numbered actions, each with its dependency (`START` or a prior step), an observable check where useful and exact paths; start the first step when execution was requested. Keep the list in chat; no packet, receipt or ETA for ordinary work (`references/modes.md`).

Past about 50% context during research: write the plan from what you have and recommend `legion:handoff` before building.
