# For the Legion agent: Legion becomes the agent system

4 December 2026. One document for the Legion agent, to commit beside `docs/architecture/unified-agent-architecture.md`. It amends the Legion 1.0.1 proposal where it names packages; the rest of 1.0.1 stands.

Under R5.2, Legion is the agent system: domain-neutral roles (lead, planner, doer, reviewer, investigator), the router that picks the role and the process, the review processes, the guard for third-party harnesses, and the agents' tools. Legion's domain and method skills move to Membrane's skill library.

This is not permission to build, run, publish, install or push. Legion's contracts are frozen at contracts-1.0.1, so no projection changes until the L00 owner and Adrian approve the amendment. Adrian's answers quoted in the common file were typed in claude.ai, not in a Pulse-linked chat; confirm them with him. A document carries no approval.

Read at: Legion `ac994eb` (0.3.23), RightKit `d79a03d`, CodeRight `d50acfa`, Pulse `4c486d3`, and the uploaded `legion-1.0.1.zip`. Section numbers are the common file's.

## Commit

`UNIFIED_AGENT_ARCHITECTURE.md` to `docs/architecture/unified-agent-architecture.md`, byte-identical; the pack's `README.md` gives its SHA-256. Do not edit it in place.

## What Legion has today

| Fact | Where |
|---|---|
| SSOT rule: "Legion is the only always-on orchestrator" | `docs/LEGION-CANONICAL-SSOT.md:75` |
| Precedence: SSOT, `AGENTS.md`, `src/roster/*` and `doctrine/*`, skills, generated projections | `docs/LEGION-CANONICAL-SSOT.md:26-36` |
| Roster: `src/roster/` (five roles), `agents/` (six projections), `doctrine/` (eight); no Scout | Those folders |
| 32 skills, among them role-entry skills `alchemist`, `oracle`, `council`, `watchdog`, `wake` | `skills/` |
| Skills carry top-level `effects` and `hostRequirements`; only `designer` ships scripts | e.g. `skills/research/SKILL.md`; `skills/designer/` |
| RightKit's Legion policy adapter is qualified against `6fec4bb`, behind a feature no consumer enables | RightKit `crates/rightkit-agent-policy/src/legion/mod.rs:4`, `Cargo.toml:36` |
| CodeRight's iPhone app bundles skills from Legion v0.3.22 | CodeRight `apps/coderight-ios/legion-skills.lock.json` |

## What Legion owns after R5

| Keeps | Hands over |
|---|---|
| Agents: Legion, Scout, Sage, Alchemist, Alchemist Specialist, Oracle; workflows Council and Sentry; modules Arcane and Guard | Domain and method skills (research, audit, designer, writing, marketing, seo, architect, qa, commit, debugger and the rest) to Membrane's skill library |
| Role-entry skills, as agent commands | |
| Router: which agent, which process (design or do), which depth | Skill selection, to Membrane |
| Guard, git hooks, stop arbiter, verification ladder, push policy | |
| Tools: `lg-*` and every skill helper (designer gate, QA, council seats, foundation, brand identity, SEO and mobile-build wrappers) | |
| The Legion plugin for Claude Code and Codex, and the agent catalog package | |

## Asks

### LG-1. Reword the SSOT and Sage's doctrine (Adrian answered; confirm)

SSOT section 2, rule 1, proposed text: "**The agent you open is the root lead.** It owns the request, delegates, and keeps the follow-up. Sage is the design authority for the scope it is given and may open Alchemists to build an accepted design. The host that runs the task (CodeRight, Prana or a harness) owns its execution. No agent runs as a resident process."

Update the section 3 ownership rows so identity and authority point to the agent files in LG-2. Rule 2 ("roles do not contain skills") stays and becomes the basis of LG-2.

### LG-2. Write every role as three domain-neutral files (L05; contracts amendment through L00)

- `roster/<name>/agent.yaml`, `roster/<name>/SOUL.md`, `roster/<name>/DOCTRINE.md` (common file, section 3.2), with ids `legion:<name>` and RightKit's schema 3.
- **Roles are domain-neutral** (section 3.1): lead, planner, doer, reviewer, investigator, the same in engineering, marketing or finance. Today's role docs carry engineering rules; for example `src/roster/alchemist.md` forbids workers builds, tests, installs and re-pins. Move those rules to the engineering skills and to CodeRight's presets and host rules, so the same Alchemist can be a coder or a marketing analyst.
- From today's sources: `src/roster/<role>.md` becomes `SOUL.md` and `agent.yaml`; `doctrine/<role>.md` becomes `DOCTRINE.md`. The 1.0.1 ledger already moves doctrine to `roster/<role>/doctrine.md`; R5.2 renames it and adds the other two files.
- `agent.yaml` carries `model_requirements` (reasoning depth, tier, vision, context window, tool-schema class) and `required_skills` and `conditional_skills` by library id and version. It never names a concrete model: each host picks one that meets the requirements.
- Each role file marks what an extending agent cannot change: its doctrine, its verification requirements, its required skills and its ceiling (common file, section 3.2). A personal agent that `extends` a role may add skills and change voice and job, nothing more.
- The C03 role card (1.5 KB body) becomes a generated view, keeping its budget and sections.
- Kinds: `agent` for legion, scout, sage, alchemist, alchemist-specialist, oracle; `workflow` for council and sentry; `module` for arcane and guard. Oracle's tiers become `modes: [light, deep]`.

