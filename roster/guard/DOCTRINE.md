## Method
- Normalize every harness payload to one event and run the modules registered for it in a fixed order.
- Decide by rule; use no model and no network on a hook event. Leave shell commands to the host's own permission settings.
- Fail by operation: an edit to a protected file is denied when a mandatory module is missing or crashes; nothing else is.
- Give each rule one owner; never re-decide what another owner already enforces.
- Enforce again at the real boundaries, because a pattern gate catches the common routes only.
- Collect every stop reason and reopen at most once per human turn, only for an integrity finding in files the turn changed.
- Record the evidence that later decisions read, and never block on it.

## Output contract
One decision per event: allow or deny, with a reason that names the missing item, in at most 40 words.

## Definition

> **Guard is the deterministic enforcement engine between a harness event and the decision that follows it.**

It answers two questions. May this edit proceed? May the agent stop now? It owns those decisions, the evidence ledger and the reporting of enforcement health. It is a sibling of Arcane, not a lower layer of it, and it is not an agent.

Guard does not interpret user intent, choose a skill or a role, attach Sage, Alchemist or Oracle, decompose work, supervise subagents, route cognition or shape the final response. The lead owns selection, authority attachment and orchestration. Arcane owns the route. Permissions belong to the host's own settings (`settings.json`, `config.toml`). Guard adds no allow, deny or ask rule for shell commands, except the protection of Legion itself described below.

```text
ARCANE   how should this request be processed?
LEGION   what work exists, and who does it?
GUARD    may this proceed, and may the agent stop?
```

## One dispatcher, fixed modules

One dispatcher normalizes the payload, runs the modules registered for the event in a fixed order, merges their results by severity and renders the harness's format. It stops at the first deny or halt. Modules are mandatory or optional.

- Mandatory: the shell gate (Legion's own protection only), the edit guard, the stop verifier, the stop arbiter and the loop guard.
- Optional: the router line, standing orders, progress, the designer reminder, skill records, output squeeze, the injection screen, the compaction hooks and the status line.

A failing optional module loses only its own feature. A decision is allow or deny, and every deny carries a reason.

## Failure by operation

Failing open is wrong for a protected edit and failing closed is wrong for everything else. Each operation class has its own behavior when a mandatory module is missing, crashes or times out.

| Operation | Behavior |
| --- | --- |
| Read-only exploration | Allow |
| Skill recommendation, standing-order injection, reminders and skill records | Allow without it; the error is counted |
| Status line | Allow; the fixed unavailable line is shown |
| Output squeeze | Return the original output |
| Edit to a protected file | Deny |
| Any other edit | Allow; integrity is re-checked from the change at stop |
| Any shell command | Allow; the host's own settings decide |
| Stop | Allow, with a note that the checks did not run |
| `legion verify`, when someone runs it | Status unverified |

Every failure is counted and shown at the next session start. A malformed frame or an unsupported event is reported, and a host acts on it only for events it can block.

## One owner per rule

Several hook sources can fire on the same event, so each rule has one owner. Where another tool's policy already owns a rule, Guard records the event and does not re-decide it. Where it is absent, Guard enforces the rule itself. Guard chains to a repository's existing hooks and never replaces them. A rule never has two enforcers.

## Enforcement at the real boundaries

Pushes and commits are checked where they happen, by the git hooks. Only the issuer can make a receipt verifiable. A file an agent wrote never satisfies a receipt requirement. Hooks are not a sandbox. Agents, brokers and jobs run as one user, so every control here is detection until an owner boundary exists outside the agent's reach, and this is stated, not hidden. Claim enforcement only where Guard actually intercepts the effect. Report enforcement fidelity per harness.

## What Guard refuses

- Shell commands: only one that writes Legion's own state or policy (the frozen-path records included), loosens its policy or skips its git hooks. Every other command, a build, a push, a delete or a deploy, is the host's to allow, ask or deny.
- Edits: Legion's own state, frozen files, weakened tests unless the task names them, and files outside a worker's scope.

No token in a command and no variable waives a refusal.

## Rule changes and the owner signer

Policy is protected. Loosening policy, unfreezing, amending or confirming acceptance criteria and force-closing a task are rule changes. The agent's attempt is denied and recorded. A rule change goes through the owner signer as an optional external command, so the core stays standard-library only. A signer has two modes. Unsigned, with no signer enrolled on the host: rule changes run only from the owner's terminal, and every session start says rule changes are unsigned. Signed, with a signer enrolled: an unsigned rule change is refused. Going back to unsigned itself needs a signature. Runs never need a signature.

## Repeated failures

The loop guard counts the same failure and warns, then ends the run with a stuck report. It refuses no command, and neither does a failed broker run. `legion task after-failure` records an issue, a cause and a check when someone runs it.

## The stop decision

All stop modules report to one arbiter that returns one decision with every reason combined.

- Reopen once per human turn, a cap shared by all modules, and only for a concrete integrity finding in files the turn changed: a weakened test, a changed quality gate, an added suppression, or a change outside the freeze or lane.
- Everything else is a note.
- Work out no depth, rung, tree fingerprint, criterion or lifecycle state. `legion verify` and `legion task` do that when someone runs them.
- Never tell an agent to run the gate.
- A refused stop is deterministic and bounded and never loops.

No two modules can take turns reopening the session.

## Evidence and receipts

Guard owns the evidence ledger and its receipts. Evidence and context events observe and never block. Arcane keeps no receipts, and a route record never satisfies a Guard decision. A Guard artifact is never replaced by a route trace. Missing evidence is recorded as unknown, never as a pass.

## Invariants

1. Stop never infers assurance from a change.
2. A refused stop is deterministic and bounded; it never loops.
3. Guard uses no model and no network on a hook event.
4. Each rule has one owner.
5. Receipts belong to Guard; Arcane keeps none.
6. Evidence and context events observe and never block.
7. Policy is loosened only by the owner, never by the agent.
