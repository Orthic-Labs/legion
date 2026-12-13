# Go tools for review evidence

These six commands inspect supplied evidence. Record the checkout revision & Blueprint generation with each review. This guide describes source behavior. Runtime verification is pending.

---

## lg-audit-scope

Usage: `lg-audit-scope <commit-sha> [--workspace-uses FILE] [--go-variants FILE --go-requirements FILE [--go-packages FILE]]`

**Input**

- First argument: full 40- or 64-character lowercase hex SHA. Otherwise exit 2.
- Options follow as flag/value pairs, each at most once. Unknown or repeated options exit 2.
- Stdin: NUL-separated `git ls-tree -rz --full-tree <sha>` output for that SHA. Limit 64 MiB. A SHA width that differs from the tree's object ids exits 2.
- `--workspace-uses FILE`: JSON array of objects with exactly `workspace` and `uses` keys. Duplicate, unknown or missing keys and trailing data are rejected.
- `--go-variants` and `--go-requirements` must be given together, or exit 2.
  - Variants: `{"expected":[...],"observed":[...]}`. Entries take `module`, `goos`, `goarch`, `tags`, `cgo`, `check`; observed entries also take `revision` and `evidence`.
  - Requirements: `[{"module":...,"checks":[...]}]`, both fields required.
- `--go-packages FILE` is valid only with both Go matrix flags, or exit 2.
  - The file is one JSON object with `revision`, `treeDigest`, and `variants`.
  - Each variant row has `variant` with `module`, `goos`, `goarch`, `tags`, `cgo`, `check`, plus `imports` and `packages`.
  - `imports` is an independently declared primary-import array. `packages` is a JSON array of `go list` objects with primary module metadata. Missing module identity creates a gap. Matching paths alone cannot authenticate a checkout.
  - `revision` and `treeDigest` must match the declared scope. Duplicate or unknown variant rows are invalid and exit 2. Missing variant evidence is reported as a gap.

**Output**

One indented JSON object, `schemaVersion` 1, `kind` `legion-audit-scope`.

- `claim`: "inventory only: no coverage, no revision authentication, no PASS verdict".
- `declaredRevision`, `treeDigest`, `scope`, `links`, `submodules`.
- `workspaceMembership`: only with `--workspace-uses`.
- `goVariantGaps`: only with the paired flags. Required checks missing from expected, plus expected-against-observed reconciliation at the declared revision.
- `goPackageGaps`: only with `--go-packages`. Package reconciliation uses independently declared `imports` against supplied `packages` for each expected variant.

**Exit codes:** 0 on success, including when gaps are reported. 2 for bad arguments, unpaired variant flags, oversized or unparseable input, bad observation files.

**Does not prove** revision authenticity, that any check or build ran, or path coverage. Workspace uses, variant observations, and package evidence are caller declarations. Empty gaps do not prove execution or authentication.

---

## lg-audit-shell

Usage: `lg-audit-shell --inventory <file> --digest <sha256:hex> [--report <file>] [--candidates <file>]`

**Input**

- `--inventory` and `--digest` are required; no positional arguments. `-h`, `--help` or `help` alone prints usage, exit 0.
- `--inventory` is bound by `audit.BoundShellScope` to the independently supplied `--digest`, with selector `audit.ShellDefaultSelector`.
- `--report`: raw `shellcheck -f json` output, parsed against the selected paths.
- `--candidates`: one full root-based JSON array (valid UTF-8; `null` rejected). Each element is checked against its array index.
- Each file is limited to 64 MiB.

When both files are supplied, `rawPairs` counts matching, different, missing, extra, duplicate & non-digestible raw records by ordinal. `invalidCandidate` counts entries without a decodable anchor. Raw matches compare only the record bytes after normalization. They can coexist with a mismatched candidate ID or path. Candidate matches describe internal consistency only. A difference in the independent report stays visible even when the candidate matches its own raw data.

**Candidate root array**

- Element fields: `id`, `path`, `line` (the last two may be null), `ruleId`, and `source` (`recordOrdinal`, `raw` object text, `tool`, `ruleId`, `rawFindingDigest`), plus `evidence`: exactly one object with `rawFindingDigest`, `path`, `line`.
- Not an object, or a missing field: `unresolved`.
- `recordOrdinal` differs from the array index: `mismatched`.
- Otherwise the anchor is compared to selected paths (`audit.CompareShellAnchor`). On a match, `verifyCandidateEvidence` runs:
  - tool not `shellcheck`, undecodable fields, or `raw` failing `audit.ShellRawDigest`: `unresolved`.
  - rule, path or line differing from the anchor, or `audit.VerifyShellDigests` failing: `mismatched`.
  - otherwise: `matched`.

**Output**

One indented JSON object, `schemaVersion` 1, `kind` `legion-audit-shell`.

- `claim`: "counts only: inventory digest match does not prove ShellCheck ran, coverage unknown, no PASS verdict".
- `coverage`: always `unknown`. `digestVerified`, `selectedPaths`, `oversizePaths`.
- `report`: always present. `supplied`, `records`, `resolved`, `unresolved`; zeros when not supplied.
- `candidates`: only with `--candidates`. `records`, `matched`, `mismatched`, `unresolved`; the outcomes sum to `records`.

