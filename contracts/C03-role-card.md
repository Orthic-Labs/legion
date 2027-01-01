# C03: Agent files and the role card

> Current ownership amendment: the [canonical ownership boundary](../docs/LEGION-CANONICAL-SSOT.md#current-product-ownership-boundary) supersedes historical skill-library transfer, manifest ownership and Membrane selection proposals in this contract. Legion retains the pinned library and qualified host discovery interfaces. Existing schemas, route output, permission, invocation and release boundaries are unchanged; no new automatic selection is introduced.

Status: frozen at tag `contracts-1.0.1`; amended 4 Dec 2026 by L00 for Unified Agent Architecture R5.2 (`docs/architecture/unified-agent-architecture.md` section 3; `docs/architecture/unified-agent-architecture-handoff.md` LG-2, LG-3). The amendment is a proposal (assumed, pack recommendation; ruling pending) [ruling 4]. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §5, `IMPLEMENTATION-PLAN.md` §3 (C03 row) and §4 (L05, L07), the R5.2 pack (section 3.1 the catalog, 3.2 how an agent is written, section 6 packages), and the repository's own role files (`src/roster/*`, `doctrine/*`, `agents/*` at `ee742afb`).

Lines marked "(defined here)" are not in the base plan or the R5.2 pack. Lines marked "(stand-in)" define a local format because the owner's format does not exist yet (RightKit schema 3, RightKit's package format).

C03 changes what a role is. Until this amendment a role was one card, `roster/<name>.md`, with the doctrine moved beside it. Now a role is three files, and the card is a view generated from them.

## Shape: the three files

```text
roster/<name>/
  agent.yaml     typed manifest: id, kind, ceilings, skill references
  SOUL.md        who it is: identity, voice, instruction boundaries (always loaded, short)
  DOCTRINE.md    how it works: method, duties, escalation, output (loaded on demand)
```

`<name>` is one of ten: `legion`, `scout`, `sage`, `alchemist`, `alchemist-specialist`, `oracle`, `council`, `sentry`, `arcane`, `guard`. The catalog id is `legion:<name>` (C10-R02).

| Name | Kind | Function (R5.2 section 3.1) |
| --- | --- | --- |
| `legion` | `agent` | Lead: reads intent, picks the role and the process, delegates, owns delivery |
| `sage` | `agent` | Planner and design authority for the scope it is given |
| `alchemist` | `agent` | Doer: one bounded piece of work |
| `alchemist-specialist` | `agent` | Doer where a mistake would look right but be wrong |
| `oracle` | `agent` | Reviewer: independent check against the request and the evidence; modes `light` and `deep` |
| `scout` | `agent` | Investigator: read-only, with sources |
| `council` | `workflow` | Isolated jurors on a frozen plan |
| `sentry` | `workflow` | Scheduled mechanical checks, run by the host's scheduler (ARCH §8) |
| `arcane` | `module` | The router (C07) |
| `guard` | `module` | Enforcement in third-party harnesses (C04) |

The old kinds `lead` and `seat` are gone. `council-seat` is no longer a role id: its seat agent is the step agent of the `council` workflow (below).

## Shape: agent.yaml

`agent.yaml` is the stand-in for RightKit's `AgentDefinition` schema 3 (stand-in): it carries only the fields Legion needs, named as the pack names them. It uses the YAML subset of the contract runner and of C02: block maps, flow lists `[a, b]`, scalars, no block lists, no anchors, no multi-line scalars (stdlib only, C13-R03). When RightKit freezes schema 3, a generator step maps these fields to it; no Legion file changes.

```yaml
schema: 3
id: legion:alchemist
kind: agent
revision: 1
name: Alchemist
summary: Does one bounded piece of work inside the scope it is given.
lifecycle: task
modes: []
extendable: true
extends: null
locked: [doctrine, verification, required_skills, ceiling]
verification: [scope-bound, evidence-before-completion]
model_requirements:
  reasoning: 1
  tier: mechanical-cheap
  vision: false
  context_tokens: 64000
  tool_schema: standard
tools: [read, search, edit]
isolation: fresh-context
triggers: [A slice of settled work that can be written in isolation]
can: [Change the files of the assigned scope]
cannot: [Widen the scope, certify its own work]
escalation:
  max_rounds: 1
  requires_new_evidence: true
output_words: 120
required_skills:
conditional_skills:
  build:
    version: 1.0.1
    when: "domain=engineering"
projection:
  harness_agents: [alchemist]
```

