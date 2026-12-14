# Engineering first

For Adrian, from the Legion cloud session, 14 December 2026. Sections 1 and 2 record your rulings and measured facts. Sections 3 to 8 are **proposed**. The only changes made are on branch `claude/jolly-albattani-7fybzr`; nothing is on `main`.

This file amends the reform you approved on 6 December ([LEGION-ENGINEERING-REFORM.md](../2026-12-06-legion-reform/LEGION-ENGINEERING-REFORM.md), [LEGION-FINAL-CHANGES.md](../2026-12-06-legion-reform/LEGION-FINAL-CHANGES.md)) by numbered items, as its rule RS5 requires. It does not replace it.

## 1. Your rulings

| Id | Date | Your words | Read as |
|---|---|---|---|
| E14-1 | 14 Dec | "the hold on compile is strictly for rust since the gate is not done nad rust builds are heavy. it was never applicable to legion" | Go work in Legion builds, vets and tests directly. The compile hold covers Rust builds only |
| E14-2 | 14 Dec | "it's for compiling programmes, not relevant to tools inside legion ... and it's not relevant to the cloud container or CI anyways" | The hold does not cover tools Legion runs, such as Ruff, Biome, Oxlint and cargo-audit. My reading is that it also does not cover cloud containers or CI; the workspace rules say otherwise for cloud containers, so that part needs your confirmation |
| E14-3 | 14 Dec | "engineering first since that completely decides if the audit and gate work gets done properly" | Order: engineering, then audit, then gate |
| E14-4 | 14 Dec | "why does legion readme or whatrever still say rust? that needs to be changed and all mention of rust, completely gone" | No text presents Rust as part of Legion |
| earlier | 4 Dec | "The local build hold is only for rust, anything rise can build easy" | The same as E14-1. Recorded as rule 7 in `docs/legion-1.0/IMPLEMENTATION-PLAN.md` |

## 2. What a direct run showed

Run on 14 December in a Linux cloud container, Go 1.24.7, commit `fbcf7fe`, the head of `main`.

| Check | Result |
|---|---|
| `go build ./...` | Exit 1. Five errors in `internal/hooks`: the code uses `ladder.Env.BaseBranch` and `DispatchDependencies.Repo`, which do not exist. Two in `cmd/xtask`: it uses names defined in a Windows-only file |
| `go vet ./cmd/... ./internal/...` | Exit 1, the same errors |
| `go test -count=1 ./cmd/... ./internal/...` | 36 packages pass, 9 fail. Three cannot build (`cmd/lg-hook`, `cmd/xtask`, `internal/hooks`). Six have failing tests (`internal/audit`, `internal/decide/pyjson`, `internal/devcli`, `internal/lgtask`, `internal/seam`, `internal/state`) |
| Which commit brought the `internal/hooks` errors | `fbcf7fe` itself, committed today. Its message says: "Uncompiled and untested; go vet has not run on this commit." |
| GitHub workflows | All six are switched off (`disabled_manually`). The last CI run on `main` was on 11 December at `49b5766a` and failed |
| Go in CI | No workflow builds, vets or tests Go |
| The gate's Python checks | Contract tests 481 passed, 0 failed. Budgets, generated files, frozen paths and the skill manifest pass. Python lint did not run: its pinned Ruff is not installed here |

So today nothing compiles Legion's Go before it reaches `main`. The rule texts tell agents not to, CI is off, and CI has no Go step. The newest commit shows the cost.

## 3. Where the rule texts lost the word "Rust"

Your 4 December ruling limited the hold to Rust. These texts state it for every language:

| Where | Text | On this branch |
|---|---|---|
| `AGENTS.md` line 20, mirrored in `docs/agent-rules.md` line 14 | "Compile, check and test locally through the gate, only with Adrian's approval (workspace rules)" | Changed |
| `skill-library/library/engineering/build/SKILL.md` line 37 | "In a managed repository nothing compiles per slice." | Changed |
| `skill-library/library/engineering/tdd/SKILL.md` line 22 | "In a managed repository, a command that compiles goes through the broker, whatever its rung" | Changed |
| `skill-library/library/engineering/tdd/references/test-quality.md` line 58 | "A test that needs a compile in a managed repository is `not-run` until the integrated batch." | Changed |
| `skill-library/library/engineering/plan/SKILL.md` line 20 | "the integration owner is the sole checker, in one batch after all coding" | Not changed. It also changes how delegated workers work: job 3 |
| Reform items EA1 and A4, 6 Dec | "Tests requiring compilation are written before code when meaningful and run in batch" | Not changed. Amended by E14-1 above |
| `contracts/C01-layout-and-ownership.md`, R11 | "Only L09 and INT compile anything." Written when Legion's only compiled code was Rust | Not changed. A contract: job 3 |
| The workspace rules, compile line and cloud-container line | Name no language | Another repository. Wording proposed to you in chat |

