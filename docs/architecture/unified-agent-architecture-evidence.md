# R5.2 evidence

Every code claim in `UNIFIED_AGENT_ARCHITECTURE.md` (R5.2) and the five handoffs, with the file and line it was read from. Read on 4 December 2026 from shallow clones of each repository's default branch. Nothing was compiled or run.

| Short name | Repository | Commit |
|---|---|---|
| RK | `bogusyogi/rightkit` | `d79a03d52fcefe20591c09c567feceba0a15325b` |
| PU | `bogusyogi/pulse` | `4c486d3dc2a633f3fec50201e3cc869fe411cb43` |
| CR | `bogusyogi/coderight` | `d50acfad3c6d5a255503283d03b305a996815466` |
| LG | `Orthic-Labs/legion` | `ac994ebd1256d0b1136fa358b9f661dd0c73023b` |

Status: **holds** = R3's claim checked and true; **corrects** = differs from R3; **new** = not in R3. Rows under "Skills, Membrane and the shared install" were added for R5, rows under "Added for R5.1" for R5.1, and rows under "Added for R5.2" for this revision.

## RightKit

| Claim | Where | Status |
|---|---|---|
| `AgentDefinition` is schema 2, rejects unknown fields, holds id, name, description, model ceiling, capabilities, tool, budget and routing ceilings, escalation graph | RK `crates/rightkit-evidence-contracts/src/agent.rs:31-45` | holds |
| `InvocationGrant` is schema 1 with agent id, task id, capabilities, tools, budget, route, context | RK `crates/rightkit-evidence-contracts/src/agent.rs:79-91` | holds |
| `AgentId` accepts any non-empty string without control characters | RK `crates/rightkit-evidence-contracts/src/id.rs:7-22, 69` | new |
| `AgentProfile::authorize` checks identity, budget, `tools.allow`, route and capabilities; it never reads `tools.deny` | RK `crates/rightkit-agent-orchestration/src/profile.rs:37-85` | holds |
| An empty `worker_profiles` allows any route; an empty `capabilities` allows any capability; an empty `tools.allow` allows no tool | RK `crates/rightkit-agent-orchestration/src/profile.rs:54-83` | new |
| `AgentDefinition` and `AgentProfile` are used by the evidence application and policy rules, not by the agent server | RK `crates/rightkit-evidence-application/src/lib.rs:27, 313, 543`; `crates/rightkit-policy-rules/src/model/decision.rs:19`; no match in `crates/rightkit-agent-server` | corrects |
| `AgentDescriptor` registry with 28 built-ins (5 core, 9 specialists, 11 workers, 3 infrastructure), names as listed in section 7.5 | RK `crates/rightkit-agent-orchestration/src/coding/registry.rs:33, 169`; `coding/builtins/roster/{core,specialists,workers,infrastructure}.rs` | holds |
| Write-capable tools per built-in role (section 7.5 table) | RK `coding/builtins/roster/*.rs`, the tool list of each `AgentDescriptor::builtin` call | new |
| `shell` can change files; signoff and verifier hold it | RK `crates/rightkit-agent-server/src/orchestrator/run_conductor/finalize_goal.rs:3, 29-31` | new |
| `RolePackV1` exists; `role_pack.rs` says it is called only from tests | RK `coding/router.rs:13`; `coding/role_pack.rs:3-5` | corrects |
| `RolePackV2` and `PersonaContract` are the live spawn path | RK `coding/role_pack.rs:38`; `coding/personas.rs:19`; `crates/rightkit-agent-server/src/orchestrator/router.rs:63-65, 80-82` | corrects |
| `personas.rs` still says nothing consults it, though the agent server now does | RK `coding/personas.rs:1-10` against `rightkit-agent-server/src/orchestrator/router.rs:63` | new |
| Three role-pack files, byte-identical in two crates | RK `crates/rightkit-agent-orchestration/data/coding/role-packs/{orchestrator,coder,verifier}.v1.toml` and `crates/rightkit-agent-server/data/role-packs/` (compared with `cmp`) | new |
| `verifier.v1.toml` declares toolset `verification-readonly`, permissions `inspect` and `run-checks`, isolation `producer-independent` | RK `crates/rightkit-agent-orchestration/data/coding/role-packs/verifier.v1.toml` | new |
| A third role-pack struct, `RolePack`, in agent-policy, with no caller found outside its crate | RK `crates/rightkit-agent-policy/src/role_pack_resolver.rs:15`; `src/lib.rs:35` | corrects |
| `AgentOverride` holds per-role model, effort, toolset, `spawnable_roles` | RK `crates/rightkit-agent-config/src/types.rs:628-648` | new |
| Spawn limit by role in the agent server | RK `crates/rightkit-agent-server/src/daemon_state.rs:403-430` | new |
| `BotProfileV1` mixes definition fields with `tool_grants`, `permissions`, `triggers`, `enabled` | RK `crates/rightkit-scheduler/src/profile.rs:34-82` | new |
| Bots are created, run, paused, imported and exported through the agent server | RK `crates/rightkit-agent-server/src/cli_definitions_command.rs:235-239, 749-770`; `crates/rightkit-agent-server/src/scheduler/execution.rs:27` | new |
| `AuthorityFreeBotPackage` carries id, name, instructions, templates, capability labels, schedules, provenance and a content hash; imported schedules are always paused | RK `crates/rightkit-workflow/src/control_plane/import_export.rs:129-155` | new |
| Legion adapter pins Legion `6fec4bb02224f1db5e876603dfa6c5e43848be62` | RK `crates/rightkit-agent-policy/src/legion/mod.rs:4` | holds |
| The adapter sits behind the `legion` feature, which CodeRight's pin does not enable | RK `crates/rightkit-agent-policy/Cargo.toml:36`; CR `engine/Cargo.toml:46` | new |
| `spawn_subagent`, `wait_for_subagents`, `interrupt_subagent` exist | RK `crates/rightkit-agent-coding-tools/src/spawn_subagent.rs:47-48, 555-556, 770-771` | holds |
| `followup_task` exists; its live supervisor is not wired | RK `crates/rightkit-agent-coding-tools/src/send_message.rs:1-14, 172` | holds |
| Crate versions in main: evidence-contracts 0.1.1, agent-orchestration 0.1.8, agent-policy 0.2.4, scheduler 0.3.1, agent-server 0.3.3, agent-config 0.1.6, agent-task-contract 0.1.2 | RK each crate's `Cargo.toml` | new |

