# Distribution

The owner opened the public release channel on 15 December 2026. A version tag makes CI sign the macOS
and Windows programs, package the four archives with their manifest, SBOM and provenance, sign the
manifest and create the GitHub release with the two installers; nothing else publishes (engineering-first
plan, sections 14 and 24). A tag with a suffix, such as `v1.0.1-rc.1`, is a pre-release. There is no
plugin branch yet. The machine-readable state is `release/distribution-contract.json`,
`release/publication-policy.json` and `packaging/channels.json`.

## What a release is

One tree per platform, the same one a harness loads and the commands run from:

| Folder | Holds |
|---|---|
| `bin/` | The one Go program, `legion`; every tool is a `legion` subcommand |
| `share/legion/` | The runtime identity (`release.json`) and the assets the commands read |
| `plugin/` | The generated plugin: every harness manifest, the hooks, the ten agent commands and the 46 library skills. No MCP server and no top-level `bin/` |

`release/version.json` is the only hand-edited version; the assembler writes it into every manifest.

## Build the archives

    go run ./cmd/xtask package-release --out <folder>
    go run ./cmd/xtask package-release --check --out <folder>

This cross-builds with `CGO_ENABLED=0` for macOS arm64, Windows x64, Linux x64 and Linux arm64,
assembles each tree and writes one archive per platform (`.tar.gz`, `.zip` for Windows), a
`<archive>.sha256` beside each, `SHA256SUMS` and `release-archives.json`. It runs on Linux or macOS.
`--compact` writes each archive as a `.tar.xz` made with the `xz` program instead, about a quarter of
the size, and nothing else. Releases from 1.0.5 on are built this way. The installers stop with a
message naming what to install when the machine's `tar` cannot read xz; on Windows that is the
`tar.exe` in `System32`. `legion update` reads xz itself from 1.0.4 on; older updaters read only
`.tar.gz` and `.zip`, so they update to 1.0.4 first (`legion update --release v1.0.4`).
`legion update` shows the same one-line download progress as the installers when its error
stream is a terminal.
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

The manifest's signature, `legion-<version>.manifest.cat`, is a Windows catalog of the manifest signed
with Microsoft Artifact Signing by RightKit's `right-package sign`. It is made in the release run only. On Windows,
`Test-FileCatalog -Path <manifest> -CatalogFilePath <catalog>` says whether the manifest is the one
that was signed, and `Get-AuthenticodeSignature <catalog>` shows who signed it. The SBOM and the
provenance are not signed by themselves: the signed manifest holds their SHA-256.

### A build outside CI

A build on a person's machine names this section as its builder in the provenance and carries no run
address. A build in the `legion-go` workflow names the workflow file and ref, and the address of the
run.

CI starts only by hand: no push, pull request, merge or tag starts the `legion-go` workflow
(`.github/workflows/go.yml`). A run with no inputs runs the Linux checks. A run with `full` also builds
the four archives, uploads none of them, installs the Linux archive in a container with no toolchains,
upgrades it, runs an upgrade that fails and checks the rollback (`scripts/ci/release_archives.sh`), and
runs the macOS and Windows tests.

### Sign a local build on Windows, over SSH

Windows signing lives in RightKit's `right-package` only (contract C10, 28D-1): the repository has no signing script.

Needs on the Windows machine:

- Go (`go.mod`).
- `signtool.exe` and `Azure.CodeSigning.Dlib.dll`: under `%LOCALAPPDATA%\AzureArtifactSigningTools`, or named by
  `AZURE_SIGNTOOL_PATH` and `AZURE_CODESIGN_DLIB_PATH`.
- The signing account, set for the user: `AZURE_CLIENT_ID`, `AZURE_TENANT_ID`, `AZURE_CLIENT_CERTIFICATE_PATH`,
  `AZURE_ARTIFACT_SIGNING_ENDPOINT`, `AZURE_ARTIFACT_SIGNING_ACCOUNT` and `AZURE_ARTIFACT_SIGNING_PROFILE`. The service
  account signs with its certificate, so nobody needs to be signed in at the desktop.

The commands, in PowerShell over SSH, from a clean checkout of the commit being released:

    go run ./cmd/xtask build-binaries --static --release --goos windows --goarch amd64 --out dist\local-sign\bin
    go run github.com/bogusyogi/rightkit/r2-upload/cmd/right-package@3d254714dec9f3710fdc3a72bffc50d3fc969de2 sign dist\local-sign\bin\legion.exe
    go run ./cmd/xtask signature-status --goos windows dist\local-sign\bin\legion.exe

It signs one file a call, checks it with `signtool verify /pa /v`, and fails unless the signer is `Damned Ventures LLC` and
a timestamp is present. `signature-status` must read the program as `signed`. `package-release` runs on Linux or macOS, so
copy `dist\local-sign\bin` to that machine and package with `--signed windows/amd64=<folder>`, as the release run does.

