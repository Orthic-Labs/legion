<picture><source media="(prefers-color-scheme: dark)" srcset=".github/banner-dark.svg"><img src=".github/banner.svg" alt="Legion. Every angle attacked. Every claim proven." style="max-width:100%;height:auto"></picture>

# Legion

Legion is the agent system for AI-assisted engineering, research, editorial, design and commercial work. It routes each
request to a role and a skill, keeps decisions, changes and independent checks separate, and records evidence before
anything is called done.

Legion 1.0.1 is one product, one repository and one plugin. Its roles are domain neutral and written as three files each.
Its skills are grouped by domain in a skill library. Hooks enforce rules when the event happens, and git hooks and your
build broker enforce them again at the real boundaries. Nothing stays running.

**Status:** 1.0.1 is not landed. It lands as a tag on `main` after integration and qualification. The 1.0.1 architecture
is in [docs/legion-1.0/ARCHITECTURE.md](docs/legion-1.0/ARCHITECTURE.md). Parts of it are proposals until Adrian rules
(each carries "assumed, pack recommendation; ruling pending").

## Install

The install is one command with no checkout and no Go
(`curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh`, or `install.ps1` on
Windows). A version tag's run signs and publishes each release; for a pre-release, put its tag in place of `latest`
(`…/releases/download/<tag>/install.sh`). An install can also come from a checkout or from an archive built from one.
The details are in [packaging/README.md](packaging/README.md).

```sh
sh packaging/install.sh --from-source . --non-interactive
```

```powershell
powershell -ExecutionPolicy Bypass -File packaging\install.ps1 -FromSource . -NonInteractive
```

The installer builds the Go commands and assembles one release tree: `bin/` (the `legion` command, which holds every subcommand), `share/legion/` and `plugin/` (the generated plugin with all 55 skills). It installs that tree under your home
with no `sudo`, puts the commands on `PATH`, registers every harness it finds and reads back what each loaded. When a
step fails it restores the previous release.

| Harness | What the install does |
|---|---|
| Claude Code | Registers a local marketplace at the installed `current/plugin`. Claude Code reads the plugin in place, so a new release reaches the next session. `claude plugin details legion@orthic-labs` reports the always-on cost |
| Codex | Adds the marketplace and the plugin with Codex's own commands (`legion setup install --client codex`); `legion update` keeps it current. Trust the hooks once in `/hooks`. On Windows the hooks start `legion-hook.cmd`, not `sh`. Not verified on this branch |
| Antigravity, Muse | Their own plugin install. Not verified on this branch |
| CodeRight | Native, speaks the hook protocol directly when its entry point lands |

`legion update --rollback --confirm` returns to the previous release. `legion setup status` shows each harness's
registration, `legion setup repair --confirm` removes and reinstalls one, and `legion doctor` reports health.
`legion install git` chains Legion's git hooks into the repository's existing hooks.

Windows is a first-class target. The launchers are `.cmd` files and copies, never symlinks, and the hook registration
does not need `sh` on `PATH`.

The repository root is not the plugin. To try a checkout without installing it, assemble it and load the output:

```sh
go run ./cmd/xtask build-binaries
go run ./cmd/xtask assemble-native-release --out /tmp/legion-tree
claude --plugin-dir /tmp/legion-tree/plugin
```

Upgrading from 0.3.23 is covered in [docs/legion-1.0/MIGRATION.md](docs/legion-1.0/MIGRATION.md), including the alias
commands that keep your old names working.

## Roles

Ten roles, each in `roster/<role>/` as `agent.yaml`, `SOUL.md` and `DOCTRINE.md`:

| Role | Job |
|---|---|
| **Legion** | `legion`: Lead. Reads intent, routes, owns delivery state and the final report |
| **Scout** | `scout`: Read-only investigation with sources |
| **Alchemist** | `alchemist`: Bounded implementation of one slice inside its scope |
| **Alchemist-specialist** | `alchemist-specialist`: Implementation where a plausible mistake would still be wrong |
| **Oracle** | `oracle`: Independent assurance. Never reviews its own fix |
| **Sage** | `sage`: Design and reassessment of material unresolved calls |
| **Council** | `council`: Isolated challenge over a frozen packet, on explicit request |
| **Sentry** | `sentry`: Scheduled mechanical checkpoints, no judgment |
| **Arcane** | `arcane`: Router: role, intent, risk and conditions |
| **Guard** | `guard`: Hook engine: allow, deny, halt; evidence; the stop arbiter |

Roles attach by events and router rules, not because a skill mentions them.

## Skill library

During the [Go port](docs/architecture/GO-MIGRATION.md), edit the 45 shared skills under `skill-library/library/` in Legion's development checkout. Its three development tools live in `skill-library/tools/`. Keep the ten command entries in `skills/`. The former Pulse source is frozen. After full Go parity, move every skill, command, implementation, test, hook & packaging tool to Membrane together. Legion keeps role definitions, authority & doctrine.

Keep development separate from the installed release. `adapters/plugin/library.lock.json` pins the released version & manifest digest. Never use the plugin's generated `library/` projection as source.

An installed release carries the library inside it: the assembler writes the 45 library skills beside the ten commands
into `plugin/skills`, checks each against the Agent Skills frontmatter rules and stops on a name collision. There is
nothing to install separately. Whether the public plugin ships the 45 library skills is the owner's ruling; nothing is
published.

## How work flows

Legion begins with your intent. Arcane reports the role, intent (`design` or `do`), risk (`L0` to `L3`) and task conditions.
Work runs inline when it is small and splits into independent slices when it is not. Oracle runs for independent
completion validation. Guard decides whether Claude may stop, and the stop arbiter reopens a turn at most once per
human turn.

Done means the evidence for the task's depth exists: R0 for a typo, R0 to R3 for a substantial change, and Oracle deep
completion validation for critical work. Status names the highest rung proven (`verified@R0`). A rung that cannot run
is reported as not run, never as a pass.

Push policy follows the same depth table. A repository can tighten it, never loosen it.

Full detail, including the lifecycle states and the budgets checked in CI, is in [references/manual.md](references/manual.md).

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

- [Canonical system architecture](docs/LEGION-CANONICAL-SSOT.md): ownership boundaries and global invariants. For 1.0.1,
  [docs/legion-1.0/ARCHITECTURE.md](docs/legion-1.0/ARCHITECTURE.md) governs where they differ
- [Historical provenance](docs/provenance/): frozen records that cite deleted code; not authoritative

## License

Source-available under the Orthic Labs Source Use License v1.0. See [LICENSE](LICENSE).

---

<picture><source media="(prefers-color-scheme: dark)" srcset=".github/orthic-labs-mark.svg"><img src=".github/orthic-labs-mark-light.svg" alt="Orthic Labs" width="22" style="max-width:100%;height:auto"></picture> **[Orthic Labs](https://orthiclabs.com)** · [github.com/Orthic-Labs](https://github.com/Orthic-Labs) · More: [SellRight](https://github.com/Orthic-Labs/sellright) · [Ember](https://github.com/Orthic-Labs/ember) · [SwiftRight](https://github.com/Orthic-Labs/swiftright) · [Pulse](https://github.com/Orthic-Labs/pulse) · [RightKit](https://github.com/Orthic-Labs/rightkit) · [RustRight](https://github.com/Orthic-Labs/rustright)