## Pulse (Prana)

| Claim | Where | Status |
|---|---|---|
| The agent request and act paths run only the `claude-code` route | PU `engine/src/journal/agent_request.rs:22, 59-62`; `engine/src/journal/agent_act.rs:36` | holds |
| `build_toolbox` builds the allowed tool set | PU `engine/src/journal/agent_act.rs:904` | holds |
| Pulse pins `rightkit-agent-task-contract` 0.1.2 and `rightkit-scheduler` 0.3.1 | PU `core/Cargo.toml:49`; `engine/Cargo.toml:95` | new |
| No `SOUL.md` or specialist code exists yet | No match for `SOUL` in PU `*.rs`, `*.ts`, `*.swift` | new |
| The Prana pack in the repository is newer than the 3 December upload (RL9, C64) | PU `docs/prana/00_START_HERE.md`, `docs/prana/BINDING_DELTA.md` section 4 | new |
| C21, C45, C52, C55 | PU `docs/prana/BINDING_DELTA.md:110, 160, 172, 175` | holds |
| P-23, P-40 journeys | PU `docs/prana/DISPATCH_BOARD.md` | holds |
| Telegram excluded (PH-D5) | PU `docs/contracts/phone.md:27`; `docs/architecture/2026-11-24-agent-blueprint/02-architecture.md:66` | holds |
| Non-exhaustive enums for anything CodeRight reads (CON-1); the `coderight.effect` scope comes with CW3-A | PU `docs/coderight-answers-2026-12-03.md`, P2 and P5 | new |
| Pulse's plugin for Claude Code, Codex and Muse | PU `plugins/{claude,codex,muse}/pulse/`; `.claude-plugin/marketplace.json` | new |

## CodeRight

