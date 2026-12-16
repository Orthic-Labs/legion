# Review summary: branch `claude/lucid-ritchie-0o8nnt`

Written 15 December 2026 for a reviewer, rewritten the same day after the owner's review of `b24b0073`, and brought up to date after the packaging work that followed the repair recheck (plan section 26). Every claim names where its proof is. The full record is `ENGINEERING-FIRST.md` in this folder; item numbers (E14-n) and contract items (15P-n, 15D-n, 15R-n) below point into it and into `contracts/`.

## 0. Standing after the owner's review

The owner's verdicts on `b24b0073`: build and test, yes; a draft pull request, yes; merge, no; closing Cognition V1 or the engineering foundation, no; closing the packaging plan, no; pushing a release tag, no. The earlier statement in this file and in E14-110 that only the tag remained was wrong and is withdrawn (E14-111).

One repair pass followed (plan section 25). This table is the state after it. "Repaired" means the code changed and a regression test for the owner's own scenario fails before the change and passes after it. It does not mean approved: approval is the owner's.

| Review item | State | Record |
|---|---|---|
| 1. A task completed with its acceptance criterion not run | Repaired | E14-112; C05 15R-1, C04 15R-1 |
| 2. Slice proof certified content that changed during the run | Repaired | E14-113; C05 15R-2 |
| 3. An installed Windows rollback missed the hand-over | Repaired; passed on Windows through the installed program (run 49489543564) | E14-116, E14-122; C10 15R-1 |
| 4. Update success and recovery reporting could disagree with the result | Repaired; Codex readback measured with a real Codex CLI after the recheck; Antigravity not verified | E14-117, E14-125; C10 15R-2, 15R-3, 15R-10 |
| 5. Broken skill references in the assembled plugin | Repaired; the two references that stayed open were repaired after the recheck | E14-118, E14-124; C10 15R-4, 15R-9 |
| 6. Grounding missed a first manifest edit | Repaired | E14-115; C04 15R-3 |
| 7. A follow-up record called a ready slice proven | Repaired | E14-114; C04 15R-2 |
| P10: `LEGION_VERSION` and `GITHUB_TOKEN` | Built; not run against GitHub with a real private release | E14-119; C10 15R-5 |
| Pull-request validation | Added: `legion-go` runs on `pull_request` to `main` | E14-119; C10 15R-7 |
| Publication without the policy's manifest, SBOM and provenance | The programs refuse; after the recheck the build produces the three files and the gate reads them | E14-119, E14-126; C10 15R-6, 15R-11 |
| The old Rust release machinery and the `rust-hybrid` profile | Removed after the recheck | E14-129; C10 15R-14 |

Two boundaries, kept apart:

- **Engineering foundation and Cognition V1** (plan sections 12, 13 and 15; packaging items P1 to P3 only). The owner's findings 1, 2, 6 and 7 were in this boundary and are repaired. Closing it is the owner's decision after the repair recheck and green checks.
- **Packaging and release lane** (plan section 14, P4 to P12). Open. Findings 3, 4 and 5 and P10 are repaired or built. The owner gave the three publication rulings on 15 December 2026 and the channels are open (E14-149). `v1.0.1-rc.1`: GitHub gave the macOS signing job no machine in six attempts, so the job moved to `macos-15-intel` (E14-150). `v1.0.1-rc.2`: every job up to and including both signing jobs passed, and `package` failed on a missing licence text, since repaired (E14-151). A manual run now publishes and makes its tag, as releases were made before the Go port (E14-152). `v1.0.1-rc.3` is published: run 49730605298 passed every job on the first attempt, and the published `install.sh` installs it. A ruling on three differences from the SSOT is still open (E14-132).

What the repair recheck covers, and what it does not:

- The recheck (E14-121) and the green runs on `f9f2cc94` (49492928946 push, 49492939491 pull request) cover the repair pass.
- The commits after it are all in the packaging lane (plan section 26). They were read once more against P6, P9, P11 and P12; the defects that reading found are repaired (plan section 27, second table below). The owner has ruled that no further independent review is run: the lead checks its own work.

