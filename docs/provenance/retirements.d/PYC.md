# Retirements: PYC (the Python cutover, 18 December 2026)

Adrian, 18 December 2026: "route agy in core/hooks/lg-hook, .gate.toml checks, and git hooks to the existing Go binaries, prove output parity, and delete the ~40k lines of duplicate Python (Groups 1 & 2)".

Before the deletion every host's hooks already ran the Go `lg-hook` (`core/hooks/lg-hook`, `lg-hook.cmd`, `hooks.json`, the per-event Muse shims), and the gate's checks were Go tests of the root workspace (`internal/gatetools/repo_checks_test.go` and the contract and generator tests). The Go installer writes the git hooks, and they call the installed `lg-verify` and `lg-decide`. Parity was compared on binaries built by the gate:
- on the final binaries and the pre-deletion tree, budgets, generated files, Python lint, frozen paths and the ledger check gave identical output and exits; the contract run differed only in the rules this change rewrote (C01-R03, C01-R06 absorbing C10-R08, C12-R02) and in the sqlite version text (482 checks became 481);
- Antigravity hooks matched in 13 of 13 cases and Muse hooks in 10 of 10;
- 23 CLI cases had equal exits;
- `lg-ctx` and `lg-stats` matched byte for byte in 8 of 8 cases;
- the Stop check matched on cleanup and complexity.

The scripts are in `/Volumes/D/scratch/parity/`. The Python is in Git at the parent of the deleting commit.

Kept: `contracts/tools/build_ledger.py` (frozen history), the `bin/lg-designer` and `bin/lg-qa` launchers of the JavaScript tools, `tests/qualification/audit_parity.py` (audit), and the CI and release helpers under `scripts/ci/` and `scripts/release/`.

