# Commit: review, delivery and the bounded review loop

`commit` is the pre-commit safety net: the lenses a whole-repository audit runs, scoped to the diff that is changing, repaired autonomously, so broken or over-engineered code never lands. It uses the packaged lenses (`correctness`, `security`, `minimize`, `ai-slop`, `schema` and the rest); no external reviewer binary is required. It absorbs the retired delivery skill, so its second half covers delivery states.

Bounds: at most 8 child agents; at most 4 outward requests, namely `git fetch` and `git push` to the verified origin and two read-only GitHub API reads (rulesets and branch protection), the reads only when the host provides GitHub access; the run adds no tasks. It may call `legion:architect` and `legion:learn`; it never dispatches a whole-repository audit. The diff contract it shares with review is `../../../_shared/review-evidence.md`. Terminal state: the frozen diff is verified, committed, pushed and identity-proven. Read the host's GitHub access rules before pushing.

Use frozen candidate paths or hunks only. Do not widen callers, tests, history, branch policy, rebuilds, durable-memory writes, commit or push without a matching capability.

## When to use, and when not

- **Use** for "commit", "review then commit", "fix this diff and push", any guarded commit-and-ship, and end-to-end PR delivery.
- **Not** for whole-repository health (`/audit`, `/audit-fix`), for designing a refactor (`legion:architect`), or for a trivial doc-only typo, which needs no gate: just commit with the host's attribution.

## 1. Scope the diff: one explicit delivery unit

`legion hunks --worktree` and `legion risk --worktree` give the inventory: unstaged and untracked changes, with a risk tier per hunk. Committed-but-unpushed, staged, unstaged and untracked changes can be four different tasks from four sessions; fusing them yields a commit message that is true of nothing. Narrow to the working tree (`--worktree`), the last commit, a base (`--base <ref>`) or an explicit path or hunk set. Scope and read horizon follow `../../../_shared/review-evidence.md`. If the set is empty, stop: nothing to commit.

**Mixed intent.** Before accepting the set as one commit, look for unrelated clusters: different package boundaries, unrelated directories, two distinct semantic changes. When clearly separable, propose two commits (or a stacked sequence), say which files fall in which cluster and let the user pick.

**Freeze the candidate tree before validating anything.** A formatter, a hook, a watcher or an editor autosave can change a file between the moment a lens read it and the moment it is committed.

```bash
git add -- <files in scope> && CAND=$(git write-tree)
test "$(git rev-parse HEAD^{tree})" = "$CAND" || echo "TREE DRIFT: do not push"
```

A mismatch means the committed content is not the validated content: rerun the gate and do not push. Record `candidateTree` in the gate artifact (step 8).

**Blast radius through Blueprint (optional capability `blueprint-graph`, used when the repository has a graph index).** Request `graph impact` over the changed files and symbols through the resident transport when available, otherwise a bounded one-shot. Two diff-scoped uses: (a) callers and dependents of changed symbols that are not in the diff are the risk surface; heavy fan-in onto a changed public contract escalates the correctness and schema lenses to those call sites. (b) Doc-claim drift in both directions: claims the graph links to changed files get a drift check now, and when a doc is itself in the diff, reverify its claims against the code it references even though that code did not change.

**`CODE-FELL-SHORT`.** If a doc in or linked to the change says done, shipped, implemented or verified, sweep the backing code for debt markers:

```bash
git grep -nIE "(TODO|FIXME|unimplemented!\(\)|todo!\(\)|NotImplemented|raise NotImplementedError|throw new Error\(['\"]not implemented)" -- <files backing the claim>
```

A "done" claim over a file with an unimplemented marker is a hard finding, not generic drift.

**Graph freshness, not just existence.** Request the provider's `doctor` status first. A stale graph is worse than none: trust impact when it is `ready`; mark it low-confidence and lean on the post-fix recheck when `degraded`; treat `stale`, `broken` and `corrupt` as no graph. Because commit runs before the commit, the committed graph lacks the change: query with the working-tree overlay where supported, otherwise state that impact was computed against the pre-change graph. Never build or rebuild the graph mid-commit.

