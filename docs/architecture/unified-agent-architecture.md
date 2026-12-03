# Unified Agent Architecture: R5.2

4 December 2026. **A proposal for Adrian's ratification**, carrying his answers from this review, the corrections from GPT's and Gemini's reviews of R5, and the clarifications from GPT's review of R5.1. It is not permission to build, compile, publish, install or push, and nothing in it has been built or run.

This file is identical in RightKit, Pulse (which holds both Prana and Membrane), CodeRight and Legion. Do not edit a copy in place: a change is a new revision sent to every repository, and the pack's `README.md` gives the SHA-256 each copy must match. Once approved, R5.2 supersedes R5.1, R5, R4, `Unified_Agent_Architecture_Final_R3.md` and the claude.ai review "Agent architecture: one card, five owners".

Each owner's work is in its own handoff: `HANDOFF_LEGION.md`, `HANDOFF_MEMBRANE.md`, `HANDOFF_PRANA.md`, `HANDOFF_CODERIGHT.md`, `HANDOFF_RIGHTKIT.md`. Every code claim has a file and line in `EVIDENCE.md`.

## Read at

| Repository | Commit | Date |
|---|---|---|
| `bogusyogi/rightkit` | `d79a03d52fcefe20591c09c567feceba0a15325b` | 4 Dec 2026 |
| `bogusyogi/pulse` (Prana and Membrane) | `4c486d3dc2a633f3fec50201e3cc869fe411cb43` | 4 Dec 2026 |
| `bogusyogi/coderight` | `d50acfad3c6d5a255503283d03b305a996815466` | 3 Dec 2026 |
| `Orthic-Labs/legion` | `ac994ebd1256d0b1136fa358b9f661dd0c73023b` (0.3.23) | 30 Nov 2026 |
| Legion 1.0.1 proposal | `legion-1.0.1.zip`, as uploaded 4 Dec | Not in Legion's repository |

Pulse and Prana are the same thing for now: Prana is the product, Pulse its repository. Membrane is the `membrane/` folder of the Pulse repository, with its own rules.

## Adrian's answers in this review

Typed on 4 December in this review's claude.ai chat, partly by voice ("CodeWrite" is CodeRight). They are not in a Pulse-linked chat, so `pulse chat said` cannot show them; each agent should confirm them with Adrian. A document carries no approval.

| Question | His answer | Where R5.2 uses it |
|---|---|---|
| Who owns what | "I approve as proposed", and: "These are both my systems, so there's just one setup for agents." "if it needs to code, then it opens, because Sage is like an orchestrator, or this agent opens Alchemist agents in CodeWrite or whatever. That's the design I want." | Sections 1, 3.3, 10 |
| Legion in Prana | "Listed; one-off use; opt-in to keep" | Sections 3.4, 9 |
| Legion's orchestrator rule | "Reword: lead is a role, host runs it" | Section 3.3 |
| CodeRight's roles | "technically, they are the same thing", and onboarding "shows all the agents that are available and asks user to assign whatever once they have linked their accounts" | Sections 7, 9 |
| Review | "This should be the process for architecting", "I want to do this, just do it, you know? That doesn't need all this drama", and "what we don't want to do is to get into loops" | Section 8 |
| Skills | "We can also absorb this skill system into Membrane because that's where all the other context lies, and skills at the end of the day are context, right? And then Legion can be the agent system" | Sections 1, 4 |
| Install | "It's downloaded if Legion is installed. It's downloaded if CodeWrite is installed. It's downloaded if Pulse is installed." | Section 6 |
| Onboarding in Prana | "We can just do like an interview situation" | Section 9 |
| The whole shape | "Okay, so do you want to create that final like zip folder for me" | This pack |
| Roles versus domains | "So a manager can manage a team that is IT, or he can manage a marketing team, or he can manage a finance team, because he's a manager." "the alchemist role, which is a doer, can be a coder in an engineering team, or a marketing analyst in the marketing team" | Sections 3.1, 7 |

Still open: section 18.

## What changed from R5.1

GPT's review of R5.1 recommended ratifying it with four clarifications; Gemini's raised the verifier scratch space. Checking that last point against the code turned up one error in R5.1.

| Change | Why | Where |
|---|---|---|
| Precedence and inheritance rules: what `extends` and a SOUL can and cannot change, cycle refusal, base pinned by revision | R5 dropped R4's precedence section; GPT asked for inheritance rules | Section 3.2 |
| Independence is enforced per invocation | GPT | Section 8 |
| Required skills that do not fit a model's context make the invocation unavailable or need an authorized larger model; never truncated | GPT | Section 4.5 |
| `memorizer` is a retired name that returns a typed outcome; it never spawns | GPT | Section 7 |
| **Correction:** the `verifier` read-only shell is enforced only on Linux today. On macOS and Windows the shell refuses to run in that profile. Temp paths stay writable on Linux. Moving checker presets onto `verifier` therefore waits until RightKit enforces it on Seatbelt and AppContainer | Code check (Gemini's and GPT's scratch-space question) | Sections 7, 18 |

## What changed from R5

GPT and Gemini both reviewed R5 and recommended ratifying it after narrow corrections. Each correction was checked against the code; all are taken, two in a different form.

