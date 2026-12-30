# Audit execution contract

## Ordinary evidence

`legion audit <root>` selects checks from the embedded registry & freezes its own inventory. It requires neither Blueprint nor a running service. A Blueprint graph can help locate consumers. Its absence or age never narrows the frozen scope. Use [the manual](manual.md) & [review protocol](lens-subagents.md) for the ordinary workflow.

The Go binary owns fixed audit-only scanners. It refuses a repository tool as a replacement for a host tool. Missing tools, unverified inputs, timeouts, unexpected exits & malformed or truncated results remain GAP. An optional check can report findings even when its absence would not block a verdict. Tool outputs & provider outputs live under `tools/` & `checks/`. Keep private inputs & original records local.

When a project has a gate, use only the stored evidence for that commit & tree. A dirty tree, missing workspace result, stale artifact or missing required target remains GAP. A passing preflight alone cannot establish a passing test, typed analysis, race check or rendered UI. Never execute repository scripts, shell strings from configuration, builds or project tests to improve an audit score.

### Owner reports

A gate can store `audit/<check>.json` in a workspace's hashed artifacts. The reader checks the file digest, check ID, commit, tree, workspace, required matrix, tool identity, command, exit, configuration, target, inputs, exclusions & diagnostics. One result is required per declared cell. To verify report ownership, the reader queries `gate preflight <root> --commit <commit> --dry-run`. This reads each workspace's input list without running checks. An input shared by several workspaces needs evidence from each. A missing list or an input outside the workspace leaves a gap. A project file merely named like a report has no authority.

The owner declares every required target before it measures results. Store one report per check & owning workspace. This abbreviated Android example shows the format. The placeholders must come from the actual build. Listing only a successful variant, fabricating a result or copying a file into a finished gate folder cannot establish coverage.

```json
{
  "schemaVersion": 1,
  "kind": "legion-target-report",
  "check": "code.android.lint",
  "commit": "<full commit>",
  "tree": "<Git tree>",
  "workspace": "app",
  "required": ["app:debug"],
  "results": [{
    "id": "app:debug",
    "tool": "android-lint",
    "version": "<observed version>",
    "target": "app",
    "variant": "debug",
    "configuration": "debug",
    "command": ["lint", "<actual arguments>"],
    "exitCode": 0,
    "status": "complete",
    "inputs": {"app/src/main/AndroidManifest.xml": "sha256:<64 hex digits>"},
    "excluded": [],
    "diagnostics": []
  }]
}
```

Record the exact argument vector, every applicable input path & its frozen digest. Empty diagnostics require a completed check. For each diagnostic supply `rule`, `severity`, `message`, an input `path` & a one-based `line`. Never put credentials in command arguments. The report belongs to the artifact manifest returned by `gate stored <root> --commit <commit> --to build`. A green build without this artifact cannot fill an owner-report gap.

- Python compile, type, test & package results bind the environment & selected source hashes. Ruff alone shows lint. A package result must cover its manifest.
- Source accounting records each file's language. Native coverage requires every applicable phase in `requiredPhases` for each file, workspace, target, variant & configuration. For example, a Go test cannot satisfy vet & a Rust build cannot satisfy Clippy. Project scripts supply names only. C & C++ require compiler, lint, analyzer, sanitizer & test evidence with a matching compilation database. PHP & Ruby each require package, lint, type, test & security results.
- For an app with a `journeys.toml`, the gate runs `qa-journeys verify <result.json> --root <checkout> --stored <record>` on the host of the run and stores what it prints as `journeys` in the result. Use one result per journey: `tool` is `qa-journeys`, `phase` is `journey`, `variant` is the journey id, `target` its platform, `framework` its app, `configuration` the `journeys.toml` path, and `testStatus` is `pass`. Legion accepts schema `rightkit.journeys.go/3` only, for the audited commit and tree, with the manifest digest equal to the frozen `journeys.toml`. A journey that verify did not print as passed leaves a gap. So does a `dev` journey listed in `app_build_not_checked`, and a run of an installed or signed build. Physical OS checks require explicit authorization.
- Typed Kotlin requires its pinned analyzer & typed, generated-source and classpath evidence. JVM, Android, Apple, .NET & Rust results retain their platform-specific targets. For Rust include `rust.package`, `rust.targetTriple`, `rust.profile`, `rust.features.mode`, `rust.toolchain` & `rust.buildConfigDigest`. The triple must match `target`. The default feature set uses `<package>:<profile>:default` for `variant`. Rust unsafe inventory needs its own `cargo-geiger` observation.
- Compatibility compares a declared baseline with bound producer & consumer files. Policy records need an owner, authority, disposition, unexpired evidence & a matching declaration. Capability ownership records retain the expected & observed owner.
- For `docs.contract`, attach `docClaims` to the gate result. Bind each claim to a whole-line authority quote, a consumer quote in a different file, a baseline input, a reason & a status of `verified` or `contradicted`. Cover every selected document in each owning workspace. A verified claim leaves unresolved citation gaps visible.
- A local SARIF document can supply candidates. Verifying it also requires a matching gate producer, version, successful invocation & frozen source locations. For a Detekt process Legion runs directly, its private output file, exact command, observed version & exit provide invocation evidence when the reporter omits it.

### Review boundaries

The host creates fresh reviewer contexts. The binary validates & merges their evidence. It does not call a model. No reviewer can certify deterministic execution. Missing bodies, contexts, corroborating observations or accepted answers stay visible. Do not send sensitive source to an unapproved service. Do not replace private inputs with synthetic evidence.

Report web captures only from Legion's contained Chrome for Testing. Use installed native build evidence through the app's approved QA route. A web preview cannot establish installed desktop coverage.

`legion verify <run>` also accepts an ordinary or historical audit folder. Without a run folder, `legion verify` retains its task checks.

## Signed compatibility route

Use only when an existing release or historical workflow explicitly needs signed artifacts. Keep these files separate from ordinary evidence.

```sh
legion audit <root> --out <signed-run>
legion audit verify <signed-run>
legion audit gate --run <signed-run> --profile release
```

The signed path writes its own plan, provider receipts, execution records, journal, JSON report & SARIF. `--plan-only` stops after the signed plan. For a supported prior plan use `legion audit <root> --plan <plan-file>` with the associated authenticated inventory. Consult `legion audit --help` for supported flags. Preserve the original host authority & artifacts when checking historical runs.

A signature authenticates evidence. Release eligibility is the decision returned by the release gate. An ordinary run never grants it, even when all its checks pass.