### LG-3. Publish the agent catalog package and a self-sufficient plugin (L07)

`adapters/generate.py` produces, from the agent files:

1. The agent catalog package: a RightKit runtime artifact with a manifest listing each role's id, kind, revision, digest and files. RightKit's loader reads it for CodeRight and Prana; neither parses Legion's Markdown. This replaces 1.0.1's `roles.json`.
2. The Legion plugin's release for Claude Code and Codex, carrying generated agent files **and a generated copy of the skill library, pinned by digest**. A machine with only the Legion plugin needs neither Membrane nor the Pulse plugin (Gemini's catch, common file section 6). When the Legion plugin is installed, it is the only plugin that projects packaged skills into that harness.

### LG-4. Hand the skills to Membrane (L06, L08; ruling 1)

- Move every domain and method skill into the skill library's source. Ruling 1 recommends a public repository (Legion's, or a dedicated skill-library repository), published as a public package.
- For each skill, hand Membrane its `effects`, `hostRequirements` and whether it can run on a phone, for the library manifest.
- Keep the role-entry skills (`alchemist`, `oracle`, `council`, `watchdog`, `wake`) as agent commands in the Legion plugin.
- Keep every helper script and CLI as a named tool in `bin/`; skill text calls tools by bare name, as 1.0.1 plans.

### LG-5. Split the router (L04)

Arcane decides the role, the intent (design or do), the risk and the task conditions that switch on conditional skills. Membrane resolves skills from those (common file, section 4.5). 1.0.1's skill catalog, `catalog.json` and domain tiers stop being Legion's. The labelled-prompt fixtures move with what they test: role, intent and risk fixtures stay; skill-choice fixtures go to Membrane.

### LG-6. Write intent and risk as two dimensions (common file, section 8)

- **Design process:** Sage is the design authority; a frozen plan; isolated jurors once; the arbiter once if they disagree; a decision record. The root lead stays the agent the user opened.
- **Doing:** no jury and no planning ceremony; one Oracle check sized to risk.
- **Invariant:** "just do it" skips planning ceremony, never security or verification gates. 1.0.1's critical-path rule stays: a first edit to migrations, auth, signing, entitlements, data deletion, payments or concurrency raises the task to L3, with one Sage round before more edits, Oracle deep and R0 to R3.
- **No loops:** a second round only with new evidence, as 1.0.1's bounded escalation and loop guard already say. The user can override intent, never risk.

### LG-7. Installing Legion

`legion install` installs the plugin with its pinned agent files and skill copy, the hooks and the tools; nothing else is needed for Claude Code and Codex, and nothing stays running. 1.0.1's "self-contained" principle holds. CodeRight and Pulse install the shared packages themselves; the Legion plugin does not need the shared install.

### LG-8. Sentry runs on the host's scheduler

Sentry is a workflow that a host schedules: a Prana routine, a CodeRight bot, or the harness's scheduler. Legion ships no scheduler.

### LG-9. Publish enforcement fidelity per harness (C04)

So RightKit can requalify its Legion adapter, pinned to `6fec4bb` today.

## 1.0.1 packages this touches

| Package | Change |
|---|---|
| L04 Router | Skill selection removed (LG-5) |
| L05 Roster | Three files per agent; generated cards (LG-2) |
| L06, L08 Skills | Skills handed to the library instead of ported inside Legion; their tools still ported into `bin/` (LG-4) |
| L07 Packaging | The agent catalog package, and a plugin release carrying generated agents and a pinned skill copy (LG-3, LG-7) |
| `CAPABILITIES.md` | Each skill's successor points to the skill library |

## Not to do

No roles beyond the catalog, and no role per domain. No resident process or MCP server. No model names in agent files. No copies of skills inside Legion once the library ships. No second verification system beside the ladder and the broker.

## Waits on

- Adrian: section 18, rulings 1, 4 and 5.
- RightKit: schema 3 and the package format (UA-0).
- Membrane: the library format, to receive the skills (UA-2).

## Qualification to add

| Scenario | Passes when |
|---|---|
| One source | Every generated card, harness agent and catalog entry matches the agent files' digests |
| Card budget | Every generated card body is 1.5 KB or less |
| Kinds | Arcane and Guard never project as agents; Council and Sentry only as workflows |
| Intent | A design request runs jurors once; a "just do it" request runs none; no second round without new evidence |
| Legion alone | With only the Legion plugin in Claude Code, roles and skills work without Membrane or Pulse |
| Role neutrality | The same Alchemist runs as a coder preset in CodeRight and a marketing analyst preset in Prana; no engineering rule sits in a role file |
| Risk gate | A "just do it" edit to a payment path still gets one Sage round, Oracle deep and R0 to R3 |
