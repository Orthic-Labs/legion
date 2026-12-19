# Go tools for review evidence

These two commands inspect supplied evidence. `lg-audit-scope`, `lg-audit-shell` and `lg-receipt-check` were retired and `lg-compare-providers` became `legion providers compare` (docs/provenance/retirements.d/AR1.md). Record the checkout revision & Blueprint generation with each review. This guide describes source behavior. Runtime verification is pending.

---

## legion verify-skills

Usage: `legion verify-skills [--eval-inventory] [repo-root]`

- `repo-root` defaults to `.`; it must be an existing directory per `Lstat`, so a symlinked root exits 2. More than one root exits 2. `-h`, `--help` or `help` prints usage, exit 0.
- Checks `skill-library/` against its manifest, and skill aliases against the pinned library lock. `--eval-inventory` adds the eval section.
- Output: one indented JSON object, `schemaVersion` 1, `kind` `legion-skill-verify`, with `proof` (fixed note: no install, model or host proof), `ok`, `devSource`, `pinnedAlias`, and with the flag `evalInventory`.
- `ok` is true only if the checks pass. A library integrity failure sets `error`, makes `ok` false, and appears in `devSource.problems`, so the run exits 1.
- Exit: 0 pass; 1 a check reported problems; 2 invalid or unreadable input or a stdout write error.
- **Does not prove** eval cases run, model behaviour, installation, or host behaviour. The eval inventory reads declared files only.

---

## legion skill-evidence

Usage: `legion skill-evidence [repo-root]`. No flags. `-h`, `--help` or `help` prints usage, exit 0.

- Output: one indented JSON object, `schemaVersion` 1, `kind` `legion-skill-evidence-inventory`, with `proof`, `skills`, `staticChecks`, and `counts` (`passed`, `failed`, `unverified`). It is written before exit is chosen, so stdout carries a report for exit 0, 1 and 2 alike.
- Exit, in order: any failed check gives 1; otherwise any unverified check, or zero passed checks, gives 2; otherwise 0. Invalid arguments and errors before the report give 2.
- **Does not prove** that skills behave with a model or execute, or that a literal text assertion reflects real behaviour.

