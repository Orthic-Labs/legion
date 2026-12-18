# C11: Retirement fragment

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `IMPLEMENTATION-PLAN.md` §3 (C11) and §1 (rule 5), `CAPABILITIES.md`, `MIGRATION-LEDGER.csv`, and the repository rule in `legion/AGENTS.md`. The base content is unchanged, except the successor column may also name a `CAPABILITIES.md` row, as the brief requires.

Lines marked "(defined here)" are not in the base plan.

Amended 4 Dec 2026 by L00 for Unified Agent Architecture R5.2 (assumed, pack recommendation; ruling pending) [ruling 4]: skills move to the library `library/<domain>/<name>/`, helper code to `tools/<name>/` with a launcher in `bin/`, roles to `roster/<name>/` (three files). The successor column names those paths.

## Shape: fragment

Each lane writes one file, `docs/provenance/retirements.d/<lane>.md`. Content:

```markdown
# Retirements: <lane>

| path | action | successor or reason |
| --- | --- | --- |
| `<path>` | `delete` or `move` | `<successor>`, or `none: <reason>` |
```

| Column | Rule |
| --- | --- |
| `path` | An exact path, a directory with a trailing `/`, or a glob. A directory or glob may cover several ledger rows that share one successor (defined here: the repository rule allows a parent or glob). |
| `action` | `delete` or `move`. |
| `successor or reason` | One of three forms (defined here): a 1.0.1 path, optionally followed by `;` and `CAPABILITIES #<n>`; `CAPABILITIES #<n>` alone; or `none: <reason>`. |

`<n>` is the number of a row in `docs/legion-1.0/CAPABILITIES.md`.

## Example

```markdown
| path | action | successor or reason |
| --- | --- | --- |
| `engine/bins/legion/src/commands/budget.rs` | `delete` | `CAPABILITIES #18` |
| `skills/commit/` | `delete` | `library/engineering/commit (push policy); CAPABILITIES #3` |
| `engine/bins/legion/src/commands/topology.rs` | `delete` | `none: command dropped (C09); conflict open, see C09` |
| `skills/designer/engine/scripts/` | `move` | `tools/designer/engine/scripts/; CAPABILITIES #22` |
| `doctrine/oracle.md` | `move` | `roster/oracle/DOCTRINE.md` |
```

The first two rows, and the last two, are real ledger successors. The third is illustrative only and reflects an open conflict.

## Rules

- C11-R01. A lane's fragment has one row for each of its `delete` and `move` ledger rows, or one row for a parent or glob that covers them with a single successor.
- C11-R02. Each successor is a 1.0.1 path, `CAPABILITIES #<n>`, or `none: <reason>` (defined here). `CAPABILITIES` is used wherever a row applies.
- C11-R03. A lane writes only its own fragment.
- C11-R04. L13 writes `docs/provenance/retirements.md` once, as the index of the fragments.
- C11-R05. The repository rule applies (`legion/AGENTS.md`): every skill file, script, hook, doctrine file, agent-rule file or native CLI module deleted after `c1d80c9d` has a row naming its path, a parent, or a glob, and its successor or why it was dropped. `legion-dev check-retirements` enforces it (defined here: the rule is carried over to these fragments).
- C11-R06. A fragment row is not a substitute for its ledger row. The ledger decides what is deleted; the fragment says why.
- C11-R07. A skill folder that moves to the library has a row naming `library/<domain>/<name>/`; code that leaves a skill folder names `tools/<name>/` and its `bin/` launcher; a role file that becomes the three agent files names `roster/<name>/` (defined here; R5.2 LG-2, LG-4). A rule that L05 removes from a role file because it is domain specific is listed in `docs/provenance/retirements.d/L05.md` with the skill, host rule or preset that now carries it, as a row with action `move` and path `roster/<name>/<file>`.

## Not verified

- Retired on 18 December 2026: `check_ledger.py --final` (successor `legion-dev check-ledger --final`) did not read fragments at `ee742afb`. C01-R08 says it does. That check is an amendment, not yet written.
- Whether `legion-dev check-retirements` reads `docs/provenance/retirements.d/` or only `retirements.md`. Not read.
- No fragment exists yet.
