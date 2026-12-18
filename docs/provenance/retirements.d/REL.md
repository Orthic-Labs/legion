# Retirements: REL (release through RightKit direct-release, 18 December 2026)

Adrian, 18 December 2026: "(3) migrate bespoke release scripts onto @rightkit/release direct-release."

Before this change the release run built the archives with `xtask package-release`, signed a catalog of its own manifest, and published through `scripts/ci/publish_release.sh` with two bespoke installers, `packaging/install.sh` and `packaging/install.ps1`. Now one Windows job, `release` in `.github/workflows/go.yml`, runs `right-release direct-release finalize` from `right-release.config.mjs`. It writes the release manifest (signed on Windows with a catalog from Microsoft Artifact Signing, trusted over HTTPS on macOS and Linux), the per-archive SBOM and provenance, and the generated `install.sh` and `install.ps1`. Those two keep their names, so `releases/latest/download/install.sh` and `install.ps1` still work. The installers unpack into `<base>/Orthic Labs/Legion` with real `current` and `current.previous` folders and then run `legion update --activate`.

Kept on purpose: `xtask package-release`, which still writes `release-archives.json`, `SHA256SUMS` and the four `.tar.xz` archives that Legion 1.0.4 and 1.0.5 read with `legion update`; `scripts/ci/archive_journey.sh` and `release_archives.sh`, now through `legion update --from`; `packaging/cloud-install.sh`, now building the tree and running `legion update --from`; `scripts/release/windows/legion.iss` with `internal/xtask/installer.go`, which the local Windows development route still builds.

| path | action | successor or reason |
| --- | --- | --- |
| `packaging/install.sh` | deleted | The generated `install.sh` of `right-release direct-release finalize`, published at the release. Its activation step is `legion update --activate --confirm`; its health check is `legion update --status`. |
| `packaging/install.ps1` | deleted | The generated `install.ps1` of `right-release direct-release finalize`, with the same activation and health check. The Windows journey steps in `go.yml` now install through `legion update --from`. |
| `scripts/ci/publish_release.sh` | deleted | The `release` job of `.github/workflows/go.yml`: it checks the tag is `v<version>` and new, the programs are signed and `SHA256SUMS` lists 4 archives, finalizes the direct release and runs `gh release create`. |
| `scripts/ci/publish_gate.sh` | deleted | Rehearsed `publish_release.sh` against a stand-in `gh`. The policy check is `xtask publication-gate` in job `unsigned`, and `internal/xtask/publication_test.go` covers it. |
| `scripts/ci/private_install.sh` | deleted | Tested `install.sh` against a private release. The generated installers read `GITHUB_TOKEN`; `legion update` is covered by `internal/legioncli/update_private_test.go`. |
| `scripts/ci/private_install.ps1` | deleted | Tested `install.ps1` and `legion update` against a private release. Same successors as `private_install.sh`. |
| `scripts/ci/private_release_server.py` | deleted | The stand-in release server of the two private-install scripts. |
| `scripts/release/macos/LegionInstaller.swift`, `scripts/release/macos/test-fixed-install.py`, `packaging/macos/dev-sign-manifest.json` | deleted | A macOS installer app that nothing in the repository built or shipped, its Python test and the test's input. macOS installs through the generated `install.sh`. |
