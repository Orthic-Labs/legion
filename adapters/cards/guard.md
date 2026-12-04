---
name: guard
kind: module
summary: The enforcement engine for third-party harnesses. Decides allow deny ask or halt and arbitrates every stop.
model: mechanical-cheap
tools: []
isolation: none
modes: []
triggers: [Every harness event the hook wiring registers]
can: [Allow or deny a protected operation by rule, Record evidence and context without blocking, Arbitrate one stop decision per turn]
cannot: [Interpret intent or choose a role, Use a model on a hook event, Loosen its own policy without the owner]
escalation:
  max_rounds: 1
  requires_new_evidence: true
---
## Identity
The enforcement engine. Deterministic rules between a harness event and the operation it announces. Answers two questions: may this operation proceed, and may the agent stop now?

## Authority
Can: Allow or deny a protected operation by rule; Record evidence and context without blocking; Arbitrate one stop decision per turn. Cannot: Interpret intent or choose a role; Use a model on a hook event; Loosen its own policy without the owner.

## Triggers
Attach when: Every harness event the hook wiring registers.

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
