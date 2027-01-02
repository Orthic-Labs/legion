<picture><source media="(prefers-color-scheme: dark)" srcset=".github/banner-dark.svg"><img src=".github/banner.svg" alt="Legion. Every angle attacked. Every claim proven." style="max-width:100%;height:auto"></picture>

# Legion

Legion is the agent system for AI-assisted engineering, research, editorial, design and commercial work. It routes each
request to a role and a skill, keeps decisions, changes and independent checks separate, and records evidence before
anything is called done.

Legion 1.0.1 is one product, one repository and one plugin. Its roles are domain neutral and written as three files each.
Its skills are grouped by domain. Hooks enforce the rules of the host; Gate owns mechanical qualification. Arcane Delivery is a recoverable scheduling mechanism, not another AI role or skill.

**Status:** Install only the [latest published release](https://github.com/Orthic-Labs/legion/releases/latest). The V5 execution and simplified skill-profile changes described below are development candidates pending qualification; the current release is not silently replaced. See [architecture](docs/legion-1.0/ARCHITECTURE.md) and [Delivery](docs/legion-1.0/DELIVERY.md) for implementation status.

## Install

The install is one command with no checkout and no Go
(`curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh`, or `install.ps1` on
Windows). A release run for a version tag, started by a maintainer with `release_tag`, signs and publishes each release; for a pre-release, put its tag in place of `latest`
(`…/releases/download/<tag>/install.sh`). Legion installs only from a published release: the installer downloads it, and
`legion update` downloads each later one. Nothing installs from a checkout, a build output or a local file. The details
are in [packaging/README.md](packaging/README.md).

The installer downloads the published release and installs one release tree: `bin/` (the `legion` command, which holds every subcommand), `share/legion/` and `plugin/` (the generated plugin with all 55 skills). It installs that tree under your home
with no `sudo`, puts the commands on `PATH`, registers every harness it finds and reads back what each loaded. When a
step fails it restores the previous release.

| Harness | What the install does |
|---|---|
| Claude Code | Registers a local marketplace at the installed `current/plugin`. Claude Code reads the plugin in place, so a new release reaches the next session. `claude plugin details legion@orthic-labs` reports the always-on cost |
| Codex | Adds the marketplace and the plugin with Codex's own commands (`legion setup install --client codex`); `legion update` keeps it current. Trust the hooks once in `/hooks`. On Windows the hooks start `legion-hook.cmd`, not `sh`. Not verified on this branch |
| Antigravity, Muse | Their own plugin install. Not verified on this branch |

`legion update --rollback` returns to the previous release. `legion setup status` shows each harness's
registration, `legion setup repair --confirm` removes and reinstalls one, and `legion doctor` reports health.
`legion install git` chains Legion's git hooks into the repository's existing hooks.

Windows is a first-class target. The launchers are `.cmd` files and copies, never symlinks, and the hook registration
does not need `sh` on `PATH`.

The repository root is not the installed plugin. Development qualification uses the repository Gate route; only a published release is an install source. See [packaging](packaging/README.md).

Upgrading from 0.3.23 is covered in [docs/legion-1.0/MIGRATION.md](docs/legion-1.0/MIGRATION.md), including the alias
commands that keep your old names working.

## Roles

Agent roles have cards under `roster/<role>/`. Legacy route and hook cards also remain for compatibility; they are not additional agents that need to be invoked in the V5 flow:

| Role | Job |
|---|---|
| **Legion** | `legion`: Lead. Reads intent, routes and reports outcomes |
| **Scout** | `scout`: Read-only investigation with sources |
| **Alchemist** | `alchemist`: Bounded implementation of one slice inside its scope |
| **Alchemist-specialist** | `alchemist-specialist`: Implementation where a plausible mistake would still be wrong |
| **Oracle** | `oracle`: Independent assurance. Never reviews its own fix |
| **Sage** | `sage`: Design and reassessment of material unresolved calls |
| **Council** | `council`: Isolated challenge over a frozen packet, on explicit request |
| **Sentry** | `sentry`: Scheduled mechanical checkpoints, no judgment |
| **Arcane** | Route and Delivery scheduling mechanism; not a user-facing AI role or skill (legacy route card retained) |
| **Guard** | `guard`: Hook engine: allow, deny, halt; evidence; the stop arbiter |

Roles attach by events and router rules, not because a skill mentions them.

## Skill library

Edit canonical source skills under `skill-library/library/` and command compatibility entries in `skills/`.

Keep development separate from the installed release. `adapters/plugin/library.lock.json` pins the released version & manifest digest. Never use the plugin's generated `library/` projection as source.

An installed release carries the library inside it: the assembler writes the library skills beside the compatibility commands
into `plugin/skills`, checks each against the Agent Skills frontmatter rules and stops on a name collision. There is
nothing to install separately.

## How work flows (V5 source baseline)

The approved pending product workflow (including postmerge QA and issue closure) is defined in [PRODUCT.md P4–P6](PRODUCT.md#p4--architect-blueprint-and-software-test). The historical/source-baseline sequence below remains subject to current required checks until the pending route is implemented and qualified.

The [pre-index skill-flow consolidation](docs/legion-1.0/SKILL-FLOW-CONSOLIDATION.md) records the canonical decisions, skill boundaries, evidence and PR scope. The later context-index experiment is separate.

Start with the desired outcome. For simple, already-authorized work, act directly and record the appropriate evidence. For material work, use the following flow; no standing lead chat or extra skill is required to supervise deterministic checks.

```mermaid
flowchart TD
    I["Request / issue / goal"] --> A["Architect<br/>Product or task contract"]
    A --> W["Workorder<br/>Bounded scope + frozen acceptance / TDD"]
    W --> S["Arcane scheduler<br/>Wakes eligible workers and records events"]
    S --> X["Alchemist or specialist<br/>Implements and opens PR"]
    X --> G["Trusted runner / Gate<br/>Component evidence"]
    G --> R["Review<br/>PR assessment + integration owner"]
    R --> C["Integrated candidate<br/>Exact Gate receipt"]
    C --> Q["QA<br/>Customer journey · UX · visual UI"]
    Q --> D{"Requirements and evidence accepted?"}
    D -->|Yes| M["Authorized merge / completion"]
    D -->|No: actionable gap| W
    R -->|Code defect| W
    AU["Audit<br/>System-wide + historical regression coverage"] -->|Confirmed gap| W
    W -.-> SP["Optional specialists<br/>Designer · Writing · Brand"]
    SP -.-> X
```

| Stage | Responsibility |
|---|---|
| Architect | Resolve real decisions; freeze the behavioral contract and observable acceptance. Grill and Spec are internal procedures; explicit compatibility commands retain their purpose. |
| Workorder | Translate the contract or backlog into independent scoped assignments, permanent file ownership, frozen pass/fail checks, prerequisites, limits and acceptance authority. Plan, Build, Dispatch and TDD are internal methods or compatibility entries, not sequential front doors. |
| Arcane | Deterministic scheduler: starts authorized eligible work, preserves state and receipts, releases prerequisites and handles interruption. It is not the implementer or semantic reviewer. |
| Delivery | Alchemist implements the bounded order and opens the PR under existing authorization. Machine checks record exact candidate and test identity. |
| Review | Independent scoped PR assessment (contract fidelity, defects, simplicity). Owns the integration and qualification decision; an authorized merge actor acts only after required integrated Gate and QA proof. |
| QA | Reuse exact trusted evidence after validating its integrity and adequacy. Obtain only missing or invalidated proof; exercise the real integrated customer journey, UX and visual UI where applicable. No component rerun just for ceremony. |
| Completion | Required evidence and approvals accepted for the exact candidate; merge/closure only within authority. Publishing, installation and release remain separate decisions. |

Audit is independent of the normal delivery flow: broader system review, including the historical failure register and its coverage, with gaps returned to Workorder. Specific regression checks belong in Workorder; customer-journey regression belongs in QA. Designer, Writing and other specialists can also be used directly. Neither creative output nor administrative work needs a PR, build or UI journey by default; use task-appropriate authority and observable proof.

The earlier experimental compact profile had Architect, Workorder, Debug, Review, QA, Audit, Writing and Designer; current canonical families also include Test (and the thin Delivery operator as documented in PRODUCT.md); Membrane tool-use guides appear only when relevant. It is a reversible projection, not a removal of all legacy command names. The live Alchemist-to-PR route, native app qualification and model selection must still be proven; a scratch worker, structural ledger, model review or manifest check is not that proof. See [Delivery](docs/legion-1.0/DELIVERY.md).

## Audit

Run `/audit` for one repository report. To start from the CLI use `legion audit <folder>`. It freezes the working tree, imports matching gate evidence, runs fixed scanners & prints the run directory under `.audit/`. Keep `status.md`, `facts.json` & the evidence files together. `legion audit tools` lists prerequisites.

```sh
legion audit <folder>
legion audit units <run>
```

The host reviews each assigned lens & unit. Follow [the review protocol](skill-library/library/engineering/audit/references/lens-subagents.md) to ingest answers, adjudicate observations & challenge each file and root-cause group once. Then run the following commands.

```sh
legion audit report <run>
legion audit verify <run>
```

Read `report.md` for BLOCK, UNKNOWN or PASS, reviewed files, findings & exact gaps. Missing required evidence prevents PASS. A requested sample covers only its selected files. See [the audit manual](skill-library/library/engineering/audit/references/manual.md) for changed files, resume, exit codes & verification. For rendered comparisons see [visual evidence](skill-library/library/engineering/audit-visual/references/manual.md).

Ordinary runs are unsigned. Release approval uses the [separate signed route](skill-library/library/engineering/audit/references/execution-contract.md#signed-compatibility-route). See the [recovery ledger](docs/plans/2026-12-14-audit-recovery/COVERAGE-LEDGER.md) for coverage & limitations.

## Repository

- [Manual](references/manual.md)
- [Architecture 1.0.1](docs/legion-1.0/ARCHITECTURE.md) and [capability successors](docs/legion-1.0/CAPABILITIES.md)
- [Migration from 0.3.23](docs/legion-1.0/MIGRATION.md)
- [Provider architecture](references/provider-architecture.md)
- [Engine interface](references/engine-interface.md)
- [Third-party notices](docs/THIRD_PARTY_NOTICES.md)
- [License](LICENSE)

## Repository truth docs

- [Canonical product architecture](PRODUCT.md): maintained product SSOT, ownership, current and approved pending behavior, and delegated subsystem specifications.
- Legacy [system architecture](docs/LEGION-CANONICAL-SSOT.md) and
  [1.0.1 architecture](docs/legion-1.0/ARCHITECTURE.md): retained subsidiary and historical references; PRODUCT.md governs conflicts.
- [Historical provenance](docs/provenance/): frozen records that cite deleted code; not authoritative

## License

Source-available under the Orthic Labs Source Use License v1.0. See [LICENSE](LICENSE).

---

<picture><source media="(prefers-color-scheme: dark)" srcset=".github/orthic-labs-mark.svg"><img src=".github/orthic-labs-mark-light.svg" alt="Orthic Labs" width="22" style="max-width:100%;height:auto"></picture> **[Orthic Labs](https://orthiclabs.com)** · [github.com/Orthic-Labs](https://github.com/Orthic-Labs) · More: [SellRight](https://github.com/Orthic-Labs/sellright) · [Ember](https://github.com/Orthic-Labs/ember) · [SwiftRight](https://github.com/Orthic-Labs/swiftright) · [RightKit](https://github.com/Orthic-Labs/rightkit) · [RustRight](https://github.com/bogusyogi/rustright)