## 4. The working rules

Keep the 6 December reform. The plans from GPT and Gemini mostly restate it. Add three items, each tied to a failure in the record:

| Id | Rule | The failure it answers | How a machine holds it |
|---|---|---|---|
| E14-5 | **Real user first.** The first acceptance line of every task is the command a real user would run on the real thing. For the audit: `legion audit <a real repository>`. For an app: install it and open it. The line is recorded failing before work starts | Tests passed while the product did not work | `lg-task` refuses to close a task without that line and its recorded failing run. This is reform item EA2, approved on 6 December and never built |
| E14-6 | **Check at every step.** In Go, Python and TypeScript: build, vet and the tests of the changed packages after each change; the whole suite before each commit. A commit that fails to build does not reach `main` | Errors found late, or found by you | A Go job in CI, switched on; the same three commands before each commit |
| E14-7 | **The pass is a file.** Done means `lg-verify` wrote a result for this exact tree. A sentence from an agent is not evidence | "Done" that was not done | Reform items RS1 and G5, already approved; `lg-verify` exists |

Kept from the reform without change: one writer per file; one plan per job, grown by dated items (RS5); tests stay out of the agent's reach (RS2); one first review and one after repair (EA7); stop after two failed attempts at the same approach (build and debug skills); proof on the installed build at delivery (LG14).

## 5. Decision models

**What Legion has.** One entry point, `decide`, with three kinds of question: yes or no, pick one, and score. It has seven backends (ScaleDown direct, ScaleDown through OpenRouter, SubQ, TypeSafe, OpenRouter, Cloudflare, a local server) plus `off` and `auto`. It is off by default, starts in shadow mode, fails open in hooks, and has timeouts, a circuit breaker and a cache. The Python tool (`bin/lg-decide`) implements it. The Go client is written (`internal/decide`) and nothing calls it: the Go `lg-decide` answers "unavailable". So Legion does not depend on one model. Changing model is one setting, `decide.backend`.

**Your standing ruling (L04, 4 December).** ScaleDown serves the commit classifier only, in shadow mode first, and turns on only after the accuracy test: 40 labelled commits, at least 18 of 20 repeats flagged, at most 2 of 20 non-repeats. It stays out of the stop, loop and squeeze hooks, because that would send your requests and Claude's replies to a third party. Guard's doctrine adds: no model and no network on a hook event.

**What outside projects show (checked 14 December).** Two public projects put a decision model into agent hooks and measured it. Canny: 25 of 25 tasks pass with the model and without it, and its README says the effect on a whole project "has not been measured yet". jev-kit: its model guard denied nothing in 30 sessions. One write-up measured a decision model as a labeller: 83% agreement against 87% for a large model, at a fraction of the cost and time. A small model is a cheap labeller. Nobody has shown that a model judge in the loop improves the work.

**E14-8, proposed.** Use the free ScaleDown month for the one job already approved: run the commit-classifier accuracy test. Then run the same 40 commits through a second backend, to prove the setting switch works. Keep the classifier in shadow mode whatever the result, and turn it on only if it passes. No model in stop, prompt or tool hooks.

It needs from you: 40 labelled commits from your own history, your OK to send those diffs to ScaleDown, the key entered through the environment's secret form, and the current ScaleDown host. The code has `api.scaledown.xyz`; the host has been an open question since 4 December.

## 6. Order of work

| Job | What | Done when |
|---|---|---|
| 1 | Green tree: fix the 7 compile errors and the 6 failing test packages on `main` | The three commands in section 2 exit 0 in a fresh container |
| 2 | Machine check: a Go job in CI, and CI switched back on. CI is generated from RightKit's `rust-hybrid` profile, so this needs a Go profile there | A push with a compile error fails CI |
| 3 | Rule texts: finish section 3 | No rule or skill line holds a Go, Python or TypeScript build |
| 4 | `lg-task` in Go: the first acceptance line is the real-user command, and its failing run is recorded before work (E14-5) | A task without it cannot close; the record shows the failing run |
| 5 | Rust wording and leftovers (section 7) | The check command in section 7 prints nothing |
| 6 | Skill check: run the six process skills (spec, plan, build, tdd, debug, verify) with and without, on three recorded tasks, using `claude plugin eval`. Cut what does not help. This is reform item RS4 | A results table |
| 7 | Commit-classifier accuracy test (E14-8) | The result file for the 40 commits |