**No graph is a recorded gap, not a silent pass.** For a low-risk diff, skip and note it. When the change touches a public API, auth, a migration, persisted data or a package boundary, absent or stale impact evidence is recorded as `impact: incomplete` and answered by broadening validation: read the callers directly and widen the test selection.

## 2. Run the diff lenses on the changed files only

Fan the lenses out as parallel subagents only when the diff is large enough to justify it (mechanical-cheap tier for mechanical lenses, a stronger tier for judgment lenses, no external model APIs); inline is the fallback and often right for a small diff.

**Fast clean path.** When deterministic checks and applicable lenses return nothing, do not manufacture comments. Record what ran, run the relevant tests, continue to the commit step.

**False-positive self-critique, before any finding surfaces.** Ask "why might I be wrong?": generated or vendored code, framework-sanctioned behavior, a test-only path, an invariant enforced elsewhere, a line outside the diff window. Reread the actual body, not the skeleton. For a `possible` finding ask "if this shipped unchanged, would it fail, with what input?" If you cannot name the input, downgrade or drop it.

**Refutation rule: a finding is withdrawn only by citing the line that disproves it.**
- *No anchor.* A candidate with no verbatim `file:line` and quote, or whose failing input you cannot name, is dropped or kept as `possible`. Doubt alone drops an unanchored guess.
- *Anchored.* A finding with a real anchor is withdrawn only by quoting the line (in the diff or in a named out-of-diff file) that proves it wrong: the guard, the validation, the test that pins the behavior, the generated-file header, the documented invariant. "Probably handled elsewhere" or "seems intentional" does not withdraw it. Without a citable line it stays, at most downgraded to `possible`, and is listed in one line as unrefuted. Withdraw with `legion task finding withdraw <id> --cite <path:line>`.
- *Protected subjects.* Secrets, authn and authz, data loss, destructive or irreversible operations and public-contract breaks are never dropped on doubt; only a cited disproving line withdraws them, otherwise they trip the hard stops.
Record every withdrawal in the gate artifact with its disproving `file:line`.

**Finding format**, only for a finding that changes the fix-or-ship decision:

```text
File: <path>:<line>
Problem: <one-line issue>
Why it matters: <impact>
Suggested fix: <concrete change>
Category: correctness | security | performance | maintainability | style
Severity: critical | high | medium | low
Evidence strength: verified | strong-inference | possible
Fixability: AUTO | GUIDED | MANUAL
```

The axes are independent: severity is impact, evidence strength is certainty, fixability is who can safely apply the change. A verified mechanical security fix can be AUTO when narrowly scoped and covered by a test; leaked credentials, authz changes, ambiguous policy changes and destructive fixes are hard stops. Interpretive or style findings never auto-fix unless a formatter or repository rule makes the change deterministic. Store each kept finding anchored: `legion task finding add --source oracle --path <file> --line <n> --severity blocker|major|minor|note "<text>"`.

**A finding may point outside the diff.** The defect in a changed contract often surfaces in an unchanged caller, serializer, config consumer or downstream package. Use two spans:

```text
causedByChangedSpan: <path>:<line>      in the diff, always required
manifestedAtSpan:    <path>:<line>      may be outside the diff
linkedBy:            <graph edge, import or call path that connects them>
```

The out-of-diff location must be connected by real evidence (a graph edge, an import, a call path you verified), never by suspicion.

**Risk level is computed.** Score from the fan-in on changed symbols, the count of changed symbols with no test, membership of a sensitive path (auth, payments, crypto, migrations, concurrency, permissions, public contracts, persisted data) and whether a status-bearing doc claim links to the change. Sensitive-path membership floors the level at high.

| Level | Required before commit |
| --- | --- |
| low | applicable lenses and the fast suite |
| medium | plus a focused regression test on the changed behavior |
| high | plus read the out-of-diff callers impact named; widen test selection to them |
| critical | plus user-gated: surface the risk and evidence, do not autonomously push |

**Lens set by diff profile**, taking the union when several match (doc-only, config-only, code, test-only, migration or SQL, new dependency, UI, public API, performance-targeted), using the same policy `/audit` applies:

