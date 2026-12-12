# Stack parity loss checklist

Source review at `fbbcecb9`. Each proposed loss needs a reproducer & control before it can be counted as an observed regression.

## Verdict

"No useful audit coverage is lost" fails for Python today. Several prior excerpt risks are also confirmed for TypeScript, React, Tauri, Rust and Go. Nothing in this list retires until its row has run evidence on the real target.

## Python

Confirmed losses:

1. **Structure.** `architecture.structure` selects no `.py` files (`src/registry/providers.json:84-100`). The architecture producer has a Python branch (`native_providers/architecture/producer.rs:251`, `:836`) that this provider never reaches for a Python-only repo. Counterexample: a repo whose only source is `app/main.py`. Unknown: whether `architecture.core` (`providers.json:7`) covers `.py`. Its selector was not read.
2. **Dependency audit.** `legacy.security.python-dependencies` selects `**/pyproject.toml`, `**/requirements*.txt` and `**/setup.py` (`providers.json:5023-5030`). Correction: the excerpt omitted `requirements*.txt`. `legacy_checks/python_requirements.rs:164-165` rejects any input not named `requirements*.txt`. The caller turns that into a refusal (`legacy_checks/mod.rs:1211-1219`). Counterexample: a repo with only `pyproject.toml`. Even for requirements files, the binding states "exact-listed-pins-only; transitive dependencies not resolved" (`python_requirements.rs:221`).
3. **SAST.** Bandit was retired with "no Bandit-equivalent coverage claimed" (`native_providers/security/scanners.rs:32`). The Python SAST rules are the opengrep file `src/registry/rules/opengrep/legion-core.yml`, not `rules/opengrep/...` as the excerpt cited. It holds two rule ids, `legion-command-injection-shell` (line 2, languages line 3) and `legion-sql-interpolation` (line 14, languages line 15), and both list `python`. Runners are `security.opengrep` (`providers.json:6110-6128`) and `legacy.security.sast` (`providers.json:5318-5336`), both `sourceFilesAtLeast 1`. Unknown: the rule bodies were not read, so coverage of sinks such as `pickle.loads`, `yaml.load` or `subprocess` with `shell=True` is not shown.
4. **Scope.** `code.python` sets `examined` to `selected.len()`, the same value as `expected` (`native_providers/code/common.rs:176-184`). Correction: the excerpt said this applied to all tools. `code/tools.rs:579-582` records `lint-scope-unproven` for the `lint` command only. Type-check file scope is not recorded in this read.

Additional path omitted by the excerpt: `legacy.quality.types` selects `ts`, `tsx` and `py` (`providers.json:3159-3166`), check `types`. Its Python parser (`basedpyright --outputjson`, `legacy_checks/parsers.rs:360`) was not read.

Tools wired (confirmed): `code/evidence.rs:771-773` maps lint to ruff or flake8, type to mypy or pyright, and test to pytest. Missing-tool behavior is unknown.

Evidence to retire: a seeded mypy error, a seeded ruff violation, a `pyproject.toml`-only repo, a repo with a ruff-excluded file, and a missing-tool run. Each must show a finding or a gap, never clean.

## TypeScript, JavaScript and Node

Confirmed:

1. **False clean on `legacy.quality.types`.** `tsc()` (`legacy_checks/parsers.rs:362-374`) counts lines containing `error TS<digit>` and returns `ok(count)`. It takes no exit code. Counterexample: any tsc output without that pattern returns 0. For check `types`, the accepted exit set falls to the default `[0, 1, 2]` (`legacy_checks/mod.rs:1846-1847`), so an exit 2 with no diagnostic lines is parsed as clean. The native path rejects this (`code/javascript_sdk.rs:528` `tsc-unrecognized-output`, `:549` `tsc-exit-diagnostic-scope-mismatch`).
2. **Framework list.** The framework selector in `legacy.framework.major-suite` (`providers.json:2054-2115`) lists express, fastify and nest. A grep of `providers.json` for `hono`, `koa`, `wrangler` and `cloudflare` returns nothing. The excerpt's claim that the coverage floor requires Hono and Workers is unverified, because `audit-coverage.md` was not read.
3. **Lint label.** The ESLint branch requires a non-empty array (`legacy_checks/parsers.rs:208-210`). An empty `[]` falls to the ruff branch (`:225-233`), which labels it `legacy.lint.ruff`. The count of 0 is right and the label is wrong.
4. **Duplication floor.** `legacy_checks/registry.rs:108` hard-codes `--min-lines 20`. A grep of that file found no override.
5. **Node resolution.** `code/javascript_native.rs:62` defines `LOCKFILES` (pnpm, npm and yarn lockfiles). A grep of `providers.json` for `exports` and `esm` returns nothing, so there is no registry row for package exports or ESM/CJS resolution. Server tests fall under `legacy.quality.test` (`providers.json:2435`), whose selector was not read.

Unknown: the `code.javascript` selector (`providers.json:213`) and its `op` were not read. The excerpt's "op: always" is unverified. The selectors for `legacy.security.node-dependencies` (`:4932`) and `legacy.stack.node-outdated` (`:5605`) were not read.

## React, Vite, Tailwind and CSS

1. **`legacy.react.hooks-config`** (`providers.json:3223-3252`). Selector `anyDependency` on `react` and `react-dom` (`:3239-3245`). `requiredWhen: optional` is confirmed (`:3251`). Dispatch at `legacy_checks/mod.rs:2457`. Implementation `native_react_hooks` (`:3396-3425`) checks five hooks: `useState`, `useEffect`, `useMemo`, `useCallback` and `useContext` (`:3399-3405`). It runs only on files containing `import React`, `from 'react'` or `from "react"` (`:3398`). It flags a hook when the last `if (` precedes it and comes after the last `}` (`:3408-3411`). It emits `react.hooks.conditional-call` only (`:3414`).
   - Counterexamples by inspection: `useReducer`, `useRef`, `useLayoutEffect` and `useId` are never checked. Hooks after an early return, inside a loop, or after a ternary are not flagged. A file that gets hooks from a local re-export module with no `react` import is skipped.
   - Unknown: whether the last-brace heuristic misfires on correct code. No fixture was run.
