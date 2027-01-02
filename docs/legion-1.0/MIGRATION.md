# Migrating to Legion 1.0.1

Status: 1.0.1 is not landed. It lands as a tag on `main` after integration and qualification. This page says what
changes for you when it does. Base: `ee742afb` (Legion 0.3.23 plus 26 local commits) and tightloop 1.2.0.
Architecture is in `ARCHITECTURE.md`; every old capability and its successor is in `CAPABILITIES.md`.

Parts of the design are proposals until Adrian rules. Each such line carries "(assumed, pack recommendation; ruling
pending)" and a `[ruling N]` tag in the architecture files.

## What changes for you

| Area | 0.3.23 | 1.0.1 |
| --- | --- | --- |
| Engine | Rust binary `legion` with the `legion-hook` binary | Go commands in the installed `bin/`: `legion`, the hook program `legion hook` and the `lg-*` tools. The Rust engine is removed. The Python core in `core/` is the reference the Go port was checked against and still serves Antigravity and Muse |
| Tools | `legion <command>` | Bare `lg-*` tools (`legion verify`, `legion task`, `legion install`, `legion guard`, `legion orders`, `legion route`, `legion doctor`) in the installed release's `bin/`. The install puts them on `PATH`; the plugin has no `bin/` of its own |
| Roles | `src/roster/*.md`, `agents/*.md`, `doctrine/*.md` | `roster/<role>/` with `agent.yaml`, `SOUL.md` and `DOCTRINE.md`. Ten roles: `legion`, `scout`, `alchemist`, `alchemist-specialist`, `oracle`, `sage`, `council`, `sentry`, `arcane`, `guard`. Generated cards are in `adapters/cards/` |
| Skills | `skills/<name>/` with a flat catalog | Domain and method skills are in the library, `library/<domain>/<name>/`, with `library/manifest.json`. The role-entry skills (`alchemist`, `oracle`, `council`, `watchdog`, `wake`) and the alias stubs stay in `skills/<name>/` |
| Helper scripts | `skills/<name>/scripts/` and `legion script` | `tools/<name>/`, called through a `bin/lg-*` launcher. The library holds no executable file except under `assets/` |
| Project state | tightloop: `.tl/` | `.legion/` holds config, tasks and plans (committed). Logs and handoff files are ignored by `.gitignore`. Runtime state lives in SQLite under the git common directory (`<git-common-dir>/legion/state.db`) |
| User state | 0.3.23 layout is kept under `pre-1.0` | `~/.legion/` on every platform (`user.db` for standing orders and prompt records) |
| Environment | tightloop: `TL_*` | `LEGION_*`. Harness variables such as `CLAUDE_PLUGIN_ROOT` keep their names |
| Background processes | MCP server (`legion serve`) | None. Hooks start, decide and exit. No MCP server, no monitors |
| Network | ScaleDown calls when a key existed | Hooks make no network calls. The commit classifier is `legion decide`, opt-in and in shadow mode first |

## Renames

Apply these to scripts, notes and muscle memory. C10 is the contract.

| From | To |
| --- | --- |
| `tl-` (tool prefix) | `lg-` |
| `.tl/` (state path) | `.legion/` |
| `tightloop:` (invocation) | `legion:` |
| `TL_` (environment) | `LEGION_` |
| `legion-hook` (Rust hook binary) | `legion hook <harness> <event>`, started by the plugin's launcher |

Example: `tl-verify --status` becomes `legion verify --status`. `TL_DECIDE_BACKEND` becomes `LEGION_DECIDE_BACKEND`.

## Alias commands

Your old command names keep working through alias stubs. Each stub is an agent command, user-invoked only
(`disable-model-invocation: true`), so it costs no model context. It routes to the new skill.

| Old command | Stub | Routes to |
| --- | --- | --- |
| `/legion:debugger` | `legion:debugger` | `legion:debug` |
| `/legion:gotchas` | `legion:gotchas` | `legion:learn` |

Build, Plan, Dispatch, Tasklist, Grill, Spec, Audit Visual, TDD and Regression are no longer separate skill entries. Call Workorder, Architect, QA or Test as applicable; native commands remain. Delivery is now a user-invoked scratch operator entry, not an alias for Commit. Use Commit for the old Git transaction.

The `session` compatibility modes are dropped. Their successors are `legion ctx` (status and brief), handoff
(`library/core/handoff`) and Scout (file search).

Named roles keep their identities and invocations: `legion:alchemist`, `legion:oracle`, `legion:sage`,
`legion:council`, `legion:watchdog`, `legion:wake`.

## Behavior that changes

- **Failure is per operation, not "fail open".** A protected edit is denied when a mandatory module is missing. Read-only
  exploration is allowed. See `ARCHITECTURE.md` section 8.
- **Evidence binds to the tree.** A receipt the broker cannot verify is `self-issued` and does not satisfy a push that
  needs issuer verification. An agent-written file never satisfies a receipt requirement.
- **No waiver token.** `# rerun` and `LEGION_RERUN` have no effect. No run is refused after a
  failure: the host's own settings decide shell commands (C04 22D-1).
- **Rule changes go through the owner signer.** Loosening policy, unfreezing, amending acceptance criteria and force-closing
  a task run from your terminal (`legion guard`, `legion task`) while no signer is enrolled. Builds never need a signature.
- **Standing orders record only your typed words.** Relays, scheduled tasks, host notices and cross-session messages
  are never orders.
- **Stopping is not completing.** `awaiting-run`, `blocked`, `halted`, `pending-acceptance`, `verified` and `complete`
  are reported honestly. A pending broker build never reopens a turn.

## Removed

| Removed | Why |
| --- | --- |
| ScaleDown stop review | It sent your request and Claude's reply to a third party whenever a key existed. The opt-in decision model in shadow mode replaces it |
| Oracle-receipt stop gate | Its trigger field never arrives in real sessions. Replaced by the lifecycle and the evidence issuer |
| MCP server (`legion serve`) | Nothing stays running |
| Portable Agent Plugin projection | The plugin is generated: the assembler writes `plugin/` into each release tree. The repository root is not the plugin |
| `legion sweep` | No caller in any kept skill. Reintroduce on demand |

## Install and check

- A version tag's run publishes each release with its installers (`packaging/README.md`). Legion installs only from a
  published release, through the installer or `legion update`; nothing installs from a checkout, a build output or a
  local file. `packaging/README.md` has the rest.
- The install is one release tree under your home (`bin/`, `share/legion/`, `plugin/`) with the commands on `PATH`. It
  registers each harness it finds: Claude Code through a local marketplace at `current/plugin`, read in place.
- `legion update --rollback` returns to the previous release. `legion install git --rollback` restores a
  repository's previous `core.hooksPath`. Nothing creates a symlink.
- Check the plugin with `claude plugin validate` and `claude plugin details legion@orthic-labs`. With all 55 skills the
  always-on cost measures about 3,000 tokens; the budget is in contract C12.
- Run `legion doctor` after any install. `legion doctor qualify` runs the installed hook program and tools through the cases
  the contracts require.
- `pre-1.0` is the rollback point for a 0.3.23 machine.

## Not verified

- The installed build on the Mac and the Dell. The cloud Linux container and GitHub's Windows and macOS machines are
  the systems it has run on.
- Codex, Antigravity and Muse registration with this build.
- The public install: there is no release, installer URL or plugin branch.