| Run on the diff | Skip (whole-repository only) |
| --- | --- |
| `correctness`, `security`, `schema` | `negative_space`, repository-wide dead-file sweep |
| `performance` static (N+1, re-render introduced by the change) | `doc-drift` unless docs are in the diff |
| `a11y` only if the diff touches UI | `performance` runtime pass (no app boot here) |
| `data-safety` only if the diff touches a migration or raw or ORM SQL | repository-wide lenses on unchanged files |

**Advisory lenses.** `minimize`, `ai-slop` and `naming` report under Advisory: they never enter the blocking repair loop, never block a commit and never mark the run `incomplete`. A broken required keyboard, focus or dialog flow is a blocking defect.

Every finding needs a real `file:line`; verify each locally before acting.

- **New dependency in the diff.** A manifest change that adds a dependency is high risk: check CVEs, check its license against this project's license (a GPL dependency in an MIT project is a licensing problem, not a tick), and challenge it with `minimize` (does the standard library or the platform already do this; is it one implementation?). Go past the direct entry: diff the transitive set the lockfile now resolves, check whether any integrity hash changed on an existing dependency, whether the registry or source moved, and whether the package runs install scripts. If kept, run the repository's own install so the lockfile resolves cleanly; never commit a manifest change with a stale or conflicted lockfile.
- **Coverage on the change.** If the diff adds or changes a function or branch and no test exercises it, flag it. Report per file, not as one boolean:

```json
{"file":"src/auth/mfa.ts","touched":["MFA.verify","MFA.challenge"],"covered":["MFA.verify"],"uncovered":["MFA.challenge"],"tests":["test/auth/mfa.test.ts"],"verdict":"partial"}
```

Aggregate to a ratio: below 0.8 is a high finding, below 0.5 critical, and a file with no test touching it is critical on any non-trivial change. This is a read of the diff against the test set, with no extra test execution. Without test infrastructure the per-change gate is `UNPROVEN`, never `clean`.
- **Per-file completion and coverage line.** A diff review is complete only when every changed file has a recorded disposition from every lens that applies to it: reviewed with no findings, reviewed with findings, or `unreviewed` with a typed reason (`too-large`, `binary`, `generated`, `lens-unavailable`, `read-failed`). Report one line, for example `reviewed 14 of 15 changed files; 1 unreviewed (generated)`. Reading the whole changed region counts as reviewed; a skim or skeleton does not. Any file unreviewed for a reason other than `binary` or `generated` makes the run `incomplete`, with the missing files named.
- **Missing companion change.** A diff is often incomplete, not wrong. When the change touches a public API, type or contract, a config key, a migration or user-facing behavior, check that its companions moved too: tests, the doc or changelog that describes it, type definitions, an `.env.example`, telemetry for a new flow. A shipped behavior whose changelog still describes the old state is a defect. Flag the absent companion, not just the present code.

## 3. Fix autonomously (diff-scoped repair)

- **AUTO**: a formatter or `--fix`, removing the unused import or dependency the scanner named.
- **GUIDED**: apply when the evidence makes the fix unambiguous.
- **MANUAL**: bounded ones in the working tree; decomposition or architecture in the diff goes through `legion:architect`. Slice until safe; never park by size.

Any fix that touches a file outside the diff's own tree, or adds or removes a file, is user-gated: show the affected paths first. AUTO stays in one file; GUIDED may reach a sibling only when the evidence makes it unambiguous; anything wider is MANUAL. A pre-commit gate that quietly edits files the user did not change is doing something other than guarding a diff.

Rerun steps 1 and 2 after fixing. Allow at most two repair-or-recheck cycles in total; stop earlier when no progress is proven; at the cap or at no progress, report `incomplete` with the open findings and do not commit or push. **No progress needs stable fingerprints, not identical text**: declare it when the fingerprint set is unchanged and no severity fell and no affected-span count shrank and the same gates still fail.

**Then run the tests; clean scanners are not intact behavior.** Run the project's fast or unit suite, or the tests covering the changed files, through the integration owner's verification batch (`legion verify`). A red test is a hard stop: do not commit, do not push; fix or revert and report. Never auto-run integration or end-to-end suites that hit a live database or network; if only those cover the change, say so and treat shipping as user-gated.

## 4. Commit message: intent-linked, not diff-summarized