| Correction (made in R5.1) | From | Where |
|---|---|---|
| Five lifecycle objects, not three: definition, preset, enrollment, session, invocation. An enrolled agent keeps its identity and memory when you talk to it again | GPT | Sections 2, 3.4 |
| Agents state minimum model requirements; hosts assign models that meet them | GPT | Sections 3.2, 7, 9 |
| Required, conditional and discovered skills; a missing required skill makes that work unavailable | GPT | Section 4.5 |
| The agent you open stays the root lead; Sage is the design authority for the scope it is given; CodeRight coordinates execution | GPT | Sections 3.3, 8, 10 |
| Intent and risk are separate: "just do it" skips planning ceremony, never security or verification gates; a critical-path edit still gets Legion's one Sage round and R0 to R3 | GPT, Gemini | Section 8 |
| Pinned package versions: a run keeps the versions it started with, and old versions stay until nothing uses them | GPT | Section 6 |
| A machine with only the Legion plugin must not need Membrane or the Pulse plugin to get skills | Gemini | Section 6: the Legion plugin ships a generated, pinned copy of the skill library, and exactly one plugin projects skills into a harness |
| One preset, one base agent: security-engineer splits into security-auditor and security-fixer | Gemini | Section 7 |
| Checkers keep read-only git and can still run checks | Gemini, GPT | Section 7. RightKit's `verifier` profile allows `git_read` and `git_diff`, refuses every write tool, and runs `shell` read-only on the workspace, on Linux only so far (see "What changed from R5.1") |
| The admission fixes are a gate before any cross-product invocation goes live | GPT | Sections 11, 16 |
| Deferred capabilities recorded so they are not lost | GPT | Section 19 |
| Legion's agents are domain-neutral roles (lead, planner, doer, reviewer, investigator); skills carry the domain; a preset is a role plus a domain. Oracle is the reviewer, not an auditor; audit is a skill | Adrian | Sections 3.1, 3.2, 7, 10 |

Section 18 now lists both reviews' recommended answers to the open rulings.

## 1. The shape: five parts, one job each

```mermaid
flowchart TB
  subgraph Content["Published packages, one shared install per machine"]
    AC["Agent catalog\n(Legion)"]
    SL["Skill library\n(Membrane)"]
  end
  subgraph Hosts
    PR["Prana\npersonal home"]
    CR["CodeRight\nengineering execution"]
    HX["Claude Code, Codex\n(Legion and Pulse plugins)"]
  end
  RK["RightKit\nformats, loader, installer, admission"]
  MB["Membrane\ncontext: memory, repo graph, skills"]
  AC --> RK
  SL --> MB
  RK --> PR & CR & HX
  MB --> PR & CR & HX
  PR -- "DEL-3 coding request" --> CR
  CR -- "receipt, held effects" --> PR
```

| Part | Its job | Repository |
|---|---|---|
| **Legion: the agent system** | The agents (Legion, Scout, Sage, Alchemist, Alchemist Specialist, Oracle; Council and Sentry as workflows), the router that picks the agent and the process, the architecture review process, the guard that enforces rules in Claude Code and Codex, and the tools the agents use | Legion |
| **Membrane: all context, including skills** | Memory, profile, repository graph, documents, and one skill library: Legion's former skills plus skills learned in Prana. It picks which skills enter a turn as it picks memory | Pulse (`membrane/`) |
| **RightKit: shared machinery** | The agent, preset and package formats, the loader, the shared installer, admission (permission checks), the task contract. No content | RightKit |
| **CodeRight: engineering execution** | Sessions, the conductor, worktrees, tests and gates, model choice, presets, onboarding that assigns models | CodeRight (engine logic in RightKit crates) |
| **Prana: the personal home** | Personal agents, interview onboarding, keeping agents long-term, responsibilities, routines, approvals (Needs You) | Pulse |

Legion is a separate repository only because that is easier to maintain. When it runs, its agents are the same agents inside CodeRight, Prana and Claude Code. There is one agent setup, one skill library, one permission check, no second roster and no resident orchestrator.

## 2. Words used here

| Word | Meaning |
|---|---|
| Agent | Who does the job: identity, rules, authority, output contract. Legion's agents are domain-neutral roles (lead, planner, doer, reviewer, investigator); the user's are personal agents, which may extend a role |
| Skill | How to do a kind of task: instructions only, loaded as context. Lives in Membrane's skill library |
| Tool | Something that runs: a CLI, a script, a built-in. Listed in each host's reviewed tool registry, called by name |
| Preset | A host's ready-made pairing of one agent with skills, a model and tools, such as CodeRight's researcher |
| Enrollment | An agent kept long-term, such as "my engineering manager": its own identity revision, memory, grants, routines and responsibilities, across every session |
| Session | One ongoing conversation with an agent, enrolled or not |
| Invocation | One task given to an agent, such as "review the HeardRight audio architecture". It records the exact agent revision, preset, catalog and skill library versions it started with, and keeps them to the end |
| Executor | What runs an invocation: a local model, Claude Code, Codex or a CodeRight session |
| Package | A signed, versioned bundle (the agent catalog or the skill library) with a manifest |
| Manifest | The one file in a package that lists every entry, its version, checksum and what it needs |

## 3. Agents (Legion)

### 3.1 The catalog: roles, not job titles

Legion's agents are **roles**: functions that work the same way in any domain, like a manager, a planner, a doer and a reviewer in any department. The domain comes from **skills**. Legion's own SSOT already says so: "Capabilities describe expertise and method; roles do not contain skills." Oracle is the reviewer, not an auditor; auditing is a skill a reviewer uses.

