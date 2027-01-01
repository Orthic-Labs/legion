# C02: Skill frontmatter and the library manifest

> Current ownership amendment: the [canonical ownership boundary](../docs/LEGION-CANONICAL-SSOT.md#current-product-ownership-boundary) supersedes historical skill-library transfer, manifest ownership and Membrane selection proposals in this contract. Legion retains the pinned library and qualified host discovery interfaces. Existing schemas, route output, permission, invocation and release boundaries are unchanged; no new automatic selection is introduced.

Status: frozen at tag `contracts-1.0.1`; amended 4 Dec 2026 by L00 for Unified Agent Architecture R5.2 (`docs/architecture/unified-agent-architecture-handoff.md` LG-3, LG-4, LG-5). The amendment is a proposal (assumed, pack recommendation; ruling pending) [ruling 4]. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §6 (frontmatter, exposure), `IMPLEMENTATION-PLAN.md` §3 (C02 row), `MIGRATION-LEDGER.csv`, the R5.2 pack (sections 4 and 6), and the current files `skills/commit/SKILL.md`, `skills/calendar-work/SKILL.md`, `skills/research/SKILL.md`.

Lines marked "(defined here)" are not in the base plan or the pack. Lines marked "(stand-in)" define a local format because the owner's format does not exist yet (Membrane's library format).

C02 now covers two kinds of skill file and one manifest:

- **Library skills** are Legion's domain and method skills. Their authored source is `skill-library/library/`; the repository root `library/` is a generated projection only. The public repository and package exclude personal learned skills and proprietary procedures. Existing manifest formats and pins are unchanged; the historical Membrane library-format proposal is superseded.
- **Agent commands** are the skills that call an agent or Legion itself: the five role-entry skills `alchemist`, `oracle`, `council`, `watchdog`, `wake`, and the five alias stubs. They stay in the Legion plugin at `skills/<name>/` and are not in the library (R5.2 section 4.1).
- **The library manifest**, `library/manifest.json`, one entry per library skill, replaces 1.0.1's `catalog.json` (C07).

## Shape: layout

```text
library/<domain>/<name>/SKILL.md        library skills, domains: core, engineering, design, writing, research, marketing, operations
library/_shared/                        shared references of library skills
library/manifest.json                   generated at INT
skills/<name>/SKILL.md                  agent commands only: alchemist, oracle, council, watchdog, wake, debugger, dispatch, tasklist, delivery, gotchas
tools/<name>/                           executable code of a skill's helpers (never in library/)
legion <name>                           the named tool a skill calls by bare name
```

A helper script or CLI is a tool, never library content (R5.2 sections 4.4 and 5). A skill's text calls it by its bare name. Executable files (`.js`, `.mjs`, `.cjs`, `.ts`, `.py`, `.sh`, `.ps1`, `.cmd`) are not allowed in `library/`, except under a folder named `assets/` (a template that is copied into an output and never run by the agent). Examples: the designer scripts live in `tools/designer/` (run by `legion designer`) and no other tool directory remains.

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
    version: <MAJOR.MINOR.PATCH>  # library skills: required (defined here)
    effects: [<string>, ...]      # library skills: required (defined here)
    host_requirements: [<string>, ...]  # library skills: required (defined here)
    phone_capable: <bool>         # library skills: required (defined here)
