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

Windows signing lives in RightKit's `right-package` only: this repository keeps
no signing script and never calls `signtool` itself (contract C10, 28D-1).
`right-package sign FILE` signs one file with Microsoft Artifact Signing
(`signtool` and the Azure.CodeSigning dlib, RFC 3161 timestamp), then checks it
with `signtool verify /pa /v`, and exits non-zero on any failure.

Its inputs are `AZURE_CLIENT_ID`, `AZURE_TENANT_ID`,
`AZURE_ARTIFACT_SIGNING_ENDPOINT`, `AZURE_ARTIFACT_SIGNING_ACCOUNT` and
`AZURE_ARTIFACT_SIGNING_PROFILE`; `AZURE_SIGNTOOL_PATH` and
`AZURE_CODESIGN_DLIB_PATH` name the tools when they are not in their usual
folder. It signs in with the certificate in `AZURE_CLIENT_CERTIFICATE_PATH`, or
in CI with the job's own `azure/login`. `packaging/README.md` has the commands.

name: Legion Windows signing

steps:
  - name: Sign and verify
    run: go run github.com/bogusyogi/rightkit/r2-upload/cmd/right-package@3d254714dec9f3710fdc3a72bffc50d3fc969de2 sign "dist\native\windows-x86_64\legion-<version>\bin\legion.exe"
For ARM64, run the same step against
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
