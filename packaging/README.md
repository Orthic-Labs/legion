# Distribution

The owner opened the public release channel on 15 December 2026. A version tag makes CI sign the macOS
and Windows programs, package the four archives, and then publish through RightKit's direct-release:
`right-release direct-release finalize`, configured by `right-release.config.mjs`, writes the release
manifest (signed on Windows), the SBOM and provenance of each archive and the two installers, and the run
creates the GitHub release; nothing else publishes (engineering-first plan, sections 14 and 24). The tag
is exactly `v<version>` for the version in `release/version.json`. There is no plugin branch yet. The
machine-readable state is `release/distribution-contract.json`, `release/publication-policy.json` and
`packaging/channels.json`.

## What a release is

One tree per platform, the same one a harness loads and the commands run from:

| Folder | Holds |
|---|---|
| `bin/` | The Go commands: `legion` and the `lg-*` tools |
| `share/legion/` | The runtime identity (`release.json`) and the assets the commands read |
| `plugin/` | The generated plugin: every harness manifest, the hooks, the ten agent commands and the 45 library skills. No MCP server and no top-level `bin/` |

`release/version.json` is the only hand-edited version; the assembler writes it into every manifest.

## Build the archives

    go run ./cmd/xtask package-release --out <folder>
    go run ./cmd/xtask package-release --check --out <folder>

This cross-builds with `CGO_ENABLED=0` for macOS arm64, Windows x64, Linux x64 and Linux arm64,
assembles each tree and writes one archive per platform (`.tar.gz`, `.zip` for Windows), a
`<archive>.sha256` beside each, `SHA256SUMS` and `release-archives.json`. It runs on Linux or macOS.
`--compact` writes each archive as a `.tar.xz` made with the `xz` program instead, about a quarter of
the size, and nothing else. Releases from 1.0.5 on are built this way, and those `.tar.xz` archives with
`release-archives.json` are what an installed `legion update` downloads; every release keeps publishing
them with the same names and layout. `legion update` reads xz itself from 1.0.4 on; older updaters read
only `.tar.gz` and `.zip`, so they update to 1.0.4 first (`legion update --release v1.0.4 --confirm`).
`legion update --confirm` shows a one-line download progress when its error stream is a terminal. The
generated installers use their own `.tar.gz` (`.zip` on Windows) archives and need no xz.
Claude Code reads the plugin in place from `current`, so every Claude Code profile registered once
loads a new release at its next session with no command; `legion setup status` reports the version it
loads. `legion update` also brings each remembered profile's own record up to date
(`claude-profiles.json` in the install root). Muse reads Claude Code's plugin store and is never sent
Claude Code's commands.
The same source and Go toolchain give the same archive bytes. A local build is not signed.
`--signed os/arch=DIR,...` packages already built and signed programs in place of a build, and
`release-archives.json` records which archives are signed. An archive counts as signed only when every
program in it carries a signature made with an issued certificate, read from the program itself. A
macOS program signed with no identity is recorded as `ad-hoc`, and a macOS or Windows program whose
certificate signed itself as `self-signed`; neither counts.

### The release build

Every build also writes the release's records beside the archives:

| File | Holds |
|---|---|
| `legion-<version>.manifest.json` | Every archive, `SHA256SUMS`, the SBOM, the provenance and the notices with their SHA-256; the signature read from each macOS and Windows program; Apple's notarization answer (`--notarization os/arch=FILE`); the qualification reports (`--qualification FILE,...`) |
| `legion-<version>.cdx.json` | The SBOM, CycloneDX 1.6: the four archives, the Go standard library and every Go module compiled into the programs, read from the programs |
| `legion-<version>.intoto.jsonl` | The provenance, an in-toto statement with a SLSA v1 predicate on one line: the archives and their SHA-256, the source commit, the Go toolchain, the targets and who built it |
| `legion-<version>.NOTICES.txt` | The licence text of the Go standard library and of each of those modules |

The parameters of the build are the version in `release/version.json`, the targets, `SOURCE_DATE_EPOCH`
(the time written into the archives; 1980-01-01 when unset) and the targets whose programs were signed
before packaging. The build is `CGO_ENABLED=0` for every target. The same inputs give the same bytes
in all four records.

`package-release --check` also checks every file the manifest lists against its SHA-256.

    go run ./cmd/xtask verify-release --manifest <folder>/legion-<version>.manifest.json

says whether the folder is a release: it exits 1 for a build whose programs are not signed, whose macOS
programs Apple has not accepted, or that carries no qualification report.