| After the recheck | Commit | State | Record |
|---|---|---|---|
| The two open library references | `ecee24e3` | Repaired | E14-124; C10 15R-9 |
| Codex refresh and readback | `4fd3b7df` | Measured with Codex CLI 0.177.4; Antigravity not verified | E14-125; C10 15R-10 |
| Release manifest, SBOM, provenance, notices; signed manifest catalog on a tag | `92531405` | Built by this repository's build, not through RightKit Release; the tag's run has never run | E14-126; C10 15R-11 |
| P11: the daily check, its session line, opt-in automatic apply, channels, pins | `48c69971` | Built; passed on Linux, macOS and Windows with the built programs; not run against a published release | E14-127; C04 15R-4, C08 15R-1, C10 15R-12 |
| P12: the public plugin door | `45944b86` | Built on this machine and tried with Claude Code; no branch exists and nothing is published | E14-128; C04 15R-5, C10 15R-13 |
| P9: the Rust release scripts and the `rust-hybrid` profile | `a7cc20e0` | Removed; `right-git` on the owner's machines not run without the profile | E14-129; C10 15R-14 |

| Defect found in the work after the recheck | State | Record |
|---|---|---|
| The unattended daily check read its release address, version and token from the environment, which a repository's harness settings can fill | Repaired: it reads the user's file only (`update.source`) | E14-136; C10 15R-15, C04 15R-6, C08 15R-2 |
| Automatic apply reinstalled the installed version when it was published again | Repaired: another version only | E14-137; C10 15R-15 |
| Two updates could change one installation at once; two sessions could begin two checks | Repaired: operating-system locks | E14-137; C10 15R-15, C04 15R-6 |
| A Windows program read as signed whenever its certificate table had a size, the rehearsal's throwaway certificate included | Repaired: an issued certificate only | E14-138; C10 15R-16 |
| The publication gate accepted any non-empty file as the manifest's signature | Repaired: a signed catalog, by an issued certificate, that lists the manifest's SHA-256 | E14-138; C10 15R-16 |
| `plugin-branch --force` removed any folder holding a file of the record's name | Repaired | E14-139; C10 15R-17 |
| Two `package.json` scripts still ran the Rust-era release tool | Removed. `right-release.config.mjs` and `release/obligations.json` remain and are stale: owner's question (E14-132) | E14-140; C10 15R-18 |
| Antigravity refresh is still uninstall then install | Not changed: its documentation has no upgrade command, and none is guessed | E14-140; C10 15R-18 |
| A macOS program read as signed whenever its signature carried a certificate part, a self-signed certificate included | Repaired: an issued certificate only, as on Windows. The reader was tried on a real Developer ID signature, which showed that it must follow Apple's encoding, and now does | E14-146; C10 15R-20 |

## 1. Where the work is

- All of it is on branch `claude/lucid-ritchie-0o8nnt`. None of it is on `main`. Pull request `Orthic-Labs/legion#182` carries it. The owner's review, step 4, set the condition for marking it ready for review: green checks on the repaired commit. It is marked ready only when both runs on its head are green. Merging it is the owner's decision.
- The repair pass is on top of the reviewed head: `2ac963ff` (findings 1, 2, 6, 7), `57b03565` (findings 3, 4, 5), `f3809514` (P10, the publication gate, pull requests), `e2bee433` (the gaps the repair recheck named), `dbb1df91` and `9cac9239` (two defects the first runs on GitHub showed). To see it: `git diff b24b0073..9cac9239`.
- The one repair recheck is done (E14-121): an independent read of the source found no defect that fails a scenario the owner named, and named four gaps, each fixed or put on record.
- After it: `f9f2cc94` (the record of the runs), then the six packaging commits of plan section 26 and two repairs their runs on GitHub showed (`e63411c9`, `7621f67c`). To see them: `git diff f9f2cc94..HEAD`.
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
| CI workflow `legion-go` on Linux, macOS and Windows, on pushes and pull requests | `.github/workflows/go.yml` | below |
| Repair pass: criterion proof as a completion invariant; slice proof bound to the inputs checked before the run; truthful follow-up records; grounding's first manifest edit | `internal/lgtask`, `internal/evidence/criteria.go`, `internal/hooks` | E14-112 to E14-115; commit `2ac963ff` |
| Repair pass: Windows hand-over for every move, harness readback decides, recovery reporting, plugin references | `internal/legioncli/update.go`, `internal/host/hostreg_run.go`, `internal/xtask/assemble_refs.go` | E14-116 to E14-118; commit `57b03565` |
| After the recheck: release manifest, SBOM, provenance, notices, signature reading, the manifest catalog | `internal/xtask/records.go`, `internal/xtask/archive.go`, `internal/xtask/publication.go`, `scripts/ci/sign_windows.ps1` | E14-126; commit `92531405` |
| After the recheck: the daily update check, its session line, automatic apply, channels, pins | `internal/updatecheck`, `internal/hooks/live_update.go`, `internal/legioncli/update.go`, `scripts/ci/background_check.sh` | E14-127; commit `48c69971` |
| After the recheck: the public plugin door and the no-runtime line | `internal/xtask/pluginbranch.go`, `core/hooks/lg-hook`, `core/hooks/lg-hook.cmd`, `scripts/ci/plugin_door.sh` | E14-128; commit `45944b86` |
| After the recheck: Codex refresh; the Rust release chain removed | `internal/host/hostreg_spec.go`; `docs/provenance/retirements.d/E14.md` | E14-125, E14-129; commits `4fd3b7df`, `a7cc20e0` |
| Repair pass: `LEGION_VERSION`, `GITHUB_TOKEN`, the publication gate | `internal/legioncli/update_download.go`, `packaging/install.*`, `internal/xtask/publication.go`, `scripts/ci/publish_release.sh` | E14-119; commit `f3809514` |

