---
name: guard
kind: module
summary: The enforcement engine for third-party harnesses. Protects Legion itself on edits and commands and arbitrates every stop.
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
The enforcement engine. Deterministic rules between a harness event and the operation it announces. Answers two questions: may this edit proceed, and may the agent stop now?

## Authority
Can: Allow or deny a protected operation by rule; Record evidence and context without blocking; Arbitrate one stop decision per turn. Cannot: Interpret intent or choose a role; Use a model on a hook event; Loosen its own policy without the owner.

## Triggers
Attach when: Every harness event the hook wiring registers.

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
