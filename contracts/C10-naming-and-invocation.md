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

## Amendment of 15 December 2026: the installed release

Approved by the owner on 15 December 2026 with the packaging scope (plan items E14-50, E14-53 and E14-54). Applied in plan items E14-68 to E14-70.

- 15P-1 (amends the `lg-install path` sentence above and C10-R03). In an installed release the tools are native programs in `<install root>/current/bin`, and the plugin has no `bin/`. `lg-install path` writes one launcher for `legion` and one for each `lg-*` program into `~/.local/bin` (or `--dir`): a `sh` script that runs the installed program, or a `.cmd` on Windows. It copies no program and makes no link. `legion-dev` and `xtask` get no launcher. Before this amendment `legion` got none, so `legion update` and `legion setup` could not be run by name.
- 15P-2. `legion update --from <tree>` installs or upgrades. Without `--confirm` it only verifies and prints the plan. It verifies that the tree's programs and plugin carry the same release identity and that its hook program starts on this machine; a tree that fails either is refused and nothing changes. With `--confirm` it copies the tree to `<install root>/staged`, renames `current` to `previous` and `staged` to `current`, then activates: the hook program must report `match`, `lg-install path` must succeed, and `legion setup install --confirm` (or `refresh` on an upgrade) must succeed. If activation fails it renames `previous` back to `current`, runs that release's `legion setup refresh --confirm`, exits 1 and says so; the release that was `previous` before the attempt is `previous` again. `legion update --rollback --confirm` exchanges `current` and `previous`. The install root is `--root`, else `LEGION_HOME`, else the fixed root of C04 item 15P-1. `--no-hosts` and `--no-path` skip those steps. Every step is in the JSON it prints.
- 15P-3. `packaging/install.sh` is the macOS and Linux entry. `--archive FILE` checks the SHA-256 (`--sha256`, or `FILE.sha256`) and refuses a missing or wrong one; `--from-source DIR` builds the tree with `xtask build-binaries` and `assemble-native-release`. It then runs that tree's `legion update`, first as a plan and, after a yes on the terminal or with `--non-interactive`, with `--confirm`. It uses no `sudo`, writes only under the user's home, and answers no harness trust prompt. It downloads nothing: no release is published, and with neither option it says so and exits 2.
- 15P-4. Not covered. A session that is running when `current` is swapped runs the new hook program at its next event; "a running session keeps the version it started with" (E14-54) needs a versioned tree and is not built. There is no network check for a newer release, no `install.ps1`, no download, no signature check beyond the SHA-256, and no archive builder: the release pipeline (E14-52) owns those. On Windows a running program cannot be renamed, so `legion update` there must be run from the new tree; it has not been run on Windows or macOS.
- 15P-5 (E14-53; replaces "no `install.ps1`" in 15P-4). `packaging/install.ps1` is the Windows entry, with the same two sources as `install.sh`: `-Archive FILE` (a `.zip`; SHA-256 from `-Sha256` or `FILE.sha256`, a missing or wrong one refused before anything is unpacked) and `-FromSource DIR`. `-Root`, `-NoHosts` and `-NonInteractive` mean what they mean there. It runs the tree's `legion update` as a plan, asks, then runs it with `--confirm`. With neither source it says no public release is published and exits 2. It needs no administrator rights and downloads nothing. It runs under PowerShell 7 and Windows PowerShell 5.1; both are run on the `windows-2025` runner.
- 15P-6 (E14-48). The plugin folder. The assembler writes a root `plugin/plugin.json` (`$schema` `https://agent-plugins.org/schemas/1.0.0/plugin.schema.json`, `name`, `version`, `description`, and Codex's `skills`, `hooks` and `interface` under `extensions.com.openai`, taken from the generated Codex manifest). The plugin has no top-level `bin/` and no MCP server. Every skill in `plugin/skills` is checked and the build stops on a failure: frontmatter present; `name` equal to its directory, lowercase letters, digits and single hyphens, at most 64 characters; `description` 1 to 1,024 characters. Legion's nested `metadata.legion` is written there as the flat text map the Agent Skills specification allows (`legion-<key>: "<value>"`, a list as its items joined by a comma); the structured form stays in the source and in `share/legion/assets/skills`, which Legion reads. Two skills with one name stop the build. Before this amendment a library skill with a command's name was dropped silently and the command won.
  - `plugin/skills` holds the ten agent commands, the 45 library skills and `_shared`, which the library skills read. The budget this is held to is in C12 (amendment of 15 December 2026).
  - Stated deviation: the Claude Code frontmatter keys the skills use (`disable-model-invocation`, `allowed-tools`, `argument-hint`, `paths`, `context`, `agent`) are kept, because Claude Code needs them; the specification names only `allowed-tools` among them.
  - Not verified: the root manifest against its schema. The schema's host is not reachable from the build machine, so the file is written to the documented shape only. `claude plugin validate` passes on the assembled plugin, with and without the library skills.
- 15P-7 (C12 item 15B-5). `legion setup install`, `refresh` and `repair` raise `skillListingBudgetFraction` to 0.05 in Claude Code's user settings (`~/.claude/settings.json`, or `CLAUDE_CONFIG_DIR`) when Claude Code is detected and the value is absent or lower. The step is in the plan that setup prints before `--confirm`. It changes that one key and keeps every other key and their order; a file that is not a JSON object, a value that is not a number and a value already at or above 0.05 are left alone. What was there before is recorded in `~/.legion/claude-skill-listing.json`, and `legion setup uninstall` puts it back unless the value was changed since. Managed and project settings are never written. A failure to write is reported and does not fail the install.
- 15P-8 (E14-49). Host registration uses the harness's own update. The Claude Code marketplace stays the local path `current/plugin`.
  - `legion setup refresh`, and an install that finds a stale registration, run `claude plugin marketplace update orthic-labs` and `claude plugin update legion@orthic-labs --scope user`. Nothing is removed. `legion setup repair` alone runs uninstall then install.
  - Measured on Claude Code 2.1.347, Linux: Claude Code reads the plugin in place (`Read from: …/current/plugin`), so a swap of `current` reaches the next session with no Claude Code command. Its own record (`installed_plugins.json`) keeps the old version until `claude plugin update` runs; that command records a move in either direction ("updated from 1.0.1 to 1.0.2", and back after a rollback) and answers "already at the latest version" with exit 0 when the version did not change.
  - The probe follows from that. While the marketplace points at `current`, the registration is `current` when the plugin there is enabled, whatever Claude Code's own stored copy holds; the copy is compared only when the marketplace is somewhere else.
  - Legion writes nothing into a harness's plugin cache and removes nothing from it. The Python `bin/lg-install` loses `refresh-hosts` (it rewrote the launcher, hooks, skills and agents inside the Codex and Claude Code caches after an install) and the removal of the `orthic-shared` copy from Claude Code's cache. Claude Code keeps one directory per version there; that is its own business.
  - Not verified: Codex's and Antigravity's upgrade commands with a bumped version. Neither is installed on the build machine, so their refresh is unchanged (remove, then add). The Mac and the Dell confirm in-place loading in their own runs (plan item E14-67).
- 15P-9 (E14-52). Release archives. `xtask package-release` builds one archive per platform from one source revision: `legion-<version>-macos-aarch64.tar.gz`, `legion-<version>-windows-x86_64.zip`, `legion-<version>-linux-x86_64.tar.gz` and `legion-<version>-linux-aarch64.tar.gz`. Each is a cross build with `CGO_ENABLED=0`, assembled by the same assembler an install from source uses, under one top folder named as the archive.
  - Beside the archives it writes `<archive>.sha256` (what `install.sh` and `install.ps1` read), `SHA256SUMS` and `release-archives.json` (version, source revision, and for each archive its platform, size, SHA-256 and the runtime and assets digests). `package-release --check` verifies a folder against all three.
  - The archives are reproducible: entries are sorted, carry one fixed time (`SOURCE_DATE_EPOCH`, or 1 January 1980) and modes 0755 or 0644, so the same source and Go toolchain give the same bytes. A release holds regular files only; a link stops the build.
  - It runs on Linux or macOS and refuses a Windows host, whose file system does not keep the executable bit. It refuses an output folder that holds other files, and replaces an earlier release there only with `--force`.
  - The archives are not signed and `release-archives.json` says so (`"signed": false`). The signed manifest, the SBOM and provenance are RightKit Release's and are not produced here.
  - CI builds the four archives on every push and uploads none: the repository is public, so an uploaded artifact would be a public download (`release/publication-policy.json`). It then runs `scripts/ci/archive_journey.sh` in an `ubuntu:24.04` container that has no toolchain, as a user without root: a wrong checksum is refused, a fresh install, `lg-doctor qualify`, an upgrade, an upgrade whose installer fails and is rolled back, and a rollback on request.
  - `release/distribution-contract.json`, `release/publication-policy.json` and `packaging/channels.json` (schema 3) describe this design and keep every public channel blocked. The repository root is no longer described as the plugin.
  - Not done here: the generated workflows and the release chain they call (`.rightgit.json` profile `rust-hybrid`, `right-release.config.mjs`, `release/obligations.json`, and the package scripts `legion:check`, `ci:unsigned-candidate`, `release:admission`, `release:finalize-*`, `release:qualify-installed`, `release:publish-qualified` and `windows:*`). They build a Rust engine this repository no longer has, the workflows are disabled, and their replacement is a Go profile in RightKit, which is not in this repository.
- 15P-10 (E14-54, what is in place and what waits). In place: `legion update` verifies, stages, swaps `current`, refreshes each harness, reads back and restores on a failure (15P-1 to 15P-4, 15P-8); a running session keeps the release it started with (C04 item 15P-12); `legion setup status` gives, for each harness, the installed release (`sourceVersion`) and the version the harness has registered (`installedVersion`), and `lg-doctor qualify --read` gives the release each session's hooks ran.
  - Waits for a public release channel, which the owner has not opened: the available version in `legion setup status`, the check at most once in 24 hours with its cached result and the one line at session start, automatic apply (opt-in), and the stable and development channels with exact pins. There is nothing to compare with or download until then, so none of it is built; a hook reads no network today.
- 15P-11 (the install in a cloud container). `packaging/cloud-install.sh` is the one command for a cloud session's container and for an environment's setup script.
  - It uses the source-checkout route and nothing else: the checkout it is in, or a clone of the repository at `--ref` (default `main`), built with Go and installed by `packaging/install.sh --from-source <checkout> --non-interactive`. It downloads no release and is no installer URL.
  - It never stops a session from starting: with no Go, no clone, a failed build or a mistyped option it says what is missing and exits 0. `--strict` exits 1 instead, for CI.
  - It answers no harness prompt. A harness that is not on `PATH` when it runs is not registered, and the script says so with the command that registers it later.
- 15P-12 (two earlier releases are kept; a rollback can discard). Amends 15P-2.
  - A successful `legion update` keeps `previous` and `older`. Before this it deleted `older`, so the `older` slot that C04 item 15P-12 reads never existed after an upgrade. A session that is two upgrades behind is now kept on its release.
  - `legion update --rollback --discard --confirm` makes `previous` current, deletes the release it rolled back from, and makes `older` the new `previous`. `--discard` without `--rollback` is a usage error, exit 2.
  - A failed upgrade restores `current` and `previous` as before; the release that was `older` before the attempt is not restored.
- 15P-13 (one command qualifies a machine). `go run ./cmd/xtask qualify-machine` runs the installed qualification of E14-67 steps 1 to 3 with E14-78 and E14-87, and prints one report (`legion-machine-qualification`, schema 1) with each check as `pass`, `fail` or `not-run`. It exits 1 when a check fails.
  - With `--install` it installs the build as the machine's release through `legion update`; the release that was installed stays as `previous`. It installs a second build with the next version number to test a running session, then removes it with `--rollback --discard` and checks that `current` and `previous` are what they were.
  - Without `--install` every program it starts gets a scratch home (`HOME`, `USERPROFILE`, and on Windows `LOCALAPPDATA` and `APPDATA`), with `LEGION_HOME`, `CLAUDE_CONFIG_DIR` and the XDG folders unset, so the machine's install and harness configuration are not touched.
  - It answers no harness prompt and sends nothing but the two Claude Code turns it starts. A check whose precondition is missing (no `claude`, no sign-in, no Python) is `not-run` with the reason, never `pass`.
  - The cases a person runs in a live session are listed in the report and stay that person's to record.
- 15P-14 (the installers download a release; amends 15P-3, 15P-5 and "no download" in 15P-4). With no `--archive` and no `--from-source`, `install.sh` and `install.ps1` download a release and install it.
  - The release is `--release TAG` (`-Release TAG`), else `LEGION_RELEASE`, else the default the script carries: `latest` in the repository, the release's own tag in the copy a release carries. The address is `https://github.com/Orthic-Labs/legion/releases/latest/download` or `…/releases/download/<tag>`; `LEGION_RELEASE_BASE` replaces the part before `/latest` or `/download` and exists for tests.
  - It reads `SHA256SUMS` first, takes the one archive for this system (`macos-aarch64`, `linux-x86_64`, `linux-aarch64`, `windows-x86_64`), downloads it and checks its SHA-256 before anything is unpacked. A release that cannot be read, a system with no archive or a wrong checksum stops the install and leaves nothing behind. `--release` with `--archive` or `--from-source` is a usage error, exit 2.
  - Only a person runs an installer. A hook downloads nothing (C04, E14-55).
- 15P-15 (signed programs; amends "The archives are not signed" in 15P-9). `xtask package-release --signed os/arch=DIR,…` packages the programs in `DIR` in place of a build for that platform; `build-binaries --static` builds them with `CGO_ENABLED=0`, as the archives' own build does. The programs are signed between the build and the assembly, because the release identity holds the digest of the programs.
  - `release-archives.json` marks each archive made from such a folder `"signed": true`, and the release `"signed": true` only when the macOS and the Windows archives both are. A `--signed` entry for a platform that is not built, or an empty folder, is refused.
  - macOS: `scripts/ci/sign_macos.sh` signs each program with the Developer ID (hardened runtime, timestamp), verifies it, and has Apple notarize them. A single program cannot carry a stapled ticket, so the check is online. Windows: each `.exe` is signed with Microsoft Artifact Signing and verified with `signtool verify /pa`. The Linux archives are not signed.
  - `package-release` checks nothing about a signature; the signing jobs do. The signed release manifest, the SBOM and provenance are still RightKit Release's and are not produced here.
- 15P-16 (the release run; amends "CI builds the four archives on every push and uploads none" in 15P-9 for a tag). The `legion-go` workflow publishes on a tag `v<version>` or `v<version>-<suffix>`, where `<version>` is the one in `release/version.json`, and on nothing else.
  - Jobs `sign-macos` and `sign-windows` run in the repository's `release` environment and read its secrets and variables; no credential is in the repository. Job `release` needs `go`, `archives`, `systems` and both signing jobs to pass, packages the four archives with the signed programs, checks them, and runs `scripts/ci/publish_release.sh <tag> <archives> <stage> --publish`.
  - `publish_release.sh` verifies the archives against `SHA256SUMS`, copies the four archives, their `.sha256` files, `SHA256SUMS` and `release-archives.json`, and adds `install.sh` and `install.ps1` with the tag as their default release. With `--publish` it refuses a release that is not signed and then creates the GitHub release for the tag; a tag with a suffix is a pre-release. Without `--publish` it only stages, which every push runs in job `archives`.
  - The signed programs pass between the jobs as workflow artifacts kept one day, in a tag's run only. A manual run with `sign_rehearsal` signs and verifies and uploads and publishes nothing.
  - Pushing the tag is the owner's act. Until a tag is pushed there is no release, and `release/publication-policy.json` keeps every channel closed.
- 15P-17 (qualification on GitHub's machines; owner's ruling of 15 December 2026; amends "by its own run only" in plan items E14-42 item 3 and E14-67). The `systems` job on `macos-15` and `windows-2025` is the macOS and Windows qualification. A run on the owner's Mac or Dell is not required before audit and gate work or before a release.
  - `qualify-machine --install` stays as a diagnostic for one machine. The checks that need a sign-in (the skill listing budget, a session across an upgrade) are `not-run` on GitHub's machines and are proved on Linux with a sign-in (plan items E14-94 and E14-96).
  - The Windows job also runs the installed qualification with no Unix tools on `PATH`, because a fixture that used `test -f` passed on GitHub's Windows machine and failed on the owner's.
- 15P-18 (replaces "Not verified: the root manifest against its schema" in 15P-6). CI downloads the manifest's `$schema` and validates the assembled `plugin/plugin.json` against it on every push (`scripts/ci/manifest_schema.py`; only an `https://agent-plugins.org/` address is fetched). First result: pass, plan item E14-103.
- 15P-19 (the signing path is rehearsed on every push). The `systems` job signs with an identity that is thrown away, so the path is proved without the release credentials.
  - macOS: `sign_macos.sh BIN --ad-hoc` signs the static programs ad hoc with the hardened runtime and notarizes nothing. The step then packages them with `--signed`, installs that archive, verifies each installed program's signature and runs `lg-doctor qualify`.
  - Windows: `scripts/ci/sign_windows.ps1 -Bin DIR -SelfSigned` downloads the two pinned packages, checks their SHA-256 and that the signing library and `signtool` are where the release job expects, and signs with a certificate it makes and deletes. The step then assembles, installs and checks that each installed program still carries the signature, and runs `lg-doctor qualify`. The `sign-windows` job runs the same script without `-SelfSigned`.
  - A rehearsal proves the order (sign, then assemble), that an archive and an install keep a signature, and that signed programs run. It does not prove the Developer ID, notarization, the Azure sign-in or the signing profile; only a run in the `release` environment does.
- 15P-20 (`legion update` downloads a published release; amends 15P-2 and the first deferred item of 15P-10). With no `--from` and no `--rollback`, `legion update` reads the newest published release, or `--release TAG` (else `LEGION_RELEASE`), from the address of 15P-14.
  - It reads `release-archives.json` first. When the installed release has that version and source revision it says so (`"status": "current"`) and changes nothing. Without `--confirm` it prints the plan and downloads nothing more.
  - With `--confirm` it downloads the archive for this system into `<install root>/download`, checks the SHA-256 the record gives, and unpacks it. It refuses an entry outside the folder, anything that is not a regular file or a folder, and an archive whose release identity is not the one the record names. A refusal changes nothing and leaves no download behind. It then installs the tree exactly as `--from` does: verify, stage, swap, refresh, read back, restore on a failure.
  - On Windows a running program's folder cannot be renamed, so the installed program starts the downloaded release's own `legion update --from <tree> --wait-pid <its process>` and ends (`"status": "handed-off"`); the downloaded program waits for it to end, installs and prints its own report. The unpacked tree stays in `<install root>/download` until the next update.
  - `--release` goes with neither `--from` nor `--rollback`, and `--wait-pid` only with `--from`: exit 2.
  - Only this command, run by a person, reads the network. No hook does (C04, E14-55). Still waiting: the available version in `legion setup status`, the check once in 24 hours with its line at session start, automatic apply, and channels.
- 15P-21 (the available release; E14-54 in part; replaces "the available version in `legion setup status`" among the items 15P-20 leaves waiting). `legion update --check` reads the published release (`--release TAG` for an exact one), writes `<install root>/update-check.json` (`legion-update-check`, schema 1: `checkedAt`, `source`, `available`) and answers `current` or `update-available`. It installs nothing. `--check` goes with neither `--confirm`, `--from` nor `--rollback`: exit 2.
  - `legion setup status` carries `availableRelease`: `not-checked` with the command that checks, or the recorded version, revision, time and address, with `updateAvailable` when a release is installed. It reads the record only and never the network.
  - Nothing runs the check by itself. The check once in 24 hours, its line at session start, automatic apply and channels are still not built; they change what a hook does and need their own amendment of C04.

## Amendment of 15 December 2026: repairs after the owner's review

Adrian reviewed head `b24b0073` (pull request 182) on 15 December 2026. The items below correct the items they name.

- 15R-1 (corrects 15P-20 and the rollback of 15P-2; E14-53). On Windows every operation that moves the installed release is done by a program outside it. 15P-20 handed over only for a download; `legion update --rollback` and `legion update --from <tree>`, run through the installed `current\bin\legion.exe`, renamed `current` while that program was running in it, which Windows refuses.
  - A program is inside the installation when its own file, with symbolic links resolved, lies under `<install root>/current`, `previous` or `older`: the three slots an update renames.
  - `--from <tree> --confirm`, from inside: the installed program starts `<tree>/bin/legion update --from <tree> --root <root> --wait-pid <its process> --confirm` (with `--no-hosts` and `--no-path` when given), reports `"status": "handed-off"` and ends. The program of the new release waits for it to end and installs.
  - `--rollback --confirm`, from inside: there is no tree outside the installation to run, because `previous` is moved too. The installed program copies itself to `<install root>/helper/legion-<pid>`, starts the copy with `update --rollback --root <root> --wait-pid <its process> --confirm` (with `--discard` and `--no-hosts` when given), reports `handed-off` and ends. If the copy cannot be made or started the command exits 1 and nothing is changed.
  - A program started with `--wait-pid`, or one that is already outside the installation, never hands over again. `--wait-pid` goes with `--from` or `--rollback` only: exit 2 otherwise. The helper waits up to a minute for the first program and retries each rename while Windows still holds the folder.
  - `helper` is never renamed. Each confirmed update removes what is left in it except the program that is running.
  - Other systems rename a running program's folder and do not hand over.
  - Proof: the Windows run of `legion-go` installs the build, then runs `--from` an older release, `--rollback` twice, `--from` the build, `--rollback --discard` and `--from` again, each through `current\bin\legion.exe`, and reads the release identity of the runtime and of the plugin in `current` and `previous` after each. The two releases differ in `sourceRevision`. Not covered: this step runs with `--no-hosts`; the harness registration through the installed program on Windows is covered only by the existing step that runs from the build's own tree.
- 15R-2 (corrects "refresh, read back" in 15P-2 and 15P-20; E14-52). A harness's state after its command decides success, not the command's exit code.
  - `legion setup install`, `refresh` and `repair` read every harness again after the commands. A harness whose command exited 0 and that does not read back `current` makes the operation `failed`, exit 1, with a `problems` list (`claude-code: its command exited 0 and it reads back absent, not current`). Before this the status was set to `complete` from the exit codes before the states were read. A harness that was skipped (no program on `PATH`, no verified command, a shared store) is not a failure, as before.
  - `legion update` reads the same report and checks it again itself: the report must parse, its status must not be `failed`, every detected and managed harness that was not skipped must be `current`, and its recorded version, when it has one, must be the release's. Any failure is an activation failure and the update is undone (15R-3).
  - Not verified: what Codex and Antigravity read back after a real refresh. If either reads back other than `current` after its own command exits 0, an update on that machine now fails and is undone, and says which harness. That is the rule working; whether those harnesses' probes are exact is still open.
- 15R-3 (corrects the rollback report of 15P-2). An update says what state it left.
  - `rolled-back`, exit 1: the activation failed and the release that was installed before is current again and registered. This is the only case that says "the change was rolled back".
  - `recovery-failed`, exit 1: the activation failed and so did the way back. The message names the state and the next command: the failed release is still current (run `legion update --rollback --confirm`); the earlier release is in `previous` and the failed one in `failed`, with the exact rename when neither is current; or the earlier release is current again and only its registration failed (run `legion setup refresh --confirm`). Before this a failed recovery was still reported as `rolled-back`.
  - `legion update --rollback` whose registration fails stays `failed`, and the message says the swap was done and is not undone, which release is current, whether the release rolled back from is kept, and what to run.
- 15R-4 (corrects 15P-6; E14-48). Every relative reference in the delivered plugin resolves inside the plugin.
  - The assembler flattens `skill-library/library/<domain>/<skill>` to `plugin/skills/<skill>` and `library/_shared` to `plugin/skills/_shared`. A reference written for the source layout (`../../_shared/anti-slop.md`, `library/design/designer/references/typography.md`) pointed outside the delivered tree. The assembler now rewrites a reference in a delivered library skill when it does not resolve from the delivered file and does resolve from the source file; the new reference is relative to the delivered file. Sources, the library lock and the manifest are not changed.
  - The plugin gains `plugin/roster/<role>/DOCTRINE.md` for every role that has one. The agent commands `oracle`, `watchdog` and `council` read their role's doctrine by a relative reference, and it was not in the payload.
  - The assembler then checks the assembled tree and fails when a reference does not resolve: every Markdown file under `plugin/skills` and `plugin/roster`, outside code fences; link targets, and plain or quoted paths that start with `../`, that start with `./` and end in `.md`, or that have the form `library/<a>/<b>.<ext>`. A reference that leaves `plugin/` is refused even when a file is there. `assemble-native-release`, `release-archives` and `package-release` share this check.
  - Not checked, on record: a bare path with no leading `./` or `../` (`references/x.md`), which cannot be told from a path in the user's project. Two such references in the library name files that do not exist in the source (`skills/seo/references/blog-post-contract.md`, `skills/seo/references/google.md`, from `writing/specialists/blogs`); that is a defect of the library source, not of delivery, and it is not repaired here. The runtime's own copy under `share/legion/assets/skills` is not what a harness reads and is not rewritten.