**Exit codes:** 0 on success. 2 for invalid arguments, unreadable input, a digest that does not bind, a rejected report, or a candidate file that is not a valid root array. Errors print an error class only. A mismatched or unresolved candidate is counted and does not exit 2.

**Does not prove** that ShellCheck ran, that the digest is authentic (caller-supplied), coverage, or PASS. Nothing is executed.

---

## lg-receipt-check

Usage: `lg-receipt-check -receipt <receipt.json> -expected <expected.json> [--result <result.json> | --provider-result <provider.json>]`. Both `-flag` and `--flag` forms are accepted.

**Input**

- `-receipt` and `-expected` are required; `-result` is optional and standalone. Positional arguments or flag errors exit 2.
- Omitting required flags, repeating a path across inputs or pointing two inputs at the same file exits 2.
- Each file is read bounded to 1 MiB and must not be empty.
- `-expected`: exactly nine string fields (`requestId`, `providerId`, `repositoryId`, `contract`, `planDigest`, `planSignature`, `inventoryGeneration`, `inventoryDigest`, `denominatorDigest`) plus unsigned integer `denominatorCount`. Extra, missing or duplicate fields are rejected. It must come from a source independent of the receipt.
- `-result`: exactly five fields: `resultDigest` and `status` (strings), `complete` (`true`/`false`), `gaps` and `requiredGaps` (string arrays). Missing, unknown, duplicate or `null` fields, invalid UTF-8 and trailing data are rejected. The caller derives these from the host result, not the receipt.

**Output**

With `--provider-result`, supply the Rust ProviderResult JSON object using snake_case keys. The command removes `details.executionReceipt` before computing a canonical SHA-256 digest. It compares the supplied receipt, result fields & declared coverage against the independent expectation. Finite floating-point detail values use the pinned serializer’s decimal thresholds. Duplicate JSON keys & non-finite values are rejected. A structural match cannot establish that review work ran.

Without `--provider-result`, stdout contains these lines.

- `structural binding: match`, or `structural binding: mismatch (N problems, values withheld)`.
- With `-result`: `result semantics: match` or `... mismatch (N problems, values withheld)`, then `result digest: supplied, not computed`.
- Always last: `authentication: unverified`, `execution: unknown`, `coverage: unknown`.

Input rejections print one line to stderr, exit 1, and nothing to stdout.

`audit.ValidateReceiptSemantics` checks: receipt schema version and kind; a non-blank result digest equal to the receipt's; a known provider status equal on both sides; `complete` and `gaps` (in order) equal. A complete result must have status `ok` or `complete`, no gaps and no required gaps. Every required gap must appear in `gaps`.

**Exit codes:** 0 when binding matches and any given semantics match. 1 for any mismatch or malformed or unreadable input. 2 for bad flags, or two inputs naming one file.

Neither mode authenticates signatures or proves execution or coverage. Only `--provider-result` computes the digest from the result. Both compare `planSignature` as a value.

---

## lg-verify-skills

Usage: `lg-verify-skills [--eval-inventory] [repo-root]`

- `repo-root` defaults to `.`; it must be an existing directory per `Lstat`, so a symlinked root exits 2. More than one root exits 2. `-h`, `--help` or `help` prints usage, exit 0.
- Checks `skill-library/` against its manifest, and skill aliases against the pinned library lock. `--eval-inventory` adds the eval section.
- Output: one indented JSON object, `schemaVersion` 1, `kind` `legion-skill-verify`, with `proof` (fixed note: no install, model or host proof), `ok`, `devSource`, `pinnedAlias`, and with the flag `evalInventory`.
- `ok` is true only if the checks pass. A library integrity failure sets `error`, makes `ok` false, and appears in `devSource.problems`, so the run exits 1.
- Exit: 0 pass; 1 a check reported problems; 2 invalid or unreadable input or a stdout write error.
- **Does not prove** eval cases run, model behaviour, installation, or host behaviour. The eval inventory reads declared files only.

---

## lg-skill-evidence

Usage: `lg-skill-evidence [repo-root]`. No flags. `-h`, `--help` or `help` prints usage, exit 0.

- Output: one indented JSON object, `schemaVersion` 1, `kind` `legion-skill-evidence-inventory`, with `proof`, `skills`, `staticChecks`, and `counts` (`passed`, `failed`, `unverified`). It is written before exit is chosen, so stdout carries a report for exit 0, 1 and 2 alike.
- Exit, in order: any failed check gives 1; otherwise any unverified check, or zero passed checks, gives 2; otherwise 0. Invalid arguments and errors before the report give 2.
- **Does not prove** that skills behave with a model or execute, or that a literal text assertion reflects real behaviour.

---

## lg-compare-providers

Usage: `lg-compare-providers BEFORE.json AFTER.json`

- Exactly two regular files, each at most 16 MiB. Any `-`-prefixed argument is rejected, except lone `-h` or `--help`, which exits 0.
- Output: indented `registry.Compare` JSON (`added`, `removed`, `changed`), written even when differences exist. Catalog metadata only; no Audit verdict.
- Exit: 0 identical; 1 any difference; 2 invalid input, usage or write error.
- **Does not prove** that a changed provider is safe, or that catalog metadata is accurate.