Then audit step 1. Jobs 1 and 2 come first because every later job needs them.

## 7. Rust wording: what was measured

The word appears in 317 tracked files, on 1,083 lines. They fall into three groups:

| Group | What happens |
|---|---|
| Text and paths that say or imply Rust is part of Legion | Removed: job 5. The README is done on this branch |
| History: `docs/provenance/`, `docs/foundation/`, dated plans and audits, the changelog, the 1.0 migration ledger | Kept unless you say otherwise. The package rules require the retirement records, and they describe what was removed |
| Rust as a language of the projects Legion works on: the Rust and Tauri skills, audit checks for Cargo projects, test fixtures | Kept. Removing them would stop Legion auditing and building your Rust apps |

The check command for job 5 prints nothing when the job is done. On `main` it prints 662 lines in 110 files; on this branch, with the README corrected, 661 lines in 109 files:

```sh
git grep -n -i -E "rust (audit )?(engine|binary|binaries|cli|port|crate|hook)|native rust|rust-hybrid|engine/crates|engine/bins" -- . ":!docs/provenance" ":!docs/plans" ":!docs/audits" ":!docs/foundation" ":!docs/apple-absorption" ":!docs/verification" ":!docs/CHANGELOG.md" ":!docs/legion-1.0/MIGRATION-LEDGER.csv"
```

| Where | Lines | What it is |
|---|---|---|
| `ci/comment-baseline.json`, `switches.json`, `.rightkit/fixture-files.json` | 402 | File lists. Most entries point at removed files or at fixtures under `engine/` |
| Skills: iOS, macOS, QA, the audit manual | 61 | "Legion's native Rust CLI" and paths into the removed engine |
| Contracts, one of them named `C09-rust-keep-list.md` | 55 | The lane "Rust engine and audit", the keep-list, the hook budgets |
| `docs/architecture/` | 44 | Links into removed files |
| Go code | 28 | Paths to fixtures under `engine/crates/` |
| Everything else: other documents, registry, config, CI | 72 | Includes the CI profile `rust-hybrid` in `.rightgit.json`; the workflows are generated from it, so they change with job 2 |

Two things the command does not show. 314 fixture files still sit under `engine/crates/legion-audit/` and `engine/bins/`; they move to Go `testdata` folders. About 40 Go comments cite the removed engine in other words, such as "the Rust source" and "the Rust struct"; the job lists them by reading.

## 8. Not taken from the two outside plans

| Proposal | From | Why not |
|---|---|---|
| A git worktree per worker | Gemini | The workspace rules forbid worktrees, and section 8 of the reform assumes no exception. A cloud session is already one workspace per agent (RS7) |
| A `.legion/flow.json` phase ledger | Gemini | The reform allows one evidence store. `lg-task` already holds criteria, scope and state |
| A new `internal/decide` package | Gemini | It exists: 1,922 lines, unconnected |
| A model judge at stop, a model prompt router, a model guard before tool calls | Gemini, GPT | Ruled out on 4 December. No measured gain anywhere |
| Trials of Pydantic, n8n and LangGraph | GPT | Each adds a second runtime beside one Go binary. Typed hand-offs are Go structs and JSON schemas, which Legion has |
| TLA+, Pact, mutation testing | GPT | Useful later for the gate, where state machines and contracts between repositories exist |
| A new five-gate process or an 18-item checklist | Gemini, GPT | They restate reform items RS1, RS2, RS4, RS5, RS7, EA2, EA7 and LG14. One approved list, grown by dated items, is the point of RS5 |

## 9. Not verified

- Why the six test packages fail. Three failing tests in `internal/audit` need ShellCheck, which this container lacks. The rest were not examined.
- Whether the tree builds on macOS or Windows. `cmd/xtask` should build on Windows, where the missing names exist.
- Who switched the workflows off, and why.
- The figures from outside projects come from their own READMEs, read once, not re-run.
- ScaleDown's host and the terms of the free month.
- Loading Legion as a plugin in a cloud container.