2. Vite, Tailwind, CSS, accessibility and browser assertions were not validated in this pass.

Evidence to retire: a fixture covering each counterexample above, with expected findings frozen from source before any run.

## Tauri

1. **Frontend calls are never scanned.** `legacy.tauri.capabilities` (`providers.json:5773-5777`) and `legacy.tauri.contract-mirror` (`:5852-5856`) both use `anyPath src-tauri/**`. The denominator comes from the selector (`legacy_checks/mod.rs:548-550`). `read_denominator` reads only `input.denominator.entries` (`:2984-2986`). The Tauri operations receive that set (`:2461-2462`), and their `invoke(` scans run over it (`native_tauri_capabilities` at `:3684`, `native_contract_mirror` at `:3717`). A frontend file such as `src/App.tsx` containing `invoke("save_note")` is never scanned. Counterexample: the finding messages at `:3708` and `:3737` cannot fire for `src/` call sites.
   - Confidence: high. The assignment of `input.denominator` from the selector result (around `:548-560`) was not read in full.
2. Evidence to retire: a fixture with a `src/` invoke and a `src-tauri/` mismatch. A run with no finding means the row is blind.

## Rust

1. **Inventory.** Five legacy ids carry rust names: `legacy.quality.rust-unused-deps` (`providers.json:2907`), `legacy.security.rust-advisories` (`:5086`), `legacy.security.rust-policy` (`:5162`), `legacy.security.rust-unsafe` (`:5241`) and `legacy.stack.rust-outdated` (`:5681`). Also `code.rust` (`:884`) and `code.rust.targets` (`:948`). The excerpt's "six legacy Cargo checks" is not reproduced. Cargo-deny, geiger, machete and clippy map to these rows by runner, and that mapping was not traced.
2. **Optional tools go silent.** Partly refuted. Machete has a gap marker, `cargo-machete-analysis-unproven` (`legacy_checks/mod.rs:2097-2104`). Clippy has `cargo-clippy-diagnostic-exit-unproven` (`:2105-2108`). Native clippy is `requires = "cargo-clippy"` with exits `[0, 101]` (`code/tools.rs:365-378`). Unknown: the missing-tool receipt path (`legacy_checks/resolver.rs:1043`, `code/tools.rs:1972`) was not read.
3. **Substitution.** `legacy_checks/registry.rs:492-497` declares cargo-machete `Substitutable` with substitute "minimize lens". Whether the coverage floor forbids this is unverified (`audit-coverage.md` not read).
4. **cargo-deny exit window.** `legacy_checks/mod.rs:1842-1843` accepts exits 0 to 15. Mitigated: a `cargo-deny-completion-unproven` gap forces `Partial` (`:2080-2086`). The predicate itself was not read.
5. **Role mismatch, confirmed.** `legacy.stack.rust-outdated` is `deterministic` (`providers.json:5687`), while cargo-outdated is `Informational` (`registry.rs:526-529`). `legacy.security.rust-unsafe` is `candidate-generator` (`providers.json:5247`), while cargo-geiger is `Informational` (`registry.rs:522-525`). The excerpt's "Optional in the map" was not verified.

Evidence to retire: a multi-target workspace run, and a missing-pinned-tool run that reports unavailable rather than clean.

## Go

1. **One module.** A glob for `**/go.mod` returns only `go.mod`. Its contents (`go 1.24`) were not read.
2. **Gate.** The `go` workspace (`gate.json:186-205`, dir `.`) runs `go build -buildvcs=false ./cmd/... ./internal/...` as `b`, and `go vet` plus `go test -count=1` as `build`. The entry has no `-race`, `-cover`, gofmt, staticcheck or govulncheck. Other gate entries were not read.
3. **Test count.** A glob returns 17 `_test.go` files, not the 12 the excerpt cited. They sit under `cmd/` (5) and `internal/` (12).
4. **Owning providers.** The `go` extension sits in the selector of `legacy.data.internal-suite` (`providers.json:2165`, selector `:2180-2197`). Go module names sit in the framework selector of `legacy.framework.major-suite` (`:2039`, names `:2084-2088`). The excerpt's "owner not read" is resolved.
5. **Gaps.** Race, build tags, GOOS/GOARCH/CGO matrix and nested-module discovery have no row. Unknown: whether any provider covers them.

Evidence to retire: none exists. Dedicated Go coverage must be built first.

## Cross-cutting LLM lenses

- A grep finds 14 `reasoning.*` ids (`providers.json:3385-4394`). The excerpt's count of 17 is not reproduced.
- No `reasoning.a11y` id exists. `legacy.accessibility.internal-suite` (`providers.json:1729`) is the nearest match. The conditional-lens triggers were not read.

Evidence to retire: a per-lens run record with trigger and packet, and a timeout case that reports incomplete rather than clean.

## Open items

1. Read the selectors for `code.javascript`, `architecture.core`, `legacy.quality.test`, `legacy.security.node-dependencies` and `legacy.stack.node-outdated`.
2. Read the `input.denominator` assignment near `legacy_checks/mod.rs:548-560` to close the Tauri finding.
3. Read the rule bodies in `src/registry/rules/opengrep/legion-core.yml` against a Python sink list.
4. Read `legacy_checks/resolver.rs:1043` and `code/tools.rs:1972` for the missing-tool receipt path.
5. Build the fixtures named in each row before any row retires.
