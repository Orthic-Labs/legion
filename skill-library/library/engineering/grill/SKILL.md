---
name: grill
description: Ask only blocking questions until a vague or high-stakes request is unambiguous, then write a one-page brief.
argument-hint: "[topic]"
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [vague request, product-level work, high stakes]
    version: 1.0.1
    effects: [source-read, artifact-write, process-exec]
    host_requirements: [legion ctx]
    phone_capable: false
---
# grill: alignment before any plan

Goal: a brief a planner can execute without asking anything else.

1. Get facts cheaply: `legion ctx`. For questions about existing code, search directly; send a `legion:scout` only after two direct searches failed.
2. Ask only **blocking** questions: ones whose answer cannot be undone later or that resolve a contradiction. Decide anything reversible yourself and list it under Assumptions in the brief. Never ask what the codebase already answers. Ask independent blocking questions together in one message, at most four, each with your recommended answer and a one-line reason so the user can reply "ok"; a question whose answer changes the next one goes alone. An answer that conflicts with a recorded decision (an ADR, the rules file, a contract) is shown beside that record, and the user chooses. Prefer options over open questions. In this order, skipping what is already clear: the problem and who has it, observable success, what we will NOT do, constraints (performance, compatibility, deadline), the riskiest unknown, how we will verify it.
3. Once, challenge the premise: is there a smaller version that delivers most of the value?
4. Stop when every branch is resolved, the user says enough, or after about 8 questions.
5. Write `.legion/briefs/<slug>.md` (at most one page): Problem, Users, Success criteria (testable), Non-goals, Constraints, Decisions (question to answer), Terms (each domain word with its meaning in this codebase, from the code or the rules), Assumptions (the reversible calls you made), Open risks.

Without subagents in this host, do any delegated step yourself with the same limits: narrow reads, findings in at most 250 words.

Next: `legion:spec` (issue-ready spec) or `legion:plan`.
