# prune docs: the run in full

The target is prose a model reads as instructions or reference: `AGENTS.md`, `CLAUDE.md`, overlays, `SKILL.md` and its references, cursor rules, agent-rule sources, and the architecture or spec docs agents are pointed at. One part of a repository per run.

## Steps

1. **Inventory.** `rightkit-lint docs report --root <repo>` gives every file, its bytes, the budget headroom, and the files no agent has read (when the read log exists). Write a ledger outside the repository: one line per claim (a bullet, a sentence that instructs, a table row), with the file and line.
2. **Classify every claim.**

| Class | Test | Action |
| --- | --- | --- |
| Restates | The code, a type, a schema, a config file or a test already says it | Delete |
| Stale | It names a path, command, skill or behaviour that no longer exists (`docs check` flags paths) | Delete; file an issue if the missing thing was meant to exist |
| Enforceable | A program could fail when it is broken: a lint rule, a compiler setting, a typed API, a schema, a test, a hook, a CI step | Write the check first, prove it fails on a violating example, then delete the sentence |
| Judgment | No check can decide it: priorities, taste, when to ask, what the user wants | Keep, in the fewest words, once, at the narrowest file that needs it |

Unsure between restates and judgment: delete it, and ask whether an agent without it would choose differently. If yes, it was judgment; restore it, shorter.

3. **Write the checks.** Prefer, in order: a type or API that makes the mistake impossible, a compiler or linter setting, a rule in `@rightkit/lint`, a test, a hook. A check that only one repository needs lives in that repository's own tests. Each new check fails on a violating fixture before the prose goes.
4. **Delete and dedupe.** One rule, one home: the narrowest file whose readers need it. Generated files are edited only at their source, then regenerated.
5. **Rules typed by the user** (bracketed ids such as `[T2553]`, quoted words) stay unless a check now enforces them; then leave a one-line pointer to the check, or ask.
6. **Lower the baseline.** `rightkit-lint docs check --update`, then `rightkit-lint docs check`.
7. **Commit locally,** citing the tracking issue.

## Report

Counts per class, bytes before and after, the checks added and where, files never read, and anything kept as judgment with its reason.

## Recurring failures

When the same failure shows up twice (in `prune report`, a review, or a failed run), the fix is a check, not a new sentence.
