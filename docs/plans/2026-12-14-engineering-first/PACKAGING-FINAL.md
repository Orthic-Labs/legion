# Legion packaging and distribution, agreed scope (14 December)

## How to use this

Append this as a new section of `docs/plans/2026-12-14-engineering-first/ENGINEERING-FIRST.md`, after the Cognition V1 section. Number the items from the live head; they are P1 to P12 here. Three reviews agree on this design. No further architecture review is needed. Only P1 to P3 block Cognition V1 qualification. The rest runs in the Go migration lane (row W of `docs/architecture/GO-MIGRATION.md`) and must not delay Audit and Gate.

Build on the Go code that already exists: `internal/xtask/assemble.go`, `internal/host/hostreg_spec.go`, `internal/legioncli/setup_hosts.go`, `internal/install`. Do not write a second installer.

## The design in one paragraph

One release identity binds the runtime, the hooks, the skills and every harness manifest. The assembler produces one install tree: `<install root>/current/` with `bin/`, `share/legion/` and `plugin/`. There are two ways in. The native installer puts that tree on the machine and registers each harness against a local marketplace at `current`. A public marketplace entry offers the same generated `plugin/` folder for people who start from a harness. An update stages a new tree, swaps `current`, and refreshes only the harnesses that keep their own copy.

## Verified at `e7a56ff`

| Fact | Where |
|---|---|
| The assembled plugin omits `release/` and `bin/`, but the launcher looks for `release/go-binaries.json`, `release/install.json` and `bin/lg-hook` under the plugin root. An installed Go hook is therefore never chosen and Python runs. | `adapters/templates/plugin-payload.json`, `core/hooks/lg-hook` |
| The plugin gets only the ten command skills. The 45 library skills go to `share/legion/assets/skills`. | same file, `assembleFlattenLibrary` |
| Refresh for Claude Code, Codex and Antigravity is uninstall then reinstall, because the version string does not change. | `internal/host/hostreg_spec.go:117-119, 191-193` |
| No workflow builds Go. `package.json` release scripts still call the Rust `xtask`. | `.github/workflows/`, `package.json:65-89` |
| The only release channel is a Windows PowerShell bootstrap, status `blocked`. No macOS or Linux installer. | `packaging/channels.json` |
| `release/distribution-contract.json` says the native release excludes the plugin, hooks and skills. The assembler includes them. | both files |
| No root `plugin.json`. v0.3.22 had one. | repository root; `v0.3.22:engine/assets/legion-plugin/plugin.json` |
| SQLite is `modernc.org/sqlite` (pure Go), so static Linux builds with `CGO_ENABLED=0` are possible. | `go.mod:5` |
| Claude Code hooks are registered as `sh` plus arguments with no shell. Claude Code's docs say this form needs a real executable on `PATH` on Windows. | `hooks/hooks.json` |
| The 45 library skills are already tracked in this public repository. | `skill-library/` |

## Blocks Cognition V1 qualification

**P1. The installed plugin runs the installed Go hook.** The launcher finds the runtime in this order: `LEGION_HOME` if set, then `current/bin` relative to the plugin when it is loaded in place, then the fixed install root for the operating system. This must work when a harness has copied the plugin into its own cache.

**P2. No silent Python in a Go install.** When an install record exists and the Go hook is missing or will not start, the launcher reports it (the D3 notice) and does not fall back to `run.py`. Python stays only for a development checkout with no install record.

**P3. Version handshake.** The plugin carries the release identity it was assembled with. At session start the hook compares it with the runtime's identity and reports a mismatch in one line. Qualification records the hook program path and version each harness actually ran.

## Go migration lane

**P4. One version source.** `release/version.json` is the only hand-edited version. The assembler writes it into every manifest and marketplace entry. Every release changes the string, so harnesses see an update without a reinstall. CI fails if any manifest disagrees.

**P5. Complete, standard plugin folder.** The generated `plugin/` contains:
- a root `plugin.json` with `$schema` `https://agent-plugins.org/schemas/1.0.0/plugin.schema.json`, and Codex settings under `extensions.com.openai`;
- `skills/` holding the ten commands and the 45 library skills, generated from the canonical library, with a build check for name collisions;
- `.claude-plugin/plugin.json`, because Claude Code reads only that;
- the other harness manifests only where that harness still needs them;
- no MCP server and no top-level `bin/` (claude.ai and Cowork refuse a plugin that has one).

