# A3 · Clarify shared Dispatch behavior

Act as `legion:alchemist` in a fresh Claude CLI Haiku session. Pulse owner integrates. Codex checks the Legion consumer.

**Scope** — Pulse primary checkout `D:/Claude/pulse`, main. Source baseline `648f09d175c29e4d8521265c6f382f0a39ef86ba`. Use Codex's live assignment header. If absent or conflicting, return the missing fields before editing. Check for an existing return before dispatch.

Read applicable AGENTS files & the paths below. Confirm live revision, scoped status & pre-edit state match the header. Use `pulse blueprint status`, owner-run `pulse blueprint refresh` if indexed revision differs from live `HEAD`, then `pulse blueprint search parallel`. If unavailable, give direct source evidence & disclose the gap. Treat other workers' changes as theirs.

## OWN · only writable paths

- `membrane/skill-library/library/engineering/build/SKILL.md`
- `membrane/skill-library/library/engineering/build/references/parallel.md`
- `membrane/skill-library/library/engineering/build/evals/evals.json`

## READ · bounded inputs plus owned files

- `membrane/AGENTS.md`
- `membrane/skill-library/README.md`
- `membrane/skill-library/tools/manifest.py`
- `membrane/skill-library/library/engineering/plan/SKILL.md`

## Implement

1. Keep Dispatch as an alias of Build. Preserve current caller, inline execution & gate restrictions. Remove ambiguity for exactly three independent slices. Prefer explicit ready parallel work when at least three disjoint slices are marked parallel. Keep the four-worker cap. A user-directed specialist or external handoff can also justify delegation. Do not automatically spawn because a skill was opened.
2. Add a guide-only route that emits assignments without activating a plan, starting workers or touching implementation files. Require explicit plan identity for delegated work. Avoid choosing the newest unrelated plan. Separate role, actual executor identity & how the host delivers work. If no native connection exists, offer a complete pasteable assignment to an authorized existing session. Never assume connectivity or silently switch models.
3. Keep one writer per file across a change. Dependencies permit ordering across separate files. A replacement requires revoking the prior assignment, preserving work & refreshing scope. Conflicting paths remain blocked even when serialized.
4. Add a concise handoff template with raw request, base, live scoped changes, attempt, dependencies, OWN/READ/FORBIDDEN, acceptance, evidence, root-only actions, stop condition & return. Make clear that worker edits never count as integrated or verified. Keep model brands out of shared policy.
5. Add expectation cases for exactly three independent slices, a shared file, stale base, disconnected executor, missing role & a worker claiming success without proof. The body is near its 3,072-byte limit. Replace duplicated lines instead of appending. Put detail in the reference. Preserve current evaluation shape & honest proof labels.

## Pulse owner checks after return

Inspect behavior for zero, one, two, three & four ready slices plus conflicting assignments. Verify no automatic grant of execution authority. Compare pinned & installed consumers separately. Pulse owner regenerates manifest through authorized path. Legion owner re-pins only after verifying the actual artifact.

## Forbidden

Every write outside OWN, including generated outputs, caches, installed plugins & other repositories. No delegation, approvals, tests, builds, gate runs, installs, generators, re-pins, commits, branches, worktrees, pushes or network actions. No changing scope to make a check pass. If assigned text-proposal mode, write nothing. Return the proposed patch instead. If blocked, finish independent in-scope work & identify the exact dependency.

## Return to Pulse owner

```text
card / attempt / actual executor / base =
finished = source changes only
remaining = open criteria, including checks not run
blocker = none or exact cause, affected paths & resume condition
evidence = each changed path, line or symbol, behavior & relevant excerpt
commands = read-only actions actually taken
next = owner integration action
```
