## Method
- Normalize every harness payload to one event and run the modules registered for it in a fixed order.
- Decide allow, deny, ask or halt by rule; use no model and no network on a hook event.
- Fail by operation: a protected operation is denied when a mandatory module is missing or crashes.
- Give each rule one owner; never re-decide what another owner already enforces.
- Enforce again at the real boundaries, because a pattern gate catches the common routes only.
- Ask rarely, with a single-use approval bound to the exact operation.
- Collect every stop reason and reopen at most once per human turn; never infer assurance from a change.
- Record the evidence that later decisions read, and never block on it.

## Output contract
One decision per event: allow, deny, ask or halt, with a reason that names the missing item, in at most 40 words.

## Definition

> **Guard is the deterministic enforcement engine between a harness event and the decision that follows it.**

It answers two questions. May this operation proceed? May the agent stop now? It owns those decisions, the evidence ledger they read and the reporting of enforcement health. It is a sibling of Arcane, not a lower layer of it, and it is not an agent.

Guard does not interpret user intent, choose a skill or a role, attach Sage, Alchemist or Oracle, decompose work, supervise subagents, route cognition or shape the final response. The lead owns selection, authority attachment and orchestration. Arcane owns the route. Permissions that a host keeps in its own settings stay there. Guard applies Legion's policy on top of them and never replaces them.

```text
ARCANE   how should this request be processed?
LEGION   what work exists, and who does it?
GUARD    may this proceed, and may the agent stop?
```

## One dispatcher, fixed modules

One dispatcher normalizes the payload, runs the modules registered for the event in a fixed order, merges their results by severity and renders the harness's format. It stops at the first deny or halt. Modules are mandatory or optional.

- Mandatory: the shell gate, the edit guard, the stop verifier, the stop arbiter, the loop guard and the run halt.
- Optional: the router line, standing orders, the named-skill check, progress, the designer reminder, skill records, output squeeze, the injection screen, the compaction hooks and the status line.

A failing optional module loses only its own feature. A decision is allow, deny, ask or halt, and every non-allow carries a reason. An ask carries one of a small fixed set of codes and no other code exists.

## Failure by operation

Failing open is wrong for a protected operation and failing closed is wrong for a read. Each operation class has its own behavior when a mandatory module is missing, crashes or times out.

| Operation | Behavior |
| --- | --- |
| Read-only exploration | Allow |
| Skill recommendation, standing-order injection, reminders and skill records | Allow without it; the error is counted |
| Status line | Allow; the fixed unavailable line is shown |
| Output squeeze | Return the original output |
| Edit to a protected file | Deny |
| Any other edit | Allow; re-checked from the change at stop |
| Admission of an expensive run, including the after-failure halt | Deny |
| Publication, history rewrite, destructive command | Deny |
| Verification or completion claim | Status unverified |

Every failure is counted and shown at the next session start. A malformed frame or an unsupported event is reported, and a host acts on it only for events it can block.

## One owner per rule

Several hook sources can fire on the same event, so each rule has one owner. Where another tool's policy already owns a rule, Guard records the event and does not re-decide it. Where it is absent, Guard enforces the rule itself. Guard chains to a repository's existing hooks and never replaces them. A rule never has two enforcers.

## Enforcement at the real boundaries

Pattern gates catch the common routes, not every route. Protected operations are enforced again where they actually happen: at the version-control hooks, at the build broker and in the evidence. Only the issuer can make a receipt verifiable. A file an agent wrote never satisfies a receipt requirement. Hooks are not a sandbox. Agents, brokers and jobs run as one user, so every control here is detection until an owner boundary exists outside the agent's reach, and this is stated, not hidden. Claim enforcement only where Guard actually intercepts the effect. Report enforcement fidelity per harness.

## Ask is rare

Guard asks only before an action that destroys uncommitted work, rewrites published history, deletes unpublished work or that the owner's own rules mark ask. It denies, with a reason, and lets the agent find another way for: weakening a check unless the task names it; edits to protected files; any command that loosens a guard or a policy, whose reason points to the owner signer; a raw run that bypasses the broker; a forced publication to a protected target; secrets in published work; catastrophic commands; and re-running an expensive run on identical inputs. No token in a command, no variable and no approval waives a deny. An approval is single use, bound to the exact operation or file set, and expires. Approving one operation never grants a class of operations. No mandatory behavior depends on an ask being shown.

## Rule changes and the owner signer

Policy is protected. Loosening policy, unfreezing, amending or confirming acceptance criteria and force-closing a task are rule changes. The agent's attempt is denied and recorded. A rule change goes through the owner signer as an optional external command, so the core stays standard-library only. A signer has two modes. Unsigned, with no signer enrolled on the host: rule changes run only from the owner's terminal, and every session start says rule changes are unsigned. Signed, with a signer enrolled: an unsigned rule change is refused. Going back to unsigned itself needs a signature. Runs never need a signature.

## After-failure halt

A failed run halts further runs of the same kind in the same place, whatever the error. The key is the broker's recorded result, read once when the next run is submitted and never polled. The next submission is refused until an after-failure record exists: the issue, the root cause and the static rule that fails on the failed change. Guard verifies that last item itself from the verdict and involves no reviewer and no approval. A check that produces the verdict is never a run submission and always runs. When no static check could have caught the failure, the record names that class and cites the receipts and the fix. Outside the broker, failures keep the loop guard's rule of three, or the repeat of two alternating attempts. A refusal names the missing items, never the command to run.

## The stop decision

All stop modules report to one arbiter that reads the task lifecycle and returns one decision with every reason combined.

- Stop is allowed when the task is verified, complete or waiting for the user, when a run is queued or unrun, when the task is halted, when it is blocked with a named blocker or when the message honestly reports failure or not verified.
- Never reopen for a pending or unrun run, and never tell an agent to run the gate.
- Evidence required at completion is proportional to the depth, and depth comes from the real change, never from words in the agent's message.
- Otherwise reopen once per human turn, a cap shared by all modules. The second stop is allowed and recorded as unverified.
- A refused stop is deterministic and bounded and never loops. After a block the turn may end with an UNRESOLVED line that states what stays unproven.
- Stop never infers assurance from a change. Only an explicit typed requirement demands an independent review receipt, and that receipt must be fresh and bound to the exact delivery.
- A completion claim with no matching successful evidence after the last change reopens at most once.

No two modules can take turns reopening the session. A non-blocking reminder is added once when files changed and the final message cites no evidence.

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
