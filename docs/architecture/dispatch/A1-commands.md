# A1 · Repair command metadata & Oracle handoff

Act as `legion:alchemist` in a fresh SubQ Savant session. Claude integrates.

**Scope** — Legion primary checkout `D:/Claude/legion`, main. Source baseline `3b21fecfd648157c2755874f23471238a121261d`. Use Claude's live assignment header. If absent or conflicting, return the missing fields before editing. No dependency on another first-batch assignment.

Read applicable AGENTS files & the paths below. Confirm live revision, scoped status & pre-edit state match the header. Use `pulse blueprint status`, owner-run `pulse blueprint refresh` if indexed revision differs from live `HEAD`, then `pulse blueprint search wake`. If unavailable, give direct source evidence & disclose the gap. Treat other workers' changes as theirs.

## OWN · only writable paths

- `skills/wake/SKILL.md`
- `skills/wake/agents/openai.yaml`
- `skills/wake/dependencies.json`
- `skills/wake/evals/evals.json`
- `skills/oracle/SKILL.md`
- `skills/oracle/dependencies.json`
- `skills/oracle/evals/evals.json`
- `skills/council/dependencies.json`

## READ · bounded inputs plus owned files

- `contracts/C02-skill-frontmatter.md`
- `contracts/C10-naming-and-invocation.md`
- `skills/watchdog/dependencies.json`
- `skills/council/SKILL.md`
- `roster/oracle/DOCTRINE.md`
- `roster/council/DOCTRINE.md`
- `tools/library/manifest.py`
- `docs/architecture/legion-system.md`

## Implement

1. Inspect ownership of each file before writing. If an output is generated, leave it untouched & name its generator for Claude. Preserve unrelated metadata.
2. Keep Wake user-only. Match implicit-invocation policy to that rule. Declare the scheduler using Watchdog's dependency pattern. Keep its missing-capability behavior, single bounded wake & no-poll rule. Trim duplicated wording inside the body limit without weakening these constraints.
3. Keep Oracle's invocation, required inputs, response handoff & independence guarantee. Point to existing doctrine for method & repair limits. Preserve current PASS/BLOCK contract & explicit treatment of unanswered questions. No role redesign.
4. Add missing package-internal doctrine paths for Oracle & Council. Preserve all other resources. Add focused evaluation cases for implicit Wake, unavailable scheduling, self-review & missing evidence. Never mark an unwired behavioral case as passed.

## Claude checks after return

Compare explicit versus implicit invocation on each supported host. Inspect dependency resolution from the installed layout, including missing scheduler. Confirm one Oracle method, raw-request handoff, original recheck limit & no stale duplicate. Check C02 using normalized bytes. Claude owns all digest refreshes & projection changes.

## Forbidden

Every write outside OWN, including generated outputs, caches, installed plugins & other repositories. No delegation, approvals, tests, builds, gate runs, installs, generators, re-pins, commits, branches, worktrees, pushes or network actions. No changing scope to make a check pass. If assigned text-proposal mode, write nothing. Return the proposed patch instead. If blocked, finish independent in-scope work & identify the exact dependency.

## Return to Claude

```text
card / attempt / actual executor / base =
finished = source changes only
remaining = open criteria, including checks not run
blocker = none or exact cause, affected paths & resume condition
evidence = each changed path, line or symbol, behavior & relevant excerpt
commands = read-only actions actually taken
next = owner integration action
```