A message derived only from the diff restates what the code now says and loses why. Pull the why from the task, issue, plan or acceptance criteria this change serves, and reference it, in changelog voice: what and why, never a file list. With no stated intent, say what problem it solves in one clause: "because X was silently failing" beats "update handler".

Discover the repository's commit policy instead of assuming it: a DCO sign-off, signing (`git config commit.gpgsign`, branch rulesets) or its own trailer convention. Never fabricate co-authorship or a sign-off. Stage only the files this run touched, never `git add -A` over unrelated dirty state. Add the running agent's own attribution trailer as the host's rule states it; never stamp one agent's trailer on another's commit. When the change will become a PR (a feature branch, or the user asks), save a short walkthrough (what and why, changes by area, test coverage) for reuse as the PR body; skip it for a direct commit to the main branch.

## 5. Push: fetch first, never force by default

```bash
git fetch origin <branch>
BEFORE=$(git rev-parse origin/<branch>)
git push origin <branch>
git ls-remote origin <branch>
```

A rejected push means the remote moved: fetch, integrate, rerun the gate. Never `--force`; history rewrite needs explicit user authorization and `--force-with-lease=<ref>:$BEFORE`. With no upstream, set it (`git push -u origin <branch>`) only when the branch is clearly this work's branch. After the push, `git ls-remote origin <branch>` must equal local `HEAD`; record the pushed object id. Push depth is the highest depth among the commits being pushed.

**Pushed is not shipped.** The delivery states are `local-validated`, `committed`, `pushed`, `remote-CI-passed`, `review-approved`, `merged`, `deployed`, `verified-in-production`. `commit` reaches `pushed`; it cannot observe CI, review, merge or deploy, so it never calls its own success "shipped", "live" or "done". "Pushed; CI not yet observed" is the accurate close. On GitHub, offer to post diff-scoped findings as inline PR comments through the host's PR review workflow only on a clear yes; without one, state that none was performed.

**Graph freshness after the push** (non-blocking, optional): if the repository has a Blueprint index, request a refresh. A refresh failure is reported as residue, never a gate. Repositories without an index are left alone.

## 6. Learning from the run

Reviews should improve future reviews, but only for a genuinely durable pattern: a repeated anti-pattern, a convention you had to be corrected on, a "never do X here". Do not log one-off fixes. Route a recurring miss by kind: a **mechanical** miss (a tool could detect it: banned call, missing field, unpinned dependency, stale generated file) gets a proposed deterministic check (a lint rule, a test, a CI gate) naming the file it would live in; a **judgment** miss (wrong abstraction, misleading name, unsafe trade-off) becomes a concrete falsifiable reviewer rule through `legion:learn`. State the routing in the summary; never leave a recurring mechanical miss as prose only. A commit-time inference is a low-authority candidate (`source: commit`, scoped to this repository), never a user instruction; only a rule the user authored is written at high authority.

## 7. Minimize check

The retired minimize receipts are replaced by diff checks: a new abstraction layer, config knob, suppression, dependency, or more than 3 new files must be justified in the plan or the task, and is flagged at stop otherwise. Never use `--no-verify`. A missing or stale check, an open finding or a staged-tree mismatch blocks the commit.

## 8. Gate artifact

Write `.audit/<ts>/commit-gate.json` so the run is auditable after the fact and the next run can say a finding is back:

```json
{"scope":{"type":"local","files":[],"clusters":[]},"candidateTree":"<sha>","committedTree":"<sha>",
 "riskLevel":"low|medium|high|critical","impact":{"state":"ready|incomplete","fanIn":0},
 "lensesRequired":[],"lensesRan":[],"findings":[],"withdrawn":[{"finding":"","disprovedBy":"<path>:<line>"}],
 "review":{"changed":0,"reviewed":0,"unreviewed":[{"file":"","reason":""}],"coverageLine":"reviewed N of M changed files"},
 "fixesApplied":[],"coverage":{"ratio":0.0,"perFile":[]},"tests":{"command":"","passed":true},
 "hardStops":[],"deliveryState":"pushed","pushedOid":"<sha>"}
```

## Hard stops: surface, do not push