| path | action | successor or reason |
| --- | --- | --- |
| `core/hooks/run.py` | deleted | The hook dispatcher. Successor: the Go `lg-hook` (`cmd/lg-hook`, `internal/hooks`), launched by `core/hooks/lg-hook` and `lg-hook.cmd` for every host. |
| `core/hooks/*.py` | deleted | The hook modules (bash gate, edit guard, loop guard, injection screen, prompt router, orders, run halt, stop arbiter and verify, session start, subagent start, compaction, progress, skill records, named skill, model switch, designer, blueprint status, pre-invocation). Successor: the same handlers in `internal/hooks`. |
| `core/hooks/muse/*.py` | deleted | One Python shim per Muse event. Successor: one two-line shell shim per event, `core/hooks/muse/<event>.sh`, which runs `core/hooks/lg-hook muse <event>`; Muse refuses two hooks with the same script (`duplicate-hook-source`). |
| `core/lib/` | deleted | The shared library (harness, checks, store, evidence, ladder, lifecycle, supervision, signer, owned worker, repo, seam, scaledown, lg). Successor: `internal/hooks`, `internal/state`, `internal/evidence`, `internal/ladder`, `internal/lifecycle`, `internal/repoctx`, `internal/seam`, `internal/scaledown`, `internal/decide` and `internal/lgtask`. The v1 schemas are pinned by digest in `internal/state/user_schema_test.go`. |
| `core/router/` | deleted | The tier-0 router, its rules and its fixture prompts. Successor: `internal/route`. Its embedded `rules.json` was byte-identical, and its golden `testdata/route_golden.jsonl` was captured from these fixtures. |
| `core/git-hooks/` | deleted | The pre-commit, pre-push and post-commit hooks that the Python `lg-install` installed. Successor: the shims that `internal/install/githooks.go` writes, which call the installed `lg-verify` and `lg-decide`. |
| `bin/lg-brand-identity`, `bin/lg-ci`, `bin/lg-conflicts`, `bin/lg-council`, `bin/lg-ctx`, `bin/lg-decide`, `bin/lg-doctor`, `bin/lg-files`, `bin/lg-foundation`, `bin/lg-guard`, `bin/lg-handoff`, `bin/lg-hotspots`, `bin/lg-hunks`, `bin/lg-install`, `bin/lg-mobile-build`, `bin/lg-orders`, `bin/lg-risk`, `bin/lg-route`, `bin/lg-seo`, `bin/lg-squeeze`, `bin/lg-stats`, `bin/lg-task`, `bin/lg-verify` | deleted | The Python commands `lg-brand-identity`, `lg-ci`, `lg-conflicts`, `lg-council`, `lg-ctx`, `lg-decide`, `lg-doctor`, `lg-files`, `lg-foundation`, `lg-guard`, `lg-handoff`, `lg-hotspots`, `lg-hunks`, `lg-install`, `lg-mobile-build`, `lg-orders`, `lg-risk`, `lg-route`, `lg-seo`, `lg-squeeze`, `lg-stats`, `lg-task` and `lg-verify`. Successor: the Go command of the same name under `cmd/`, built by the gate and shipped in the release. `bin/lg-designer` and `bin/lg-qa` stay. |
| `adapters/generate.py` | deleted | Successor: `legion-dev generate-adapters` (`internal/gatetools/generate.go`). |
| `contracts/tools/contract_tests.py` | deleted | Successor: `legion-dev contract-tests`, run as `TestContractTestsRunPasses`. |
| `contracts/tools/check_budgets.py` | deleted | Successor: `legion-dev check-budgets`, run as `TestRepositoryBudgetsHold`. |
| `contracts/tools/check_ledger.py` | deleted | Successor: `legion-dev check-ledger`. |
| `scripts/lint/python_lint.py` | deleted | Successor: `legion-dev python-lint`, run as `TestRepositoryPythonLints`. `python-files.txt` and `ruff.requirements.txt` stay as its inputs. |
| `scripts/frozen/frozen_paths.py` | deleted | Successor: `legion-dev frozen-paths`, run as `TestRepositoryFrozenPathsHold`. |
| `scripts/ci/core_tests.py` | deleted | Ran `tests/core`. Successor: `go test` of the root workspace, run by `gate build .` and job `go`. |
| `scripts/ci/python-checks.mjs` | deleted | Ran the six Python checks for the package `test` script. That script is now `gate build .`. |
| `scripts/board/lg_evidence.py` | deleted | Successor: `legion-dev board-evidence`. |
| `tests/core/` | deleted | Python unit tests of the deleted modules. Successor: the Go tests of each package. The designer import test is `TestDesignerEngineModulesLoad`. |
| `tools/council/seats.py` | deleted | Successor: `lg-council` (`cmd/lg-council`, `internal/council`). |
| `tools/foundation/foundation.py` | deleted | Successor: `lg-foundation` (`cmd/lg-foundation`, `internal/foundation`). |
| `tools/brand-identity/color_check.py` | deleted | Successor: `lg-brand-identity` (`cmd/lg-brand-identity`, `internal/lgtools/brand.go`). |
| `tools/library/manifest.py` | deleted | The library loader of the generator. Successor: `LibFlavorTools` in `internal/gatetools/libmanifest.go`. |
| `skill-library/tools/manifest.py` | deleted | Successor: `legion-dev skill-manifest`. |
| `skill-library/tools/package.py` | deleted | Successor: `legion-dev skill-package`. |
| `skill-library/tools/journey.py` | deleted | Successor: `legion-dev skill-journey`. |
| `tests/qualification/harness.py` | deleted | Drove `core/hooks/run.py` through the qualification scenarios. Successor: `xtask qualify-scenarios --hook <lg-hook>` (`internal/qualify`). |
| `tests/qualification/hook_latency.py` | deleted | Successor: `xtask hook-latency --hook <lg-hook> --host <label>`, which keeps the C12 budgets (150 ms p95 per event, 2000 ms stop). |
| `tests/qualification/live_claude.py` | deleted | Successor: `xtask qualify-live-claude`. |
| `tests/qualification/report.py` | deleted | Successor: `xtask qualify-report`. |
| `tests/qualification/scenarios.jsonl` | deleted | Moved byte for byte to `internal/qualify/testdata/scenarios.jsonl` and embedded as the default scenario set. |