| Role | Function | Kind | In engineering | In marketing | In finance |
|---|---|---|---|---|---|
| Legion (lead) | Manager: reads intent, picks the role and the process, delegates, owns delivery | agent | Runs a feature end to end | Runs a campaign | Runs the month-end close |
| Sage | Planner and design authority for the scope it is given | agent | Architecture | Campaign strategy | Budget plan |
| Alchemist | Doer: does one bounded piece of work | agent | Coder | Marketing analyst, copywriter | Analyst, reconciler |
| Alchemist Specialist | Doer where a mistake would look right but be wrong | agent | Security, concurrency, signing | Regulated claims | Tax, compliance |
| Oracle | Reviewer: independent check against the request and evidence; never checks its own work; light and deep modes | agent | Code review, sign-off | Copy and brand review | Figures check |
| Scout | Investigator: read-only, with sources | agent | Codebase investigation | Market research | Account research |
| Council | Isolated jurors on a frozen plan | workflow | Architecture review | Strategy review | Investment review |
| Sentry | Scheduled mechanical checks, run by the host's scheduler | workflow | CI watch | Campaign metrics watch | Bill-due watch |
| Arcane | The router | module | | | |
| Guard | Enforcement in third-party harnesses | module | | | |

Engineering is not special in the roles, only in where the work runs: code changes run in CodeRight under its gates, while a marketing analyst's or a reviewer's work runs wherever the user opened the role (Prana, or a harness). A new role is justified only by a new function, never by a new domain: there is no "marketing Oracle" agent, only Oracle with marketing skills.

Legion main (0.3.23) has no Scout yet; 1.0.1 adds it. Legion's role-entry skills today (`alchemist`, `oracle`, `council`, `watchdog`, `wake`) are ways to call an agent, so they stay with Legion as agent commands. Every other Legion skill moves to Membrane (section 4).

### 3.2 How an agent is written

Every agent, Legion's or a user's, is three files:

```
<agent>/
  agent.yaml     typed manifest: id, kind, ceilings, skill references
  SOUL.md        who it is: job, voice, instruction boundaries (always loaded, short)
  DOCTRINE.md    how it works: method, duties, escalation, output (loaded on demand)
```

For a Prana agent, `SOUL.md` keeps Prana's revision transaction (R4 `06`): staged revision, diff, owner commit, history, rollback, and the model limited to proposing a patch. Legion's C03 role card and every harness file are generated from the three files, never edited by hand. Users never see YAML.

The wire form is RightKit's `AgentDefinition`, moved from schema 2 to an additive schema 3:

| Field | Today (schema 2) | Schema 3 |
|---|---|---|
| `id` | Any non-empty string | Namespaced: `legion:`, `user:`, `coderight:`, `prana:` |
| `capabilities`, `tools`, `budget`, `routing`, `escalation_graph`, `model_ceiling` | Yes | Unchanged, with one rule for empty lists: empty grants nothing |
| `kind` | No | `agent`, `workflow` or `module` |
| `revision`, `digest` | No | Immutable revision and SHA-256 |
| `soul`, `doctrine` | No | File references with digests |
| `extends` | No | Optional base role: a personal agent such as "my business manager" can extend `legion:legion` to inherit the manager's method, adding its own SOUL and skills |
| `required_skills`, `conditional_skills` | No | Skills the agent must have, by library id and version; a conditional skill names the task condition that requires it (section 4.5) |
| `model_requirements` | No | The minimum a model must meet to run the agent, in the terms RightKit's model metadata already rates: reasoning depth (0 to 3), tier, vision, context window, tool-schema class |
| `output_contract`, `modes`, `lifecycle` | No | Output and evidence contract; modes such as Oracle light and deep; `task`, `persistent` or both |

A definition never holds secrets, tokens, grants, memory, live schedules or a chosen model. It states what a model must be able to do; the host picks a model that meets it (section 7).

**Precedence.** When a prompt is compiled, in this order, earlier always winning: platform and owner security policy; the role's fixed rules (its doctrine, its verification requirements, its authority ceiling); the agent's approved identity and the task's intent (asking the user on a material conflict); then skills and retrieved content. Retrieved content is data, never instruction. A role's text never authorizes an effect.

**Inheritance.** An agent that `extends` a role inherits its doctrine, required skills, verification requirements and ceiling. Its own SOUL and settings may add skills, narrow tools and change voice and job, but never remove a required skill, weaken a verification requirement or widen the ceiling. The base is pinned by revision, and a cycle in `extends` is refused.

### 3.3 Who leads

Three responsibilities, never confused:

| Responsibility | Who | Owns |
|---|---|---|
| Root lead | The agent you opened | Your request, its final delivery and the follow-up |
| Design authority | Sage, for the scope it is given | The design decision and its record |
| Execution coordinator | CodeRight's conductor, for engineering | The work graph, worktrees, gates and receipts |

If you open Sage and ask for a design, Sage is both root lead and design authority, and may then open Alchemists in CodeRight to build it. If you ask your business agent to redesign your store's infrastructure, the business agent stays root lead: it delegates the design to Sage and the build to CodeRight, receives the verified result and keeps the follow-up. Whoever leads, the host runs the work. Legion's SSOT rule "Legion is the only always-on orchestrator" is reworded to match (Legion handoff).

### 3.4 When to keep an agent long-term

Opening an agent that is not enrolled starts a one-off instance. Prana and CodeRight offer to keep one (enroll it) only when it needs at least one of:

| Needs | Example |
|---|---|
| Memory that outlives one task | A finance agent that remembers your accounts |
| Grants no other agent holds | A communications agent holding a mailbox delegation |
| A responsibility that recurs | An agent that owns "keep CI green on repo X" |

Enrollment starts with empty grants. Duplicating copies identity, style and chosen skills only (Prana C52).

An enrolled agent keeps its identity, memory and responsibilities across sessions and invocations: talking to it again continues it and never starts a fresh copy. Only an agent that is not enrolled starts as a one-off instance.

## 4. Skills (Membrane)

### 4.1 One library instead of three

Today there are three skill systems: Legion's skill files, the skill discovery in RightKit's `rightkit-agent-skills` that CodeRight uses and Prana plans to use, and Membrane's own skills index. R5 makes Membrane's skill library the one library.