## Publish a release

A release is built, signed and published from the Mac, with the Dell signing the Windows program over
`ssh win`, when both machines are free. When the gate on either machine is busy, or its tests fail on
timing under load, do not wait and do not rerun it (Adrian, 30 December 2026, L18): start a cloud chat
from the Legion chat, have it build and test the commit there, and then sign and publish through CI, by
"Release in CI". The cloud chat is the build; the `legion-go` workflow is only the signing and publishing.

Read `docs/rules/release-signing.md` in the workspace first. It names where the signing sign-ins live and
what to do when one looks missing.

### Local release (the default)

Before starting: `release/version.json` holds the new version, `docs/CHANGELOG.md` has its entry, the
commit is on `main` at `origin/main` with a clean tree, and `gate build . --workspace root` passes for
it, on the Mac and on the Dell. The gate reuses the pass of a package nothing changed in, so also run every test
once on each: `go test -count=1 ./cmd/... ./internal/...`. The gate stores `bin/xtask` for that commit; `gate stored . --to build` prints its folder. Below,
`xtask` is that program, `$R` is a new empty folder under `/Volumes/D/scratch`, and `$V` is the version.
Run every step from a clean worktree of the commit (`git worktree add --detach $R/src <commit>`), never
from the primary checkout: the assembler reads the working tree, and a stale untracked folder under
`skills/` stops it with "skill name collision".

| Step | Where | Command |
|---|---|---|
| 1. Build the two programs that are signed | Mac | `xtask build-binaries --static --release --goos darwin --goarch arm64 --out $R/darwin/bin`, then the same with `--goos windows --goarch amd64 --out $R/windows/bin` |
| 2. Sign and notarize the macOS program | Mac | `sh scripts/ci/sign_macos.sh $R/darwin/bin` |
| 3. Sign the Windows program | Dell | Copy `legion.exe` to `D:\scratch\rel-$V\bin` with `scp`, run `right-package sign legion.exe` over `ssh win`, and copy the signed file back to `$R/windows-signed/bin`. `xtask signature-status --goos windows` must read it as `signed` |
| 4. Qualify the Mac | Mac | `xtask qualify-machine --work $R/qm --report $R/qualification/macos-15.md --wait 3m` |
| 5. Package | Mac | `xtask package-release --out $R/release --signed "darwin/arm64=$R/darwin/bin,windows/amd64=$R/windows-signed/bin" --notarization "darwin/arm64=$R/darwin/notarization.json" --qualification $R/qualification/macos-15.md --compact`, then `xtask package-release --check --out $R/release` |
| 6. Sign the manifest | Dell | Make `legion-$V.manifest.cat` from `legion-$V.manifest.json` with `New-FileCatalog -CatalogVersion 2.0`, sign the catalog with `right-package sign`, and copy it back beside the manifest |
| 7. Verify | Mac | `xtask verify-release --manifest $R/release/legion-$V.manifest.json` exits 0 |
| 8. Stage | Mac | `sh scripts/ci/publish_release.sh v$V $R/release $R/stage` lists what would be published and publishes nothing |
| 9. Try the staged release | Mac | Copy `$R/stage` to `$R/smoke-site/download/v$V`, serve `$R/smoke-site` with `python3 -m http.server 8733 --bind 127.0.0.1`, then `mkdir -p $R/smoke-mac/home` and `HOME=$R/smoke-mac/home LEGION_RELEASE_BASE=http://127.0.0.1:8733 sh $R/stage/install.sh --root $R/smoke-mac/root --no-hosts --non-interactive`. `spctl -a -vv -t install` on the installed `legion` must answer "Notarized Developer ID". The scratch `HOME` matters: without it the installer points the real `~/.local/bin/legion` at the scratch copy |
| 10. Publish | Mac | `LEGION_RELEASE_TARGET=<full commit id> sh scripts/ci/publish_release.sh v$V $R/release $R/stage --publish` |

Step 2 reads four variables. `APPLE_DEVELOPER_ID` is the name of the Developer ID Application identity
in the login keychain (team `6KLGD3LLKF`). `APPLE_API_KEY` is the id of the notarization key and
`APPLE_API_KEY_PATH` its `.p8` file under `~/.apple-keys`; `docs/rules/release-signing.md` names both.
`APPLE_API_ISSUER` is already exported in the Mac's shell. Never print the issuer or the key file. The
script writes Apple's answer to `$R/darwin/notarization.json`.

Steps 3 and 6 run
`go run github.com/bogusyogi/rightkit/r2-upload/cmd/right-package@3d254714dec9f3710fdc3a72bffc50d3fc969de2 sign FILE`
in an SSH session on the Dell. It needs no Node and no desktop session.