- A **secret** in the diff that auto-fix cannot resolve: never push a leaked key.
- A **failing test**, or coverage only from an integration or end-to-end suite that needs live services.
- A **`data-safety` finding** confirming data loss or a prod-locking migration.
- Fixes that **will not converge** (no progress with findings still open).
- A **protected or shared default branch** where the repository's norms require a PR. Discover the norms: the remote and default branch (`git remote`, `git symbolic-ref refs/remotes/origin/HEAD`), branch protection or rulesets, required checks, CODEOWNERS and signing policy (through the GitHub API only where the host provides it). Where direct-to-default is genuinely the norm, proceed; where protection or a required check exists, open a PR; when it cannot be determined, ask.
- The **candidate tree does not match the committed tree**.
- A **non-code-risk gate**: credentials, payments, legal or compliance, destructive data operations, external accounts or business positioning are the user's call.
- The push target or remote is ambiguous or unverified.

## 9. Delivery to a PR or merge (the retired delivery skill)

Legion owns integration and delivery; this workflow coordinates capabilities and grants no role or effect authority.

1. Recover the live user intent, the exact repository and change, exclusions, acceptance criteria and the terminal state: **branch-pushed**, **PR-ready-for-user** or **merged**. An unspecified PR handoff defaults to PR-ready-for-user. Merge needs explicit current-request authorization; "full-send" or "full-stop" alone specifies neither scope nor permission.
2. One integration owner holds HEAD, the index, receipts and outward effects. Parallelize independently ready changes with disjoint writes through `legion:workorder`; keep implementation moving while admitted checks run, within build admission and the root-only verification rule.
3. Complete and verify the change. Oracle independently reviews others' work against the raw intent and the exact head and base; unresolved outcome or safety findings stay visible. Council stays an optional advisory challenge.
4. Before a push on a PR intended for user handoff, inspect existing auto-merge and merge-queue state: the push can trigger an already configured merge. Stop that effect until the user authorizes it or the mechanism is safely disabled through an authorized host action.
5. For a PR goal, take one bounded observation (`legion ctx --pr`, or `gh pr view` and `gh pr checks`) and bind all checks, policy and proofs to the current head and base. Missing access, incomplete pages, pending checks, stale proofs or unknown policy leave readiness unproven. Never invent success and never poll repeatedly. Use a wake only for a real host event or one bounded authorized inspection; with no external event source, return a blocker and the resume action, never a watcher loop.
6. Return PR-ready-for-user only after required checks, reviews, threads and exact-revision proofs pass, with auto-merge disabled and the PR outside the merge queue. For an authorized merge, use an existing host action, revalidate the revision immediately before it, then read back the merged state and merge commit. A ready assessment grants no effect authority.

Report only reached states: branch pushed, PR ready, merged, deployed and verified in production are different outcomes. Do not claim installed, live, visual, cross-host, release or production acceptance without matching receipts.

## 10. Bounded review loop

Successive reviews of one change keep finding continuity. Bind the round to the exact artifact digest and base, name the implementer and the independent reviewer, and set a finite round budget (here, two repair-or-recheck cycles at most) before starting. Begin with a complete full review with evidence. A delta review names the prior digest, follows a complete evidenced round and keeps the same base; a base change requires a new full review, and stale approval is never reused. Independent review of another agent's work belongs to Oracle, and Oracle's own repair-and-recheck limit is smaller.

Keep stable finding ids, a kind (`outcome`, `safety`, `advisory`) and a criterion. A fix is `fixed_pending` until independent source or evidence review resolves it at the reviewed digest. Omission never closes a finding, and relabeling a blocker as advisory does not resolve it. Open, disputed, fixed-pending or deferred outcome and safety findings block approval; advisory residue is reported without blocking. A self-review, an incomplete round, missing evidence or invalid lineage cannot yield approval. At budget exhaustion stop with the named findings and a resume action. Invalid historical rounds stay non-approvable even after a later valid round; correct erroneous records with traceable evidence while retaining genuine unresolved findings and the actual budget, and never discard history or restart an exhausted budget to manufacture approval. An approved diagnostic from a tool is imported evidence and grants no authorization.

## Relationship to the audit

`commit` is `/audit-fix` intersected with the diff, plus the commit and push: the same lenses, the same fix tiers and the same `legion:architect` route, scoped to changed files and ending in a shipped commit. Run `/audit` for whole-repository health.