## 4. Proof

GitHub Actions, repository `Orthic-Labs/legion`, workflow `legion-go`. Each run is at `https://github.com/Orthic-Labs/legion/actions/runs/<id>`.

| Run | Commit | What it shows | Result |
|---|---|---|---|
| 49698992824 | the tag `v1.0.1-rc.2` on `49c50646` | `go`, `archives`, both `systems` jobs, `sign-windows` and `sign-macos` passed on the first attempt: Legion's programs signed with the owner's Developer ID (notarized) and Artifact Signing account read as `signed`. `package` failed writing the notices; `sign-manifest` and `release` were skipped | not published; repaired (E14-151) |
| 49627100848 | `49c50646`, signing rehearsal | Both signing jobs passed, `sign-macos` on `macos-15-intel`. GitHub gave the `systems` job on `macos-15` no machine, twice | signing: pass (E14-151) |
| 49627100907, 49627084080 | `49c50646`, pull request and push | Every step on all three systems; in the push run the macOS job passed on its second attempt | pass (E14-151) |
| 49610404107 | the tag `v1.0.1-rc.1` on `cba24989` | `go`, `archives`, both `systems` jobs and `sign-windows` passed: the publication gate allowed the release, and Legion's Windows programs signed through the owner's Artifact Signing account were read as `signed` by the changed reader. `sign-macos` got no machine from GitHub in six attempts; `package`, `sign-manifest` and `release` were skipped | not published (E14-150) |
| 49568567451, 49568554338 | `cba24989`, the channels opened, pull request and push | Every step on all three systems. In the push run GitHub gave the macOS job no machine on two attempts; that job passed on its third | pass (E14-150) |
| 49562559493, 49562575529 | `f7acdacb`, push and pull request | Every step on all three systems, first attempt, with the catalog signed through Microsoft Artifact Signing read as `signed` | pass (E14-149) |
| 49554860730, 49554846223 | `5a906853`, pull request and push | Every step on all three systems, with the new Windows step: a program signed through Microsoft Artifact Signing read as `signed`. In the push run GitHub gave the macOS job no machine on the first attempt; that job passed on its second | pass (E14-148) |
| 49550241954, 49550253802 | `69317238`, the macOS signature repair, push and pull request | Every step on all three systems, first attempt, with the new macOS step: a real Developer ID signature read as `signed` | pass (E14-147) |
| 49544862008, 49544877755 | `0e45fbdc`, push and pull request | Every step on Linux, macOS arm64 and Windows x64, first attempt | pass |
| 49537852396, 49537862617 | `9d5add5f`, push and pull request | Every step on all three systems. In the pull-request run GitHub gave the macOS job no machine on the first attempt; that job passed on its second | pass (E14-144) |
| 49534400058 | `5f3f3090`, pull request | Every step, with the reader tried on Microsoft-signed files and system catalogs on Windows | pass (E14-144) |
| 49534386787 | `5f3f3090`, push event | One Windows test in `internal/audit` exceeded its one-second limit. The limit was raised in `9d5add5f`; nothing under test changed | fail, then repaired (E14-144) |
| 49530517541, 49530530621 | `7165db0d`, push and pull request | Every step on all three systems | pass |
| 49527128578 | `9a769cd1`, the repairs of plan section 27, pull request | Every step on Linux, macOS arm64 and Windows x64, the new ones among them: the gate's reader on real Windows signatures and a real catalog, the daily check with a hostile environment, the publish gate with real signed catalogs | pass (E14-142) |
| 49527115161 | `9a769cd1`, push event | Linux, archives and Windows passed. The macOS job never started: GitHub assigned it no machine | incomplete, not a pass (E14-142) |
| 49514380458, 49514389501 | `7621f67c`, the head with all the work after the recheck, push and pull request | Every step on Linux, macOS arm64 and Windows x64, the new ones among them: release records, signature reading, the daily-check journey, the public plugin door, the no-runtime line | pass (E14-135) |
| 49511361054 | `e63411c9`, push event | One Windows step failed: its own file reader raced the swap it was watching. The pull-request run on the same commit (49511370920) passed in full. Repaired in the workflow | fail, then repaired (E14-134) |
| 49508725091 | `a168d155`, push event | Windows failed `lg-doctor qualify`: an edit had saved `lg-hook.cmd` with bare line feeds. Repaired in `e63411c9`, with a test that runs on every system | fail, then repaired (E14-133) |
| 49504352672 | `48c69971`, after the recheck, push event | `archives`, macOS and Windows passed every step, with the release records, the signature reading and the daily-check journey. `go` failed at the Python core tests: a new script was missing from the lint manifest. Repaired in `45944b86` | fail, then repaired (E14-130) |
| 49500424928 | `92531405`, after the recheck, push event | Linux, archives and Windows passed, with the records steps and the manifest catalog rehearsal. The macOS job never started: GitHub assigned it no machine | incomplete, not a pass (E14-130) |
| 49492928946, 49492939491 | `f9f2cc94`, the repair pass as recorded, push and pull request | Every step on Linux, macOS arm64 and Windows x64 | pass (E14-123) |
| 49489543564 | `9cac9239`, the repair pass, pull request event (the merge with `main`) | Every step on Linux, macOS arm64 and Windows x64, with the new ones: the installed Windows hand-over, the private-release installs on all three systems, the publication gate | pass (E14-122) |
| 49489533414 | `9cac9239`, push event | Linux, archives and Windows passed. The macOS job never started: GitHub assigned it no machine | incomplete, not a pass |
| 49485185299 | `e2bee433` | `go test` failed on macOS and Windows in one test of the hand-over decision. Repaired in `dbb1df91` | fail, then repaired (E14-122) |
| 49467293438 | `bf3b5e71`, before the owner's review | Every step on Linux, macOS arm64 and Windows x64, as the steps then were | pass |
| 49465392951 | `e17d8785`, manual, signing rehearsal | 39 macOS programs signed with the Developer ID and notarized by Apple; 39 Windows programs signed with Microsoft Artifact Signing and verified. Nothing uploaded or published | pass |
| 49463780608 | `910d9784` | Windows: `legion update` from a download hands over to the downloaded release, which installs and qualifies | pass |
| 49461877693 | `7bae3538` | Signing path with throwaway identities: sign, package or assemble, install, signatures verified, `lg-doctor qualify`, on macOS and Windows | pass |
| 49445902826 | `81ee878e` | `qualify-machine` with real Claude Code 2.1.347 on all three systems: the plugin is read in place and a live session calls the installed Go hook, `match` | pass (E14-95) |
| 49454296782 | `358f25cb` | One check failed on all three systems: this branch's plugin-listing reader. Repaired in `6f7fbb98` | fail, then repaired (E14-103) |
| 49449977642 | `9a494086` | Python core tests failed: a new script was missing from the lint manifest. Repaired in `358f25cb` | fail, then repaired (E14-100) |