This manifest is checked in the release run by `verify-release` and is not signed or published. The
signed manifest of a release is the direct-release one, `release-manifest.json` with its Windows catalog
`release-manifest.cat`, made with Microsoft Artifact Signing in the release run only. On Windows,
`Test-FileCatalog -Path release-manifest.json -CatalogFilePath release-manifest.cat` says whether the
manifest is the one that was signed, and `Get-AuthenticodeSignature release-manifest.cat` shows who
signed it. The release also carries `checksums.json` and, for each of the four direct-release archives,
`sbom-<target>.cdx.json` and `provenance-<target>.intoto.jsonl`; the signed manifest holds their SHA-256.
The SBOM, provenance and notices above are published beside the `.tar.xz` archives they describe.

### A build outside CI

A build on a person's machine names this section as its builder in the provenance and carries no run
address. A build in the `legion-go` workflow names the workflow file and ref, and the address of the
run.

CI starts only by hand: no push, pull request, merge or tag starts the `legion-go` workflow
(`.github/workflows/go.yml`). A run with no inputs runs the Linux checks. A run with `full` also builds
the four archives, uploads none of them, installs the Linux archive in a container with no toolchains,
upgrades it, runs an upgrade that fails and checks the rollback (`scripts/ci/release_archives.sh`), and
runs the macOS and Windows tests.

## Publish a release

    gh workflow run go.yml --ref <branch> -f release_tag=v<version>

The tag must be exactly `v<version>` for the version in `release/version.json`, because the manifest
that direct-release writes points at `releases/download/v<version>/`. The run makes the tag at the
commit it built, and refuses a tag that exists. Push nothing to the branch while it runs. The
`legion-go` workflow runs its checks on Linux, macOS and Windows, signs the macOS programs with the
Developer ID and has Apple notarize them, signs the Windows programs with Microsoft Artifact Signing,
and refuses to go on unless `release/publication-policy.json` and `release/distribution-contract.json`
allow it (`go run ./cmd/xtask publication-gate`); job `release` runs the gate again with `--dir` on what `finalize` wrote, which checks `release-manifest.json`, its `release-manifest.cat`, `checksums.json` and every archive, SBOM and provenance file the manifest names. Job `package` then packages the four archives from the
signed programs with the release's records, checks that they verify and reads each archive back into a
release tree. Job `release`, on Windows, runs `right-release direct-release finalize` on those trees and
creates the GitHub release with: `release/version.json` may hold a SemVer pre-release such as `1.0.6-rc.1`: the release is then published at tag `v1.0.6-rc.1` with `--prerelease`. Build metadata (`+`) is refused.

- the four `.tar.xz` archives, their `.sha256` files, `SHA256SUMS` and `release-archives.json`, which
  installed releases read with `legion update`;
- the four direct-release archives (`.tar.gz`, `.zip` for Windows), `release-manifest.json` and its
  signature `release-manifest.cat`, `checksums.json`, an SBOM and a provenance statement for each
  archive, and the generated `install.sh` and `install.ps1`;
- the xtask SBOM, provenance, notices, Apple's notarization answer and the qualification reports.

It publishes nothing when a check or a signature fails. The signing credentials are the secrets and
variables of the repository's `release` environment; none is in the repository. A manual run of the
workflow with `sign_rehearsal` signs and verifies and publishes nothing. The version of
`@rightkit/release` that the `release` job installs is the one pinned in `package.json`.

## Install

The installers are generated by RightKit's direct-release and published with each release as
`install.sh` (macOS and Linux) and `install.ps1` (Windows). They install under the user's home with no
`sudo` and no administrator rights. Once a release is published, the install is one command and needs
no checkout and no Go:

    curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh

    iwr -useb https://github.com/Orthic-Labs/legion/releases/latest/download/install.ps1 -OutFile "$env:TEMP\legion-install.ps1"
    powershell -ExecutionPolicy Bypass -File "$env:TEMP\legion-install.ps1"

`…/releases/download/<tag>/install.sh` installs that release. The options of `install.sh` are `--version X.Y.Z`, `--root DIR`, `--non-interactive`, `--allow-downgrade`, `--no-post-swap` (install the files and register no harness) and `--manifest-sha256 HEX` (insist on a manifest whose SHA-256 you already know). The installer reads the release manifest
over HTTPS from the official GitHub release and checks each archive's SHA-256 against it. On Windows the
manifest also carries an Authenticode catalog signature from Microsoft Artifact Signing, and the
installer checks that the program is validly signed. On macOS it checks the code signature, the
notarization and the Apple team `6KLGD3LLKF`; on Linux the checksum is the check. There is no
manifest-signing key on macOS or Linux. With `GITHUB_TOKEN` set, the installer reads a release that is
not public.