When the Mac is driven over SSH from the Dell, two steps need a detour, because the Mac's login keychain
stays locked in a remote session. Both ran this way for 1.0.36; `rel-1.0.36` in each machine's scratch
folder holds the scripts and logs.

- **Step 2.** The keychain will not sign, so `codesign` has to reach RightKit's signing agent. Put a
  `codesign` script first on `PATH` that runs
  `exec /opt/homebrew/bin/node /Volumes/D/claude/rustright/node_modules/@rightkit/release/codesign-shim.mjs "$@"`.
  The agent refuses a file under `/Volumes/D/scratch` with `MAC_SIGNING_AGENT_PATH_DENIED`, so copy
  `legion` to `$(mktemp -d /private/tmp/legion-sign.XXXXXX)/bin`, run `sign_macos.sh` on that folder, and
  copy the program and `notarization.json` back to `$R/darwin`. The script that ran is
  `/Volumes/D/scratch/rel-1.0.36/mac-sign.sh`. The client is a Node file in another repository's
  `node_modules`; at 1.0.36 it had no Go replacement.
- **Step 10.** `gh` keeps its token in that keychain, so the upload is refused. Run step 10 on the Mac
  all the same: before it fails at the upload it adds seven record files to `$R/stage` (the manifest and
  its catalog, the SBOM, the provenance, the notices, Apple's answer and the qualification report), which
  makes 19. Then publish those 19 from the Dell: take `shasum -a 256 *` of `$R/stage` on the Mac, copy the folder to
  `D:\scratch\rel-$V\stage`, and pass every file through `sha256sum -c`. Confirm the tag does not exist,
  then run `gh release create v$V -R Orthic-Labs/legion --target <full commit id> --title "Legion $V"
  --notes "<the notes publish_release.sh writes>" stage/*` and check that the tag sits at that commit.

Step 10 makes the tag at the commit it is given and refuses a tag that exists. It publishes nothing
unless `release/publication-policy.json` and `release/distribution-contract.json` allow it and the
archives are signed. After it, `gh release view v$V` lists the four archives, `SHA256SUMS`,
`release-archives.json`, the manifest and its catalog, the SBOM, the provenance, the notices, Apple's
answer, the qualification report, `install.sh` and `install.ps1`. Then run `legion update` on each
machine. In the first minutes after publishing it can still answer "current" for the old release;
`legion update --release v$V` installs the new one at once.

Keep `$R`: its logs are the record of the release. `/Volumes/D/scratch/rel-1.0.13` is the 1.0.13 run,
with the two PowerShell scripts it ran on the Dell (`dell-sign.ps1`, `dell-catalog.ps1`).

### Release in CI

When the local gate is busy, or when Adrian asks for a CI release:

    gh workflow run go.yml --ref <branch> -f release_tag=v<version>

The tag must be `v<version>` or `v<version>-<suffix>` for the version in `release/version.json`; a tag
with a suffix becomes a pre-release. The run makes the tag at the commit it built, and refuses a tag
that exists. Push nothing to the branch while it runs. The `legion-go` workflow runs its checks on Linux, macOS and
Windows, signs the macOS programs with the Developer ID and has Apple notarize them, signs the Windows
programs with Microsoft Artifact Signing, packages the four archives from the signed programs with the
release's records, checks that the manifest verifies, signs the manifest's catalog and creates the
GitHub release with the same files as a local release. It publishes nothing when a check or a signature
fails, and nothing unless `release/publication-policy.json` and `release/distribution-contract.json`
allow it (`xtask publication-gate`). The signing credentials are the
secrets and variables of the repository's `release` environment; none is in the repository. A manual
run of the workflow with `sign_rehearsal` signs and verifies and publishes nothing.

## Install

`packaging/install.sh` (macOS and Linux) and `packaging/install.ps1` (Windows, PowerShell 7 or Windows
PowerShell 5.1) install a release under the user's home with no `sudo` and no administrator rights.
They download the published release for this system from GitHub and check its SHA-256. Once a
release is published, the install is one command and needs no checkout and no Go:

    curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh

    iwr -useb https://github.com/Orthic-Labs/legion/releases/latest/download/install.ps1 -OutFile "$env:TEMP\legion-install.ps1"
    powershell -ExecutionPolicy Bypass -File "$env:TEMP\legion-install.ps1"

The installer a release carries installs that release; `--release TAG` (`-Release TAG`),
`LEGION_VERSION` (`1.0.1` or `v1.0.1`) or `LEGION_RELEASE` picks another, in that order. A pre-release
is not `latest`: use `…/releases/download/<tag>/install.sh`. With `GITHUB_TOKEN` set, the installers and
`legion update` read a release that is not public through the GitHub API; the token is sent to
`api.github.com` only, never to the host that stores the files. Legion installs only from a published
release: nothing installs from a checkout, a build output or a local archive.

Each unpacks the archive it downloaded and verified against `SHA256SUMS`, then runs that tree's own
`legion update --release <tag>`, which downloads and verifies the published release again, stages it,
swaps `current`, puts the commands on `PATH`, registers each detected harness and reads back what it
loaded. When any step fails it restores the previous release. A harness's trust prompt for hooks is shown, never bypassed.

### Upgrading from 1.0.9 or earlier

Legion 1.0.10 ships one program, `legion`. An install of 1.0.9 or earlier carries the old layout with a
set of programs of its own (`lg-hook`, `lg-install` and the other `lg-*` tools), and its updater rejects a payload without `lg-hook`. Such an install
therefore upgrades once by hand, with either of:

    curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh

    iwr -useb https://github.com/Orthic-Labs/legion/releases/latest/download/install.ps1 -OutFile "$env:TEMP\legion-install.ps1"
    powershell -ExecutionPolicy Bypass -File "$env:TEMP\legion-install.ps1"

Until that one upgrade is done, automatic update on an old install fails. After it, `legion update` works as
usual.

| System | Install root |
|---|---|
| macOS | `~/Library/Application Support/Orthic Labs/Legion` |
| Windows | `%LOCALAPPDATA%\Orthic Labs\Legion` |
| Linux | `${XDG_DATA_HOME:-~/.local/share}/Orthic Labs/Legion` |

## Update, roll back, repair

    legion update --check
    legion update
    legion update --release <tag>
    legion update --rollback
    legion update --rollback --discard
    legion setup status
    legion setup repair --confirm

`legion update` reads the newest published release, and `--release <tag>` an exact one. It downloads
the archive for this system, checks its SHA-256, installs it and keeps the release you had as `previous`;
when the installed release is already the published one it changes nothing. It installs only a published
release: no option installs a folder, a build or a local file. On Windows the installed program hands over
to a copy of itself outside the installation, which downloads and installs the release and prints its own
report a moment later. Running the install command again does the same.

`legion update --check` only reads the published release and records it; `legion setup status` then
shows it as `availableRelease`.

### The daily check

Once in 24 hours, the first session you start begins that same check as a separate program and goes on
without waiting for it. No hook reads the network. The session after that prints one line when a newer
release is recorded:

    legion update: release 1.0.2 is available (installed: 1.0.1). The user runs `legion update`; nothing is installed by itself.

Nothing is installed unless you ask. The settings are yours alone, in `~/.legion/config.json`; a
repository's configuration cannot set them:

    {"update": {"check": true, "auto_apply": false, "channel": "stable", "pin": "", "source": ""}}

| Key | Default | What it does |
|---|---|---|
| `update.check` | `true` | `false` starts no check. `LEGION_UPDATE_CHECK=0` does the same for one process |
| `update.auto_apply` | `false` | `true` lets the daily check install a newer version, exactly as `legion update` would. The next session says so. The version you have, published again, is announced and never installed by itself. A session that was open keeps the release it started with |
| `update.channel` | `stable` | `stable` follows the newest full release. `development` follows the newest release, pre-releases included |
| `update.pin` | none | A version such as `1.0.1`. Legion then stays on exactly that release |
| `update.source` | none | Another address to read releases from, such as a mirror: `https`, or `http` on this machine's own loopback address |

`legion update --channel development` installs from a channel once without changing the
setting, and `LEGION_VERSION=1.0.1` or `--release v1.0.1` names one release. Without a pin, the daily
check never installs an older release than the one you have. `legion setup status` shows the settings
as `updateSettings`.

The daily check reads these settings and nothing else. It ignores `LEGION_RELEASE_BASE`,
`LEGION_RELEASE_API`, `LEGION_VERSION`, `LEGION_RELEASE` and `GITHUB_TOKEN`, so a session's
environment cannot choose what it reads or have a token sent. Those variables apply only to
`legion update` and the installers run by hand. One update changes an installation at a time: a second
`legion update` says another is at work and changes nothing.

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

    go run ./cmd/xtask qualify-machine --report legion-qualification.md

It builds the checkout, runs `legion doctor qualify` on the build, publishes the build as a release on
this machine's loopback address, installs it with `legion update --release <tag>` under a scratch home,
runs `legion doctor qualify` again from the install,
starts one live Claude Code session that runs a failing command and reads back which hook program
answered, checks that Claude Code did not cut the skill listing, installs a second build with the next
version number, published the same way, over the open session and checks that the session stays on its
release, then rolls back and deletes the second build. Every check is reported as pass, fail or not-run; it exits 1 when one
fails. The report ends with the cases only a person in a live session can run.

It does all of that under a scratch home in `--work` and leaves the machine's install and its Claude Code
configuration alone: no option installs a build as the machine's release. CI runs it on Linux, macOS and
Windows. It needs Go and git; the live checks need `claude` on `PATH` and a sign-in, and the second build needs
Python.
