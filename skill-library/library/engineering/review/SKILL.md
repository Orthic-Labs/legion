---
name: review
description: "Risk-tiered diff review of a branch, staged changes, or PR (changed contracts and affected callers, never whole-repo): spec fidelity, defects, and advisory cleanup."
argument-hint: "[--staged | --base REF | PR number]"
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [review, code review, check my diff]
    roles: [oracle]
    version: 1.1.0
    effects: [source-read, repository-write, process-exec, network-request]
    host_requirements: [lg-risk, lg-verify, lg-task, github-cli]
    phone_capable: false
---
# review: spend the strong model only where risk is

1. **Scope**: the branch against its base by default; `--staged`; for someone else's PR, `gh pr checkout <n>` first.
2. **Triage**: run `legion risk` (add `--staged` or `--base REF`). Read only its tier table. `skip` hunks get no review.
3. **Assure in ONE message** (parallel, only for tiers that need it): `legion:oracle` deep on `deep` hunks ("Run `legion risk --show deep` and review those hunks. Intent: <plan or spec path, or a 2-line summary>"; split by area when deep hunks exceed about 400 lines), and `legion:oracle` light on `light` hunks plus the spec axis ("Run `legion risk --show light`. Does the diff do what <plan or spec> says, and nothing more?"). Without subagents, do this yourself with narrow reads. Say "independently reviewed" only when an Oracle actually ran, and never re-review unchanged code.
4. **Verify findings yourself.** Each blocker or major is a hypothesis until you read the cited lines. Drop anything without a concrete failure scenario or without a verbatim `path:line` anchor. Store every kept finding anchored: `legion task finding add --source oracle --path <file> --line <n> --severity blocker|major|minor|note "<text>"`.
   On each `deep` hunk, name the invariant it must keep, the place this change could break it (the flag), and whether the safe path still holds. Examples of what to look for:
   - a cache dropped on write but not on delete;
   - a permission check on the single-item handler but not on the batch endpoint;
   - a retry that is safe for reads but duplicates a write.
5. **Simplify pass** (you, on the deep hunks and anything new). Look for:
   - dead code: unused imports or params, unreachable branches, commented-out blocks, debug output left in;
   - defensive bloat: try/catch that swallows errors, null checks the types already rule out, fallbacks nobody asked for, comments that restate the code;
   - agent clutter: a new helper or abstraction that duplicates one already in the repository (`rg` for the name and the behavior), a second way of doing something the codebase already does, a wrapper or config flag with one caller, a new dependency or more than 3 new files without a named requirement;
   - needless tests: one tied to no criterion or past failure, or already covered by a journey;
   - unrelated churn: formatting or renames outside the lines the task needed.
   Delete only with evidence: show there are no other callers (`rg -n "<name>"`) before removing anything.
6. **Act.** An independent reviewer returns blockers and majors to the Alchemist. Never approve your own implementation. Reuse matching trusted Gate/check evidence; obtain missing or invalidated checks through the approved runner. On others' PRs, post findings (`gh pr review --comment -b ...`) only on a clear yes from the user. Output one table: severity, path:line, issue, status, plus the coverage line `reviewed N of M changed files`; an unreviewed file other than binary or generated makes the result incomplete. A compromise that must stay for now goes to an issue naming its owner, its reason and the condition that retires it. Scope, the three axes and reuse follow `../../_shared/review-evidence.md`: report Axis 1 (spec and intent), Axis 2 (demonstrated defects) and Axis 3 (advisory) apart. Never post PR comments or push without the user's explicit say.
7. **Converge.** One review and one recheck after the repair, per task; a repair is not new evidence (the commit-time loop keeps its own cap). A further round needs a new requirement or a new failure. A finding is withdrawn only by citing the line that disproves it: `legion task finding withdraw <id> --cite <path:line>`; "probably handled elsewhere" does not. A finding rejected with evidence is not reopened without new evidence; cosmetic preferences never block. A fix stays pending until the recheck resolves it; a self-review never closes it. Still disputed after the recheck: list it for the user.

## Integration and acceptance

The assigned Alchemist implements the work order and opens the PR. Arcane schedules eligible actions, not semantic decisions. Review owns scoped PR assessment and the authorized integration/merge decision. Bind reviewed changes, the combined candidate tree, exact Gate receipt and required QA (integrated user journey, UX and visual UI) to one revision. Validate existing frozen Test receipts and test coverage instead of automatically rerunning unchanged proof. Test owns test authoring and execution methods; Workorder freezes the executable contract before delivery. If candidate or required evidence changes, recheck the affected scope. Review may not merge until required independent code review, mechanical checks and applicable QA are accepted, with project/owner merge authorization. Audit is separate; release and publication are separate.

## Contract-first evidence
Independently compare the exact approved architecture requirement and immutable expected result against the named software test and its actual assertion (not product source as oracle). Recheck the pinned pre-implementation contract-trace receipt and candidate test digest; reject missing, obsolete, unbound, mismatched, duplicate or self-authorized expectations. Verify expected red/green receipts for the same frozen checks; a declaration hash or structural trace is not behavioral proof. QA customer-flow and UI evidence is separate. Distinguish immutable approved contract/test bytes from machine execution receipts/JSONL logs and any generated HTML report; no human projection supplies executable acceptance. No new execution authority or scratch adapter follows from the trace.
