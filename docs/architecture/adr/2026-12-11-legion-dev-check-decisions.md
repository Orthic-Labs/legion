# ADR: Decisions in the legion-dev checks and legion-readonly

Date: 2026-12-11
Status: Accepted
Source: `engine/bins/legion-dev/src/`, `engine/crates/legion-readonly/src/lib.rs`

Each entry gives the decision, the line it sat on in the file under the heading (at `c30520098`), and the comment's own words. The comment ratchet (`ci/comment-baseline.json`) moved these comments out of the code (78-C, orthic#36 7608976983). Line-break joins in the quotes are shown as spaces. The Windows workaround in `legion-readonly` (`remove_empty_root`) is a shortcut, not a decision; it is Orthic-Labs/legion#170.

## `engine/bins/legion-dev/src/checks/dependency_closure.rs`

### A 1.0.1 skill with no declaration file declares only its frontmatter's host capabilities

- Item: line 442
- Comment: "A 1.0.1 skill states its host requirements in `metadata.legion` (C02), so one with no declaration file declares no package resource and exactly the host capabilities its frontmatter names."

### An agent command's declaration file alone states its host needs

- Item: line 446
- Comment: "An agent command carries no `host_requirements` key (C02-R13): its declaration file alone states what it needs from the host."

### Host requirements are read from metadata.legion first, then the older top-level form

- Item: line 589
- Comment: "Host requirements of a Legion 1.0.1 skill, whose frontmatter keeps Legion's keys under `metadata.legion` (C02). `None` when the text is not in that form, so the older top-level form is parsed instead. The inner `None` is a 1.0.1 skill with no `host_requirements` key: an agent command."

### An alias may route to a pinned library skill Legion does not carry

- Item: line 781
- Comment: "Ids of the library skills the plugin pins in `adapters/plugin/library.lock.json`. Legion does not carry the library; an alias may still route to a pinned skill."

### Bundles are found by location, and an agent command wins a shared name

- Item: line 814
- Comment: "Every packaged semantic bundle as `(id, directory relative to the package root)`: agent commands at `skills/<id>` and library skills at `library/<domain>/<id>`. An agent command wins a name both would claim."

### A missing bundle is reported at the agent-command location

- Item: line 853
- Comment: "The directory of bundle `id` relative to the package root. An id that names no bundle keeps the agent-command location, so its absence is reported against that path."

### With no manifest registry, every SKILL.md directory enters the closure

- Item: line 1116
- Comment: "Legion 1.0.1 keeps no per-skill manifest registry: a bundle is a directory with a SKILL.md, and each one enters the closure."

## `engine/bins/legion-dev/src/checks/retirements.rs`

### Retirement rows may live in the ledger or in a lane fragment

- Item: line 1
- Comment: "Retirement-ledger gate. AGENTS.md requires every deleted skill file, script, hook, or rule to get a row in `docs/provenance/retirements.md` or in a lane fragment under `docs/provenance/retirements.d/`."

## `engine/bins/legion-dev/src/checks/run_skill_evals.rs`

### The eval executor covers agent-command and library eval corpora

- Item: line 1
- Comment: "Deterministic executor for the skill-eval corpus (`skills/**/evals/*.json` and `library/**/evals/*.json`)."

### Specialist eval paths map to (parent, branch) in both corpora

- Item: line 677
- Comment: "`skills/<parent>/specialists/<branch>/evals/..` or `library/<domain>/<parent>/specialists/<branch>/evals/..` → `(parent, branch)`."

## `engine/bins/legion-dev/src/checks/skill_evals.rs`

### The structural eval gate covers agent-command and library eval corpora

- Item: line 1
- Comment: "Structural gate for the skill-eval corpus: `skills/**/evals/*.json` (agent commands) and `library/**/evals/*.json` (library skills)."

### Skills live under skills/ and library/

- Item: line 78
- Comment: "Directories that hold skills: agent commands and library skills."

### Library eval cases may name Legion's agent commands

- Item: line 98
- Comment: "Legion's agent commands. The library's eval cases name them as the skill a prompt must or must not reach, and the library's source does not hold them."

## `engine/bins/legion-dev/src/repo.rs`

### The repository root is found by walking up, and the skill library's source counts as one

- Item: line 3
- Comment: "Walk up from the current directory until a directory containing `package.json` and either an `engine/` directory (Legion) or `library/manifest.json` (the skill library's source, so the skill-eval checks run there too) is found. Mirrors the Node scripts' `resolve(dirname(fileURLToPath(import.meta.url)), '..')` (repository root, one level above `scripts/`), without depending on the binary's own install location."

## `engine/crates/legion-readonly/src/lib.rs`

### A failed removal names what it left behind

- Item: line 69
- Comment: "Names what is still under `root` after a removal, up to eight entries, each with its kind and read-only flag, so a failure says what was kept."