What each push and pull request runs (job and step names are in `.github/workflows/go.yml`):

- Linux: `gofmt`, `go build`, `go vet`, `go test` (48 packages), contract tests (482 checks) and budgets, Python core tests, Python lint, frozen paths, retirements, the cloud install script, the daily-check journey, the plugin manifest against its published schema, the machine qualification, the public plugin door with Claude Code and the marketplace files against their published schema.
- Archives: four release archives, then in a container with no toolchains: a wrong checksum refused, a fresh install, an upgrade, a failed upgrade that rolls back; the manifest, SBOM, provenance and notices written and checked, and an unsigned build refused as a release; the release files staged without publishing; the publication gate; a private-release install with a token.
- macOS and Windows: build, vet, install, upgrade, rollback, the installed qualification (on Windows also with no Unix tools on `PATH`), the Windows hook started without `sh`, `install.ps1` from source, archive and download, `legion update` from a download, `--from` and `--rollback` through the installed program (Windows), a private-release install with a token, the signing rehearsal (with a manifest catalog on Windows), a real Developer ID signature read by the build (macOS), the daily-check journey, the no-runtime install line (Windows) and the public plugin door (macOS), the machine qualification, `go test`.

Runs outside CI:

- The owner's Mac (Claude Code 2.1.318) and Dell (2.1.346), `qualify-machine --install`: the installed hook answered a live session with `match` on both. The runs found three defects in this branch's tools, all repaired (E14-98).
- A disposable cloud container: the cloud install and `qualify-machine --install`, 9 checks, 9 pass (E14-96).