The installer unpacks the release into `<install root>/.current-next`, renames `current` to
`current.previous`, renames the new tree to `current`, and runs the new tree's
`legion update --activate --root <install root> --confirm`. That puts the commands on `PATH`,
registers each detected harness and reads back what it loaded, exactly as `legion update --from` does
after it unpacks. It then runs `legion update --status`, which must report the release, `bin/legion`
and `bin/lg-hook` (`.exe` on Windows) and a hook program that starts. When the activation or the
status fails, the installer renames the folders back and activates the release it put back. It keeps
the replaced release as `current.previous`, and it lets the activation run for up to 300 seconds
because a harness command can take minutes. A harness's trust prompt for hooks is shown, never
bypassed.

To install from a checkout, build and assemble a tree and let it install itself:

    CGO_ENABLED=0 go run ./cmd/xtask build-binaries
    go run ./cmd/xtask assemble-native-release --out <tree>
    <tree>/bin/legion update --from <tree> --confirm

### In a cloud container

`packaging/cloud-install.sh` is the one command for a cloud session's container. It builds Legion from
a checkout with Go, installs it under the home directory and registers each harness it finds:

    sh legion/packaging/cloud-install.sh

In an environment's setup script, which starts in the folder that holds the checkouts:

    if [ -d legion ]; then
      sh legion/packaging/cloud-install.sh
    else
      git clone --quiet --depth 1 https://github.com/Orthic-Labs/legion.git /tmp/legion-source && sh /tmp/legion-source/packaging/cloud-install.sh
    fi

It exits 0 when Legion cannot be installed (no Go, no clone, a failed build, a mistyped option) and
says why, so a session still starts; `--strict` exits 1 instead. `--ref REF` or `LEGION_REF` picks the
branch or tag it clones when it is run on its own; `--no-hosts` registers no harness. The full output
of a failed install is in `${TMPDIR:-/tmp}/legion-cloud-install.log`. It downloads no release: it
builds what is in the checkout and installs it with `legion update --from`.

| System | Install root |
|---|---|
| macOS | `~/Library/Application Support/Orthic Labs/Legion` |
| Windows | `%LOCALAPPDATA%\Orthic Labs\Legion` |
| Linux | `${XDG_DATA_HOME:-~/.local/share}/Orthic Labs/Legion` |

## Update, roll back, repair

    legion update --check
    legion update --confirm
    legion update --release <tag> --confirm
    legion update --from <tree> --confirm
    legion update --activate --confirm
    legion update --status
    legion update --rollback --confirm
    legion update --rollback --discard --confirm
    legion setup status
    legion setup repair --confirm

`legion update` with no source reads the newest published release, and `--release <tag>` an exact one.
Without `--confirm` it only says what it would install. With it, it downloads the archive for this
system, checks its SHA-256, installs it and keeps the release you had as `previous`; when the installed
release is already the published one it changes nothing. On Windows the installed program hands over to
the downloaded one, which prints its own report a moment later. Running the install command again does
the same.

`legion update --check` only reads the published release and records it; `legion setup status` then
shows it as `availableRelease`.

### The daily check

Once in 24 hours, the first session you start begins that same check as a separate program and goes on
without waiting for it. No hook reads the network. The session after that prints one line when a newer
release is recorded:

    legion update: release 1.0.2 is available (installed: 1.0.1). The user runs `legion update --confirm`; nothing is installed by itself.

Nothing is installed unless you ask. The settings are yours alone, in `~/.legion/config.json`; a
repository's configuration cannot set them:

    {"update": {"check": true, "auto_apply": false, "channel": "stable", "pin": "", "source": ""}}

| Key | Default | What it does |
|---|---|---|
| `update.check` | `true` | `false` starts no check. `LEGION_UPDATE_CHECK=0` does the same for one process |
| `update.auto_apply` | `false` | `true` lets the daily check install a newer version, exactly as `legion update --confirm` would. The next session says so. The version you have, published again, is announced and never installed by itself. A session that was open keeps the release it started with |
| `update.channel` | `stable` | `stable` follows the newest full release. `development` follows the newest release, pre-releases included |
| `update.pin` | none | A version such as `1.0.1`. Legion then stays on exactly that release |
| `update.source` | none | Another address to read releases from, such as a mirror: `https`, or `http` on this machine's own loopback address |