| Claim | Where | Status |
|---|---|---|
| The orchestration crate is a one-line re-export of RightKit's | CR `engine/crates/orchestration/src/lib.rs:1` | holds |
| Pins `rightkit-agent-orchestration` =0.1.8, `rightkit-agent-policy` =0.2.4 (as `coderight-policy`), `rightkit-scheduler` =0.3.1, `rightkit-agent-config` =0.1.6, `rightkit-agent-server` =0.3.3 | CR `engine/Cargo.toml:46, 63, 97, 99, 108` | holds |
| The final plan is approved | CR `docs/plans/2026-12-03-coderight-final/00_START_HERE.md:3` | corrects |
| DEL-3 and CJ-42 | CR `docs/plans/2026-12-03-coderight-final/DISPATCH_BOARD.md:251, 371` | holds |
| The iOS app bundles skills from Legion v0.3.22 (`3fda87d`) | CR `apps/coderight-ios/legion-skills.lock.json:4-5` | new |
| The bundle script reads `skills/*/SKILL.md` and drops skills declaring `process-exec` or any `hostRequirements` | CR `apps/coderight-ios/scripts/bundle-legion-skills.py:37, 94-97, 137-147` | new |
| CodeRight's desktop has a Bots pane over the same bot routes | CR `apps/coderight-tauri/src/components/bots/BotsPane.tsx`; `engine/fixtures/bots/bot-profile-v1.json` | new |

## Legion

| Claim | Where | Status |
|---|---|---|
| SSOT section 2, rule 1: "Legion is the only always-on orchestrator" | LG `docs/LEGION-CANONICAL-SSOT.md:75` | holds |
| SSOT precedence ranks `src/roster/*` and `doctrine/*` as owners and generated projections last | LG `docs/LEGION-CANONICAL-SSOT.md:26-36` | new |
| Current roster: `src/roster/` (alchemist, alchemist-specialist, oracle, sage, sentry); `agents/` (those five plus council-seat); `doctrine/` (alchemist, arcane, council-seat, guard, legion, oracle, sage, sentry); no Scout | LG `src/roster/`, `agents/`, `doctrine/` | new |
| Skills today carry top-level `effects` and `hostRequirements` | LG `skills/research/SKILL.md` (example) | new |
| Legion 1.0.1 nests skills in domain folders and restricts top-level frontmatter | `legion-1.0.1.zip`: `ARCHITECTURE.md` sections 3 and 6 (C02) | new |

## Skills, Membrane and the shared install (R5)

| Claim | Where | Status |
|---|---|---|
| Membrane: no MCP server, HTTP listener, installer or updater; state root fixed at `Orthic Labs/Membrane/state`; hook context capped at 10,000 characters; Adapt only proposes | PU `membrane/AGENTS.md:11, 20, 24, 26` | new |
| Ledger registers portable skill bodies against manifests, source identity, revision and hash | PU `membrane/docs/product-specification.md:111` | new |
| Skill documents come from `tools/skills/<name>/SKILL.md`, at most 512 | PU `membrane/engine/crates/membrane-runtime/src/ledger/skill_documents.rs:14-18` | new |
| The engine ingests git-tracked `tools/skills/` bodies into a `skills` table | PU `membrane/engine/crates/membrane-runtime/src/store.rs:3671-3690, 3736, 3777` | new |
| `ingest-skills` and `skill-read` commands | PU `membrane/engine/crates/membrane-runtime/src/cli.rs:1453-1470` | new |
| Membrane's pull feeds a skills source to the federation | PU `membrane/engine/crates/membrane-runtime/src/pull/federation_sources.rs:343-347` | new |
| The skills lane takes one generation-sealed index; at most 512 skills and 5 results | RK `crates/rightkit-context-federation/src/providers/skills.rs:3, 25-26` | new |
| A skill catalog entry: id, repository, generation, source hash, title, keywords | RK `crates/rightkit-context-provider-sdk/src/source.rs:62-70` | new |
| P1 Route A: RightKit runtime artifacts plus the shared install for Membrane | PU `membrane/docs/implementation/membrane-delivery-proposal.md:27-46` | new |
| 4 December draft: Pulse or CodeRight may host the Membrane resident | PU `membrane/docs/decisions/2026-12-04-membrane-resident-hosting.md` | new |
| Shared install layout and per-app references | RK `crates/rightkit-models/src/suite/paths.rs:12-13`; `crates/rightkit-models/src/store.rs:641-722` (`register_shared`, `unregister_shared`, `gc_shared`) | new |
| The app list has no `pulse` or `legion`; the kind list has no agent or skill kinds | RK `crates/rightkit-models/src/rightapps.rs:16-34` | new |
| Suite root `Orthic Labs/shared`, already used by HeardRight, ScrapeRight and CutRight | RK `crates/rightkit-roots/src/suite.rs:7-11` | new |
| Project skills under `.agents/skills` and `.claude/skills`, only in trusted workspaces | RK `crates/rightkit-agent-skills/src/shared_roots.rs:13, 31` | new |
| CodeRight's skill catalog goes through `rightkit-agent-skills` | CR `engine/crates/engine/src/skill_catalog.rs:10-11` | new |
| CodeRight onboarding steps: welcome, providers, model, Pro, done | CR `apps/coderight-tauri/src/OnboardingApp.tsx:157, 164, 187, 201, 203` | new |
| Built-in default model per role (section 7 table) | RK `coding/builtins/roster/*.rs`, the model argument of each `AgentDescriptor::builtin` call | new |
| The Pulse plugin ships a `membrane` skill | PU `plugins/claude/pulse/skills/membrane/SKILL.md` | new |
| Legion has 32 skills with a `SKILL.md`; role-entry skills `alchemist`, `oracle`, `council`, `watchdog`, `wake`; only `designer` ships scripts | LG `skills/` | new |
| Prana's first run allows an optional, skippable guided interview | PU `docs/prana/source/R4/06_Agents_Responsibilities_and_Learning.md:53` | new |
| The agent's model route is the owner's choice (RL5) | PU `docs/prana/BINDING_DELTA.md`, section 4 | new |

