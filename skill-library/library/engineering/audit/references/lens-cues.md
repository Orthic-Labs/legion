# Lens cues + CodeRabbit absorption

The cue lists of the lens plan (`internal/audit/lens_plan.go`) reach every reviewer through its frozen
questions. This file carries the longer form of those cues. The absorption table is the ownership map
proving no separate CodeRabbit round is needed.

## CodeRabbit absorption (no separate CodeRabbit round)

`/audit` covers CodeRabbit's review surface across existing lenses — running the CLI afterward is
redundant. The mapping (own it; if a CodeRabbit class isn't here, the lens is under-running, not the
audit under-scoped):

| CodeRabbit class | Owned by lens |
|---|---|
| Logic bugs, edge cases, races, unhandled errors, resource leaks, regressions | `correctness` (the fold) — backed by `tsc`/lint + tests |
| Security (injection, authz/IDOR, secrets, SSRF, crypto) | `security` + the scanners (`gitleaks`/`semgrep`/`audit`) |
| Performance (N+1, re-renders, blocking I/O, bundle) | `performance` (static cues; a measurement exists only as imported native evidence) |
| Best-practice / code smells / duplication | `ai-slop` (+ `jscpd` dup) |
| Over-engineering / dead flexibility / cut suggestions | `minimize` (full ponytail) |
| Missing tests / CI / coverage gaps | the file list and the stored Gate result (existence and behavior) + `/commit` coverage-on-the-change check (CodeRabbit's "you changed code, nothing tests it") |
| Diff-awareness (review just the change) | `legion audit units <run> --changed-from <commit>` |

CodeRabbit's edge is that it *runs a suite of OSS analyzers and is diff-aware by default* — `/audit`
matches the first with its own scanner pool (`gitleaks`/`tsc`/`eslint`/`knip`/`jscpd`/`semgrep`/…) and
the second with `--changed-from`. What it does NOT do that the CLI also does: post inline GitHub PR
comments. If you want PR-inline delivery specifically, use the host's PR review flow, if any (CodeRabbit as an external reviewer is retired); that is not a coverage gap in `/audit`.

## Lens cues (high-signal heuristics, applied within the relevant lens)

Versioned semantic patterns for existing lenses are defined in [`pattern-cards.md`](pattern-cards.md); the native packet selects only cards owned by its current lens. These cards require source traces and explicit falsifiers, and unresolved traces remain unknown.

- `ai-slop` / `minimize`: swallowed exceptions (catch only to log + continue), functions with >3 boolean args, single-implementation interfaces that only forward, comments that restate the code, **identical comment blocks repeated across files** (LLM copy-paste tell), commented-out code blocks.
- `ai-slop` (things that do not exist; check each against the lockfile, the installed version's types or the repository, never from memory): an imported package absent from the manifest or lockfile, or present under a name whose publisher, age or purpose does not match the use; a method, option, parameter or config key the installed version does not have; code written for a different major version than the lockfile pins; an import of a project file, function, environment variable, route or column that is not there; a comment citing a standard, benchmark or issue that cannot be found. Each is a correctness or security finding with the missing thing named, not a style note.
- `ai-slop` (fake completeness, on a production path): a stub that returns a constant, an empty collection, `true` or a mock; a handler that accepts input and discards it; hard-coded sample data where a query or call belongs; UI wired to nothing; a fallback that reports success after the real operation failed; a test that asserts only that a mock was called or that the code did not throw. A `TODO` alone is not a finding; the reachable unfinished behaviour is.
- `security` (agent and model-driven code): an authorisation rule that exists only in a prompt, a system message or a tool description, with no check in code at the effect; retrieved pages, repository files, tool output or stored memory concatenated into instructions with no data boundary, so their text can redirect the agent; a memory or note store that any tool result can write and every later run trusts; a tool that performs an external or persistent effect with no allow-list, no confirmation and no budget. Report the reachable effect, not the missing best practice.
- `correctness` / `resilience` (whole paths): for each entry point that ends in a durable or external effect, follow one real path through validation, authorisation, core logic, the effect and its failure handling, across process and IPC boundaries. A defect that only exists between two individually correct units is found here and nowhere else.
- `correctness` / `ai-slop` (suppressions and doubles): a lint or type suppression, a skipped test or a mocked collaborator is a lead. It becomes a finding only when the thing it hides is named: the state the suppressed rule would have caught, or the behaviour the mock never exercises. Do not report every suppression.
- `minimize`: tool sprawl — two deps doing the same job (e.g. two HTTP clients) or conflicting versions of a core lib (read the `outdated` + dependency list).
- `architecture`: stack suitability (is the tech overkill/misfit for the domain?) and the file list — absent tests / CI / lockfile / LICENSE are findings only when the list shows the absence, and a missing unit-test file alone is not one.
- `doc-drift`: compare doc/JSDoc/docstring params against the actual signature; flag empty docstrings that only restate the name; check README setup commands/env vars still exist.
- `doc-drift` (plan-implementation drift — the inverse direction): sweep `docs/plans/` + design docs for named symbols/identifiers and grep the tree — an approved plan whose symbols have ZERO code hits is drift, deterministic to detect. Same for commit-claim drift: when a recent commit/changelog claims "fix X", enumerate every path X implicates and verify each — a fix covering one of three paths is an open finding, not a fixed one. Public/marketing-claim files (GTM docs, site copy in-repo) are in scope: a shipped claim the code disproves is a launch-blocker class.
- `doc-drift` / `correctness` (business-constant consistency — verify-before-propagate as a lens): grep propagated values (prices, seat/device counts, wake word, version strings, URLs, key IDs) across code + tests + docs + config; any divergence is a finding citing both loci. Cheap and greppable.
- `correctness` / `performance` (desktop/Tauri targets): apply the concurrency/lock-discipline + IPC-waterfall cue sets in `references/desktop-tauri-checklist.md` §1-§2 — `Mutex::lock().unwrap()` in async, locks held across `.await`/transactions, sync `#[tauri::command]` doing I/O, missing `spawn_blocking`, sequential `await invoke()` chains, event→full-refetch storms. Every cue is one `rg` away.
- `performance` / `data-safety` (embedded-DB targets — SQLite/SQLCipher in deps): apply `references/sqlite-local-first.md` — PRAGMA posture, WAL checkpoint policy + placement, FTS5 UNINDEXED invariants, leading-wildcard LIKE, missing ANALYZE, EXPLAIN-QUERY-PLAN regression tests, unbounded history growth.
- `resilience` / `data-safety` (observability — can a prod failure be *diagnosed*, not just logged?): catch blocks that swallow an error with NO log AND no telemetry (silent catch — distinct from the `ai-slop` log-only cue: this leaves zero signal), production entry points with no crash reporter (Sentry/Crashlytics) initialized, and PII/secrets leaking into log or telemetry payloads (full request bodies, tokens, emails). Greppable: `catch {}`/`catch(e){}` with no report/log call inside; analytics/log calls passing a raw request/user object.
- `security` (desktop): env-var escape hatches + Tauri config posture per `references/desktop-tauri-checklist.md` §3-§4 — release-reachable `std::env::var` behavior switches without `#[cfg(debug_assertions)]`, prod CSP with dev origins, the `legacy.tauri.contract-mirror` and `legacy.tauri.capabilities` rows of `facts.json` for the uncalled-handler surface and broad-grant flags (allow-all/default on fs·shell·http·process, shell exec/spawn, wide `**` scopes) + exposed-command count.
- `security` (positive assurance): answer a fixed question set WITH grep evidence, not just emit findings — does anything disable TLS/cert-validation? does any secret/token reach a log sink? do all mutating routes/commands enforce auth/validation? A cited clean answer is a deliverable; silence is not.
- `security` (invariant falsification): extract THIS app's own stated security invariants from its docs ("renderer receives opaque grants", "history never leaves the device"), then test each against the command/IPC/network surface. A doc-drift × security hybrid — the app's claims are the checklist.
- `correctness` (test quality): tests that assert source-code substrings or are snapshot-only are FALSE coverage — classify, don't count. A critical subsystem with no behavior-level test is a finding; so is an `unsafe` cluster with no error-path test.
- `correctness` (SPEC fidelity): compare each explicit requirement or acceptance criterion with
  observable behavior through its public interface. Mark `missing`, `partial`, `wrong`, or
  `unrequested` behavior separately; cite exact requirement and implementation loci. Do not infer
  requirements from a preferred design.
- `correctness` (test quality): prefer behavior-level assertions, independently
  derived expected values, and real DI/framework seams. Flag excessive internal mocks,
  implementation-detail assertions, source-substring tests, snapshot-only coverage, and tests that
  are likely to fail on harmless refactors or pass while behavior is wrong.
- `ai-slop` (STANDARDS): compare code against supplied repository-local standards, lint/config
  policy, documented exceptions, and ADR conventions. Apply contextual design cues — feature
  envy, data clumps, primitive obsession, repeated dispatch, and shotgun surgery — only with
  evidence. Preserve valid DI seams and framework conventions; generic style preference is not a
  standard.
- `ai-slop` / `minimize`: apply an interface-complexity and deletion test before suggesting an
  abstraction be removed: inspect callers, implementations, contracts, extension points, and
  behavior added by wrapper. Cite ADRs or exceptions that justify the shape.
- All semantic lenses: classify finding provenance relative to frozen diff as `introduced`,
  `pre-existing`, or `unknown` (unknown when baseline is unavailable). Summarize change risk as
  `reversible`, `one-way`, or `unknown`, including blast radius and before/after evidence when
  available; remediation stays bounded and actionable.
- `correctness` (test shape, leads only): `NO_ASSERTION` (a test that asserts nothing), `SNAPSHOT_ONLY`,
  `SUPPRESSED` (skipped, ignored or `.only`). Name what goes unprotected before calling one a finding.
- `security` (manifests, leads only): `preinstall`/`postinstall` lifecycle scripts and git or tarball
  dependencies without a pinned commit or digest.
- `minimize` (leads only): a `shortcut:` or `ponytail:` marker with no upgrade condition is a
  `no-trigger` advisory, never a defect by itself.
- `security` / `minimize`: read `debt_markers.meta` — surface `ponytail:` shortcuts with no upgrade trigger and TODO/FIXME density.
- `security` (app-level — beyond the scanners): reason over the application-security taxonomy in `references/security-checklist.md` (100 checks: authn, authz/**IDOR**, injection classes, XSS/CSP, CSRF/CORS, **SSRF**, crypto, uploads, API hardening). The scanners catch secrets/CVEs/SAST patterns; this catches the *logic* they miss. Every finding still needs a real `file:line`. Deterministic backers where the project configures them: `eslint-plugin-security`, semgrep app-sec rulesets — absent tool = NOT-SCANNED, never "clean".
- `performance` (static, catch concrete risks — a measurement exists only as imported native evidence): React re-render hazards include unstable Context values, inline object/array/arrow props to memoized children, state/context lifted so unrelated consumers rerender, components declared inside another component's render, index keys, unvirtualized large lists, and expensive derived work repeated in render. Do not recommend adding `React.memo`, `useMemo`, or `useCallback` from absence alone: establish a measured or clearly hot path with profiling evidence, and check whether React Compiler is enabled and already handles memoization. Deterministic backers (if configured in eslint): `@eslint-react/no-unstable-context-value`, `react/no-unstable-nested-components`, `react/no-array-index-key`, `react-hooks/exhaustive-deps`.
- `performance` (full-stack — the cue above is FRONTEND-only): for the server side the static lens is blind to, reason over `references/performance-checklist.md` — **database (N+1 / missing indexes / full-table loads / no pooling)**, network waterfalls + un-parallelized requests, caching strategy (Cache-Control, server/edge/SWR, invalidation), bundle/assets (code-split, tree-shake, image/font), backend (blocking I/O, cold starts, background jobs), and Core Web Vitals (LCP/CLS/INP + a CI perf budget). N+1 and missing indexes are the highest-yield catches and are greppable (ORM calls inside loops, query sites without an index migration).
