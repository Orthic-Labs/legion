# Migrating to Legion 1.0.1

Status: 1.0.1 is not landed. It lands as a tag on `main` after integration and qualification. This page says what
changes for you when it does. Base: `ee742afb` (Legion 0.3.23 plus 26 local commits) and tightloop 1.2.0.
Architecture is in `ARCHITECTURE.md`; every old capability and its successor is in `CAPABILITIES.md`.

Parts of the design are proposals until Adrian rules. Each such line carries "(assumed, pack recommendation; ruling
pending)" and a `[ruling N]` tag in the architecture files.

## What changes for you

| Area | 0.3.23 | 1.0.1 |
| --- | --- | --- |
| Engine | Rust binary `legion` with the `legion-hook` binary | Python 3.9+ standard library core in `core/`. The Rust engine stays for audit, comments and Apple extras. `legion-hook` is deleted last, after hook latency is measured on the Mac and the Dell |
| Tools | `legion <command>` | Bare `lg-*` tools in the top-level `bin/` (`lg-verify`, `lg-task`, `lg-install`, `lg-guard`, `lg-orders`, `lg-route`, `lg-doctor`). Claude Code puts `bin/` on `PATH`; other harnesses use `lg-install path` |
| Roles | `src/roster/*.md`, `agents/*.md`, `doctrine/*.md` | `roster/<role>/` with `agent.yaml`, `SOUL.md` and `DOCTRINE.md`. Ten roles: `legion`, `scout`, `alchemist`, `alchemist-specialist`, `oracle`, `sage`, `council`, `sentry`, `arcane`, `guard`. Generated cards are in `adapters/cards/` |
| Skills | `skills/<name>/` with a flat catalog | Domain and method skills are in the library, `library/<domain>/<name>/`, with `library/manifest.json`. The role-entry skills (`alchemist`, `oracle`, `council`, `watchdog`, `wake`) and the alias stubs stay in `skills/<name>/` |
| Helper scripts | `skills/<name>/scripts/` and `legion script` | `tools/<name>/`, called through a `bin/lg-*` launcher. The library holds no executable file except under `assets/` |
| Project state | tightloop: `.tl/` | `.legion/` holds config, tasks and plans (committed). Logs and handoff files are ignored by `.gitignore`. Runtime state lives in SQLite under the git common directory (`<git-common-dir>/legion/state.db`) |
| User state | 0.3.23 layout is kept under `pre-1.0` | `~/.legion/` on every platform (`user.db` for standing orders and prompt records) |
| Environment | tightloop: `TL_*` | `LEGION_*`. Harness variables such as `CLAUDE_PLUGIN_ROOT` keep their names |
| Background processes | MCP server (`legion serve`) | None. Hooks start, decide and exit. No MCP server, no monitors |
| Network | ScaleDown calls when a key existed | Hooks make no network calls. The commit classifier is `lg-decide`, opt-in and in shadow mode first |

## Renames

Apply these to scripts, notes and muscle memory. C10 is the contract.

| From | To |
| --- | --- |
| `tl-` (tool prefix) | `lg-` |
| `.tl/` (state path) | `.legion/` |
| `tightloop:` (invocation) | `legion:` |
| `TL_` (environment) | `LEGION_` |
| `legion-hook` (Rust hook binary) | `core/hooks/run.py <harness> <event>` |

Example: `tl-verify --status` becomes `lg-verify --status`. `TL_DECIDE_BACKEND` becomes `LEGION_DECIDE_BACKEND`.

## Alias commands

Your old command names keep working through alias stubs. Each stub is an agent command, user-invoked only
(`disable-model-invocation: true`), so it costs no model context. It routes to the new skill.

| Old command | Stub | Routes to |
| --- | --- | --- |
| `/legion:debugger` | `legion:debugger` | `legion:debug` |
| `/legion:dispatch` | `legion:dispatch` | `legion:build` |
| `/legion:tasklist` | `legion:tasklist` | `legion:plan` |
| `/legion:delivery` | `legion:delivery` | `legion:commit` |
| `/legion:gotchas` | `legion:gotchas` | `legion:learn` |

The `session` compatibility modes are dropped. Their successors are `lg-ctx` (status and brief), handoff
(`library/core/handoff`) and Scout (file search).

Named roles keep their identities and invocations: `legion:alchemist`, `legion:oracle`, `legion:sage`,
`legion:council`, `legion:watchdog`, `legion:wake`.

## Behavior that changes

- **Failure is per operation, not "fail open".** A protected edit is denied when a mandatory module is missing. Read-only
  exploration is allowed. See `ARCHITECTURE.md` section 8.
- **Evidence binds to the tree.** A receipt the broker cannot verify is `self-issued` and does not satisfy a push that
  needs issuer verification. An agent-written file never satisfies a receipt requirement.
- **No waiver token.** `# rerun` and `LEGION_RERUN` have no effect. A failed broker run halts the next run for that
  repository and run kind until an after-failure record exists.
- **Rule changes go through the owner signer.** Loosening policy, unfreezing, amending acceptance criteria and force-closing
  a task run from your terminal (`lg-guard`, `lg-task`) while no signer is enrolled. Builds never need a signature.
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
| Portable Agent Plugin projection | The repository root is the plugin for every harness |
| `legion sweep` | No caller in any kept skill. Reintroduce on demand |

## Install and check

- Claude Code loads the repository root as the Legion plugin. The marketplace entry is generated at integration. The exact
  install command is not verified in this document.
- Check the plugin with `claude plugin validate --strict` and `claude plugin details`. The always-on cost must be at most
  1,000 tokens.
- Other harnesses: run `lg-install path` for the `bin/` tools, then `lg-install git` for the repository's git hooks.
  `lg-install git --rollback` restores the previous `core.hooksPath`. `lg-install` never creates a symlink.
- Run `lg-doctor` after any install. It reports rule changes as unsigned until a signer is enrolled.
- `pre-1.0` is the rollback point: `lg-install rollback` is the way back.

## Not verified

- The Claude Code install command and marketplace flow for 1.0.1.
- Whether `claude plugin validate --strict` accepts `./library/<domain>/` skill roots.
- Whether `claude plugin details` counts library skills the same as `skills/` skills.
- Whether `py -3` runs on the Dell.
