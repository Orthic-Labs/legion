# Roster

The ten Legion roles. A role is three files in `roster/<name>/`:

| File | Holds | Limit |
| --- | --- | --- |
| `agent.yaml` | The typed manifest (schema 3): kind, tier, tools, isolation, skills, can, cannot, escalation, output words | C03 |
| `SOUL.md` | `## Identity`, `## Voice`, `## Boundaries` | 1 KB, Identity at most 3 sentences |
| `DOCTRINE.md` | `## Method` (at most 8 bullets), `## Output contract`, then the full method | output words equal `output_words` |

Contract: `contracts/C03-role-card.md`. Architecture: `docs/legion-1.0/ARCHITECTURE.md` section 5.

## Roles

| Id | Kind | Tier | Attaches |
| --- | --- | --- | --- |
| `legion:legion` | agent | frontier-judgment | Every request; the lead |
| `legion:scout` | agent | mechanical-cheap | Investigation that two direct searches did not settle |
| `legion:sage` | agent | frontier-judgment | A material unresolved design choice |
| `legion:alchemist` | agent | mechanical-cheap | Delegated settled-scope work (the default doer) |
| `legion:alchemist-specialist` | agent | balanced-executor | One bounded function where a mistake would look right, or after one failed default attempt |
| `legion:oracle` | agent | frontier-judgment | Independent review; modes `light` and `deep` |
| `legion:council` | workflow | deliberation | An explicit Council run; its step agent is the council seat |
| `legion:sentry` | workflow | mechanical-cheap | An explicitly requested recurring checkpoint |
| `legion:arcane` | module | mechanical-cheap | The router; no model on a hook event |
| `legion:guard` | module | mechanical-cheap | The Python hook engine; allow, deny, ask, halt and the stop arbiter |

Tiers are capability tiers, never vendor or model names. A host resolves a tier to a model it has.

## What is generated and who writes it

The card (`adapters/cards/<name>.md`), the harness agents and `adapters/catalog/manifest.json` are generated from these files at integration by `legion-dev generate-adapters`. They are never edited by hand. The catalog digest of a role is the digest over its three files; the host rules block of an adapter template is not part of it.

## Extending a role

Only kind `agent` is extendable. An extension names its base as `<base id>@<revision>` and may narrow a role, never weaken it: the doctrine is inherited or named by digest, required skills and verification requirements stay, the tool ceiling and the model requirements are not lowered, no item is unlocked and no mode is added (C03-R12). A change to any of the three files raises `revision` in `agent.yaml`; a changed digest with an unchanged revision is refused (C03-R16).

## Neutrality

Roles are domain neutral (C03-R10). In kinds `agent` and `workflow` no file states an engineering rule; the modules `arcane` and `guard` are exempt because they enforce harness-level policy. A role reaches domain method through `required_skills` and `conditional_skills`, each conditional skill gated by a `when` clause over the task conditions Arcane reports.

Rules the old role files carried and that now live elsewhere:

| Rule | Was in | Now in |
| --- | --- | --- |
| Workers run no cargo, tests, builds, generators, installs, commits, pushes or merges, and create no worktree or branch | `doctrine/alchemist.md` | `library/engineering/build` (Worker rule) and the adapter host rules block |
| Only the integration owner checks, on the primary checkout, each group of slices as it lands | `doctrine/alchemist.md` | `library/engineering/verify`, `library/engineering/build/references/parallel.md` and the host rules block |
| Never push unless the assignment authorizes it; the coordinator pushes after verification | `doctrine/alchemist.md` | `library/engineering/commit` (push only when asked) and the host rules block |
| Every commit routes through the commit skill; a plain commit runs no review | `doctrine/legion.md` | `library/engineering/commit` and the host rules block |
| Coding proceeds while an admitted build queues; build limits govern build launch | `doctrine/legion.md` | `library/engineering/build/references/parallel.md` |
| Commits, receipts and pushes serialize within their owning repository | `doctrine/legion.md` | `library/engineering/build/references/parallel.md`; the role keeps the neutral rule: serialize conflicting shared writes, integration and delivery |
| Do not run or rerun tests in Completion Validation; read tests when they clarify intent | `doctrine/oracle.md` | The role keeps the neutral rule: read the checks, never run them. The ladder that runs them is `library/engineering/verify` |
| Sage may author code, patches and tests but never performs the effect; running a repro or a focused test to establish a fact is allowed | `doctrine/sage.md` | The role keeps the neutral rule for artifacts and facts (a specification, a script or a draft; read-only runs to establish a fact). No engineering skill restates the code, patch and test examples |
| Judge Standards (repository rules) and Spec separately | `doctrine/oracle.md`, `doctrine/council-seat.md` | The role keeps the two axes with neutral wording: house rules and the raw request |
| A seat reads no repository, runs no command | `doctrine/council-seat.md` | The role keeps the rule as: read nothing outside the packet |

Each row also has a `move` row in `docs/provenance/retirements.d/L05.md`.

## Council tool

`legion council` (`cmd/lg-council`, `internal/council`) holds the request digest, record and packet validation, the seat mix by artifact type, the seat roster, the seat payload, the isolation check and the NIM seat stream. Seat models and the artifact-to-card mix are host configuration held in that command, never in a role file.

## Tests

`tests/core/test_roster.py` checks the ten roles against C03: file set, schema, kinds, SOUL and DOCTRINE shape, neutrality, vendor names, the deterministic card render, the extension rules, the catalog digest and revision rules, that every doctrine principle maps to a card line or the doctrine file, and the council tool.
