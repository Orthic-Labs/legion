# Distribution

No release is published yet and there is no plugin branch. The release run is in place: a version tag
makes CI sign the macOS and Windows programs, package the four archives and create the GitHub release
with the two installers. The owner pushes that tag; nothing else publishes (engineering-first plan,
sections 14 and 24). The machine-readable state is `release/distribution-contract.json`,
`release/publication-policy.json` and `packaging/channels.json`.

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
The same source and Go toolchain give the same archive bytes. A local build is not signed.
`--signed os/arch=DIR,...` packages already built and signed programs in place of a build, and
`release-archives.json` records which archives are signed. The signed manifest, the SBOM and provenance
come from RightKit Release, which is not part of this repository.

CI builds the four archives on every push and uploads none of them (`.github/workflows/go.yml`, job
`archives`). It then installs the Linux archive in a container with no toolchains, upgrades it, runs an
upgrade that fails and checks the rollback (`scripts/ci/release_archives.sh`), and stages the release
files without publishing them.

## Publish a release

    git tag v<version> && git push origin v<version>

The tag must be `v<version>` or `v<version>-<suffix>` for the version in `release/version.json`; a tag
with a suffix becomes a pre-release. The `legion-go` workflow then runs its checks on Linux, macOS and
Windows, signs the macOS programs with the Developer ID and has Apple notarize them, signs the Windows
programs with Microsoft Artifact Signing, packages the four archives from the signed programs and
creates the GitHub release with the archives, `SHA256SUMS`, `release-archives.json`, `install.sh` and
`install.ps1`. It publishes nothing when a check or a signature fails. The signing credentials are the
secrets and variables of the repository's `release` environment; none is in the repository. A manual
run of the workflow with `sign_rehearsal` signs and verifies and publishes nothing.

## Install

`packaging/install.sh` (macOS and Linux) and `packaging/install.ps1` (Windows, PowerShell 7 or Windows
PowerShell 5.1) install a release under the user's home with no `sudo` and no administrator rights.
With no source they download the release for this system from GitHub and check its SHA-256. Once a
release is published, the install is one command and needs no checkout and no Go:

    curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh

    iwr -useb https://github.com/Orthic-Labs/legion/releases/latest/download/install.ps1 -OutFile "$env:TEMP\legion-install.ps1"
    powershell -ExecutionPolicy Bypass -File "$env:TEMP\legion-install.ps1"

The installer a release carries installs that release; `--release TAG` (`-Release TAG`),
`LEGION_VERSION` (`1.0.1` or `v1.0.1`) or `LEGION_RELEASE` picks another, in that order. A pre-release
is not `latest`: use `…/releases/download/<tag>/install.sh`. With `GITHUB_TOKEN` set, the installers and
`legion update` read a release that is not public through the GitHub API; the token is sent to
`api.github.com` only, never to the host that stores the files. They also install from a local archive
(the SHA-256 is required) or from a checkout (needs Go):

    sh packaging/install.sh --archive legion-<version>-linux-x86_64.tar.gz --non-interactive
    sh packaging/install.sh --from-source . --non-interactive
    powershell -ExecutionPolicy Bypass -File packaging\install.ps1 -Archive legion-<version>-windows-x86_64.zip -NonInteractive
    powershell -ExecutionPolicy Bypass -File packaging\install.ps1 -FromSource . -NonInteractive

Each runs the tree's own `legion update`, which verifies the tree, stages it, swaps `current`, puts the
commands on `PATH`, registers each detected harness and reads back what it loaded. When any step fails
it restores the previous release. A harness's trust prompt for hooks is shown, never bypassed.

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
builds what is in the checkout.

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
shows it as `availableRelease`. Nothing checks by itself, and no hook reads the network.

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