Validate the generated skills against the Agent Skills specification. Keep Legion's structured metadata in the source and project only what the specification allows. Measure the always-on context cost with 55 skills and report it against the existing budget; do not trim silently. Do not adopt the Agent Plugins 1.1 hooks draft until it is published.

**P6. Host registration uses native updates.** Keep the local marketplace at `current`. Claude Code's docs say a plugin from a local-path marketplace loads in place and is not pinned by `version`; confirm this on the Mac and the Dell, and if true, a swap of `current` needs no Claude Code command at all. For harnesses that copy (Codex, Antigravity), use their upgrade command with the bumped version. Keep uninstall then reinstall only inside `legion setup repair`. Retire the cache-patching `refresh-hosts` in the Python `bin/lg-install`. Nothing writes into a harness's plugin cache.

**P7. Bare `lg-*` commands.** With no plugin `bin/`, `legion setup install` puts `current/bin` on `PATH` (the existing `path` step). Do not wait for the single-binary consolidation; ship the `bin/` directory as it is.

**P8. Windows hook registration.** The Windows plugin must not depend on `sh` being on `PATH`. Generate a registration that Claude Code can start directly, and prove it on the Dell.

**P9. Build and release pipeline.** CI builds Go for macOS arm64, Windows x64, Linux amd64 and Linux arm64 (Linux static, `CGO_ENABLED=0`), runs the assembler, and produces one archive per platform with checksums, the signed manifest, SBOM and provenance through RightKit Release. Remove the Rust release scripts and the `rust-hybrid` profile. Rewrite `release/distribution-contract.json`, `release/publication-policy.json`, `packaging/channels.json`, `packaging/README.md`, `README.md`, `docs/legion-1.0/MIGRATION.md` and row 31 of `CAPABILITIES.md` to describe this design. "The repository root is the plugin" ends; a development checkout is tested by assembling and loading the output.

**P10. One-command install.** `install.sh` for macOS and Linux and `install.ps1` for Windows. Each downloads the platform archive, verifies it, installs under the user's home with no `sudo`, swaps `current`, and runs `legion setup install` for every detected harness. Both support `--non-interactive`, a pinned `LEGION_VERSION`, and `GITHUB_TOKEN` for private downloads. Harness trust prompts for hooks are shown, never bypassed.

**P11. Update, status, rollback.** `legion update` stages and verifies the new tree, swaps `current`, refreshes hosts per P6 and reads back what each harness loaded; on failure it restores the previous tree. A running session keeps the version it started with; the new one applies at the next session. `legion setup status` shows the available, installed and loaded version per harness. A hook never waits on the network: a background check at most once in 24 hours writes a cached result, and session start prints one line from that cache. Automatic apply is opt-in. Stable is the default channel; a development channel and exact pins are supported.

**P12. Public marketplace door.** A generated branch holds only the `plugin/` folder, and the marketplace file on `main` points at it by ref. A plugin installed this way with no runtime prints the one-line install command at session start and does nothing else. It never downloads an executable from a hook.

## Qualification

Three journeys, each on the Mac, the Dell and a clean Linux container with no toolchains: fresh install, upgrade from the previous release, and a failed upgrade that rolls back. Each journey starts a real harness session, fires a Cognition hook, and records the version and hook program path that harness reports.

## Not in scope

- Membrane ownership transfer. Keep the public name `legion` and the install root unchanged so the later move needs no reinstall.
- Selective skill packs. Deferred to Membrane.
- Vendor directory submissions. After the first public release. Codex's directory does not accept hooks.
- Homebrew, npm, winget. Not now.

## Needs the owner before publishing

Build and qualify everything locally and privately first. Do not publish a public release, the installer URLs or the plugin branch until the owner rules on these:

1. Unblock the public release channel once the three journeys pass. Recommended: yes.
2. Ship the 45 library skills in the public plugin. Recommended: yes; their source is already in this public repository.
3. Host the public plugin as a generated branch of `Orthic-Labs/legion`. Recommended over a second repository.