---
```

Top-level keys are only these nine (`name`, `description`, `disable-model-invocation`, `paths`, `allowed-tools`, `argument-hint`, `context`, `agent`, `metadata`). Any other top-level key is an error.

| Field | Enumeration or limit |
| --- | --- |
| `domain` | `core`, `engineering`, `design`, `writing`, `research`, `marketing`, `operations`. A library skill's folder is `library/<domain>/`; an agent command has domain `core` |
| `tier` | `always`, `domain`, `paths`, `user-only`, `alias` (defined here). It is the exposure class that the Legion plugin projection uses (which descriptions are listed, which are user-only). It is not a route selection: Arcane does not select a skill by this field (C07). The former Membrane selection proposal is superseded by Legion ownership |
| `description` | One string after YAML parsing. Quoting is allowed. Length counted in characters after parsing. `always`: at most 200. Every other tier: at most 140 (defined here for `paths`, `user-only` and `alias`; §6 states only the always and domain limits). |
| `name` | Equals the folder name. Lowercase letters, digits and hyphens. |
| `allowed-tools` entries | A harness tool name, or a bare `lg-*` name from C10 (including the skill-helper tools: `Bash(legion designer *)`, `legion council`, `legion foundation`, `legion brand-identity`, `legion seo`, `legion mobile-build`, `legion route`) |
| `paths` entries | Glob strings relative to the project root, no leading `/`. Required non-empty when `tier` is `paths` (defined here). |
| `version` | `MAJOR.MINOR.PATCH`, digits only. The library skill's own version; `1.0.1` for every skill at the 1.0.1 release (assumed: no per-skill history exists) |
| `effects` | List of lowercase hyphenated strings. The effects the skill declares (for example `source-read`, `artifact-write`, `network-request`, `repository-write`, `process-exec`). Carried from the base file's top-level `effects` unchanged |
| `host_requirements` | List of lowercase hyphenated strings. The host capabilities and tools the skill needs (for example `legion`, `web-search`, `legion verify`). Carried from the base file's top-level `hostRequirements` unchanged, plus every bare `lg-*` tool the skill calls |
| `phone_capable` | Boolean. `true` only when the skill can run on a phone, which runs no commands: `effects` has no `process-exec` and `host_requirements` is empty (C02-R14). Set from the base rule that CodeRight's iPhone bundle applies (drops a skill that declares `process-exec` or any host requirement) |
| Body | At most 6 KB (6,144 bytes). It is the index: the steps and the rules that always apply, with pointers into `references/` (amended 14 Dec 2026, below). |

Tier to skill (from `ARCHITECTURE.md` §6):

- Library, `always`: the engineering skills and the core skills `handoff`, `learn`, `decide`. `user-only`: `guard`, `terse`. `paths`: `ios-development`, `macos-development`, `android-development`. `domain`: the rest.
- Agent commands, `always`: `oracle`, `council`, `alchemist`. `user-only`: `watchdog`, `wake`. `alias`: `debugger`, `dispatch`, `tasklist`, `delivery`, `gotchas`.

`version`, `effects`, `host_requirements` and `phone_capable` are library keys. An agent command carries none of them: it is not in the manifest (C02-R13).

## Shape: library manifest

`library/manifest.json` is generated at INT by the library loader, `tools/library/manifest.py` (retired on 18 December 2026; successor `LibFlavorTools` in `internal/gatetools/libmanifest.go`), which runs C02-R01 to C02-R15 first (C02-R10). It follows the entry shape that C07's `catalog.json` had, with the fields R5.2 section 6 lists for a package manifest (stand-in).

```json
{
  "schema": 1,
  "package": {
    "kind": "skill-library",
    "name": "legion-skills",
    "version": "1.0.1",
    "source_commit": null,
    "visibility": "public",
    "stand_in": "membrane-library-format"
  },
  "compat": {"manifest_schema": 1, "min_host_schema": null},
  "skills": [
    {
      "id": "example-skill",
      "version": "1.0.1",
      "path": "library/engineering/example-skill",
      "digest": "<sha256 hex>",
      "domain": "engineering",
      "tier": "always",
      "description": "<C02 description>",
      "paths": [],
      "triggers": [],
      "roles": [],
      "disable_model_invocation": false,
      "effects": [],
      "host_requirements": [],
      "phone_capable": true,
      "files": [{"path": "SKILL.md", "sha256": "<hex>", "size": 1}]
    }
  ]
}
```

- One entry per library skill, sorted by `id`. `id` is the `name`. Values copy the SKILL.md frontmatter; `files` lists every file of the skill folder, sorted by path, with the path relative to the skill folder.
- `digest` is the SHA-256 hex of the text formed by writing, for each file in sorted path order (bytewise), `<path>`, a NUL character, its `sha256` and a line feed (the same formula as C03's catalog manifest).
- `source_commit` is `null` in the committed file and is filled when a release is cut. `visibility` is `public`, `private` or `unconfirmed`; source visibility follows C02-R16. Package publication requires separate authorization. Never publish a package marked `unconfirmed`. `compat` states the manifest schema and the host schema the package needs; `null` means none exists yet (assumed, pack recommendation; ruling pending) [ruling 5].
- The Legion plugin's release carries a generated copy of the library, pinned by the manifest's digest. `adapters/plugin/library.lock.json` (generated at INT) records `{"schema": 1, "library_version": "<package.version>", "manifest_sha256": "<sha256 of library/manifest.json>", "skills": <count>}`. A machine with only the Legion plugin needs neither Membrane nor the Pulse plugin (LG-3).
- Each consumer reads the manifest, never the folders: CodeRight's iPhone build takes the entries with `phone_capable: true` instead of crawling `skills/*/SKILL.md` and reading keys from the top of each file.

## Shape: alias stub

An alias is an agent command with `disable-model-invocation: true`, `tier: alias` and `alias_of` set. It lives at `skills/<alias>/SKILL.md`. Its body is one line:

```text
Alias of `legion:<alias_of>`. Load that skill.
```

Example, the stub for `debugger` (`skills/debugger/SKILL.md`):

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

An alias stays a Legion plugin command because it names a Legion invocation (`legion:debug`); it is not a skill of the library (defined here; the pack lists only the five role-entry skills as agent commands, so this is an assumption).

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
    version: 1.0.1
    effects: [source-read]
    host_requirements: [legion verify]
    phone_capable: false
---
```

Illustrative only. Not a shipped file.

## Removed keys

These keys are removed from SKILL.md (defined here). Each has a stated reason or successor.

| Key | Where it is today | Successor |
| --- | --- | --- |
| `kind` | Top level (40 files) | None. Skill selection leaves Legion (C07). |
| `capabilityClass`, `discoverability`, `target`, `operations` | Top level | None. |
| `effects` | Top level (40 files) | `metadata.legion.effects`, for the library manifest (R5.2 LG-4) |
| `hostRequirements` | Top level | `metadata.legion.host_requirements`, for the library manifest (R5.2 LG-4). It no longer stays only in `dependencies.json` |
| `domain` | Top level | `metadata.legion.domain` |
| `metadata.legion.provenance`, `licenseState`, `rightsReceipt`, `publish` | `metadata.legion` | None. `RIGHTS.json` stays beside the skill (below). |

## Sidecar files

Sidecar files stay beside their `SKILL.md`. They move or are deleted with it, as the ledger row for each path says (defined here: the rule that the ledger already applies).

| Sidecar | Rule (defined here) |
| --- | --- |
| `agents/openai.yaml` | Kept unchanged. C02 does not read it. Its descriptions are not budgeted. |
| `dependencies.json` | Kept unchanged. C02 does not read it. |
| `evals/*.json` | Kept unchanged, except that the `skill` field must equal the new `name` after the move. |
| `RIGHTS.json` | Kept unchanged. It exists beside six skills (`audit`, `audit-fix`, `audit-visual`, `brand`, `foundation`, `commit`). Its only deletion is `commit`, per the ledger. A skill with a `RIGHTS.json` is published only after its rights are checked (C02-R16). |
| `references/`, `config/` | Kept unchanged. |

## Rules

- C02-R01. `name` equals the folder name and is unique across the library and the agent commands.
- C02-R02. Every SKILL.md has `description`, `metadata.legion.domain` and `metadata.legion.tier`.
- C02-R03. A top-level key outside the nine listed is an error (the check fails; its Python form `tools/library/manifest.py` was retired on 18 December 2026, successor `internal/gatetools/libmanifest.go`).
- C02-R04. `metadata.legion` holds only `domain`, `tier`, `triggers`, `roles`, `alias_of`, `version`, `effects`, `host_requirements` and `phone_capable`.
- C02-R05. `always` descriptions are at most 200 characters. Every other tier is at most 140.
- C02-R06. Body at most 6 KB. The body is the index; depth goes to `references/`.
- C02-R07. A `tier: alias` skill has `disable-model-invocation: true` and `alias_of`, and its body is the one line above. The alias set is `debugger` to `debug`, `dispatch` to `build`, `tasklist` to `plan`, `delivery` to `commit`, `gotchas` to `learn`.
- C02-R08. A `tier: paths` skill has a non-empty `paths` list.
- C02-R09. A `tier: user-only` skill has `disable-model-invocation: true`.
- C02-R10. The library loader (`tools/library/manifest.py`, retired on 18 December 2026; successor `internal/gatetools/libmanifest.go`) runs C02-R01 to C02-R09 and C02-R12 to C02-R15 before it emits `library/manifest.json`. One failure fails the build. It replaces `catalog.py` and `catalog.json` (C07).
- C02-R11. At `ee742afb` the rules are violated, and the ledger's L05, L06, L08, L10, L11 and L12 rows fix them. Forty SKILL.md files carry `kind:`. Thirty SKILL.md files have a description line over 205 bytes, counted with the key. The count is a fact of the base; the fix is the lane's.
- C02-R12. A library skill has `version` (`MAJOR.MINOR.PATCH`), `effects`, `host_requirements` (lists of lowercase hyphenated strings) and `phone_capable` (boolean) in `metadata.legion` (defined here).
- C02-R13. An agent command (a skill under `skills/`) has none of the four library keys, and is not in the manifest (defined here).
- C02-R14. `phone_capable: true` requires no `process-exec` in `effects` and an empty `host_requirements`. The iPhone bundle takes exactly the entries marked `true` (R5.2 section 17, "iPhone skills").
- C02-R15. The library holds instructions and data only. No executable file is under `library/` except under an `assets/` folder; a helper is a tool in `tools/<name>/` with a launcher in `bin/` (R5.2 section 20: no executable code inside the skill library). The manifest tool refuses a violation.
- C02-R16. Skill source is public, including the reusable health & brand procedures. Health & brand input data are private. Keep those inputs out of tracked examples, fixtures, generated outputs, packages & published history [Adrian, 13 Dec 2026, Orthic #41]. It holds no personal learned skill and no proprietary procedure. A skill whose folder has `RIGHTS.json` is listed in the manifest only after its rights are confirmed; until then it is marked in `library/README.md` as not yet cleared. Not verified: the rights status of any skill.
- C02-R17. The canonical authored skill source remains `skill-library/library/` in Legion. The repository root `library/` is a generated, digest-pinned projection only; it is never the authored source. The packaged manifest and compatibility lock retain their existing verification requirements.

## Not verified

- Whether `claude plugin validate --strict` accepts `metadata` as a nested mapping. The spike verified the nested folder layout, not this key.
- Whether the plugin manifest may list `./library/<domain>/` directories as skill roots. The spike used `./skills/<domain>/`; the path name is the only difference, not tested.
- Whether Codex reads `agents/openai.yaml` in 1.0.1. `ARCHITECTURE.md` §13 says only "harness-native install".
- Whether any 1.0.1 tool reads `dependencies.json`. The base plan names no reader.
- Whether any rights check reads `RIGHTS.json` after the removal of `metadata.legion.rightsReceipt`. The base plan names no such check; C02-R16 states the intent only.
- The eval validator for `evals/*.json` in 1.0.1. `legion-dev check-skill-evals` exists today; the base plan does not say it is kept.
- Membrane's library format. The manifest above is a stand-in named after the pack's wording; Membrane (UA-2) owns the real one, and the move to a package is then a change of this manifest's writer, not of any skill.
- The set of `effects` and `host_requirements` values. They are carried from the base files unchanged and are not a closed vocabulary here.
- The body limit was 3 KB, set for the Claude Code listing. Amended 14 Dec 2026 (owner, in chat): the listing carries only descriptions, a body loads only when its skill runs, and 17 of 55 bodies sat within 100 bytes of the limit with wording cut to fit. The limit is now 6 KB, a ceiling and not a target. Skills move to Membrane (Pulse) after Z1; whether its library keeps any limit is its choice.
- Which skills have rights that allow public release. No rights review has run.
