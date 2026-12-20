# Audit execution contract

## Ordinary evidence

`legion audit <root>` selects checks from the embedded registry & freezes its own inventory. It requires neither Blueprint nor a running service. A Blueprint graph can help locate consumers. Its absence or age never narrows the frozen scope. Use [the manual](manual.md) & [review protocol](lens-subagents.md) for the ordinary workflow.

The Go binary owns fixed audit-only scanners. It refuses a repository tool as a replacement for a host tool. Missing tools, unverified inputs, timeouts, unexpected exits & malformed or truncated results remain GAP. An optional check can report findings even when its absence would not block a verdict. Tool outputs & provider outputs live under `tools/` & `checks/`. Keep private inputs & original records local.

When a project has a gate, use only the stored evidence for that commit & tree. A dirty tree, missing workspace result, stale artifact or missing required target remains GAP. A passing preflight alone cannot establish a passing test, typed analysis, race check or rendered UI. Never execute repository scripts, shell strings from configuration, builds or project tests to improve an audit score.

### Owner reports

A gate can store `audit/<check>.json` in a workspace's hashed artifacts. The reader checks the file digest, check ID, commit, tree, workspace, required matrix, tool identity, command, exit, configuration, target, inputs, exclusions & diagnostics. One result is required per declared cell. A project file merely named like a report has no authority.

- Python compile, type, test & package results bind the environment & selected source hashes. Ruff alone shows lint. A package result must cover its manifest.
- Source accounting records each file's language. Native coverage requires every applicable phase in `requiredPhases` for each file, workspace, target, variant & configuration. For example, a Go test cannot satisfy vet & a Rust build cannot satisfy Clippy. Project scripts supply names only. C & C++ require compiler, lint, analyzer, sanitizer & test evidence with a matching compilation database. PHP & Ruby each require package, lint, type, test & security results.
- For installed apps, attach a RightKit QA v4 bundle to the gate result. Bind the config & installed binary digests, app, platform, scenario & time interval. Every named scenario must have a passing check. A skipped check leaves a gap even when the overall bundle says it passed.
- Typed Kotlin requires its pinned analyzer & typed, generated-source and classpath evidence. JVM, Android, Apple, .NET & Rust results retain their platform-specific targets. Rust unsafe inventory needs its own owner observation.
- Compatibility compares a declared baseline with bound producer & consumer files. Policy records need an owner, authority, disposition, unexpired evidence & a matching declaration. Capability ownership records retain the expected & observed owner.
- A local SARIF document can supply candidates. Verifying it also requires a matching gate producer, version, successful invocation & frozen source locations.

### Review boundaries

The host creates fresh reviewer contexts. The binary validates & merges their evidence. It does not call a model. No reviewer can certify deterministic execution. Missing bodies, contexts, corroborating observations or accepted answers stay visible. Do not send sensitive source to an unapproved service. Do not replace private inputs with synthetic evidence.

Report web captures only from Legion's contained Chrome for Testing. Use installed native build evidence through the app's approved QA route. A web preview cannot establish installed desktop coverage.

## Signed compatibility route

Use only when an existing release or historical workflow explicitly needs signed artifacts. Keep these files separate from ordinary evidence.

```sh
legion audit <root> --out <signed-run>
legion audit verify <signed-run>
legion audit gate --run <signed-run> --profile release
```

The signed path writes its own plan, provider receipts, execution records, journal, JSON report & SARIF. `--plan-only` stops after the signed plan. For a supported prior plan use `legion audit <root> --plan <plan-file>` with the associated authenticated inventory. Consult `legion audit --help` for supported flags. Preserve the original host authority & artifacts when checking historical runs.

A signature authenticates evidence. Release eligibility is the decision returned by the release gate. An ordinary run never grants it, even when all its checks pass.