## 5. Not done, not verified, and known failures

A reviewer should not take these as passed.

| Item | State |
|---|---|
| A published release | Done as a pre-release: `v1.0.1-rc.3` on `9deba51f`, run 49730605298, every job passed on the first attempt (E14-152). The published `install.sh` installed it under a fresh home; `legion --version` reads 1.0.1 and `legion update --check --channel development` reads the release. The full `v1.0.1` on `f7d4ab70`, run 49745294344, every job passed on the first attempt; `releases/latest` points at it and its `install.sh` installs it |
| Three differences from the SSOT: CI publishing, the manifest's file names, the RightKit build route | Open, for the owner (E14-132) |
| The commits after the repair recheck | Not independently reviewed, by the owner's ruling; checked by the lead |
| Legion's own programs signed with the Developer ID and Artifact Signing, read by the build | Done: both read `signed` in the run of `v1.0.1-rc.2` (E14-151) |
| `LEGION_VERSION` and `GITHUB_TOKEN` against GitHub itself | Not run: it needs a published private release and the owner's token. Proved against a stand-in with separate API and storage hosts |
| The harness readback for Antigravity | Not verified: no `agy` program was available. Codex is measured (E14-125), outside CI |
| `right-release.config.mjs`, `release/obligations.json`, `packaging/windows/sign.md` | Left: RightKit Release's inputs; they still describe the Rust release (E14-129). An update in place was examined and is not possible without RightKit Release (E14-145) |
| `right-git` and the host gate on the owner's machines with no `.rightgit.json` | Not run: RightKit could not be read from this session |
| The skill listing budget and a session across an upgrade, on GitHub's machines | Not run there: they need a Claude Code sign-in. Proved on Linux with a sign-in (E14-94, E14-96); the budget also on the Dell (E14-98) |
| The same two checks on the Mac | Not run: the sign-in had expired (E14-98) |
| Antigravity's own upgrade command | Not verified (C10 items 15P-8, 15R-10). No source names one; the program could not be obtained from here (E14-147) |
| The 24-hour update check, automatic apply, channels (E14-54) | Built (E14-127). Not run against a published release; not shown to outlive a harness that ends its hook's process tree |
| The plugin branch and marketplace door (E14-55) | Built on this machine (E14-128). No branch exists; publishing is the owner's ruling. Not tried through GitHub, nor with Codex or Antigravity |
| Homebrew, Scoop, winget | Not built |
| Signed release manifest, SBOM, provenance | Produced by this repository's build, not through RightKit Release (E14-126). The real signing of the manifest catalog has never run; a catalog of a stand-in manifest is now signed through Artifact Signing in `sign-windows` (E14-151) |
| `legion-dev check-canonical-names` and `check-portability` | Fail on this branch and failed before it; not in CI |
| The comment check tool (`rightkit-lint`) | Not installed in the build container, so the comment rule (C12-R02) was kept by hand |
| Model-graded contract cases | Report `requires-model`; they are not proof |
| What was left out of Cognition V1 on purpose | E14-43 |
| The on-hold audit work (`internal/auditctl`, `internal/legioncli/audit_*`) | Not touched by this lane |

## 6. Owner's rulings this work rests on

- Section 1 of the plan; the Cognition V1 decisions in section 13; the packaging scope in section 14, and the three publication rulings of 15 December 2026 (E14-149).
- 15 December (E14-99): qualification on GitHub's macOS and Windows machines stands for those systems; an install is one command from a published release; signing is wired in now.
