# Distribution channels

Primary public distribution is one branded PowerShell bootstrap command. GitHub Pages hosts
the custom-domain wrapper; immutable GitHub Releases own signed native payloads. Current channel state is recorded in
`packaging/channels.json`.

No package-manager or vendor distribution lane is supported.

`release/distribution-contract.json` is machine publication SSOT; product architecture lives in
`docs/LEGION-DISTRIBUTION-AND-CLIENT-INTEGRATION.md`. RightKit Release owns shared bootstrap,
signed-manifest, immutable GitHub publication, & transaction primitives. Legion owns activation.

## Local install (not published)

`packaging/install.sh` installs a release tree under the user's home with no `sudo`, from a local
archive (`--archive FILE`, SHA-256 required) or from a checkout (`--from-source DIR`, needs Go). It
runs `legion update`, which verifies, stages, swaps `current`, registers each detected harness and
restores the previous release when activation fails (contract C10, amendment of 15 December 2026).
Nothing here is a public channel: no release, installer URL or plugin branch is published, and the
script downloads nothing.

    sh packaging/install.sh --from-source . --non-interactive
    legion update --rollback --confirm

`packaging/install.ps1` is the same on Windows (`-Archive FILE` as a `.zip`, or `-FromSource DIR`),
under PowerShell 7 or Windows PowerShell 5.1, with no administrator rights:

    powershell -ExecutionPolicy Bypass -File packaging\install.ps1 -FromSource . -NonInteractive
