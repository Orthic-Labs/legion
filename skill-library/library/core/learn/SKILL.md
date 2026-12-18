---
name: learn
description: Turn a lesson or recurring agent failure into structure (test, type, lint rule, config); a gotchas.md entry only last.
argument-hint: "[what went wrong or was slow]"
metadata:
  legion:
    domain: core
    tier: always
    triggers: [lesson, gotcha, we hit this again, record this]
    version: 1.0.1
    effects: [source-read, repository-write, process-exec]
    host_requirements: []
    phone_capable: false
---
# learn: compound the lesson

1. Name the lesson (from `$ARGUMENTS` or this session): what was wrong or slow, and its root cause in one line. Separate the observed symptom from the inferred cause; promote a cause only with evidence another agent can inspect.
2. Encode it at the highest level that works, in this order:
   a. **Code**: a regression test, a type that makes the bad state unrepresentable, an assertion at the boundary.
   b. **Tooling**: a lint rule, pre-commit check or repository script that does the repeated work. Route by kind: a mechanical miss (a tool could detect it) gets a deterministic check, never a reminder; a judgment miss gets a falsifiable reviewer rule.
   c. **Legion config** (`.legion/config.json`): verify commands, `edits.protect` and `edits.note` patterns, `gate.protected_branches`, squeeze exemptions. Editing it asks the user, because it configures the gates that check you.
   d. **Docs**, only if nothing above fits: `docs/solutions/<slug>.md` (Symptom, Cause, Fix, How to detect; at most 20 lines). One line in the agent rules file only if it applies to every session, since that file costs tokens on every turn.
   e. **`gotchas.md`** last, for a user-confirmed recurring failure; the eligibility tests, entry fields and result contract are in `references/gotchas.md`.
3. Prove a check: it fails on the revision that had the failure and passes on the fix. Where that cannot be shown, say the lesson is unproven.
4. Show the diff and commit as `chore(learn): <lesson>`.

For a reviewer miss that keeps recurring, record it as an **invariant / flag / safe path** triple: the invariant the code must keep, the place a change can break it, and the safe path that keeps it. Encode it per step 2, preferably as a test or type. Examples:
- Invariant: a cached value is dropped when its record changes. Flag: the delete handler, which skips the invalidation the write path does. Safe path: one invalidate call shared by write and delete.
- Invariant: every write is permission-checked. Flag: the batch endpoint, which reuses the handler but not its check. Safe path: batch items go through the same authorize function.
- Invariant: a retry never duplicates a write. Flag: a generic retry wrapper applied to writes. Safe path: retry reads only, or send an idempotency key with each write.

Never invent a root cause, occurrence, user confirmation or evidence reference. Record no secret values. A lesson is not a license to widen the current task's scope.