`legion update --channel development --confirm` installs from a channel once without changing the
setting, and `LEGION_VERSION=1.0.1` or `--release v1.0.1` names one release. Without a pin, the daily
check never installs an older release than the one you have. `legion setup status` shows the settings
as `updateSettings`.

The daily check reads these settings and nothing else. It ignores `LEGION_RELEASE_BASE`,
`LEGION_RELEASE_API`, `LEGION_VERSION`, `LEGION_RELEASE` and `GITHUB_TOKEN`, so a session's
environment cannot choose what it reads or have a token sent. Those variables apply only to
`legion update` and the installers run by hand. One update changes an installation at a time: a second
`legion update --confirm` says another is at work and changes nothing.

In a cloud environment's setup script, once a release is published, the install needs no Go and no
clone, and never stops a session from starting:

    curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh -s -- --non-interactive || true

Claude Code reads the plugin in place from `current/plugin`, so a new release reaches the next session;
`legion update` also runs Claude Code's own `plugin update` so its record shows the version. Only
`legion setup repair` removes and reinstalls a registration. Legion never writes into a harness's
plugin cache (contract C10, amendment of 15 December 2026).

Two earlier releases are kept beside `current`: `previous` and `older`. `--rollback` exchanges `current`
and `previous`. With `--discard` it deletes the release it rolls back from instead, and `older` becomes
`previous` again.

An install made by `install.sh` or `install.ps1` keeps the release it replaced as `current.previous` instead;
`legion update --rollback` uses `previous` and falls back to `current.previous` when there is no `previous`.
`legion update --activate` is what those installers run after their swap: it registers the release that is
already in `current` and moves no folder (without `--confirm` it only verifies the tree). `legion update --status`
prints JSON about `current` and changes nothing; the installers use it as their health check.

## The public plugin door (built, not published)

The second way in is for someone who starts from a harness: a branch that holds the `plugin/` folder
alone, and a marketplace file on `main` that points at it by ref. Neither exists. Publishing them waits
for the owner's rulings, and the publication policy refuses the `plugin-branch` channel.

What is built is the generator and the plugin's behaviour:

    go run ./cmd/xtask plugin-branch --tree <release tree> --out <dir>
    go run ./cmd/xtask plugin-branch --check --out <dir>

It writes three things into `<dir>` and nothing anywhere else: `branch/` (the plugin folder, with no
`bin`, no `share` and no compiled program), `marketplace.json` (the repository's marketplace file with
the plugin's source set to `{"source": "github", "repo": "Orthic-Labs/legion", "ref": "plugin"}`) and
`plugin-branch.json` (the release, the ref and a digest of the folder). It creates no branch and pushes
nothing. It takes a macOS or Linux tree: a Windows tree registers its hooks through `cmd`, and one
branch serves every system.

A plugin installed this way on a machine with no Legion prints one line at session start and does
nothing else on any event. It never downloads a program:

    [legion] The Legion plugin is loaded, but Legion itself is not installed on this machine, so no Legion hook checks anything in this session. To install it, the user runs: curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh

On Windows the line names `install.ps1`. Once Legion is installed, the same plugin's hooks run the
installed programs. Known limit: on Windows the branch's hooks start through `sh`, which is on PATH
only where Git for Windows put it there; the native installer registers the Windows form and has no
such need.

## Qualify a machine

One command runs a machine's installed qualification and writes the report:

    go run ./cmd/xtask qualify-machine --install --report legion-qualification.md

It builds the checkout, runs `lg-doctor qualify` on the build, installs it as the machine's release
(the release that was installed stays as `previous`), runs `lg-doctor qualify` again from the install,
starts one live Claude Code session that runs a failing command and reads back which hook program
answered, checks that Claude Code did not cut the skill listing, installs a second build with the next
version number over the open session and checks that the session stays on its release, then rolls back
and deletes the second build. Every check is reported as pass, fail or not-run; it exits 1 when one
fails. The report ends with the cases only a person in a live session can run.

Without `--install` it does all of that under a scratch home in `--work` and leaves the machine's
install and its Claude Code configuration alone. CI runs it that way on Linux, macOS and Windows. It
needs Go and git; the live checks need `claude` on `PATH` and a sign-in, and the second build needs
Python.
