# C10: Naming and invocation

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `IMPLEMENTATION-PLAN.md` §3 (C10), `ARCHITECTURE.md` §3, §10, §11, the final plan (change 8, change 10), and `contracts/tools/check_ledger.py` (the `LEGION_LANE` variable).

Lines marked "(defined here)" are not in the base plan.

## Shape: names

| Kind | Form | Example |
| --- | --- | --- |
| Plugin | `legion` | |
| Skill | `legion:<skill id>` | `legion:debug` |
| Role | `legion:<role id>` | `legion:alchemist` |
| Tool | bare `lg-<name>`, in top-level `bin/` | `lg-verify`, `lg-task`, `lg-install`, `lg-guard`, `lg-orders`, `lg-decide`, `lg-doctor` |
| Rust binary | `legion`; dev binary `legion-dev` | |
| Repository state | `.legion/` (config, tasks, plans committed; logs and handoff ignored) | `.legion/config.json` |
| User state | `~/.legion/` on every platform | `~/.legion/user.db` |
| Environment | `LEGION_*` | `LEGION_LANE`, `LEGION_DECIDE_BACKEND` |

## Shape: rename map

| From (tightloop) | To (1.0.1) |
| --- | --- |
| `tl-` (tool prefix) | `lg-` |
| `.tl/` (state path) | `.legion/` |
| `tightloop:` (invocation) | `legion:` |
| `TL_` (environment) | `LEGION_` |

Example: `tl-verify --status` becomes `lg-verify --status`. `TL_DECIDE_BACKEND` becomes `LEGION_DECIDE_BACKEND` (`tl.py:689`).

Harness variables are not renamed (defined here): `CLAUDE_PLUGIN_ROOT`, and the `CLAUDE_PLUGIN_OPTION_*` names the harness passes to plugins.

## Shape: interpreter resolution

`resolve_python()` (C13) tries, in this order, and returns the first that runs `-c ""`:

1. `py -3`
2. `python`
3. `python3`

This is the order in the pre-commit hook that `check_ledger.py --print-hook` writes, and it applies on every platform (defined here: the plan states it for Windows, and the hook uses it on all hosts).

## Shape: Windows install

`lg-install path` writes, for each `lg-*` tool, a `<name>.cmd` shim and a copy of the script into a directory on `PATH`. It never creates a symlink (final plan, change 10; `tl-install:132-141` made symlinks, which the workspace forbids).

## Rules

- C10-R01. A skill's id is its folder name. It is invoked as `legion:<id>`.
- C10-R02. A role's id is its C03 name. It is invoked as `legion:<id>`.
- C10-R03. Tools are `lg-*` scripts in the top-level `bin/`, called by bare name. Claude Code puts the plugin's `bin/` on `PATH`. Other harnesses get the same names from `lg-install path`.
- C10-R04. Skill files contain no harness-specific paths. Tool calls use bare names.
- C10-R05. Apply the rename map to every name in 1.0.1. No `tl-`, `.tl/`, `tightloop:` or `TL_` name remains outside `docs/provenance/` and the tightloop research doc.
- C10-R06. Harness variables keep their names (defined here).
- C10-R07. On Windows, every tool is reached through a `.cmd` shim or a copy written by `lg-install`. No symlink or junction is created.
- C10-R08. Interpreter resolution is C13's `resolve_python`, in the order above.
- C10-R09. User state lives under `~/.legion/` on every platform. Repository config lives under `.legion/`. Runtime state lives in the git common directory (C14), not in `.legion/`.
- C10-R10. `LEGION_LANE` is the lane id the pre-commit hook reads (C01-R06). Other `LEGION_*` names are defined by the contract that uses them.
- C10-R11. No `LEGION_RERUN` variable exists, and no `# rerun` token has any effect (final plan, change 8).
- C10-R12. An alias is a stub skill named by C02-R07.

## Example

A hook command written for 1.0.1 (defined here):

```text
py -3 "${CLAUDE_PLUGIN_ROOT}/core/hooks/run.py" claude PreToolUse
```

Illustrative. The exact hook command is C04's.

## Not verified

- Whether `py -3` runs on the Dell. The base plan says the audits disagree on `python3`, and the Dell's interpreter was not checked.
- Whether a `.cmd` shim in `PATH` reaches Codex, Antigravity or Muse on Windows. Not tested.
- Whether `lg-install path` on Windows copies rather than links every tool. The rule is stated; the installer is not yet written.
