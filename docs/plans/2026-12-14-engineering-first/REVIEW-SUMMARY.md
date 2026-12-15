# Review summary: branch `claude/lucid-ritchie-0o8nnt`

Written 15 December 2026 for a reviewer. Every claim names where its proof is. The full record is `ENGINEERING-FIRST.md` in this folder; item numbers (E14-n) and contract items (15P-n, 15D-n) below point into it and into `contracts/`.

## 1. Where the work is

- All of it is on branch `claude/lucid-ritchie-0o8nnt`. None of it is on `main`. No pull request is open for it.
- The branch is 41 commits ahead of `main` and 0 behind: 252 files, 17,998 lines added, 1,502 removed. To see it: `git log origin/main..origin/claude/lucid-ritchie-0o8nnt` and `git diff origin/main...origin/claude/lucid-ritchie-0o8nnt`.
- Nothing is published: no tag, no GitHub release, no plugin branch.

## 2. The specifications

| Specification | File |
|---|---|
| The owner's rulings and the master plan | `ENGINEERING-FIRST.md`, sections 1 and 12 |
| Cognition V1, final, as uploaded | `COGNITION-V1-FINAL.md`; recorded as section 13 of the plan |
| Cognition, the earlier proposal | `COGNITION-SPEC.md` (section 13 governs where they differ) |
| Packaging and distribution, as uploaded | `PACKAGING-FINAL.md`; recorded as section 14 of the plan (P1 to P12 are E14-44 to E14-55) |
| Contract amendments | `contracts/C04-hook-protocol.md`, `C05-evidence-and-lifecycle.md`, `C10-naming-and-invocation.md`, `C12-budgets.md`, `C14-state-store.md`: the sections dated 14 and 15 December 2026 |
| Repository rules | `AGENTS.md`, `docs/LEGION-CANONICAL-SSOT.md`, `docs/legion-1.0/ARCHITECTURE.md`, `docs/architecture/GO-MIGRATION.md` |

## 3. What was built, and where to read it

| Work | Code | Record |
|---|---|---|
| Go baseline restored: builds, vets, tests pass | whole tree | plan section 12; commit `5fff945c` |
| D1 to D3: plan check, local-only decision client, narrowed stop exemption, missing hook program reported | `internal/planstate`, `internal/decide`, `internal/hooks` | plan section 12; commits `482f12d6`, `e7a56ffa` |
| Cognition V1: failure events, evidence per criterion, enforced progression, grounding | `internal/cognition`, `internal/hooks`, `internal/lgtask`, `internal/state` | plan sections 13 and 15; C04, C05, C14 amendments of 15 December; commit `b192cf43` |
| The one integration review and its recheck | repairs in `03eda438`, `694bef2b` | E14-65 |
| The installed Go hook with a version handshake; a running session keeps its release | `cmd/lg-hook`, `internal/hooks/session_pin.go` | plan section 21; C04 item 15P-12; review repair in E14-89 |
| Install, update, rollback (`legion update`), two earlier releases kept | `internal/legioncli/update.go`, `packaging/install.sh`, `packaging/install.ps1` | plan sections 17 and 23; C10 items 15P-2, 15P-3, 15P-5, 15P-12 |
| Release archives for four platforms, reproducible, with checksums | `internal/xtask/archive.go` | plan section 20; C10 item 15P-9 |
| The plugin folder, all 55 skills, the listing budget | `internal/xtask`, `adapters/` | plan section 19; C10 items 15P-6, 15P-7; C12 amendment |
| Host registration through the harness's own update | `internal/host` | C10 item 15P-8 |
| Cloud-container install script | `packaging/cloud-install.sh` | E14-90, E14-96; C10 item 15P-11 |
| One command qualifies a machine | `internal/xtask/machine.go` | plan section 23; C10 item 15P-13 |
| Installers download a release; `legion update` downloads; `--check` and the available release in `legion setup status` | `packaging/install.*`, `internal/legioncli/update_download.go` | E14-101, E14-106, E14-109; C10 items 15P-14, 15P-20, 15P-21 |
| Signed release run on a version tag | `.github/workflows/go.yml` (jobs `sign-macos`, `sign-windows`, `release`), `scripts/ci/sign_macos.sh`, `scripts/ci/sign_windows.ps1`, `scripts/ci/publish_release.sh` | E14-102, E14-105, E14-110; C10 items 15P-15, 15P-16, 15P-19 |
| CI workflow `legion-go` on Linux, macOS and Windows | `.github/workflows/go.yml` | below |

