# Windows signing contract: windows-raw-exe-authenticode-before-portable-v1.
# Uses Microsoft Artifact Signing/SignTool with RFC3161 timestamping.

## Target identity

Each invocation must select exactly one target. The archive name, release
identity, signing receipt, and release architecture must agree:

| Legion architecture | Cargo target | Release architecture | signed file |
| --- | --- | --- | --- |
| `x86_64` | `x86_64-pc-windows-msvc` | `x64` | `bin\legion.exe` |
| `arm64` | `aarch64-pc-windows-msvc` | `arm64` | `bin\legion.exe` |

Never infer target identity from a host architecture or a filename. All three
raw EXEs are fully patched before signing, then copied byte-for-byte into the
portable ZIP. A receipt is valid only when it records exactly three files with
`Authenticode: Valid`, subject `CN=Damned Ventures LLC`, a trusted timestamp,
and each final SHA-256.

Windows signing lives in `@rightkit/release` only: this repository keeps no
signing script and never calls `signtool` itself. The one signer is the
module `node_modules/@rightkit/release/sign-windows.mjs`, run with `node`; it
signs each file with Microsoft Artifact Signing (`signtool` and the
Azure.CodeSigning dlib, RFC 3161 timestamp), then verifies it with
`signtool verify /pa /v`, and exits non-zero on any failure. It is not run
through the `right-release` command, whose guards are for app repositories
(contract C10, 15R-37).

Signing inputs use canonical `sign-windows.mjs` environment names:
`AZURE_CODESIGN_DLIB_PATH` (or `AZURE_ARTIFACT_SIGNING_DLIB_PATH`),
`AZURE_SIGNTOOL_PATH`, `AZURE_ARTIFACT_SIGNING_METADATA` (or the three of
`AZURE_ARTIFACT_SIGNING_ENDPOINT`, `AZURE_ARTIFACT_SIGNING_ACCOUNT` and
`AZURE_ARTIFACT_SIGNING_PROFILE`). Credentials come from the environment,
workload identity or the Azure CLI.

Over SSH there is no desktop logon session and the Azure CLI's token cache
cannot be read, so `sign-windows.mjs` runs `signtool` and `az` inside the
signed-in desktop session through a scheduled task: two tasks per file, headless
since 0.6.115. Node must be on `PATH` of the SSH session. `packaging/README.md`
has the commands.

name: Legion Windows signing

steps:
  - name: Sign and verify
    run: node node_modules/@rightkit/release/sign-windows.mjs --receipt ".right-release\receipts\windows-x86_64-raw-exe.json" "dist\native\windows-x86_64\legion-<version>\bin\legion.exe"
  - name: Verify again
    run: node node_modules/@rightkit/release/sign-windows.mjs --verify-only "dist\native\windows-x86_64\legion-<version>\bin\legion.exe"

For ARM64, run same two steps against
`dist\native\windows-arm64\legion-<version>\bin\legion.exe` & select the
`aarch64-pc-windows-msvc` target at assembly time.

receipt:
  path: .right-release/receipts/windows-<architecture>-raw-exe.json
  requiredFields: [schema, files, file, after.sha256, authenticode, subject, timestampPresent]
  requiredFileCount: 3
  requiredValues:
    schema: 1
    authenticode: Valid
    subject: "CN=Damned Ventures LLC"
    timestampPresent: true

portablePackage:
  command: pnpm windows:package -- --architecture x86_64 --signature-receipt .right-release/receipts/windows-x86_64-raw-exe.json --require-signature
  alternateCommand: pnpm windows:package -- --architecture arm64 --signature-receipt .right-release/receipts/windows-arm64-raw-exe.json --require-signature
  archive: legion-<version>-windows-<architecture>.zip
  channel: BLOCKED_UNTIL_QUALIFIED

failClosed:
  - "Missing signtool.exe, Azure signing client, metadata, identity, or timestamp fails the step."
  - "A missing, stale, invalid, or digest-mismatched receipt never becomes signed evidence."
  - "Unsigned/local-build provenance remains blocked and cannot produce a publication grant."

documentation:
  - "The release job must use the current Microsoft Artifact Signing integration metadata."
  - "Verify the downloaded final artifact, not only the pre-upload path."
  - "Bind the signed digest, target triple, provenance, and qualification receipt to the release manifest."