## Added for R5.1

| Claim | Where | Status |
|---|---|---|
| Legion's SSOT rule 2: "Capabilities describe expertise and method; roles do not contain skills." | LG `docs/LEGION-CANONICAL-SSOT.md:78` | new |
| Legion's Alchemist role file carries engineering rules (workers run no builds, tests, installs or re-pins) | LG `src/roster/alchemist.md:39` | new |
| The `verification-readonly` role-pack toolset maps to the `verifier` profile | RK `crates/rightkit-agent-server/src/api_toolsets.rs:914` | corrects R5 |
| The `verifier` profile: `shell` read-only on the workspace (sandbox write withheld), `git_read`, `git_diff`, LSP; refuses write tools, `git_write`, web and delegation | RK `crates/rightkit-agent-server/src/api_toolsets.rs:746-793` | corrects R5 |
| The built-in security-engineer is read-only analysis: "Security analysis, threat modelling, CVE review. Do NOT use for general implementation."; tools `read_file`, `search`, `git_diff`, `shell` | RK `crates/rightkit-agent-orchestration/src/coding/builtins/roster/workers.rs:127-131` | new |
| Model metadata per model: tier, reasoning depth 0 to 3, context window, vision, tool-schema class, supported efforts | RK `crates/rightkit-llm/src/agent_providers/model_metadata.rs:22-69` | new |
| Shared activation is atomic: staging, `current`, one kept `current.previous` for rollback | RK `crates/rightkit-models/src/store.rs:668-674` | new |
| Effect classes in the task contract: Reversible, IrreversibleDestruction, Spend, Publication | PU `docs/prana/BINDING_DELTA.md:75` (C01) | new |

## Added for R5.2

| Claim | Where | Status |
|---|---|---|
| The verifier read-only shell withholds workspace writes and keeps temp paths writable; only Linux (Landlock) enforces it; macOS and Windows return "not available on this platform yet" | RK `crates/rightkit-agent-coding-tools/src/shell/tools.rs:854-890` | corrects R5.1 |
| The option is off by default; a host turns it on | RK `crates/rightkit-agent-coding-tools/src/shell/host_options.rs:143-147` | new |
| CodeRight turns `shell_verifier_read_only` on | CR `engine/crates/tool_host/src/lib.rs:318-321` | new |
| A verifier role-pack session sets the toolset the shell reads | RK `crates/rightkit-agent-server/src/api_state_subagents.rs:904-907` | new |
| Seatbelt's write-only profile always allows the system temp paths | RK `crates/rightkit-sandbox/src/seatbelt.rs:331-336` | new |