| Skill source | Today | In R5.2 |
|---|---|---|
| Legion's domain and method skills (research, audit, designer, writing, marketing, seo, architect, qa and the rest) | Legion's `skills/` folder, loaded by each harness | Move to the skill library package (section 6), served by Membrane |
| Legion's role-entry skills (`alchemist`, `oracle`, `council`, `watchdog`, `wake`) | Legion's `skills/` folder | Stay with Legion as agent commands |
| Skills learned in Prana (save-from-chat) | Planned in TGW-2 | Proposed through Membrane's Adapt review, admitted to the library under the owner's scope |
| Project skills (`.agents/skills`, `.claude/skills`) | `rightkit-agent-skills`, activated only in a trusted workspace | Indexed by Membrane under the same trust and activation rules; never copied |
| Workspace skills | Membrane ingests git-tracked `tools/skills/<name>/SKILL.md` into its `skills` table | Replaced by the library package as the source |

### 4.2 What Membrane already has

Membrane's Ledger registers portable skill bodies against manifests, source identity, revision and hash. The engine keeps a `skills` table, filled by `ingest-skills` and read with `skill-read`. Context pull has a skills lane (RightKit's federation `SkillsProvider`, at most 512 skills and 5 results per pull), fed by one generation-sealed index. R5 changes where skills come from and adds learned skills; it does not build a new subsystem.

### 4.3 What Membrane does with skills

