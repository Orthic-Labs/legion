# C02: Skill frontmatter

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §6 (frontmatter, exposure), `IMPLEMENTATION-PLAN.md` §3 (C02 row), `MIGRATION-LEDGER.csv`, and the current files `skills/commit/SKILL.md`, `skills/calendar-work/SKILL.md`.

Lines marked "(defined here)" are not in the base plan.

## Shape: SKILL.md frontmatter

```yaml
---
name: <skill id>                  # required
description: <string>             # required
disable-model-invocation: <bool>  # optional, default false
paths: [<glob>, ...]              # optional
allowed-tools: [<string>, ...]    # optional
argument-hint: <string>           # optional
context: <string>                 # optional
agent: <string>                   # optional
metadata:
  legion:
    domain: <domain>              # required
    tier: <tier>                  # required
    triggers: [<string>, ...]     # optional
    roles: [<role id>, ...]       # optional
    alias_of: <skill id>          # required when tier is alias (defined here)
---
```

Top-level keys are only these nine (`name`, `description`, `disable-model-invocation`, `paths`, `allowed-tools`, `argument-hint`, `context`, `agent`, `metadata`). Any other top-level key is an error.

| Field | Enumeration or limit |
| --- | --- |
| `domain` | `core`, `engineering`, `design`, `writing`, `research`, `marketing`, `operations` |
| `tier` | `always`, `domain`, `paths`, `user-only`, `alias` (defined here: the exposures in `ARCHITECTURE.md` §6, one name each) |
| `description` | One string after YAML parsing. Quoting is allowed. Length counted in characters after parsing. `always`: at most 200. Every other tier: at most 140 (defined here for `paths`, `user-only` and `alias`; §6 states only the always and domain limits). |
| `name` | Equals the folder name. Lowercase letters, digits and hyphens. |
| `allowed-tools` entries | A harness tool name, or a bare `lg-*` name from C10. |
| `paths` entries | Glob strings relative to the project root, no leading `/`. Required non-empty when `tier` is `paths` (defined here). |
| Body | At most 3 KB (3,072 bytes). |

Tier to skill (from `ARCHITECTURE.md` §6): `always` for the engineering skills and the core skills `oracle`, `council`, `alchemist`, `handoff`, `learn`, `decide`; `user-only` for `guard`, `terse`, `watchdog`, `wake`; `alias` for `debugger`, `dispatch`, `tasklist`, `delivery`, `gotchas`; `paths` for `ios-development`, `macos-development`, `android-development`; `domain` for the rest.

## Shape: alias stub

An alias is a skill with `disable-model-invocation: true`, `tier: alias` and `alias_of` set. Its body is one line:

```text
Alias of `legion:<alias_of>`. Load that skill.
```

Example, the stub for `debugger` (`skills/core/debugger/SKILL.md`):

```yaml
---
name: debugger
description: Alias of legion:debug.
disable-model-invocation: true
metadata:
  legion:
    domain: core
    tier: alias
    alias_of: debug
---
Alias of `legion:debug`. Load that skill.
```

## Shape: example skill

```yaml
---
name: example-skill
description: One sentence that says when to use the skill.
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [build, change]
    roles: [alchemist]
---
```

Illustrative only. Not a shipped file.

## Removed keys

These keys are removed from SKILL.md (defined here). Each has a stated reason or successor.

| Key | Where it is today | Successor |
| --- | --- | --- |
| `kind` | Top level (40 files) | None. Routing is in `rules.json` (C07). |
| `capabilityClass`, `discoverability`, `target`, `operations`, `effects` | Top level | None. Routing is in `rules.json` (C07). |
| `hostRequirements` | Top level | None (defined here). Host capabilities that a skill declares stay in its `dependencies.json`. The base plan names no other home. |
| `domain` | Top level | `metadata.legion.domain` |
| `metadata.legion.provenance`, `licenseState`, `rightsReceipt`, `publish` | `metadata.legion` | None. `RIGHTS.json` stays beside the skill (below). |

## Sidecar files

Sidecar files stay beside their `SKILL.md`. They move or are deleted with it, as the ledger row for each path says (defined here: the rule that the ledger already applies).

| Sidecar | Rule (defined here) |
| --- | --- |
| `agents/openai.yaml` | Kept unchanged. C02 does not read it. Its descriptions are not budgeted. |
| `dependencies.json` | Kept unchanged. C02 does not read it. |
| `evals/*.json` | Kept unchanged, except that the `skill` field must equal the new `name` after the move. |
| `RIGHTS.json` | Kept unchanged. It exists beside six skills (`audit`, `audit-fix`, `audit-visual`, `brand`, `foundation`, `commit`). Its only deletion is `commit`, per the ledger. |
| `references/`, `config/` | Kept unchanged. |

## Rules

- C02-R01. `name` equals the folder name and is unique across all seven domains.
- C02-R02. Every SKILL.md has `description`, `metadata.legion.domain` and `metadata.legion.tier`.
- C02-R03. A top-level key outside the nine listed is an error (`catalog.py` fails).
- C02-R04. `metadata.legion` holds only `domain`, `tier`, `triggers`, `roles` and `alias_of`.
- C02-R05. `always` descriptions are at most 200 characters. Every other tier is at most 140.
- C02-R06. Body at most 3 KB. Depth goes to `references/`.
- C02-R07. A `tier: alias` skill has `disable-model-invocation: true` and `alias_of`, and its body is the one line above. The alias set is `debugger` to `debug`, `dispatch` to `build`, `tasklist` to `plan`, `delivery` to `commit`, `gotchas` to `learn`.
- C02-R08. A `tier: paths` skill has a non-empty `paths` list.
- C02-R09. A `tier: user-only` skill has `disable-model-invocation: true`.
- C02-R10. `catalog.py` runs C02-R01 to C02-R09 before it emits `catalog.json` (C07). One failure fails the build.
- C02-R11. At `ee742afb` the rules are violated, and the ledger's L06, L08, L10, L11 and L12 rows fix them. Forty SKILL.md files carry `kind:`. Thirty SKILL.md files have a description line over 205 bytes, counted with the key. The count is a fact of the base; the fix is the lane's.

## Not verified

- Whether `claude plugin validate --strict` accepts `metadata` as a nested mapping. The spike verified the nested folder layout, not this key.
- Whether Codex reads `agents/openai.yaml` in 1.0.1. `ARCHITECTURE.md` §13 says only "harness-native install".
- Whether any 1.0.1 tool reads `dependencies.json`. The base plan names no reader.
- Whether any rights check reads `RIGHTS.json` or `metadata.legion.rightsReceipt` after the removal. The base plan names no such check.
- The eval validator for `evals/*.json` in 1.0.1. `legion-dev check-skill-evals` exists today; the base plan does not say it is kept.