## 4. Proof

GitHub Actions, repository `Orthic-Labs/legion`, workflow `legion-go`. Each run is at `https://github.com/Orthic-Labs/legion/actions/runs/<id>`.

| Run | Commit | What it shows | Result |
|---|---|---|---|
| 49467293438 | `bf3b5e71`, the branch head before this file | Every step on Linux, macOS arm64 and Windows x64 | pass |
| 49465392951 | `e17d8785`, manual, signing rehearsal | 39 macOS programs signed with the Developer ID and notarized by Apple; 39 Windows programs signed with Microsoft Artifact Signing and verified. Nothing uploaded or published | pass |
| 49463780608 | `910d9784` | Windows: `legion update` from a download hands over to the downloaded release, which installs and qualifies | pass |
| 49461877693 | `7bae3538` | Signing path with throwaway identities: sign, package or assemble, install, signatures verified, `lg-doctor qualify`, on macOS and Windows | pass |
| 49445902826 | `81ee878e` | `qualify-machine` with real Claude Code 2.1.347 on all three systems: the plugin is read in place and a live session calls the installed Go hook, `match` | pass (E14-95) |
| 49454296782 | `358f25cb` | One check failed on all three systems: this branch's plugin-listing reader. Repaired in `6f7fbb98` | fail, then repaired (E14-103) |
| 49449977642 | `9a494086` | Python core tests failed: a new script was missing from the lint manifest. Repaired in `358f25cb` | fail, then repaired (E14-100) |

What each push runs (job and step names are in `.github/workflows/go.yml`):

- Linux: `gofmt`, `go build`, `go vet`, `go test` (47 packages), contract tests (482 checks) and budgets, Python core tests (751 tests), Python lint, frozen paths, retirements, the cloud install script, the plugin manifest against its published schema, the machine qualification.
- Archives: four release archives, then in a container with no toolchains: a wrong checksum refused, a fresh install, an upgrade, a failed upgrade that rolls back; the release files staged without publishing.
- macOS and Windows: build, vet, install, upgrade, rollback, the installed qualification (on Windows also with no Unix tools on `PATH`), the Windows hook started without `sh`, `install.ps1` from source, archive and download, `legion update` from a download, the signing rehearsal, the machine qualification, `go test`.

Runs outside CI:

- The owner's Mac (Claude Code 2.1.318) and Dell (2.1.346), `qualify-machine --install`: the installed hook answered a live session with `match` on both. The runs found three defects in this branch's tools, all repaired (E14-98).
- A disposable cloud container: the cloud install and `qualify-machine --install`, 9 checks, 9 pass (E14-96).

## 5. Not done, not verified, and known failures

A reviewer should not take these as passed.

| Item | State |
|---|---|
| A published release | Not done. The release run is written and its signing ran with the real credentials, but the `release` job has never run: it runs only on a tag, and pushing the tag is the owner's decision |
| The skill listing budget and a session across an upgrade, on GitHub's machines | Not run there: they need a Claude Code sign-in. Proved on Linux with a sign-in (E14-94, E14-96); the budget also on the Dell (E14-98) |
| The same two checks on the Mac | Not run: the sign-in had expired (E14-98) |
| Codex's and Antigravity's own upgrade commands | Not verified: neither is installed on a build machine (C10 item 15P-8) |
| The 24-hour update check, its line at session start, automatic apply, channels (E14-54) | Not built: each changes what a hook does and needs an amendment of C04 |
| The plugin branch and marketplace door (E14-55) | Not built: owner's ruling pending |
| Homebrew, Scoop, winget | Not built |
| Signed release manifest, SBOM, provenance | Not produced: they are RightKit Release's |
| `legion-dev check-canonical-names` and `check-portability` | Fail on this branch and failed before it; not in CI |
| The comment check tool (`rightkit-lint`) | Not installed in the build container, so the comment rule (C12-R02) was kept by hand |
| Model-graded contract cases | Report `requires-model`; they are not proof |
| What was left out of Cognition V1 on purpose | E14-43 |
| The on-hold audit work (`internal/auditctl`, `internal/legioncli/audit_*`) | Not touched by this lane |

## 6. Owner's rulings this work rests on

- Section 1 of the plan; the Cognition V1 decisions in section 13; the packaging scope in section 14 with its three publication rulings still open.
- 15 December (E14-99): qualification on GitHub's macOS and Windows machines stands for those systems; an install is one command from a published release; signing is wired in now.