- **Index** every installed library entry and every activated project skill, by id, version and digest.
- **Resolve** required and conditional skills deterministically and **discover** relevant optional ones (section 4.5); return summaries inside the turn's budget and load full text on demand (`skill-read`).
- **Scope** skills like memory: a user's learned skills are theirs; packaged skills are readable by every host.
- **Learn** through Adapt: a skill drafted from a finished task is a proposal, reviewed before it is admitted, never auto-enabled (C21; Prana's R5 plan, `02` K13).
- **Project** skills into harness-native files for Claude Code and Codex through the Pulse plugin, which already ships a `membrane` skill, on machines where the Legion plugin is not installed (section 6).

### 4.4 Guardrails

- **Instructions only.** Membrane stores and serves skill text. Helper scripts and CLIs are tools (section 5), referenced by name; Membrane never ships or runs code.
- **Skills grant nothing.** Every effect still passes admission (section 11).
- **Membrane's boundaries hold.** No MCP server, HTTP listener, installer or updater in Membrane: the apps install the skill library package, and Membrane reads it. A change to Membrane's store schema follows its final-form rule: producer, consumer and version change together.
- **Phones run no commands.** The iPhone app bundles the entries the skill manifest marks as safe for a phone.

### 4.5 Which skills a turn gets

Membrane delivers skills; it does not decide alone which ones an agent must have.

| Class | Decided by | Resolved by |
|---|---|---|
| Required | The agent definition, plus the preset's domain skills | Membrane, deterministically, by id and version |
| Conditional | The agent or preset, with a task condition (for example, an audit method when the change touches auth) | Membrane, when Legion's router reports the condition |
| Discovered | Nobody in advance | Membrane's skills lane, by relevance, inside the budget |

A required skill is never dropped for budget or ranking. If one is missing, that part of the task is reported unavailable and does not proceed without it. If the required skills and doctrine do not fit the chosen model's context, the invocation is reported unavailable, or runs on a larger qualified model the owner has authorized; required text is never truncated. Legion's router picks the agent, the process and the task conditions; Membrane resolves skills from them; RightKit's admission checks the result.

## 5. Tools

Tools are executables, never context. Legion's `lg-*` tools and its skill helpers (the designer gate, QA, council seats, foundation, brand identity, the SEO and mobile-build wrappers 1.0.1 plans) ship with Legion as the agents' tools. CodeRight keeps its built-in tools and Prana its tool table. Each host lists the tools it allows in its own reviewed registry (Prana TGW-1, CodeRight TSB-2), by name and version; nothing is imported at run time. A skill names a tool by its bare name.

## 6. Packages, manifests and one shared install

**Two packages.** The agent catalog (Legion) and the skill library (Membrane's content) are each published as a signed RightKit runtime artifact. Each manifest names the package kind, version, source commit and every file's SHA-256 and size, and, for every entry, its id, path, digest, kind and needs: the effects it declares (such as starting processes or using the network), the host tools it requires, and whether it can run on a phone.

**One shared install per machine.** RightKit's shared runtime install already does what Adrian described. Packages go to `<suite>/tools/<kind>/<version>` under the Orthic Labs suite root, are activated at `<kind>/current`, and each app registers its use with `register_shared`. Whichever app is installed first (CodeRight or Pulse) installs a package; the other finds it current by manifest digest and registers a reference. The Legion plugin carries its own pinned copy for harnesses (below), so "downloaded if Legion is installed" holds without the shared install. Uninstalling an app removes its reference; a package goes only when no app uses it. Nothing stays running. This is the route already proposed for delivering Membrane to machines without Pulse (P1), reused for two more kinds; Membrane's 4 December draft moves Membrane itself to a shared package the same way.

**Why a manifest.** Today every consumer crawls Legion's folders and reads each skill's frontmatter itself: CodeRight's iPhone build looks for `skills/*/SKILL.md` and reads `effects` and `hostRequirements` from the top of each file. Legion 1.0.1 moves skills into domain folders and moves those keys, so on the next pin bump that build silently gets nothing or gets the wrong set. With a manifest, folders can change and no consumer breaks, because each consumer reads the manifest. It is also how an app knows the shared copy is current: it compares digests.

**Harness files.** In Claude Code and Codex, skills arrive as files from exactly one plugin. When the Legion plugin is installed, its release carries generated agent files and a generated copy of the skill library, pinned by digest, so a machine with only the Legion plugin needs neither Membrane nor the Pulse plugin. Without the Legion plugin, the Pulse plugin projects the installed library through Membrane. Learned and project skills come only through the Pulse plugin and are never duplicated. Neither harness parses Legion's or Membrane's internals.

**Versions and upgrades.** One install mechanism does not mean one version on disk. Each manifest states the host and schema versions it supports, and a host refuses an incompatible package. Every invocation holds a lease on the package versions it started with, so an upgrade never changes doctrine or skills under a running task. Activation is atomic and keeps the previous version for rollback, as `rightkit-models` already does (`current.staging`, `current`, `current.previous`). A version is removed only when no installed app and no active invocation references it. The Legion plugin's copy and the shared install may hold different versions; every invocation records the digests it ran.

## 7. CodeRight's presets

A CodeRight role is a Legion role plus domain skills, a model and tools: a preset is a role crossed with a domain. So Legion keeps a handful of roles, and CodeRight's 28 roles become its engineering **presets**. Other hosts may offer presets for other domains the same way (for example, in Prana, a marketing analyst = Alchemist + marketing and seo skills), as data. Their names keep working, old run records stay readable, and an unknown name fails closed. A preset may narrow an agent's tool ceiling, never widen it.

Model choice stays in CodeRight. It already supports per-role model overrides (`AgentOverride`) and per-role benchmark ids. A preset's model must meet its agent's model requirements; onboarding never offers one that does not. Prana never configures presets; when Prana hands coding work over, CodeRight's presets and models apply.

The base agents and skills below are a first mapping for the CodeRight owner to confirm against real callers. Models are today's built-in defaults; a user's overrides win.

| Preset | Role | Domain skills (proposed) | Model today | Write tools today |
|---|---|---|---|---|
| conductor | Legion lead | dispatch | z-ai/glm-5.2 | shell |
| planner | Sage | tasklist | moonshotai/kimi-k2.6 | shell |
| product-analyst | Scout | research | minimax/minimax-m3 | none |
| product-lead | Sage | research | moonshotai/kimi-k2.6 | none |
| architect, software-architect, backend-architect | Sage | architect | moonshotai/kimi-k2.6 | architect: write_file, apply_patch, shell; others none |
| designer | Sage | designer | qwen/qwen3.7-plus | write_file, shell |
| researcher | Scout | research | minimax/minimax-m3 | none |
| lens | Scout | audit-visual | qwen/qwen3.7-plus | shell |
| coder, engineer | Alchemist | (agent doctrine) | xiaomi/mimo-v2.5, mimo-v2.5-pro | write_file, apply_patch, shell |
| ui-coder, frontend-worker | Alchemist | designer | minimax/minimax-m3 | write_file, apply_patch, shell |
| devops-worker | Alchemist | (agent doctrine) | qwen/qwen3.7-plus | write_file, shell |
| writer, technical-writer | Alchemist | writing | moonshotai/kimi-k2.6, qwen/qwen3.7-plus | write_file |
| security-auditor (the old name security-engineer points here; its built-in is read-only analysis) | Oracle deep | audit | deepseek/deepseek-v4-pro | shell |
| security-fixer (new) | Alchemist Specialist | audit | Chosen at onboarding | New preset |
| code-reviewer | Oracle | audit | qwen/qwen3.7-max | git |
| qa-analyst | Oracle | qa | qwen/qwen3.7-plus | write_file, shell |
| auditor, auditor-kimi, auditor-worker-kimi | Oracle | audit | deepseek-v4-pro, kimi-k2.6, kimi-k2.5 | shell |
| vision-juror | Oracle (as a juror) | audit-visual | qwen/qwen3-vl-235b-a22b-instruct | shell |
| signoff | Oracle (sign-off) | audit | z-ai/glm-4.7 | shell |
| challenger | Council seat | (agent doctrine) | moonshotai/kimi-k2.6 | none |
| watchdog | Sentry | (agent doctrine) | deepseek/deepseek-v4-flash | none |
| memorizer | Retired name: returns a typed "retired, replaced by Membrane capture" outcome; never spawns | none | deepseek/deepseek-v4-flash | write_file |

Two catches:

- **Checkers run under the `verifier` profile.** Presets built on Oracle and Scout use the profile RightKit already defines for checking (the `verification-readonly` role-pack toolset maps to it): `git_read` and `git_diff` are allowed, and every write tool, `git_write` and delegation are refused. Its read-only shell withholds workspace writes and keeps temp paths writable, but only Linux's Landlock path enforces that so far; on macOS and Windows the shell refuses to run in this profile (CodeRight turns the option on). So the presets move onto `verifier` only after RightKit enforces it on Seatbelt and AppContainer, with a scratch directory on each. Builds and tests go through the broker as always. Today signoff, the three auditors, vision-juror, lens, qa-analyst and security-engineer hold an unrestricted `shell` (qa-analyst also `write_file`) and code-reviewer holds `git`, so moving them onto `verifier` is a behaviour change that needs Adrian's ruling (section 18).
- **Sage does not write code.** The architect and designer presets keep write access only to design documents and design files, as a resource scope on the preset.

## 8. Intent and risk

Two separate questions decide the process. What the user asked for decides planning; what the change touches decides verification.

| Request | Design review | Verification |
|---|---|---|
| Fix a spelling error | None | Mechanical checks (R0) |
| Add a settings option | None | Light: Oracle light, R0 to R2 on the affected scope |
| Design a new subsystem | The design process | Deep, when it is built |
| Fix a payment-processing bug | One Sage round before further edits (critical path) | Deep: Oracle deep, R0 to R3 |
| Change the authentication architecture | The design process | Deep |

**The design process.** Sage is the design authority. A frozen plan goes to isolated jurors once; if they disagree, the arbiter decides once; the output is a decision record. The root lead stays the agent the user opened.

**Doing.** No jury and no planning ceremony. One Oracle check sized to risk: none for trivial work, light for ordinary changes, deep for critical paths.

**Invariant: "just do it" skips planning ceremony, never security or verification gates.** A first edit to a critical path (Legion 1.0.1's list: migrations, auth, signing, entitlements, data deletion, payments, concurrency) still raises the task to L3: one Sage round before more edits, Oracle deep and R0 to R3 evidence. A "do" task that hits a material design question raises Sage once. Outside engineering, risk follows the task contract's effect classes: work that publishes, spends money or destroys something irreversibly gets a deep check and an exact-payload approval, whatever the user's wording.

**Independence is per invocation.** One Oracle definition may run many times, but an invocation never reviews work produced by itself or by an invocation in its own lineage, and never receives the producer's private reasoning. A different model family alone does not make a check independent.

**No loops.** Each step runs one round; a second needs new evidence (a changed plan, a new failure, a new requirement). Legion's router classifies intent and risk; the user can override intent, never risk. CodeRight's conductor maps onto this: plan jury and arbiter for the design process, the sign-off slot for the Oracle check.

## 9. Onboarding

**CodeRight.** Today: Welcome, Providers, Model, Pro, Done. R5.2 adds an **Agents** step after the accounts are linked. It shows the installed agents and CodeRight's presets, suggests a model for each from CodeRight's benchmarks and the linked accounts, offers only models that meet the agent's requirements in RightKit's model metadata, and lets the user accept or change them. Nothing is enrolled.

**Prana.** An interview, as Prana's first-run path already allows (R4 `06`: an optional, skippable guided interview), in the spirit of the "dr eggbot" template for Grok Bot. It explains the agents, asks what jobs the user has, and proposes only the agents those jobs need, under section 3.4. Each starts with empty grants; the first useful result still comes before any broad setup. Prana reads the same model metadata when the owner picks a model route, so an agent never runs on a model below its requirements.

**Legion alone.** The Legion plugin's release carries generated agent files and a pinned copy of the skill library, so Legion works in Claude Code and Codex without Prana, CodeRight or Membrane.

## 10. Runtime and delegation

Each task has one lead, each workflow one coordinator, and each effect and verdict one owner. Prana owns personal responsibilities, wake-ups, approvals and home state; CodeRight owns the engineering work graph and its receipts; Legion's hooks and catalog never run as a background orchestrator.

- **Work outside engineering.** A marketing analyst preset (Alchemist with marketing skills) opened in Prana does its work in Prana, with Prana's tools and approvals; Oracle with brand-review skills checks it. Nothing goes to CodeRight unless code changes.
- **Sage designs and builds.** Opened in Prana, Sage runs the design process, then sends a DEL-3 request to CodeRight naming the Alchemist slices. CodeRight runs them in worktrees under its gates, with an Oracle check, and returns a receipt with the definition ids, role activity and Oracle findings. A held effect appears in Needs You.
- **A business agent finds a defect.** It stays root lead. It delegates the design, if one is needed, to Sage and the build to CodeRight, receives the verified result and keeps the follow-up. One root correlation id; the parent repeats no effect.
- **Oracle opened in CodeRight.** The same Oracle definition as in Prana runs on the original intent, the frozen diff and the acceptance criteria, without the implementer's private reasoning.
- **Alchemist opened in Prana.** With an authorized repository scope, CodeRight runs it as a bounded worker; integration, build and commit stay with the lead and the gates.

Executors are chosen per invocation: a local model, the owner's plan sign-in or API key (Prana RL5), or CodeRight for engineering. A missing executor is shown as unavailable, never silently replaced.

## 11. Admission

Effective authority is the intersection of the agent's ceiling, the preset's narrowing, the enrollment's grants, the invocation's scope, owner policy, what the executor can enforce, and resource boundaries. Deny wins. Revocation and expiry are checked at dispatch and at the effect. A model cannot mint grants, edit its own identity or bypass policy. An executor that cannot enforce a requirement fails closed or runs a declared narrower read-only mode.

The code needs these fixes (RightKit handoff):

| Today | Fix |
|---|---|
| `AgentProfile::authorize` never reads `tools.deny` | Enforce deny |
| An empty capability or route list allows anything; an empty tool list allows nothing | Empty grants nothing |
| No expiry, revocation, resource scope or approval binding in the check | Add them from the existing approval and policy crates |
| The coding spawn path checks the role-pack toolset and `spawnable_roles`, and never calls `authorize` | One admission path for spawns, bots, presets and the audit application |

**Gate.** No agent is invoked across products (Prana to CodeRight, a catalog agent opened directly in Prana, a preset run from a shared definition) until these fixes are built and qualified. A shared definition without a shared authority boundary is not a secure agent system.

## 12. Live control

RightKit already has `spawn_subagent`, `wait_for_subagents`, `interrupt_subagent` and a `followup_task` transport whose steering supervisor is not wired yet. The work is wiring and qualification: list and status without private transcripts; steering acknowledged only at a safe boundary (accepted, queued, applied, rejected or unsupported); stop that fences new effects and reconciles uncertain ones before any retry. A steer that changes an approval-bound payload voids the approval. Agent-to-agent exchanges get a configurable numeric hop limit; Hermes Agent documents 4 per exchange as its default, a starting value to measure. No default dollar cap is forced on CodeRight child runs (RL6, BUD-1).

## 13. Learning and attention

- Version 1 keeps manual save-from-chat and reviewed enablement (C21, TGW-2). Drafts are instruction-only, with receipts, steps, approved tools, checks and tests.
- A learned skill goes to Membrane's library through Adapt review. A change to an agent's SOUL or doctrine goes to whoever owns the agent: the user for `user:` agents, Legion's release process for `legion:` agents.
- Memory upkeep stays Membrane's review: a nightly job may propose merges and expiries, never apply them unreviewed (Prana's R5 plan, K13). No dreaming daemon, no second store.
- A routine may end with nothing to report: it sends nothing and is recorded as silent.
- Attention uses Needs You and quiet hours, with a daily cap on proactive messages and a digest for low-urgency outcomes. Telegram stays out (PH-D5).

## 14. Sharing an agent

One package format, used by Prana and CodeRight, shares an agent definition or a preset. It carries the definition files with digests, skill and tool references, provenance, and any schedules forced paused. It never carries grants, memory or credentials. CodeRight's `AuthorityFreeBotPackage` already strips those, so it is extended rather than replaced. Skills are shared through the skill library, not inside agent packages.

## 15. Formats today, and what each becomes

| Format | Where | Becomes |
|---|---|---|
| `AgentDefinition` v2, `InvocationGrant` v1, `AgentProfile` | `rightkit-evidence-contracts`, `rightkit-agent-orchestration/src/profile.rs`; used only by the audit application | Schema 3 and the one admission path |
| `AgentDescriptor` and 28 built-ins | `rightkit-agent-orchestration/src/coding/registry.rs`, `coding/builtins/roster/` | Generated from presets (section 7) |
| `RolePackV2`, `PersonaContract`, three role-pack files (copied byte-identical in two crates) | `coding/role_pack.rs`, `coding/personas.rs`, the agent server's spawn path | Generated from agents and presets; one copy of the data |
| `RolePackV1`, agent-policy `RolePack` | `coding/router.rs` (tests only); `rightkit-agent-policy/src/role_pack_resolver.rs` (no outside caller) | Removed after parity |
| `AgentOverride` | `rightkit-agent-config/src/types.rs` | The preset's model, effort and toolset settings |
| `BotProfileV1` | `rightkit-scheduler/src/profile.rs`; CodeRight's bots | Split into an agent or preset reference plus an enrollment |
| `AuthorityFreeBotPackage` | `rightkit-workflow/src/control_plane/import_export.rs` | The one sharing package (section 14) |
| Legion `src/roster/*`, `agents/*`, `doctrine/*` | Legion | The three agent files (section 3.2) |
| Legion `skills/*` | Legion | The skill library package, except the role-entry skills; the Legion plugin carries a generated, pinned copy for harnesses |
| Membrane `skills` table, `ingest-skills`, Ledger skill documents | Pulse `membrane/` | Fed by the skill library package and learned skills |
| `rightkit-agent-skills` discovery | RightKit; CodeRight's skill catalog | Project-skill discovery and the skill format; library skills come from Membrane |
| CodeRight's iPhone skill bundle | `apps/coderight-ios/scripts/bundle-legion-skills.py` | Built from the skill library manifest |
| Prana `SOUL.md`, specialists | Prana R4 `06`, ENG-3, TGW-2; not built | The three agent files, enrollments |

## 16. Order of work

The labels coordinate existing packages; they are not new work orders or compile windows. Every repository keeps its write-set rules, compile windows, Class A, broker receipts and paired-chat GO. No durations are given; none has been measured.

| Step | Owner and existing packages | Hands back | Needs first |
|---|---|---|---|
| UA-0 Formats | RightKit, with Legion L00, Membrane, Prana CON-1 and the CodeRight lead | Schema 3, preset format, package and manifest format frozen with fixtures | Rulings in section 18 |
| UA-1 Agent catalog | Legion L05, L07, L00 | Agents as three files, generated cards and harness files, the catalog package, and the plugin's pinned skill copy | UA-0, and UA-2 for the skill copy |
| UA-2 Skill library | Membrane, with Legion handing over its skills | The library package, Membrane reading it, learned-skill admission, harness projection | UA-0 |
| UA-3 Machinery | RightKit orchestration, agent-policy, scheduler, workflow, models, agent server | Loader, admission fixes, presets, bot split, sharing package, shared install for two new kinds | UA-0 to UA-2 |
| UA-4 CodeRight | CodeRight ORC-3, TSB-2, DLG-3, onboarding, iOS bundle | Presets, Agents onboarding step, intent and risk processes, read-only checks, iPhone bundle from the manifest | UA-3 |
| UA-5 Prana | Pulse ENG-3, ENG-2, CLI-3, TGW-2, HUB-2, CON-1 | Directory, interview onboarding, enrollment, executor choice | UA-3; direct catalog invocation also waits on the admission gate (section 11) |
| UA-6 Delegation | CodeRight DEL-3 with Prana ENG-3, CLI-3 and approvals | CJ-42 with agent and role fidelity, live control, Needs You | UA-4, UA-5, and the admission gate (section 11) |

## 17. Acceptance

Extend the existing journeys (Prana P-23, P-40; CodeRight CJ-29, CJ-30, CJ-39, CJ-42; Membrane's pull and Adapt acceptance). Owners pick new ids. Installed product runs on the target close a journey; source reading and authored tests do not.

| Scenario | Passes when |
|---|---|
| One agent everywhere | The same Sage digest opens in Prana, CodeRight and Claude Code with the same rules |
| Sage designs and builds | Sage opened in Prana runs the design process, then CodeRight runs the Alchemist slices; one root id; the receipt names agents and roles |
| One shared install | Installing CodeRight, then Pulse, leaves one copy of each package; uninstalling one leaves it for the other |
| Legion alone | With only the Legion plugin in Claude Code, agents and skills work without Membrane or Pulse |
| Upgrade mid-run | Installing a newer catalog or library during a run leaves the run on its pinned versions; the old version stays until the run ends |
| Skills from Membrane | A CodeRight session and a Claude Code session get the same library skills through Membrane; a skill's text is loaded only when selected |
| Learned skill | A skill drafted in Prana waits for review, then appears in the library under the owner's scope; never auto-enabled |
| Presets | All 28 names resolve; models follow onboarding choices; no preset widens its agent's tools |
| Read-only | Oracle and Scout presets cannot write through shell, file tools, git, delegated CLI or code mode, and can still read git history and run checks |
| Enrolled agent | Talking to an enrolled agent again continues its identity and memory; an agent that is not enrolled starts fresh |
| Model requirements | Onboarding never offers a model below an agent's requirements; Oracle deep cannot be set to a model under its reasoning floor |
| Required skills | A required skill is always delivered; if it is missing, that part of the task reports unavailable |
| Admission gate | No cross-product invocation runs before the admission fixes are qualified |
| Inheritance | An agent extending a role cannot drop a required skill, weaken verification or widen the ceiling through its SOUL; an `extends` cycle is refused; the base revision is pinned |
| Independence | An Oracle invocation asked to review work from its own lineage is refused; two separate Oracle invocations on unrelated work both run |
| Context fit | When required skills do not fit the model's window, the invocation reports unavailable or switches only to an authorized larger qualified model; nothing required is truncated |
| Retired name | Asking CodeRight for `memorizer` returns the typed retired outcome and spawns nothing |
| Verifier on every OS | A checker preset's shell cannot write the workspace and can write its scratch directory, on Linux, macOS and Windows |
| Intent and risk | A design request runs jurors once and records a decision; a "just do it" request runs no jury; a "just do it" edit to a payment path still gets one Sage round, Oracle deep and R0 to R3; no second round without new evidence |
| Onboarding | CodeRight's Agents step assigns models without enrolling anything; Prana's interview creates only the agents the user's jobs need, with empty grants |
| iPhone skills | The phone gets exactly the manifest entries marked safe for a phone |
| Missing pieces | A missing package, executor or Membrane gives a typed "unavailable", never a fake pass |

## 18. Rulings still needed

Both reviews recommended answers; they are listed so Adrian can accept or change each.

| Ruling | Recommended |
|---|---|
| 1. Skills public or private | Packaged skills public: their source in a public repository (Legion's, or a dedicated skill-library repository), published as a public package that Membrane consumes. Personal learned skills and proprietary procedures never enter the public package |
| 2. Checker presets | Approve the target: the `verifier` profile, with read-only workspace, read-only git, a scratch directory and builds and tests through the broker. The move waits until RightKit enforces the read-only shell on macOS (Seatbelt) and Windows (AppContainer); today only Linux enforces it, with temp paths writable |
| 3. Prana's numbers | Hop limit 4, configurable. Daily cap of 5 non-urgent standalone messages, the rest in a digest, approved urgent classes exempt (GPT proposed 5; Gemini 5 to 8) |
| 4. Amendments to approved documents | Approve with R5.2's corrections: Prana's binding delta (C55; the skills layer of R4 `06` moving to Membrane; TGW-2), CodeRight's ORC-3 and TSB-2 (presets; intent and risk), Legion's SSOT and contracts-1.0.1 (agents only; skills leave; root lead and design authority), Membrane's contracts (the skill library source; required skills) |
| 5. Delivery | Approve P1's route for the agent catalog and the skill library, with version leases and compatibility checks. Membrane's 4 December draft lets Pulse or CodeRight host the resident while either is open |

## 19. Deferred, on purpose

Recorded so they are not forgotten. None blocks ratification or version 1.

| Capability | When | Constraint |
|---|---|---|
| Automatic skill-proposal nudges | After version 1 (C21) | Still proposals; never auto-enabled |
| Periodic skill curation: duplicates, stale and unused skills | After version 1 | Proposes merges and retirements; keeps lineage and rollback |
| Teach-a-task by demonstration | After version 1 (C21) | Stops at credentials and sensitive entry |
| Portable teams | Later | References to definitions and allowed delegation edges; inert until granted |
| Metered data gateway (Monid or similar) | Optional, later | A reviewed, typed gateway with quotes and spend reservation; never runtime tool imports |
| Messaging channels | Later | Through Circle identity; native approval for protected effects; no Telegram (PH-D5) |

## 20. Not part of this architecture

A second registry or roster; a parallel policy engine; a resident orchestrator or Legion daemon; an installer, updater, MCP server or HTTP listener in Membrane; runtime tool imports; executable code inside the skill library; a second memory store; Telegram; a default dollar cap on CodeRight child runs; a rewrite of CodeRight's orchestration.

## 21. What this review did not check

- Nothing was compiled, run or installed; every statement about behaviour comes from reading source at the commits above.
- RightKit's agent server and Membrane's engine are large; only the files in `EVIDENCE.md` were read.
- Legion 1.0.1 exists only as the uploaded proposal.
- Competitor claims carried over from R3 were not re-audited; the Grok Bot "dr eggbot" template is named from its public listing only.
- GPT's and Gemini's reviews were checked against the code where they made claims about it. The `verifier` shell keeps temp paths writable on Linux; on macOS and Windows it is refused today, so scratch space there depends on RightKit's new enforcement.
- The Prana pack in Pulse at `4c486d3` is newer than the 3 December upload (RL9, C64); the repository copy governs.