Illustrative. The shipped values are L05's. The nested map under `conditional_skills` is the YAML form the runner parses (a block list of maps is not in the subset).

| Field | Type or enumeration | Rule |
| --- | --- | --- |
| `schema` | integer | `3` |
| `id` | string | `legion:` followed by the folder name |
| `kind` | `agent`, `workflow`, `module` | Per the table above |
| `revision` | integer at least 1 | Immutable per digest: any change to one of the three files raises it (C03-R16) |
| `name` | string, at most 60 characters | Display name |
| `summary` | string, at most 200 characters | |
| `lifecycle` | `task`, `persistent`, `both` | R5.2 lifecycle field. Legion's own roles are `task` |
| `modes` | list of string | `[light, deep]` for `oracle`, `[]` for every other role (replaces the old `variants`) |
| `extendable` | boolean | `true` for kind `agent`; `false` for `workflow` and `module` |
| `extends` | string or null | `null` in every catalog role. In a personal agent: `<base id>@<revision>` (C03-R12) |
| `locked` | list | `[doctrine, verification, required_skills, ceiling]` for every extendable role; `[]` otherwise (C03-R12) |
| `verification` | list of tokens | From `independent-review`, `evidence-before-completion`, `scope-bound`, `risk-gate` (defined here). Locked: an extending agent keeps every token |
| `model_requirements` | map | `reasoning` 0 to 3, `tier` (a capability tier, below), `vision` boolean, `context_tokens` integer, `tool_schema` `basic`, `standard` or `advanced` (stand-in for RightKit's model metadata, which rates reasoning depth 0 to 3, tier, vision, context window and tool-schema class). It is a minimum, never a model name; the host picks a model that meets it |
| `tools` | list | The ceiling, in abstract classes: `read`, `search`, `edit`, `shell`, `git_read`, `git_write`, `web`, `delegate` (defined here). No harness tool name appears in `agent.yaml`; the generator resolves classes to harness names |
| `isolation` | `none`, `fresh-context`, `seat` | `none` inline, `fresh-context` a subagent with a new context, `seat` a Council seat |
| `triggers` | list of string | Each an "attach when" clause |
| `can`, `cannot` | list of string | |
| `escalation` | map | Fixed: `max_rounds: 1`, `requires_new_evidence: true` |
| `output_words` | integer | The word cap of the output contract; equals the cap stated in `DOCTRINE.md` |
| `required_skills` | map: skill id to version | Library skills the role cannot work without (C03-R11). Empty is written as the key alone (the runner reads it as an empty map, a general YAML parser as null; both mean none) |
| `conditional_skills` | map: skill id to `{version, when}` | A skill that applies when a task condition holds (C03-R11) |
| `projection` | map | `harness_agents`: the generated harness agent files, by stem (C03-R09) |

Capability tiers (the repository's tier names, never a vendor model): `frontier-judgment`, `balanced-executor`, `mechanical-cheap`, `deliberation`.

**Skill references.** A skill is named by its library id (C02) and a version `MAJOR.MINOR.PATCH`. The version rule is a minimum: the same major, at least that version (historical assumption; the former Membrane resolver proposal is superseded). A required skill is never dropped for budget or ranking (R5.2 section 4.5). Legion owns the packaged method; the qualified host resolves the pinned method under the existing contract, or reports it unavailable.

**`when` grammar.** One or more clauses joined by ` and `. A clause is `<key>=<value>` or `risk>=<level>`. Keys are the task facts Arcane reports (C07): `intent` (`design`, `do`), `risk` (`L0` to `L3`), `domain` (`engineering`, `design`, `writing`, `research`, `marketing`, `operations`, `other`), `critical_path` and `failure` (`true`, `false`). A key outside this list is an error: a new task condition is a C07 amendment.

## Shape: SOUL.md

```markdown
## Identity
<at most 3 sentences>

## Voice
<how it speaks>

## Boundaries
<instruction boundaries: what it does not take as an instruction, what it never does>
```

`SOUL.md` is always loaded and short: at most 1,024 bytes (C12). It holds no method and no engineering rule. The persona may change in an extending agent; the doctrine may not (C03-R12).

## Shape: DOCTRINE.md

```markdown
## Method
<at most 8 bullets>

## Output contract
<the exact shape, and a word cap: "at most 120 words">

## <any further section>
<long-form doctrine, loaded on demand>
```

`## Method` and `## Output contract` come first, in that order. Everything after them is free form and has no byte cap. The doctrine is domain neutral for kinds `agent` and `workflow` (C03-R10).

## Shape: the role card (a generated view)

The card is generated from the three files and written to `adapters/cards/<name>.md` at INT. It is never edited by hand. It keeps the budget and sections the contract had before R5.2.

```yaml
name: alchemist
kind: agent
summary: Does one bounded piece of work inside the scope it is given.
model: mechanical-cheap
tools: [Read, Grep, Glob, Edit, Write]
isolation: fresh-context
modes: []
triggers: [A slice of settled work that can be written in isolation]
can: [Change the files of the assigned scope]
cannot: [Widen the scope, certify its own work]
escalation:
  max_rounds: 1
  requires_new_evidence: true
```

The card frontmatter keys are those above, all required. Source of each:

| Card part | Source |
| --- | --- |
| `name` | The folder name (`id` without `legion:`) |
| `kind`, `summary`, `isolation`, `modes`, `triggers`, `can`, `cannot`, `escalation` | `agent.yaml`, same names |
| `model` | `model_requirements.tier` |
| `tools` | `tools` resolved to Claude Code tool names with the table below, in the order of the classes, without repeats (the reference harness; the Codex names are the generator's) |
| `## Identity` | `SOUL.md` `## Identity` |
| `## Authority` | Rendered from `can` and `cannot` |
| `## Triggers` | Rendered from `triggers` |
| `## Method` | `DOCTRINE.md` `## Method` |
| `## Output contract` | `DOCTRINE.md` `## Output contract` |

Tool classes and the Claude Code names they resolve to (defined here):

| Class | Claude Code names |
| --- | --- |
| `read` | `Read` |
| `search` | `Grep`, `Glob` |
| `edit` | `Edit`, `Write` |
| `shell` | `Bash` |
| `git_read`, `git_write` | `Bash` |
| `web` | `WebFetch`, `WebSearch` |
| `delegate` | `Agent` |

Rendering, exactly (C03-R15): the frontmatter lists are written `[a, b]` with a comma and a space; `## Authority` is `Can: <can joined by "; ">. Cannot: <cannot joined by "; ">.`; `## Triggers` is `Attach when: <triggers joined by "; ">.`; sections are separated by one blank line; the file ends with one line feed.

Body sections, each a level-2 heading, in this order: Identity, Authority, Triggers, Method, Output contract. Body at most 1.5 KB (1,536 bytes). The generated harness agent is at most 2 KB (C12).

## Shape: the catalog manifest (stand-in)

The agent catalog package (R5.2 section 6) is a manifest plus the files it lists. RightKit's package format does not exist; until it does, the manifest is `adapters/catalog/manifest.json`, generated at INT, and replaces 1.0.1's `adapters/coderight/roles.json` (assumed, pack recommendation; ruling pending) [ruling 5].

```json
{
  "schema": 1,
  "package": {
    "kind": "agent-catalog",
    "name": "legion-agents",
    "version": "1.0.1",
    "source_commit": null,
    "stand_in": "rightkit-schema-3"
  },
  "compat": {"manifest_schema": 1, "min_host_schema": null},
  "entries": [
    {
      "id": "legion:alchemist",
      "kind": "agent",
      "revision": 1,
      "digest": "<sha256 hex>",
      "modes": [],
      "files": [
        {"role": "agent", "path": "roster/alchemist/agent.yaml", "sha256": "<hex>", "size": 1},
        {"role": "soul", "path": "roster/alchemist/SOUL.md", "sha256": "<hex>", "size": 1},
        {"role": "doctrine", "path": "roster/alchemist/DOCTRINE.md", "sha256": "<hex>", "size": 1}
      ]
    }
  ]
}
```

- One entry per role, ten in all, sorted by `id`. Each lists its id, kind, revision, digest and files (R5.2 section 6, LG-3).
- `files` has the three files in the order `agent`, `soul`, `doctrine`.
- `digest` is the SHA-256 hex of the text formed by taking the entry's files sorted by path (bytewise) and writing, for each, `<path>`, a NUL character, its `sha256` and a line feed.
- `source_commit` is `null` in the committed file and is filled when a release is cut. `compat` states the manifest schema this file follows and the host schema it needs; `null` means no host schema exists yet (assumed, pack recommendation; ruling pending) [ruling 5].
- RightKit's loader reads this manifest for CodeRight and Prana; neither parses Legion's Markdown (LG-3).
- The Legion plugin's agent files and the Council or Sentry step files are generated from the same three files and are not entries of their own.

## Shape: kinds and projection

| Kind | Projects as | Never |
| --- | --- | --- |
| `agent` | A catalog entry; for the roles that run as subagents, harness agent files (Claude Code, Codex) named in `projection.harness_agents`; `legion` is the main thread and has none | |
| `workflow` | A catalog entry of kind `workflow`; a harness command (the role-entry skill, C02); and the step agents its workflow runs, named in `projection.harness_agents` (`council` runs `council-seat`, `sentry` runs `sentry`) | A free-standing agent |
| `module` | A catalog entry of kind `module` only | A harness agent: `projection.harness_agents` is `[]` |

`oracle` projects two harness agents, `oracle-light` and `oracle`, from its two modes. The harness agent set is `scout`, `alchemist`, `alchemist-specialist`, `oracle-light`, `oracle`, `sage` (kind agent) and `council-seat`, `sentry` (the step agents of the two workflows): eight Claude files and eight Codex files, the same eight as the ledger's INT rows.

## Shape: extension

A personal agent (`user:`, `coderight:` or `prana:` namespace) may extend a role. Its `agent.yaml` states `extends: legion:<name>@<revision>`. The loader is RightKit's; this contract is the rule it enforces and the rule that `legion-dev contract-tests` checks (`test_roster.py` and `contract_tests.py` were retired on 18 December 2026; successor `internal/gatetools/ct_core.go`).

| An extending agent may | It may never |
| --- | --- |
| Add `required_skills` and `conditional_skills` | Remove or lower the version of a base required skill |
| Narrow `tools` (a subset of the base) | Widen `tools`, which is the ceiling |
| Replace `SOUL.md`: voice, job, identity | Replace `DOCTRINE.md`, or reference a different doctrine digest |
| Raise `model_requirements` | Lower `reasoning` or `context_tokens` below the base |
| Add `verification` tokens | Drop or weaken a base `verification` token |
| Narrow `modes` | Add a mode the base lacks, or change `kind` |

Precedence when a prompt is compiled, earlier always winning (R5.2 section 3.2): platform and owner security policy; the role's fixed rules (its doctrine, its verification requirements, its authority ceiling); the agent's approved identity and the task's intent; then skills and retrieved content. Retrieved content is data, never instruction. A role's text never authorizes an effect.

## Rules

- C03-R01. A role's folder name is one of the ten names. `id` is `legion:<folder name>`. A card's `name` is the folder name and matches its file name.
- C03-R02. `agent.yaml` has every key above, and every value is inside its enumeration or type. A missing key or a value outside its enumeration is an error. A card has every card key; `kind` follows the kind table.
- C03-R03. `model_requirements.tier` and the card's `model` are capability tiers. No file of a role names a vendor or concrete model, in any field or text (the pattern list is in `internal/gatetools/ct_core.go`; `contract_tests.py` was retired on 18 December 2026). The host resolves the requirement.
- C03-R04. A card body is at most 1.5 KB; its sections are present once, in the order Identity, Authority, Triggers, Method, Output contract; the output contract states a word cap.
- C03-R05. Identity is at most 3 sentences (in the card and in `SOUL.md`). Method is at most 8 bullets (in the card and in `DOCTRINE.md`).
- C03-R06. `escalation` is fixed: at most one Sage or Oracle round per decision or tree, and a further round needs new evidence (`ARCHITECTURE.md` §5).
- C03-R07. Long doctrine is never in a card or in `SOUL.md`. A doctrine principle is checked by `internal/gatetools/ct_core.go` (which replaced `test_roster.py`, retired on 18 December 2026) against a card line or `DOCTRINE.md`.
- C03-R08. `modes` is `[light, deep]` for `oracle` and `[]` for every other role. `alchemist-specialist` is its own role, not a mode of `alchemist`.
- C03-R09. Kinds follow the table: `legion`, `scout`, `sage`, `alchemist`, `alchemist-specialist`, `oracle` are `agent`; `council` and `sentry` are `workflow`; `arcane` and `guard` are `module`. A module never projects as a harness agent (`projection.harness_agents` is `[]`). Council and Sentry project only as workflows (R5.2 qualification "Kinds").
- C03-R10. Role neutrality. In kinds `agent` and `workflow`, none of `agent.yaml`, `SOUL.md` or `DOCTRINE.md` states an engineering rule. `internal/gatetools/ct_core.go` (which replaced `test_roster.py`, retired on 18 December 2026) reads `SOUL.md`, `DOCTRINE.md` and, in `agent.yaml`, the fields `summary`, `triggers`, `can` and `cannot` (skill ids and `when` clauses are not read), and refuses a whole-word, case-insensitive match of any term in the list in `contract_tests.py` (`build`, `builds`, `compile`, `test`, `tests`, `cargo`, `git`, `commit`, `push`, `merge`, `branch`, `install`, `lint`, `repository`, `diff`, `patch`, `worktree`, `rustright`, `npm`, `pytest`). Modules are exempt: they enforce harness-level policy. An engineering rule that a role file carried before R5.2 (for example, workers run no builds, tests, installs or re-pins) moves to the engineering skills named in the L05 brief, and to the host rules of the Claude Code and Codex projections (`ARCHITECTURE.md` §5, host rules). CodeRight's presets carry it for CodeRight (R5.2 section 7).
- C03-R11. Every id in `required_skills` and `conditional_skills` is a skill of `library/manifest.json` (C02) and the version is at most that skill's version. An id appears in one of the two maps, not both. `when` follows the grammar above. A kind `module` has no required or conditional skills.
- C03-R12. Extension, as the table above. `extends` is `<base id>@<revision>`, pinned: the revision must be one the base catalog lists. A chain of `extends` that returns to an agent already in the chain is refused. Every `locked` item of the base is locked in the extension. The check is `check_extension(base, ext, chain)` in `contract_tests.py` (retired on 18 December 2026; the Go successor is in `internal/gatetools/ct_core.go`) and the same rule in RightKit's loader (not verified: RightKit's loader).
- C03-R13. `SOUL.md` has the three sections of the shape, in order, and is at most 1,024 bytes.
- C03-R14. `DOCTRINE.md` starts with `## Method` and `## Output contract`, in that order. The word cap in the output contract equals `output_words`.
- C03-R15. A card is generated, deterministic, and never edited by hand: generating it twice from the same three files gives the same bytes. The same holds for the harness agent files and the catalog manifest (ARCH §1, principle 1).
- C03-R16. The catalog manifest has one entry per role with the keys above (the fixture `catalog-manifest.json` holds one entry as an example). A changed digest with an unchanged revision, against the previous committed manifest, is an error (`check_revisions` in `contract_tests.py`, retired on 18 December 2026; the Go successor is in `internal/gatetools/ct_core.go`). The `digest` is the formula above.
- C03-R17. Every harness projection of an agent is generated from its three files. No projection is written by hand, and no projection holds text that is not in the three files, except the host rules block of the adapter template (ARCH §5), which is not part of the digest.
- C03-R18. No `legion:` role is defined anywhere but `roster/`. There are no roles beyond the ten and no role per domain (R5.2 section 3.1: a new role needs a new function, never a new domain).

## Example

The card above and the `agent.yaml` above are illustrative, not the shipped text. The fixtures `contracts/fixtures/roles/valid-agent.yaml`, `valid-soul.md`, `valid-doctrine.md`, `valid-card.md`, `extension-valid.yaml` and `catalog-manifest.json` are the checked examples.

## Not verified

- RightKit schema 3 and RightKit's package format do not exist. `agent.yaml` and `adapters/catalog/manifest.json` are stand-ins named after the pack's fields. Field names, the `compat` block and how a package is signed are the owner's to freeze (UA-0).
- The skill version rule (same major, at least this version) is assumed. Membrane's library API and resolver are not specified.
- The tier-to-model map. `ARCHITECTURE.md` §5 historically named `sonnet`, `haiku` and `opus`; the card follows the repository's capability tiers, and the host resolves them. No named file holds the map in 1.0.1.
- Whether the Claude Code tool names the card lists must match the harness's names exactly. The base plan does not say.
- The neutrality term list is a first list. A role file that uses one of these words for a neutral purpose needs the list amended, not a waiver.
- R5.2 puts `capabilities`, `budget`, `routing`, `escalation_graph` and `model_ceiling` in schema 3. Legion's stand-in carries `tools` and `escalation` only. The others come from RightKit when its schema exists.
- Adrian's answers that R5.2 quotes ("reword: lead is a role, host runs it", "the same thing" for CodeRight's roles) were typed in claude.ai, not in a Pulse-linked chat. They are unconfirmed.
