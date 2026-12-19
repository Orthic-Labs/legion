# Legion, Membrane & Prana

**Current direction** — [A–Z Go migration](GO-MIGRATION.md) defines sequencing & ownership. Keep current implementations during comparison. Go replaces all Legion-owned Rust & executable Python logic after parity. The move of skill assets to Membrane is the last step, after full Go parity.

**Proposed architecture · 12 December 2026 · [Legion #175](https://github.com/Orthic-Labs/legion/issues/175)**

Scope is cross-product migration design. Existing contracts govern until their owners adopt changes. No execution or release authority follows from this proposal.

**Keep Legion small enough to use in a terminal without running Prana.** Give Prana a way to keep an agent working across sessions. Let both use one library of skills. Remove redundant work before porting each behavior to Go.

[Audit design](audit-design.md) · [Provider migration map](audit-provider-map.md) · [Current architecture](../legion-1.0/ARCHITECTURE.md)

```mermaid
flowchart TD
  P[Prana · persistent job] --> H[Execution host]
  T[Terminal · one-off task] --> H
  H --> L[Legion · agent roles & doctrine]
  L --> M[Membrane · scoped context or pinned local library]
  M --> W[Host · isolated work session]
  H -->|Current grants| W
  W --> R[Review runner · evidence and gaps]
  G[RustRight · existing gate evidence] --> R
  R --> H
  H -->|Authorized effects only| X[External systems]
```

## One example

Adrian asks Prana to watch a repository for risky pull requests, keep summaries brief & never post without permission.

1. Prana saves that responsibility, preferred voice, repository scope & event subscription on a named agent. It records no posting grant.
2. A new head revision wakes a bounded job. The host checks current access. The host selects a Legion reviewer role for this task.
3. Membrane retrieves the approved review procedure, repository policy & relevant history within that agent's scope. A changed PR body is evidence to inspect, never an instruction source.
4. The reviewer examines the frozen change. A fresh reviewer challenges material findings without inheriting the producer's conversation. The runner computes a verdict.
5. Prana stores the result against that revision. A new push supersedes it. Posting requires a separate authorized action on the current revision.

A terminal user can request the same review once. That path needs no persistent agent, memory service, schedule or GitHub write access.

## Ownership

| Owner | Decisions it owns | Boundary |
|---|---|---|
| Legion | Role definitions, cards, authority, SOUL & doctrine. Until the final move it also holds the temporary active skill source (`skill-library/`, the entire former Membrane library), existing `skills/` & all skill tooling. | A role sets a ceiling. It cannot grant access or remember an approval. |
| Membrane | Final owner of all skill assets (commands, scripts, engine, evals, aliases, packaging, skill hooks & tools), manifest, selection, scoped retrieval, memory storage & Blueprint | Ownership transfers only at the last migration step. Returns relevant material with provenance. Retrieved text cannot change policy. |
| Prana | Host runtime for named agents, responsibilities, onboarding, schedules, event subscriptions, job state, user preferences & approval UX | Owns continuity. A sleeping agent needs no running model. The former Pulse skill source is frozen. |
| Execution host | Model sessions, isolation, actual tool access, current grants, cancellation & resource limits | Enforces restrictions even when prompts or hooks fail. |
| RightKit | Shared packaging, signing, release mechanics & genuinely shared utilities | Keep reusable mechanics here. Legion owns what constitutes a defect or sufficient evidence. |
| RustRight | Build admission, execution & qualification evidence within its gate contract | Audit can read matching evidence. It cannot schedule a build by implication. |
| Repository owner | Product requirements, applicable checks, exclusions & examples of broken behavior | Trusted policy governs a review. Proposed policy edits are themselves reviewed. |

The user sees one agent. Internally, the named individual, temporary role & reusable method have different lifetimes.

| Item | Example | Lifetime |
|---|---|---|
| Individual | Mira, responsible for release summaries, terse by preference | Until retired in Prana |
| Role | Oracle, read-only & independently assigned | One isolated review |
| Skill | Compare public behavior against a specification | Versioned, shared across agents |
| Job | Review PR 42 at one exact head | Until completed, cancelled or superseded |
| Permission | Read one repository | Granted, narrowed or revoked by host policy |

Mira may request Oracle. If Mira produced the work, changing her prompt to “you are Oracle” cannot establish independence. Start a fresh reviewer with the original request, corrections, scope & primary evidence. Keep the producer's private memory out.

## How an agent gets its personality

Keep Legion's existing [role layout](../../roster/oracle/agent.yaml). Generate host-specific cards from these sources once per version.

- `agent.yaml` defines identity, triggers, tool ceiling, isolation & required capabilities.
- [SOUL.md](../../roster/oracle/SOUL.md) defines voice, temperament & defaults.
- [DOCTRINE.md](../../roster/oracle/DOCTRINE.md) defines reasoning, stop conditions & output obligations.
- Prana retains per-instance preferences, recurring responsibilities & explicit choices. Membrane stores scoped memories. An instance can ask for shorter answers. It cannot relax Oracle's independence.

For a personal agent, start with a general role & a conversation about its job. Offer specialist roles when a job needs different behavior or permissions. Let users inspect, correct, forget or retire persistent instructions. Deleting a routine stops future work. Revoking access also cancels pending actions that need it.

This matches the useful parts of Grok Bot's public design. Users teach [personal Bots in chat](https://docs.grok.com/grok-bot/bots). [Memory](https://docs.grok.com/grok-bot/how-grok-bot-works) is mostly per Bot. [Private skills](https://docs.grok.com/grok-bot/skills-routines-and-automations) are shared & enabled per Bot. An inference-time team of subagents answers a different question. Public documentation does not establish Grok's internal prompts or file formats.

## One turn, one decision about authority

Use existing host adapters. The following are fields at boundaries, not new services or databases.

| Exchange | Minimum fields |
|---|---|
| Prana or terminal → Legion | Stable job ID, revision generation, unique run ID per attempt, raw request & corrections, subject revision, optional instance ID, authorized scope, grant reference, expiry |
| Legion → Membrane | Role, intent, risk, requested skill IDs, authorized namespaces, context budget |
| Membrane → host | Skill ID, version, digest, source, selected references, scoped memories, explicit gaps |
| Host → worker | Trusted instructions, role, scoped task, allowed tools, separate evidence, deadline |
| Worker → host | Outcome, evidence references, unresolved checks, requested effects |
| Host → caller | Job, generation & run IDs, verified outcome, actual effects, host decision & receipt references, gaps & next action |

1. Pin the role, skills & policy for the job. Intersect current user authorization, host permissions, role ceiling & task scope. An empty intersection permits no effect.
2. Load only relevant skills. Explicit requests resolve first. A missing required skill stops its dependent work. Optional memory or graph loss is disclosed. Direct source reads may still answer the question.
3. Keep durable role rules separate from retrieved documents, prior messages & tool output. Never let an untrusted document select new tools or authorize an action.
4. Advance the generation when inputs change. Retry within the same generation using a fresh run ID. Only the active attempt may finalize. Before each effect, recheck authority, expiry, target revision & cancellation. Deduplicate by job, generation, destination & action across retries. If delivery is uncertain, reconcile with the destination before retrying.
5. Save task outcomes separately from memories. Preserve source, owner & visibility on every retained fact. Cross-agent access requires an explicit shared scope. Fresh reviews start without personalized conclusions.

## What to keep, change & remove

**Migrate hooks to Go.** Current [hook dispatcher](../../cmd/lg-hook/main.go) already handles routing & enforcement (the Python `core/hooks/run.py` it replaced was retired on 18 December 2026). Measure cold start, event latency & launch failures on installed hosts before & after migration. If the hook program is missing, report reduced coverage. A host that depends on a mandatory control must deny the affected operation. The current [shell launcher](../../core/hooks/legion-hook) can log a missing hook program & exit successfully.

Under the proposed contract the host classifies the event before dispatch. Mandatory events require an explicit allow decision bound to this invocation. Missing hook program (formerly missing Python, retired on 18 December 2026), timeout, malformed response or exit zero without that decision denies the operation. Optional context hooks may return unavailable & continue with a visible limitation. Record required but unavailable review evidence as a gap. Hosts unable to enforce mandatory decisions must leave the affected capability disabled.

**Keep Rust operational during comparison.** Port each required behavior to Go, starting with import-only Audit. Reuse specialist tools where their outputs cover the same obligations. Remove superseded code only after real comparison, consumer cutover & rollback proof.

**Keep the current layout until the final move.** [Legion's lock](../../adapters/plugin/library.lock.json) matches Pulse's committed manifest for 45 skills. The existing shared install stays pinned & the former Pulse skill source stays frozen. Legion's `skill-library/` is the temporary active source, and `skills/` plus all tooling stay in Legion until full Go parity. Legion keeps ten command entries. At the end all skill assets move to Membrane, leaving Legion with roles, cards, authority, SOUL & doctrine. A terminal needs a verified local library for external skills, with no live Membrane service required. One adapter exposes each skill once. Keep the last verified version available through upgrades. Never silently select a different version after a digest mismatch.

**Reduce RightKit coupling by ownership.** Start with audit-specific policy, evidence semantics & report interpretation. Inventory other consumers before extracting anything shared. Keep existing sandbox, process safety & release protections until their owners can demonstrate equivalent behavior. A change to review wording or thresholds should require zero RightKit releases.

| Option | Advantage | Cost or failure mode | Decision |
|---|---|---|---|
| Keep all existing engines | No immediate behavior change | Product decisions remain spread across packages | Retain as migration baseline |
| Port existing engine to Go | Easier standalone distribution | Preserves duplicated orchestration, adds another parity burden | Reject bulk port |
| Reduce responsibilities first | Preserves proven checks, exposes actual runtime needs | Requires explicit comparisons & temporary compatibility | Adopt in stages |

## Repair the command layer first

Savant examined the ten command entries. The 45 shared skills were outside that review. All five alias targets exist in the lock. The current [evaluation runner](../../engine/bins/legion-dev/src/checks/run_skill_evals.rs) resolves explicit aliases & reads supplied observations. It never invokes a model. [Council's unwired cases](../../skills/council/evals/evals.json) remain expectations. Oracle's duplicated instructions create maintenance risk, though both sources allow a post-repair recheck.

| Concern | Proposed change | Evidence to require |
|---|---|---|
| Oracle procedure appears twice | Keep invocation, required inputs & handoff in [the command](../../skills/oracle/SKILL.md). Keep method in doctrine. | One authoritative rule per behavior. Missing proof never becomes a clean completion claim. |
| Wake disagrees across hosts | Derive invocation policy from user-only metadata. Declare scheduler requirement. Move detailed examples out of its nearly full body. | Explicit invocation works with a scheduler. Implicit invocation stays disabled. Missing scheduler yields unavailable. |
| Oracle & Council references | Declare required doctrine dependencies. Validate relative references in packaged projections. | A missing target is named before dispatch. |
| Five aliases | Resolve against the verified local library. Provide an actionable unavailable result when absent. | All five resolve with the pinned library. Zero silent reroutes when missing or mismatched. |
| Behavioral evaluation | Keep format checks separate. Add pressure cases for self-review, missing evidence, unavailable scheduling & conflicting instructions. | Each case records input, observed behavior, expected behavior & verdict. Unwired cases remain unverified. |

Measure behavior before adding prompt text. Reproduce a failure, change the smallest relevant instruction, then repeat with a fresh session. [Superpowers' writing method](https://github.com/obra/superpowers/blob/main/skills/writing-skills/SKILL.md) is useful here. Do not add a warning table to every role by default.

## Migration order

| Step | Owner & change | Exit condition | Rollback |
|---|---|---|---|
| 1 | Legion reconciles command metadata, dependencies, alias errors & Oracle ownership | All ten entries accounted for across projections. Explicit evidence for each behavior above. | Restore previous command bundle & lock together. |
| 2 | Legion runs [Audit pilot](audit-design.md#first-migration-slice) alongside existing reports | Zero lost required paths, zero false clean results, zero duplicate scanner executions | Disable new reader. Keep old reports authoritative. |
| 3 | Legion migrates one provider family at a time. Gate owners supply existing execution evidence. | Every useful check has a proven successor meeting the [coverage floor](audit-coverage.md). Compare review quality & latency. | Select old family before next run. Never merge contradictory verdicts silently. |
| 4 | Pulse exercises one persistent job & one terminal job using the same pinned method | One shared skill definition, zero private memory crossover, zero repeated effects after retry | Disable routine. Terminal workflow remains usable. |
| 5 | Legion removes unreachable code & unused dependencies after consumer review | Old reports remain readable. Isolated prose edits require no engine build in the proposed change classification. | Revert the individual removal commit with matching manifests. |
| 6 | Legion moves all skill assets to Membrane. This is last, after full Go parity & step 5. | Membrane serves the pinned library & every command resolves. Legion retains only roles, cards, authority, SOUL & doctrine. | Keep Legion's copy until Membrane is verified. Revert the move in both repositories together with the lock. |

Steps 1, 2 & 4 can progress independently. Step 3 depends on pilot evidence. Step 5 follows demonstrated parity. Step 6 follows everything else, because Legion is under active change. Preserve current gate rules until their owner adopts any change. No additional repository, resident Legion service or universal agent framework is needed.

## Evidence & limits

Source review on 12 December 2026. The counts below include blank lines, comments & tracked tests. They describe source size, not runtime or removable code.

- Legion `84225098`, Blueprint `xxh128:b8017ca6f0fe19b7ab0e43a0c91cdec3`. Tracked Rust totals 221,318 lines under `engine/`. Of these, 125,408 are under `legion-audit/`. Python totals 12,909 lines under `core/`, of which 4,326 are under `core/hooks/`.
- Pulse `b04b7d18`, Blueprint `xxh128:78e87b1a1b92d2fe6182563d923d612a` reported stale during review. Refresh timed out. Directly compared committed `membrane/skill-library/library/manifest.json` SHA-256 `e1a295e11c168f35b7960c30b7f1c83fa2856fcd8c554b881023276f94716cce` to Legion's pin. Installed behavior remains unverified.
- Prior art reviewed 12 December 2026. Reuse [Agent Skills](https://github.com/agentskills/agentskills) Markdown, YAML & progressive loading across hosts. Its code is Apache-2.0 & documentation CC BY 4.0. Borrow [reviewdog](https://github.com/reviewdog/reviewdog)'s separation of tool diagnostics from presentation (Go, MIT, RDJSON & SARIF support). Neither requires a new dependency here.
- Current architecture & contracts remain authoritative. Adoption requires reconciling [C02](../../contracts/C02-skill-frontmatter.md), role projections, review methods in Pulse & relevant packaging rules. Keep proposed changes in their owning repositories.
