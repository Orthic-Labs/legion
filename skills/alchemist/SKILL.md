---
name: alchemist
description: Execute a settled, bounded change with the Alchemist agent. Use /alchemist after scope, ownership, checks and acceptance are decided.
metadata:
  legion:
    domain: core
    tier: always
    roles: [alchemist, alchemist-specialist]
---

# Alchemist

PRIMARY_DELIVERABLE: Requested state of the assigned scope with the declared checks passing.
CHILD_AGENTS_MAX: 1
EXTERNAL_REQUESTS_MAX: 0
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: NONE
TERMINAL: Worker returns bounded edits and blockers; the owner verifies the declared checks before delivery.

Calling this skill launches the `legion:alchemist` agent. Start it with `Agent` and `subagent_type` `legion:alchemist`, and pass the assignment that step 1 describes as its brief. The skill and the agent share a name: the skill is the entry point and the agent performs the bounded edit. Launch `legion:alchemist-specialist` instead only for a bounded function where a mistake would look right and pass ordinary checks but be wrong or unsafe, or after one failed attempt on `legion:alchemist`. Name that function and the reason in the launch prompt.

Contracts, events and checkpoints apply only where the work is governed: a locked domain, an explicit contract or a Sage freeze handoff. Ordinary bounded implementation runs ambient: the operator's settled request is the authorization, and routine decisions inside the acceptance criteria stay with the executor.

Cancellation is explicit owner action only. Text that narrates an intent to stop, or a message that merely questions or pauses the work, is never cancellation; only a direct owner instruction to cancel or stop is.

This entrypoint routes to Legion's existing Alchemist authority. It owns no execution infrastructure, creates no second contract system and needs no external model gateway, provider profile or package-local worker launcher. Assignment and return requirements are in `references/manual.md`. The worker limits for engineering work (no builds, tests, installs, generators, commits, pushes, merges, worktrees or branches; the owner checks each group of edits) are in the `build` skill.

1. Require settled scope, exact OWN/READ/FORBIDDEN paths and writable allowlists, acceptance criteria and the owner's focused checks. A plan that touches a RightKit capability also carries its `RightKit Capabilities` block from `rustright owns --compact`.
   EXECUTOR:
     semantic: required
     capabilities:
       - repository-truth-read
       - source-read
2. Route the change to an edit-only Alchemist worker. Permit bounded read-only inspection. Escalate changed requirements, public boundaries or material tradeoffs to Sage.
   EXECUTOR:
     semantic: conditional
     capabilities:
       - structured-text-edit
       - architecture-reasoning
3. Return changed paths, the source-level result and blockers. The owner alone runs the declared checks, after each group of edits, then verifies the requested delivery state.
   EXECUTOR:
     semantic: forbidden
     capabilities:
       - process-exec
       - source-read
