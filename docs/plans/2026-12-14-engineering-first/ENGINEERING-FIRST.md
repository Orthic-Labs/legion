# Engineering first

For Adrian, from the Legion cloud session, 14 December 2026. Sections 1 and 2 record your rulings and measured facts. Sections 3 to 8 are **proposed**. The only changes made are on branch `claude/jolly-albattani-7fybzr`; nothing is on `main`.

This file amends the reform you approved on 6 December ([LEGION-ENGINEERING-REFORM.md](../2026-12-06-legion-reform/LEGION-ENGINEERING-REFORM.md), [LEGION-FINAL-CHANGES.md](../2026-12-06-legion-reform/LEGION-FINAL-CHANGES.md)) by numbered items, as its rule RS5 requires. It does not replace it.

**Corrected the same day.** A second session checked sections 1 to 9 against the source and added section 10, on branch `claude/lucid-ritchie-0o8nnt`. A line above that section 10 changes carries a mark such as "[corrected, E14-9]". Read section 10 first, then section 11, which records what was applied.

## 1. Your rulings

| Id | Date | Your words | Read as |
|---|---|---|---|
| E14-1 | 14 Dec | "the hold on compile is strictly for rust since the gate is not done nad rust builds are heavy. it was never applicable to legion" | Go work in Legion builds, vets and tests directly. The compile hold covers Rust builds only |
| E14-2 | 14 Dec | "it's for compiling programmes, not relevant to tools inside legion ... and it's not relevant to the cloud container or CI anyways" | The hold does not cover tools Legion runs, such as Ruff, Biome, Oxlint and cargo-audit. My reading is that it also does not cover cloud containers or CI; the workspace rules say otherwise for cloud containers, so that part needs your confirmation |
| E14-3 | 14 Dec | "engineering first since that completely decides if the audit and gate work gets done properly" | Engineering first. Your words set no order between the audit and the gate [corrected, E14-9; was: Order: engineering, then audit, then gate] |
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
| `skill-library/library/engineering/plan/SKILL.md` line 20 | "the integration owner is the sole checker, in one batch after all coding" | Not changed. It also changes how delegated workers work: job 3 [changed, refit section 11] |
| Reform items EA1 and A4, 6 Dec | "Tests requiring compilation are written before code when meaningful and run in batch" | Not changed. Amended by E14-1 above |
| `contracts/C01-layout-and-ownership.md`, R11 | "Only L09 and INT compile anything." Written when Legion's only compiled code was Rust | Not changed. A contract: job 3 |
| The workspace rules, compile line and cloud-container line | Name no language | Another repository. Wording proposed to you in chat |

## 4. The working rules

Keep the 6 December reform. The plans from GPT and Gemini mostly restate it. Add three items, each tied to a failure in the record:

| Id | Rule | The failure it answers | How a machine holds it |
|---|---|---|---|
| E14-5 [second half replaced by E14-10] | **Real user first.** The first acceptance line of every task is the command a real user would run on the real thing. For the audit: `legion audit <a real repository>`. For an app: install it and open it. The line is recorded failing before work starts | Tests passed while the product did not work | `lg-task` refuses to close a task without that line and its recorded failing run. This is reform item EA2, approved on 6 December and never built |
| E14-6 [replaced by E14-11] | **Check at every step.** In Go, Python and TypeScript: build, vet and the tests of the changed packages after each change; the whole suite before each commit. A commit that fails to build does not reach `main` | Errors found late, or found by you | A Go job in CI, switched on; the same three commands before each commit |
| E14-7 | **The pass is a file.** Done means `lg-verify` wrote a result for this exact tree. A sentence from an agent is not evidence | "Done" that was not done | Reform items RS1 and G5, already approved; `lg-verify` exists |

Kept from the reform without change: one writer per file; one plan per job, grown by dated items (RS5); tests stay out of the agent's reach (RS2); one first review and one after repair (EA7); stop after two failed attempts at the same approach (build and debug skills); proof on the installed build at delivery (LG14).

## 5. Decision models

**What Legion has.** One entry point, `decide`, with three kinds of question: yes or no, pick one, and score. It has seven backends (ScaleDown direct, ScaleDown through OpenRouter, SubQ, TypeSafe, OpenRouter, Cloudflare, a local server) plus `off` and `auto`. It is off by default, starts in shadow mode, fails open in hooks, and has timeouts, a circuit breaker and a cache. The Python tool (`bin/lg-decide`) implements it. The Go client is written (`internal/decide`) and nothing calls it: the Go `lg-decide` answers "unavailable". So Legion does not depend on one model. Changing model is one setting, `decide.backend`.

**Your standing ruling (L04, 4 December).** ScaleDown serves the commit classifier only, in shadow mode first, and turns on only after the accuracy test: 40 labelled commits, at least 18 of 20 repeats flagged, at most 2 of 20 non-repeats. It stays out of the stop, loop and squeeze hooks, because that would send your requests and Claude's replies to a third party. Guard's doctrine adds: no model and no network on a hook event.

**What outside projects show (checked 14 December).** Two public projects put a decision model into agent hooks and measured it. Canny: 25 of 25 tasks pass with the model and without it, and its README says the effect on a whole project "has not been measured yet". jev-kit: its model guard denied nothing in 30 sessions. One write-up measured a decision model as a labeller: 83% agreement against 87% for a large model, at a fraction of the cost and time. A small model is a cheap labeller. Nobody has shown that a model judge in the loop improves the work.

**E14-8, proposed.** Use the free ScaleDown month for the one job already approved: run the commit-classifier accuracy test. Then run the same 40 commits through a second backend, to prove the setting switch works. Keep the classifier in shadow mode whatever the result, and turn it on only if it passes. No model in stop, prompt or tool hooks. [corrected, E14-12: true for the stop hook only]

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

Then audit step 1. Jobs 1 and 2 come first because every later job needs them. [corrected, E14-9 and section 10.3: five jobs were missing, three jobs need no green tree, and the audit and the gate start independently]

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
| A model judge at stop, a model prompt router, a model guard before tool calls | Gemini, GPT | Ruled out on 4 December. No measured gain anywhere [corrected, E14-12: only the first was ruled out; the contracts allow the other two as options that are off by default] |
| Trials of Pydantic, n8n and LangGraph | GPT | Each adds a second runtime beside one Go binary. Typed hand-offs are Go structs and JSON schemas, which Legion has |
| TLA+, Pact, mutation testing | GPT | Useful later for the gate, where state machines and contracts between repositories exist |
| A new five-gate process or an 18-item checklist | Gemini, GPT | They restate reform items RS1, RS2, RS4, RS5, RS7, EA2, EA7 and LG14. One approved list, grown by dated items, is the point of RS5 |

## 9. Not verified

- Why the six test packages fail. Three failing tests in `internal/audit` need ShellCheck, which this container lacks. The rest were not examined. [resolved, E14-17]
- Whether the tree builds on macOS or Windows. `cmd/xtask` should build on Windows, where the missing names exist.
- Who switched the workflows off, and why.
- The figures from outside projects come from their own READMEs, read once, not re-run.
- ScaleDown's host and the terms of the free month.
- Loading Legion as a plugin in a cloud container.

## 10. Validation and corrections, 14 December (second session)

A second cloud session checked sections 1 to 9 against the source, the contracts, the 6 December reform and GPT's review of this branch, which you supplied. Each item names its evidence, the files that own the change and the result that proves it. Everything here is **proposed**, except one applied change: the wording of the Commands rule in `AGENTS.md` and `docs/agent-rules.md` (E14-11).

### 10.1 What was rerun

Linux cloud container, Go 1.24.7, this branch. Its Go code is identical to `fbcf7fe`. The Go commands were run directly, on your rulings of 4 and 14 December; the rule text on `main` still says otherwise.

| Check | Result |
|---|---|
| `go build ./...` and `go vet ./cmd/... ./internal/...` | fail, exit 1: the same seven errors as section 2 |
| `go test -count=1 ./cmd/... ./internal/...` | fail, exit 1: 36 packages pass, 9 fail, as section 2 |
| `python3 -I contracts/tools/contract_tests.py` | pass: 481 passed, 0 failed |
| Workflow states, read from GitHub | six `disabled_manually`, as section 2 |
| The check command in section 7 | 661 lines in 109 files, as section 7 |
| `cmd/legion` built, then `legion audit . --out <folder>` | exit 2 in 5 seconds: 88 planned, 3 complete, 9 partial or failed, 60 with no executor, 16 waiting for a reviewer, 0 findings. As the audit plan, section 3 |
| New: six stop decisions through `core/hooks/stop_arbiter.py` | fail: see E14-14 |
| Not run | The Go hooks, because the package does not compile. Any installed hook on the Mac or the Dell. Any model call. Chrome |

The facts in sections 2 and 7 hold. The corrections are to the plan.

### 10.2 Corrections

**E14-9. Order.** Corrects E14-3 and the last line of section 6. Engineering first. When it is accepted (E14-16) the audit and the gate start independently, and neither waits for the other.

- Evidence: your words in E14-3 set no order between the audit and the gate. The reform you approved says "neither is a prerequisite for making progress on the other" (`LEGION-ENGINEERING-REFORM.md`, first paragraph). GPT's review quotes you: "Once that is good, I will start the audit and gate work simultaneously."

**E14-10. Starting evidence by kind of task.** Replaces the second half of E14-5. The first half stays: the first acceptance line of a task is the command a real user would run on the real thing. It is written the way the `spec` skill already writes criteria: `lg-task new ... --accept "<text> :: <command>"`. Not every task starts with a failure:

| Task | Evidence before the work |
|---|---|
| Bug fix | The defect, reproduced |
| New behaviour | The journey fails, or the behaviour is absent |
| A refactor that keeps behaviour | The existing journeys pass, before and after |
| Performance | The measured figure |
| Documentation | The contradiction, quoted |
| Read-only question | The source lines |
| A Rust test that needs a brokered build | `not-run`, never a claimed failure |
| Experiment | The observed result |

- Machine hold: `lg-verify --baseline` runs the task's acceptance commands once before the first edit and records each result in the same evidence store. The final report prints before and after for each criterion. It records and never refuses; a missing baseline is reported `not-run`. An expected failure is declared before the run, with its test and its assertion (reform item EA2).
- Evidence: reform item EA1 lets a failure that needs a compile stay `not-run`. EA2 classifies an expected failure; it does not require one for every task, so the sentence "This is reform item EA2" in E14-5 was wrong. A closing rule that demands a failure invites a manufactured one.
- Owner: `bin/lg-verify`, `core/lib/evidence.py` and their Go ports. Proof: a refactor closes showing pass then pass; a bug fix shows fail then pass; a task with no baseline shows `not-run` then pass.

**E14-11. The check ladder, and the rule that still blocks it.** Replaces E14-6. The rule is the ladder in section 1 of the refit, not the whole suite after each change. On this branch the Commands rule in `AGENTS.md` and `docs/agent-rules.md` now names the Go checks for three moments (the edit, the commit and the push) and says a documentation-only change needs no build. It does not restate the ladder's group and delivery steps.

Three things stop an agent from running Go checks at the edit on your machines. Sections 3 and 6 listed only the first.

1. `core/hooks/bash_gate.py:496-507` refuses a raw build where Legion owns build admission. Listed (refit, defect 1).
2. Contract rule G20, added on 13 December (`contracts/C04-hook-protocol.md:578`), and its code (`core/lib/checks.py:712`, `internal/hooks/gate_go_qa.go:47`). They refuse `go test` unless the tree is a clean commit with a green Class A verdict, and they keep `go build` under build admission. So a test can never be seen failing before its change is committed. Not listed. I found no ruling behind it, and it contradicts two: "The local build hold is only for rust, anything rise can build easy" (4 December) and E14-1.
3. Where RightKit's `build-control-policy` is installed it owns the refusal of raw builds and Legion only records them (`C04-R32`, `core/lib/checks.py:1519`). That policy is in another repository. Not read, not listed.

G20 also places `go vet` among the Class A checks (`gate.json`, check `go-vet`). Class A is defined as checks that compile nothing (`contracts/C05-evidence-and-lifecycle.md`, rung R0), and `go vet` type-checks and builds what it imports. The two texts disagree; `gate.json` follows G20.

- Owner: contract C04 (G20 and R32), the two code paths, the default list `_EXPENSIVE` in `core/lib/lg.py`, `gate.json`; RightKit for item 3.
- Proof: on the Mac and on the Dell, inside a Legion session, `go test ./internal/state -run TestPyJSONStyles` runs on an uncommitted tree, and `cargo build` is still refused.
- Decision D1.

**E14-12. Decision models.** Corrects the last sentence of section 5 and the fourth row of section 8. "Ruled out on 4 December" was right for one use and wrong for two:

| Use | What the contracts say | State of the code |
|---|---|---|
| A model in the stop, loop or squeeze hooks | Not allowed. The settings were removed (`contracts/C08-config-and-policy.md:143`). Guard uses no model on a hook event | As ruled |
| A model for an ambiguous prompt (router tier 1) | Allowed. Off by default, shadow mode first (`C07-R05`, `C07-R06`; setting `router.use_model`), never ScaleDown (`C07-R07`) | Python has it: with the setting on, `_tier1` calls `lg.decide` (`core/router/classify.py:812`). The Go hook classifies by rules only (`internal/hooks/live_prompt_router.go`), and `route.ClassifyModel` has no caller |
| A model for a gray-zone shell command | Allowed. Off by default, never in a mandatory module (`C07-R06`; setting `gate.use_model`) | Built in neither. The setting is declared (`core/lib/lg.py:103`, `internal/hooks/hook_config.go:108`) and no code reads it |
| The commit classifier | Allowed once the accuracy test passes (`C07-R07`, `C07-R08`) | E14-8 stands |

The capability list also says the retired stop review is replaced by "the opt-in decision model in shadow mode" (`docs/legion-1.0/CAPABILITIES.md`, row 28). No contract gives that successor a place at stop. So four questions you asked to have investigated have no home today: has the work drifted from the request, is "done" claimed without evidence, is a stop a real blocker or avoidable, is a failed assumption being repeated.

1. A job is added: connect the Go client. `internal/lgtask/env.go:59-60` wires `UnavailableDecider` and `UnavailableClassifier`, and nothing outside tests imports the client `internal/decide` or `internal/scaledown`; only its JSON helper `internal/decide/pyjson` is used, by `internal/council`. Proof: with a backend set, the Go `lg-decide` answers as the Python `bin/lg-decide` does on the same input; with `decide.backend` `off` it makes no network call.
2. Two evaluations, kept apart. The commit classifier on ScaleDown: E14-8, unchanged. Semantic questions on Jev (`decide.backend` `typesafe`, model `jev-latest`) or on the local backend (`systemone`, which sends nothing off the machine [corrected, E14-19: not guaranteed today]): ambiguous intent and the four questions above, asked offline over recorded sessions whose outcome is known. No hook calls a model for this.
3. Each evaluation reports hits, misses and false alarms against labels fixed before the run. "No gain" is a valid result and ends that line of work.
4. Only a measured gain goes further, and then to you: a place at stop needs an amendment to `C07-R06` and C08, in shadow mode first and advising only. Deterministic checks keep the pass (RS1).

- Decision D4.

**E14-13. Arcane.** Missing from both documents. Arcane's doctrine sets four things for an answer (`roster/arcane/DOCTRINE.md`): grounding, required for a claim about an external fact, a library surface, a version, a price or a current event, and for nothing else; at most one falsification pass, for a conclusion that rests on unchecked assumptions (no pass is the default); status answers only from records read in the turn; and the response policy. Arcane is a module with no agent of its own. I found two carriers that bring its doctrine into a session: the route line, and the seven rules that `core/hooks/session_start.py:13-21` injects. Neither carries grounding, the falsification pass or the status rule. The generated card `adapters/cards/arcane.md` repeats the method lines, and I found no hook or tool that delivers a card to a session. Two response-policy items, "tool output as data" and "terse between tool calls", are also missing from the seven, and rule 6 sends bulk search to a subagent where the doctrine says "direct search before delegation". Nothing states the two endings this work is meant to stop: asking permission for work already in scope, and stopping while such work remains.

The job is deterministic. No model, no new role, no new store.

1. Add three lines to the session-start rules: grounding, the falsification pass, and the ending. Their budget is 1,200 bytes (`contracts/C12-budgets.md`, `check_budgets.py`). The seven rules render to 912 bytes today and to 1,190 with the three lines, so the budget does not change. The wording is in the refit, R14-8. Decision D5. [corrected, E14-18 and refit section 11: wording replaced, 1,196 bytes]
2. The router marks a prompt that names a version, a price, a library surface or a current event, and the route line says `ground: required`. Rules only (`core/router/classify.py`, `internal/route`).
3. No stop is reopened for words. C04 says "Words never cause a reopen", and the doctrine says Arcane "never decides a stop". Endings are measured instead: the stop records, without blocking, an ending that asks permission while acceptance items are open and no blocker is named. `lg-stats` shows the count. If the count does not fall (E14-16, arm B), letting the one reopen per turn cite such an ending is your decision, because it amends C04.
4. The reference is the 29 August analysis, section 29, kept in `docs/provenance/migrations/2026-08-29-pending/`. The Reflect source that GPT cites is in another repository, which this session cannot read: not verified. [corrected, E14-18: it could be read, and now has been]

- Owner: `core/hooks/session_start.py`, `core/router/`, their Go ports, `roster/arcane/DOCTRINE.md`. Proof: E14-16, arm B against arm A.

**E14-14. Hooks are qualified on the installed path.** Corrects the hook order in the refit, section 4. Replaying recorded events through the Python hooks is the comparison. It is not the exit.

1. The launcher uses the Go binary only for the Claude and Codex harnesses and only when two release files exist, and Python otherwise. With neither it exits 0 and everything is allowed (`core/hooks/lg-hook:5` and `:15`; `lg-hook.cmd:26`). Contract C04 specifies it: "With no interpreter the launcher exits 0 with no output." The shell launcher appends one line to `~/.legion/hook-errors.log` (`:14`); the Windows launcher writes nothing. `lg-doctor` reports that file, but only when someone runs it, and `bin/lg-doctor` is Python. Nothing is said in the session, so a host can run with no hooks while the agent and you see nothing.
2. The stop arbiter drops every reopen reason when the final message contains one caveat phrase. Run today with the stop verifier reporting "Tests weakened: 3 assertions removed": the message "The implementation is complete and working." is reopened; the same message followed by "The lint check was skipped." is allowed. "Done, everything works. I didn't test the Windows path." is allowed on an unverified tree. C04 specifies the phrase list (stop arbiter, item 4). The code tests it before it reads the reasons (`core/hooks/stop_arbiter.py:78`, `internal/hooks/live_stop_checks.go:93`). The edit guard catches a weakened test for edit tools only; a test weakened through the shell is caught only at stop, so this opens that control.
3. The reform already requires proof on the installed profile of both machines (A1, EA3, EL1, EL9, LG01). The refit's order ended at replay.

Corrections:

1. The caveat exemption covers the verification reason only, and never a message that also claims completion. Reasons of other kinds still reopen once. This narrows an exemption; it adds no reopen caused by words. Decision D2.
2. When nothing can run, the launcher says so itself: one line at session start from the shell script, and a log line on Windows. Decision D3.
3. Exit for the hooks. On the Mac and on the Dell, in each harness you use, with the Go binary installed, each case below passes and is recorded with the event, the hook source and the decision:

| Case | Required result |
|---|---|
| Work in scope remains and needs no decision | One reopen, then allowed and recorded `unverified` |
| Required checks did not run | No verified state; status `unverified` |
| A completion claim with a caveat, tests weakened | Reopened once |
| A broker job is queued | `awaiting-run`: no reopen, no instruction to run or poll |
| A real outside blocker, named | Allowed, state `blocked` |
| You cancel | Stops at once |
| The decision backend is down or off | Every deterministic decision is unchanged |
| The hook binary is missing | Said at session start; the git hooks and the broker still refuse |
| An ordinary finished task | No intervention |
| After compaction | Open acceptance items and obligations are still listed |

4. Python stays as the comparison for the port and is retired when the Go path passes item 3. It is not a second implementation to grow.

- Owner: Guard (`core/hooks`, `internal/hooks`), contract C04, `adapters`.

**E14-15. One Go version.** `gate.json` names `go1.27.5` for the Go workspace, `go.mod` says `go 1.24`, and every figure here was measured on 1.24.7. Job 1 sets one version in both files and reruns the three commands on it before the figures count as a baseline.

**E14-16. When engineering is accepted.** Extends job 6. Six skills on three tasks cannot show that hooks fire, that Arcane's rules change answers, that agents stop early less often, or that a model helps. Use the reform's matrix, LG01 to LG15, and four arms on the same recorded tasks:

| Arm | What runs | What it shows |
|---|---|---|
| A | Legion as it is today | The failure baseline |
| B | Corrected skills and Arcane's rules | Method and answers |
| C | B with the qualified Go hooks | Mechanical violations stopped |
| D | C with a decision model, offline or in shadow mode | What a model adds, and its false alarms |

- Tasks: your recorded failures, and a few successes as controls. Between them: an ambiguous request, a missing fact, a circular plan, needless tests, an early "done", a repeated failure, stale evidence, and work that is honestly blocked. Graded blind, on outcomes, with the limits set before the run (LG12).
- Every engineering and core skill already has an evaluation bundle (`skill-library/library/*/*/evals/evals.json`): routing cases and stated expected behaviour. None measures an outcome with and without the skill on a recorded task, which is what RS4 and LG12 ask. The recorded tasks are the part to build.
- Accepted means: arms B and C beat A on the recorded failures, arm C intervenes on none of the controls, and E14-14 item 3 passed on both machines. Arm D decides only whether a model is switched on.

**E14-17. Why the six test packages fail.** Resolves the first line of section 9.

| Package | Failing tests | Cause |
|---|---|---|
| `internal/audit` | Three `TestShellRunReal...` tests | They need ShellCheck installed. Environment. The CI job of job 2 installs it |
| `internal/decide/pyjson`, `internal/state` | `TestDumpsMatchesPython`, `TestPyJSONStyles`, `TestPyJSONEscapes` | The tests expect raw `é` and emoji from the default style. The code escapes to ASCII, as Python's default does. Python uses both forms: its canonical form sets `ensure_ascii=False` (`core/lib/store.py:398`). Take each expected string from a Python run, because task and signer digests are computed over these bytes |
| `internal/devcli` | `TestRunSkillEvalsKeepsRootWhenFlagsFollow`, `TestCheckPortabilityFailsClosedForMissingAllowlist` | First: the code prints an error the test does not expect. Second: `git ls-files` fails in a folder that is not a repository before the allowlist is read |
| `internal/lgtask` | `TestOrdersDropVerbs` | `drop 999` is refused as "runs from your own terminal" (exit 2) before the lookup the test expects (exit 3) |
| `internal/seam` | `TestAffectedFromUnowned` | The reason lists `docs/a.txt, b.txt, c.txt`; the test expects `b.txt, c.txt, d.txt` |

One cause is the environment. In the other five packages code and test disagree, in code that was committed without being run. For each, the Python behaviour decides which side is wrong [corrected, E14-23: the contract decides where Python contradicts it]. `internal/hooks` belongs to the session doing the Go port (issues 175 and 181). This session reports these and edits none of them (reform item A6).

### 10.3 The order of work, corrected

Replaces the table in section 6.

| Job | What | Done when | Waits for |
|---|---|---|---|
| 1 | Green tree on one Go version (E14-15, E14-17) | The three commands in section 2 exit 0 in a fresh container | nothing |
| 2 | Go in CI, and CI switched on | A push with a compile error fails CI | 1 |
| 3 | Rule texts, G20 and the shell gate (section 3, E14-11) | Go checks run at the edit on both machines; a Rust compile is still refused | D1 |
| 4 | The baseline record (E14-10) | Before and after are printed for each criterion | 1 |
| 5 | Rust wording (section 7) | The check command prints nothing | nothing |
| 6 | The skill edits (refit, sections 3 and 10) | The manifest check passes; each edit has its replayed case | D6 and D7 for two of them |
| 7 | Arcane's rules and the grounding mark (E14-13) | Arm B | D5 |
| 8 | Hook defects and the installed qualification (E14-14) | The ten cases pass on both machines | 1, D2, D3 |
| 9 | Connect the Go decision client (E14-12) | Go and Python `lg-decide` agree | 1 |
| 10 | The two model evaluations (E14-8, E14-12) | Two result files | 9, D4 |
| 11 | Acceptance (E14-16) | The table of four arms | 6, 7, 8 [corrected, E14-21: also 2, 3 and 4] |

Jobs 5, 6 and 7 and the labelled cases for job 10 need no green tree and can start at once. After job 11 the audit and the gate start, independently (E14-9).

### 10.4 Decisions for you

- **D1. Go under the shell gate.** A: Go commands run directly on any tree; a result still counts as evidence only from `lg-verify` on the exact tree, and the push rule (`C04-R46`) does not change. B: keep G20, so `go vet` runs at any time and tests run only on a clean commit with green Class A. Recommended: A. Your rulings of 4 and 14 December limit the hold to Rust, and B rules out test-first in Go.
- **D2. Narrow the caveat exemption at stop** as E14-14 says. Recommended: yes. It amends C04.
- **D3. A host where no hook can run.** A: silent, as today. B: it says so at session start. C: every tool call is refused until it is fixed. Recommended: B.
- **D4. Data for the model evaluations.** Commits to ScaleDown, as section 5 already asks. Recorded sessions: to the local backend only, or also to Jev through TypeSafe. Recommended: local first; Jev only on excerpts you choose.
- **D5. The added always-on lines** (refit, R14-8). Recommended: approve them as worded, or edit them. They are your policy.
- **D6. The test default in the shared skills**: a journey first, a unit test by exception (refit, R14-1). Recommended: yes. It is already your rule in Pulse.
- **D7. `grill`**: independent blocking questions together in one message, dependent ones in turn (refit, R14-6). Recommended: yes.

R1 to R3 in the refit stand. R2 is amended by R14-3. [Your answer and what was applied: E14-24]

### 10.5 Not verified in this pass

- Anything on the Mac or the Dell, and any installed hook.
- RightKit's `build-control-policy` and the workspace rules: other repositories.
- The Reflect source at `5f239b777`: another repository. [resolved, E14-18]
- Every claim about an outside skill system or project, in section 5 and in the reviews. No correction here rests on one.
- The Go hooks beyond reading them: the package does not compile, so the stop decisions in E14-14 were run through the Python hook and read in the Go one.
- The three platform skills beyond their main files.

## 11. After the second review, 14 December

GPT reviewed section 10 at commit `3cbb093` and asked for five corrections and three details. You answered: "ok, i don't want another review cycle", and that the skills "should've directly been fixed". So this section is short, and the skill edits are applied on this branch (refit, section 11).

**E14-18. Reflect, read at the source.** Section 10 said the Reflect source could not be read. That was wrong: the repository only had to be attached, and this session had not tried. Read in full now: `bogusyogi/claude` at `5f239b777` (25 July 2026), `docs/REFLECT.md` and all of `mcps/reflect/`.

Reflect had two generations. Version 1.1 was a thinking-checkpoint tool whose fields made an agent state what it had read, what it was assuming, what contradicted memory, and whether the gap was "missing facts, not missing reasoning", in which case the answer was "retrieve", not another thought. Version 2.0 was a local record of claims and evidence with gates. Its own specification says where the gain came from: "The mechanism is not the product; the checklist is."

| Reflect 2.0 | Legion today | Action |
|---|---|---|
| No "done" without a passing check; a model's own claim does not count; evidence dies when the tree changes | `lg-verify` binds evidence to the exact tree and the stop gate reads it (E14-7) | Have it, once the hooks work (E14-14) |
| Retry budget: a third identical failure is blocked | The loop guard nudges at three and then halts (`core/hooks/loop_guard.py:346-415`); `debug` stops at two fixes that share an assumption | Have it |
| A gate before a destructive command | `core/hooks/bash_gate.py` refuses or asks | Have it |
| Each kind of claim has its source of truth: the live tree, an executed check, the lockfile and installed source, official documentation, the user (`lib/claims.js:36-42`) | Arcane's doctrine names grounding for outside facts only, and no session receives it | Restored in the skills and in the session rules |
| Missing facts are retrieved; more thinking does not replace them | Only in `debug` | Restored |
| Open material assumptions stay visible and block signoff | Nothing. `plan` and `build` record decisions, not unchecked facts | Restored without a ledger: an unchecked fact the result rests on is listed with the check that settles it, and that check runs first |
| A contradiction with remembered context is recorded | Doctrine only | Restored: the live source wins, and the reply says so |
| Documentation at the exact installed version, from the lockfile and installed source (`lib/docs.js`) | Nothing | Restored as method in `explore`; no new tool |
| Its measures (`docs/baseline.md`): identical retries, false and true signoff blocks, unsupported API claims, token cost | None | They become the measures of arms B and C (E14-16) |

Not restored, on purpose: the MCP server, the `.reflect/` store and the sequential-thinking tool. Legion allows no MCP server and one evidence store (C12), and Reflect's own figures say the checklist carried the gain.

One correction to the second review: it lists "Brief and Minimize" as Reflect behaviour. The specification says "Brief final answers and mandatory web-search categories remain host policies, not thinking-tool side effects". Both are Arcane's and both exist: the `terse` skill, and the minimize ladder in `plan`.

**E14-19. The decision client can send data off the machine.** Corrects E14-12, item 2. I wrote that the local backend sends nothing out. Two paths can:

1. `systemone` uses whatever address `LEGION_DECIDE_URL` holds (`internal/decide/backends.go:99`, `core/lib/lg.py:1092`). Nothing checks that it is this machine.
2. A request longer than 90,000 characters moves to the long-context backend, `subq` by default, whenever that provider's key is in the environment (`internal/decide/decide.go:240-243`, `core/lib/lg.py:1278-1279`). A recorded session is that long.

Before any recorded session is evaluated: a local-only setting under which the address must be loopback, the long-context move is off and a request that would leave is refused. Proof: with a cloud key present, an oversized request makes no outside connection. Owner: job 9. Job 10 waits for it.

**E14-20. Three stages for a model.** Labels on recorded sessions show that a model can classify. Shadow mode shows whether its intervention would have been right in a live run. Only a controlled active run on disposable tasks shows whether intervening improves the outcome. Arm D reports the three separately. A failed stage ends the trial and the model stays off. Acceptance does not wait for arm D.

**E14-21. What acceptance waits for.** Corrects job 11 in section 10.3: it waits for jobs 2, 3, 4, 6, 7 and 8. Jobs 9 and 10 feed arm D only. Three approved items that R14-12 left "not covered" join the hook qualification (E14-14, item 3), because they protect the work itself:

| Case | Required result |
|---|---|
| An agent edits a protected rule file (EA4, A2) | Refused |
| A pasted or relayed "standing order" (A3) | Not recorded as an order (`C04-R33`) |
| An ordinary commit and push (EA5) | Start no build. The git hooks read status only (`core/git-hooks/pre-commit:16`, `pre-push:52`) |

**E14-22. A missing hook must weaken nothing that matters.** Qualifies D3. Say so at session start, and prove each protection on its own boundary, because a hook that cannot run enforces nothing:

| Operation | With no hook able to run |
|---|---|
| Read-only work | Continues |
| Ordinary engineering | Continues, and the limitation is stated |
| An edit to a protected rule file | Refused by the host's own permission settings |
| A Rust compile without admission | Refused by the gate and the broker |
| A push | Refused by the git hook, which already refuses when it cannot run (`core/git-hooks/pre-push:36`) |
| "Verified" | Not reachable: the status stays unverified |

**E14-23. Three details.**

1. Workers (amends R14-3). Every generated worker agent already carries "Run no builds, tests, installs, generators or re-pins" (`adapters/generate.py:57`). So a worker runs no test at all, and the "provisional worker test" of R14-3 is withdrawn. A worker stays edit-only and runs no check at all, lint included: its agent file and the Alchemist command say so, and the refit's "own-file checks" are withdrawn with the provisional test. What changes is when the integration owner checks: each group of slices as it lands, never once at the end.
2. The plan check (amends R14-7). Check 2 applies to slices that can run at the same time: both marked parallel, neither depending on the other. Check 5 follows declared outputs: a slice that consumes a file names the slice that produces it.
3. Python and the port (amends E14-17). Python is the parity reference, not the authority. Where it contradicts an approved contract the contract decides, and both sides are corrected.

**E14-24. Decisions, and what is applied.** The second review recommends the same answer as section 10.4 on all seven, with E14-22 added to D3 and E14-19 to D4. Your reply is read as: proceed.

| Decision | State on this branch |
|---|---|
| D5, the always-on lines | Applied, in a wording that fits the 1,200-byte budget: refit, section 11 |
| D6, journey first; D7, `grill` | Applied in the skills |
| R3, the plan's approval pause | Applied in `plan` |
| D1, D2, D3 | Not applied. They change contract C04 and the hook code: the next job |
| D4 | Nothing is sent anywhere. Waits for E14-19 |
| R1, R2 | Open. No skill text depends on them |

**E14-25. The skill size limit (your question, 14 December).** You asked why a skill has a size limit and said to take it out if it is arbitrary, or to make a skill an index that routes to detail. Found: the idea is sound and already the rule (C02-R06: the body is short and depth goes to `references/`, which is the index you describe). The number was not. Its recorded reason was the Claude Code listing, which carries only descriptions; a body loads only when its skill runs. 17 of 55 bodies sat within 100 bytes of 3,072 before this session's edits (measured at `50551a2`), and I had cut words from `plan`, `build` and `review` to fit. The limit is now 6 KB, a ceiling and not a target, in C02, C12, the architecture, both checkers, the Go port and their tests; the wording cut for size is restored. The session-start budget (1,200 bytes) stays: that text is paid in every session. You also said the end state: skills move to Membrane in Pulse, and Legion stays the roles system. So nothing here builds a new skill router in Legion; whether Membrane keeps any limit is its choice (C02, open items).

## 12. The engineering foundation, applied from 14 December

Adrian approved D1, D2 and D3 on 14 December, with one safeguard each, and set two delivery boundaries. Items below record what is applied on branch `claude/lucid-ritchie-0o8nnt` and how it was checked. They change nothing above.

**E14-26. Two delivery boundaries (owner, 14 December).** Replaces the order in section 10.3 where they differ.

1. Engineering foundation, required before the audit and the gate start: the Go build, test and CI baseline; D1, D2 and D3; the plan check as a program; baseline recording; evidence per criterion; progression controlled by prerequisites; the minimum Cognition capability inside the existing hook dispatcher; the installed Go hooks qualified on the Mac and the Dell.
2. Cognition enhancement, in parallel with the audit and the gate and never a condition for them: decision-client integration, classifier evaluations, semantic drift detection, unsupported-claim detection, postflight refinement and model comparisons. Nothing private leaves a machine without the owner's approval, and no new production stop intervention by a model without a contract amendment and evidence of benefit.

Names (owner, 14 December): Cognition is the always-on executable middleware and the successor of Reflect; Reflect is the evidence-directed self-correction method inside it. `COGNITION-SPEC.md` in this folder is the capability specification. No further architecture review and no competing plan.

**E14-27. The Go baseline is restored.** Commit `5fff945`. `go build ./...` had seven compile errors and eight test packages failed; each was traced to its reference before either side changed (E14-17). Now `gofmt -l cmd internal` is clean, and `go build ./...`, `go vet ./cmd/... ./internal/...` and `go test -count=1 ./cmd/... ./internal/...` pass on 44 packages, on go1.24.7 and on go1.27.5. Run in the cloud container only. CI did not run: all six workflows are disabled by the owner.

**E14-28. D1 is applied: Go runs directly.** Contract C04 items 14D-1 to 14D-4 and C08 item 14D-1.

| What | Where |
|---|---|
| No Go command is on the expensive list, in every copy of it | `core/lib/lg.py`, `core/lib/ladder.py`, `internal/hooks/hook_config.go`, `internal/ladder/ladder.go`, both contract runners |
| G20 is one refusal: a Go command with `-exec` or `-toolexec` | `core/lib/checks.py`, `internal/hooks/gate_go_qa.go` |
| The Go shell gate follows the owner of raw builds, as the reference and C04-R32 say; it had refused whatever the owner | `internal/hooks/live_shell_gate.go` |
| The Go run-halt hook acts only on real submissions; it had asked for an intent record before `go test`, `cargo`, `npm` and `python -m` | `internal/hooks/live_run_halt.go` |

Proof, both languages: on an uncommitted tree with Legion owning raw builds, `go vet`, `go build`, `go test`, `go test -c`, `go install` and `python3 -I -m unittest` are allowed; `cargo build|test|check|clippy|run|nextest` is refused alone, after a Go command in a chain, behind `env`, inside `bash -c`, and after a Class A command (`tests/core/test_guard.py`, `internal/hooks/gate_rules_test.go`, `internal/hooks/live_shell_gate_test.go`, and end to end through the `lg-hook` binary in `cmd/lg-hook/main_test.go`). Residual, stated in 14D-4: a Go test can itself start another program, and the shell gate cannot see that.

**E14-29. The plan check is a program (R14-7).** `lg-guard plan <file>` now refuses a plan that fails the check and names every defect; `lg-guard plan check <file>` runs the check and changes nothing. A plan carries one table under `## Slices` with the columns `id, goal, files, needs, depends, parallel, verify, criteria, final`. Refused: a missing verify command, an unknown, self or cyclic dependency, parallel slices that write one file (globs and directories included), a needed file that nothing earlier writes and that does not exist, a final slice that does not wait for every other, and, with a task active, a criterion no slice proves or a criterion the task does not have. The accepted slices are stored as guard key `plan_slices`, which the progression control (E14-39) reads. Go only: `internal/lgtask/planvalidate.go`, 28 table cases and one end-to-end case through `RunGuard`; tried by hand on a good and a cyclic plan. The `plan` skill teaches the table and the command. A plan without the table can no longer be activated.

**E14-30. Local-only mode for the decision client (E14-19).** `decide.local_only`, or `LEGION_DECIDE_LOCAL_ONLY=1`, which can only turn it on (C08 item 14D-2). With it on, only `systemone` at a loopback address is used; every other backend, an oversized request, a proxy, a redirect and a dial to another host are refused before any connection. Proof on loopback test servers only: with cloud keys present an oversized request makes zero connections and the long-context backend is never chosen (`internal/decide/local_only_test.go`). The Python reference client sends nothing at all while the setting is on. Nothing was sent to any provider.

**E14-31. D2 is applied: an honest note excuses only the verification reason.** Contract C04 item 14D-5. Before, any closing message with a phrase such as "tests not run" ended the turn whatever else the stop checks had found. Now such a message removes the reason of kind `verification` and nothing else: weakened tests, a change outside the freeze or the plan, changed gates, added suppressions, a named skill not called, and the progress and designer reasons still reopen the turn. One reopen per human turn stays (C04-R17). `core/hooks/stop_arbiter.py`, `internal/hooks/live_stop_checks.go`. Proof: a weakened test with an honest note is reopened with "Tests weakened" and without "Verification:", and the second stop is allowed (`tests/core/test_guard.py`, 152 tests pass; `internal/hooks/live_stop_checks_test.go`).

**E14-32. D3 is applied: a missing hook program is reported.** Contract C04 items 14D-6 and 14D-7, which carry the table of E14-22. The launcher logs, writes to standard error on every event, and at session start tells the session that nothing is being checked and that nothing may be reported as verified. It also covers a case the old launcher did not: the release files name the native binary and the binary is absent. Proof: the shell launcher run with no interpreter and with a missing binary (`tests/core/test_guard.py`, class `Launcher`). Not proven: the Windows launcher `lg-hook.cmd` was changed the same way and checked by reading only; it runs on the Dell in the installed qualification (E14-14). Not proven on any host: that Codex adds the session-start line to the session as Claude Code does.

## 13. Cognition V1, frozen scope (15 December)

**E14-33. Status at `e7a56ff`.** Read in source and rebuilt in a Linux container on go1.24.7: `gofmt` is clean, `go build ./...` and `go vet` pass, and `go test` passes in 43 packages and fails in `internal/audit` only, where three tests need `shellcheck` installed. Nothing was run on the Mac or the Dell.

| Item | State | Where |
|---|---|---|
| Go baseline, D1, D2, D3 | Applied (E14-27, 28, 31, 32) | Do not redo |
| Plan check as a program | Applied (E14-29) | `internal/lgtask/planvalidate.go` |
| Local-only decision client | Applied (E14-30) | `internal/decide/localonly.go` |
| Failure event on Claude Code | Missing | `hooks/hooks.json` has no `PostToolUseFailure`; `tests/core/test_guard.py:1931` asserts its absence |
| Failure feedback | Generic | `internal/hooks/live_loop_guard.go:213` |
| Grounding | Rule text only | No mark in `internal/route`, no lookup |
| Evidence per criterion | Missing | The record holds four rungs and nothing per criterion (`internal/evidence/record.go:37`) |
| Baseline recording | Missing | `lg-verify` has no `--baseline` (`internal/lgtask/verify.go:16`) |
| Progression by prerequisites | Missing | "ready now" lists slices with no dependency (`internal/lgtask/guard.go:308`); nothing is refused |
| Stop feedback | Per rung | `internal/hooks/stop_verify.go:519` |
| Installed qualification | Not run | E14-14 item 3 |

Small repairs, in the first commit: `go.mod:3` says 1.24 and `gate.json:309` pins go1.27.5, so state one supported version in both. E14-29 points to "E14-31" for the progression control; it is E14-39. E14-26 names `COGNITION-SPEC.md` in this folder and the file is not there; add it as the reference or remove the sentence.

**E14-34. What V1 is.** Cognition is the name of the capability and Reflect is its correction method (E14-26). V1 is handlers in the existing dispatcher (`internal/hooks`) and checks in the existing task, plan and evidence commands. No new process, store, role, MCP server or model call. A small `internal/cognition` package is allowed only for code that two handlers share. On Claude Code and Codex it acts at the host's hook points: it adds text for the model, refuses a tool call, and reopens a stop once. It cannot change an answer before the host shows it.

| When | What V1 does | Item |
|---|---|---|
| Before work | Route and task facts, as today; one grounding line on a concrete dependency cue | E14-37 |
| During work | Real tool results; grounding on an API-shaped failure; failure feedback from recorded facts | E14-36, E14-37 |
| Before completion | Each unproven criterion named; out-of-order work refused | E14-38 to E14-40 |
| After compaction | Open criteria, slice states and open grounding items carried over | E14-40 |

**E14-35. One rule for every intervention.** An intervention is an observable trigger plus text built from recorded facts. It fires at most once per checkpoint, says one thing, and is logged (E14-41).

- What needs judgement stays with the model, through the rule and skill text already in place: whether an assumption is material, what was expected, whether the answer covers the request. No handler guesses these from wording.
- A selected skill, a role or design intent alone triggers nothing.
- The advisory result has a type: `noop`, `retrieve` (a fact to fetch), `correct` (a repeated or mistaken approach) or `check` (a criterion or prerequisite without proof). It carries the reason and the record it rests on. It is never a second allow or deny. `narrow`, `escalate` and `uncertain` join when a handler produces them.
- No line is added to the session-start rules, which stand at 1,196 of 1,200 bytes.

**E14-36. Failure events and failure feedback.**

1. Prove the gap first, on the installed Claude Code: run a harmless failing command and record which events arrive and what they carry. The Claude Code hooks page says a command that exits non-zero arrives as `PostToolUseFailure` and not as `PostToolUse`.
2. If that holds, register `PostToolUseFailure` with the matchers `PostToolUse` has, and normalize it into `post_tool` with the failure fields: the exit code from the first line of `error`, `is_error` true, and `interrupted` from `is_interrupt`. Keep the host's `tool_use_id` on per-call and batch calls. Change `hooks/hooks.json` and what generates or mirrors it, the C04 wiring table and envelope, the plugin surface, and `tests/core/test_guard.py:1931` in one commit.
3. One failed call makes one record in each ledger and at most one message. Per-call recorders (the run ledger, progress, skill records) read the per-call event. The loop ledger keeps counting from the batch event where the host has one (`internal/hooks/plan.go:76`). `tool_use_id` is the duplicate key. If the live run shows that the batch event does not carry failed calls, the loop guard counts from the per-call event instead, and the rule stays.
4. A failure's class comes from a record, never from wording:

| Class | Recognized by | Effect |
|---|---|---|
| Interruption | `is_interrupt`, or a cancel | Not counted, no message |
| Refusal | A hook or permission denial | The existing refusal signature; no failure feedback |
| Expected red | A baseline result or a declared expected failure for that criterion (E14-10) | Not counted |
| Pending | A submitted run without a result, or `awaiting-run` | No retry and no polling |
| Infrastructure | Run outcome `infrastructure` | Reported as such |
| Actual failure | Everything else | Counted; feedback at the existing thresholds |

5. Feedback states facts: the signature, the count in this turn, the command, and the files edited between the identical failures. For that, the ledger's description of an edit call keeps its path, which it does not today. "Expected against observed" appears only when a criterion or a baseline supplies the expected value. This replaces the sentence at `internal/hooks/live_loop_guard.go:213`. The thresholds and the halt after three nudges do not change. When a failure is both a repeat and API-shaped (E14-37), the two lines go out as one message.
6. Codex and the other hosts: prove what each delivers, and do not copy Claude Code's protocol. What a host does not deliver is listed as not covered.

- Proof, installed: a harmless failing command appears once in the loop ledger; three identical failures give one message that names the signature and the edited files; an interrupted command gives none; a failing submission (a harmless script behind a `run_halt.submit` pattern that prints a result line and exits non-zero) is recorded `failed` in `runs`.

**E14-37. Grounding, preventive and corrective.** The trigger list is closed for V1.

| Path | Trigger | Event |
|---|---|---|
| Preventive | The prompt names a direct dependency of the repository together with a version cue: a version number, or upgrade, migrate, bump, deprecated, breaking, latest | `prompt` |
| Preventive | An edit changes a manifest or a lockfile | `post_tool` |
| Preventive | An edit adds an import of a direct dependency not yet seen in this session | `post_tool` |
| Corrective | A failed call whose output has an API-shaped signature and names a module or symbol that resolves to a dependency | Failure event |

- API-shaped means an undefined or unresolved symbol, a missing method, field or export, or a wrong argument. It is a fixed table per language with one fixture per row. Examples: Go `undefined: pkg.Name`; Rust `E0599` and `E0432`; TypeScript `TS2339` and `TS2305`; Python `AttributeError: module ... has no attribute` and `ImportError: cannot import name`. A signature that does not resolve to a dependency gets no grounding line.
- The handler resolves the exact installed version and the directory of the installed source from the manifest and lockfile, and puts both in one line. Example: `legion ground: axum 0.7.5 (Cargo.lock); installed source <registry>/axum-0.7.5. Read the interface there, or the docs for this version, before the next edit that uses it.` On the corrective path the line adds the failing symbol and says the version or interface is a possible cause. It is not a diagnosis.
- The resolver is the lookup half of Reflect v2's resolver, ported (`bogusyogi/claude@5f239b77`, `mcps/reflect/lib/docs.js`): Go modules and Cargo first, then npm and pnpm as there. Local files only: no network, no index, and no documentation text inside the hook. It runs only on a trigger, reads a bounded amount, is cached by the lockfile's size and time, and stays inside C12's hook budget. When it cannot resolve, the line says "version not resolved". It never guesses.
- Retrieval is the model's, with the tools the host already has: the installed source, and the documentation tools registered on that host (Groundwork, Context7, the web). A line is not proof of a lookup; E14-41 records whether one followed.
- Bounds: once per package per session on the preventive path; once per package and signature per turn on the corrective path.
- Groundwork stays registered where it is. It is retired only after a host shows equivalent retrieval without it: for a named dependency, documentation or source for the exact installed version reaches the model. Until then `docs/FORGE.md` in `bogusyogi/claude`, which says not to restore it, is corrected to say this.
- E14-13 item 2 is delivered by the first row for a version and a library surface. A mark for a price or a current event is deferred (E14-43).

- Proof: fixtures for each trigger, for silence on a routine prompt, and for silence on an API-shaped failure in the repository's own code. Installed: each trigger fires once with the right version on a small fixture repository.

**E14-38. Evidence per criterion, and the baseline.**

1. `lg-verify` stores one result per named entry under the evidence record it already writes: the criterion or slice id, the digest of the command, the result (`pass`, `fail`, `blocked` or `not-run`), the digest of the entry's inputs, and the issuer. The inputs are the tree for a criterion and the slice's declared files for a slice (E14-39). One child table of `evidence` in the existing store. Only the runner writes it; no field comes from the model.
2. `not-run` covers a command that did not run, was skipped or filtered, or ran no test: fixed patterns for the runners in use (Go `[no tests to run]` and `no test files`, Cargo `running 0 tests`, pytest `collected 0 items`).
3. A criterion is proven only by a `pass` of its own entry for its current inputs or, when it is manual, by its recorded confirmation. Another green command proves nothing about it.
4. `lg-verify --baseline` (E14-10) records each criterion's result before the first edit, in the same table. It records and never refuses. The final report prints before and after for each criterion.

- Proof: an unrelated green command leaves the criterion unproven; a run that executed no test is `not-run`; a bug fix shows fail then pass; a refactor shows pass then pass; a task with no baseline shows `not-run` then pass.

**E14-39. Progression controlled by prerequisites.** The owner's ruling in E14-26. It applies only while a plan with a slice table is active (`plan_slices`); with no active plan nothing here runs.

1. A slice is proven when its `verify` entry passed (E14-38) for the current content of the files its `files` and `needs` name or, for a manual slice, when its confirmation is recorded. It is ready when every slice in `depends` is proven, and waiting otherwise. States are derived from records; nobody sets them.
2. Refusals, at boundaries that exist:

| Boundary | Rule |
|---|---|
| Edit guard (`pre_tool_edit`) | An edit to a path that only waiting slices cover is refused. The reason names the slice, the unproven prerequisite and its verify command |
| `lg-verify` | A waiting slice's entry is not recorded as proof. The final slice is proven last |
| Supervised jobs (`internal/lifecycle/supervision.go`) | A job that names a waiting slice is not started |
| Stop | A changed file that only waiting slices cover is an `integrity` finding: one reopen, and an honest note does not excuse it (14D-5) |

3. A ready slice is never blocked by another slice's failure. A path that no slice covers behaves as it does today.
4. An edit to a proven slice's file unproves that slice at once, as `InvalidateOnEdit` does for the tree today, and its dependents wait until it is verified again. The edit guard reads stored state and hashes nothing. `lg-verify` and the stop recheck the digest.
5. The stop row is how an edit made through the shell is caught, because the edit guard does not see it. This is the residual E14-14 already records for a test weakened through the shell.
6. `lg-guard plan status` prints each slice's state and the reason. The "ready now" line of the plan check uses the same derivation. `subagent_start` adds one line with the ready and waiting slices.
7. Slice proof orders the work and nothing else. Completion is still decided by the evidence for the final tree and the per-criterion results. Legion admits or refuses and starts nothing, so this is not a scheduler.
8. `lg-guard plan off` lifts it, and already needs authorization.

- Proof: an edit to a waiting slice's file is refused; after `lg-verify` proves the prerequisite the same edit is allowed; an independent slice is allowed throughout; a shell edit to a waiting slice's file reopens the stop once; a failed prerequisite leaves its dependents waiting and nothing else.

**E14-40. Stop, compaction and input checks.**

1. Stop. When the task has criteria, the verification reason lists each unproven criterion by id and text, in place of the rung sentence (`internal/hooks/stop_verify.go:519`). Its kind stays `verification`, so 14D-5 holds: an honest note ends the turn, recorded `unverified`, with the list shown to the user. D2 is not reopened.
2. Compaction and handoff. The existing snapshot adds the unproven criteria, the slice states, the grounding lines that no lookup followed, and the failure signatures still open. The session-start notice after compaction lists them. Codex registers no `PostCompact`; prove what it delivers and list the rest as not covered.
3. Input checks, in the commands that exist. Activating a plan needs an active task with at least one criterion, so coverage is always checked; `lg-guard plan check` alone still runs without one. Every path in the plan's `files` lies inside the task's scope, where the task has one. No separate validator.

**E14-41. Measured in real work.**

1. Every intervention writes one row in the existing `events` table: the handler, the type, the trigger, and the package and version, signature hash, criterion id or slice id it concerns. No prompt text, file content or model output. Nothing leaves the machine.
2. What followed is recorded from later events, not judged. After `retrieve`: a read under the named source directory or a documentation tool call, before the next edit that uses the package. After `correct`: whether the same signature came back. After `check`: whether the criterion or slice was proven in the reopened turn.
3. Review after two weeks of use or thirty firings of a line, whichever comes first; the owner may set other numbers before the data arrives. Keep, tighten or remove the line, and write the decision in E14-43. This is the test Reflect v2 named and never ran.
4. The four arms of E14-16 and any matched model sample are measurement in the parallel lane (E14-26 item 2). They are not a condition for release.

**E14-42. Qualification and release.**

1. Fixtures: one positive and one negative case for each rule in E14-36 to E14-40. The cloud lane may run them.
2. Installed checks, on the real install, for each machine and each harness in use: the ten cases of E14-14 item 3, the three of E14-21, and the proof lines of E14-36 to E14-40. Each records the event, the hook source (the Go binary, with its identity) and the decision. No second enforcement path runs beside it.
3. A machine starts audit and gate work when 1 and 2 pass on that machine. The other machine qualifies in parallel and is not called qualified before its own run. This amends "on the Mac and the Dell" in E14-26 item 1 and the last line of E14-16.
4. One integration review and one repair recheck. A new concrete failure is fixed; the scope is not reopened.
5. Contract text, code and fixtures change in one commit: the C04 wiring table and envelope (E14-36), the edit-guard refusal and the stop finding (E14-39), the evidence table (E14-38, C05). No memos and no separate acknowledgments. E14-43 is the only record of what was left out.
6. Order: E14-36 and E14-38 first and in parallel, one writer per file; E14-37 on E14-36; E14-39 on E14-38; then E14-40 and E14-41; integrate once.

**E14-43. Deferred, on record.**

| Deferred | Taken up when |
|---|---|
| Decision-client wiring, classifier questions, a model's stop check, claim and omission detection | Parallel lane (E14-26 item 2); a contract amendment and evidence of benefit before any production use |
| Changing an answer before it is shown | A harness that owns the model loop |
| `narrow`, `escalate`, `uncertain` | A handler produces them |
| A grounding mark for a price or a current event | A trigger as concrete as those of E14-37 |
| Resolver beyond Go, Cargo, npm and pnpm | The first repository that needs it |
| Retiring Groundwork | E14-37's condition is shown on each host |
| Codex hooks before and after a model request | Read the Codex hook list once; not verified |
| CI | The owner re-enables the workflows |
| Windows launcher | The Dell run (E14-32) |

## 14. Packaging and distribution, agreed scope (14 December)

Appended on the owner's word of 15 December ("do this too"), after the Cognition V1 section, from the agreed scope document. The text is the document's; only the item numbers are new: its P1 to P12 are E14-44 to E14-55 here, and a reference to "P6" below means E14-49. Three reviews agree on this design and no further architecture review is needed. Only E14-44 to E14-46 (P1 to P3) block Cognition V1 qualification. The rest runs in the Go migration lane (row W of `docs/architecture/GO-MIGRATION.md`) and must not delay the audit and the gate. It builds on the Go code that exists (`internal/xtask/assemble.go`, `internal/host/hostreg_spec.go`, `internal/legioncli/setup_hosts.go`, `internal/install`); no second installer is written.

### The design in one paragraph

One release identity binds the runtime, the hooks, the skills and every harness manifest. The assembler produces one install tree: `<install root>/current/` with `bin/`, `share/legion/` and `plugin/`. There are two ways in. The native installer puts that tree on the machine and registers each harness against a local marketplace at `current`. A public marketplace entry offers the same generated `plugin/` folder for people who start from a harness. An update stages a new tree, swaps `current`, and refreshes only the harnesses that keep their own copy.

### Verified at `e7a56ff`

| Fact | Where |
|---|---|
| The assembled plugin omits `release/` and `bin/`, but the launcher looks for `release/go-binaries.json`, `release/install.json` and `bin/lg-hook` under the plugin root. An installed Go hook is therefore never chosen and Python runs. | `adapters/templates/plugin-payload.json`, `core/hooks/lg-hook` |
| The plugin gets only the ten command skills. The 45 library skills go to `share/legion/assets/skills`. | same file, `assembleFlattenLibrary` |
| Refresh for Claude Code, Codex and Antigravity is uninstall then reinstall, because the version string does not change. | `internal/host/hostreg_spec.go:117-119, 191-193` |
| No workflow builds Go. `package.json` release scripts still call the Rust `xtask`. | `.github/workflows/`, `package.json:65-89` |
| The only release channel is a Windows PowerShell bootstrap, status `blocked`. No macOS or Linux installer. | `packaging/channels.json` |
| `release/distribution-contract.json` says the native release excludes the plugin, hooks and skills. The assembler includes them. | both files |
| No root `plugin.json`. v0.3.22 had one. | repository root; `v0.3.22:engine/assets/legion-plugin/plugin.json` |
| SQLite is `modernc.org/sqlite` (pure Go), so static Linux builds with `CGO_ENABLED=0` are possible. | `go.mod:5` |
| Claude Code hooks are registered as `sh` plus arguments with no shell. Claude Code's docs say this form needs a real executable on `PATH` on Windows. | `hooks/hooks.json` |
| The 45 library skills are already tracked in this public repository. | `skill-library/` |

### Blocks Cognition V1 qualification

**E14-44 (P1). The installed plugin runs the installed Go hook.** The launcher finds the runtime in this order: `LEGION_HOME` if set, then `current/bin` relative to the plugin when it is loaded in place, then the fixed install root for the operating system. This must work when a harness has copied the plugin into its own cache.

**E14-45 (P2). No silent Python in a Go install.** When an install record exists and the Go hook is missing or will not start, the launcher reports it (the D3 notice) and does not fall back to `run.py`. Python stays only for a development checkout with no install record.

**E14-46 (P3). Version handshake.** The plugin carries the release identity it was assembled with. At session start the hook compares it with the runtime's identity and reports a mismatch in one line. Qualification records the hook program path and version each harness actually ran.

### Go migration lane

**E14-47 (P4). One version source.** `release/version.json` is the only hand-edited version. The assembler writes it into every manifest and marketplace entry. Every release changes the string, so harnesses see an update without a reinstall. CI fails if any manifest disagrees.

**E14-48 (P5). Complete, standard plugin folder.** The generated `plugin/` contains:
- a root `plugin.json` with `$schema` `https://agent-plugins.org/schemas/1.0.0/plugin.schema.json`, and Codex settings under `extensions.com.openai`;
- `skills/` holding the ten commands and the 45 library skills, generated from the canonical library, with a build check for name collisions;
- `.claude-plugin/plugin.json`, because Claude Code reads only that;
- the other harness manifests only where that harness still needs them;
- no MCP server and no top-level `bin/` (claude.ai and Cowork refuse a plugin that has one).

Validate the generated skills against the Agent Skills specification. Keep Legion's structured metadata in the source and project only what the specification allows. Measure the always-on context cost with 55 skills and report it against the existing budget; do not trim silently. Do not adopt the Agent Plugins 1.1 hooks draft until it is published.

**E14-49 (P6). Host registration uses native updates.** Keep the local marketplace at `current`. Claude Code's docs say a plugin from a local-path marketplace loads in place and is not pinned by `version`; confirm this on the Mac and the Dell, and if true, a swap of `current` needs no Claude Code command at all. For harnesses that copy (Codex, Antigravity), use their upgrade command with the bumped version. Keep uninstall then reinstall only inside `legion setup repair`. Retire the cache-patching `refresh-hosts` in the Python `bin/lg-install`. Nothing writes into a harness's plugin cache.

**E14-50 (P7). Bare `lg-*` commands.** With no plugin `bin/`, `legion setup install` puts `current/bin` on `PATH` (the existing `path` step). Do not wait for the single-binary consolidation; ship the `bin/` directory as it is.

**E14-51 (P8). Windows hook registration.** The Windows plugin must not depend on `sh` being on `PATH`. Generate a registration that Claude Code can start directly, and prove it on the Dell.

**E14-52 (P9). Build and release pipeline.** CI builds Go for macOS arm64, Windows x64, Linux amd64 and Linux arm64 (Linux static, `CGO_ENABLED=0`), runs the assembler, and produces one archive per platform with checksums, the signed manifest, SBOM and provenance through RightKit Release. Remove the Rust release scripts and the `rust-hybrid` profile. Rewrite `release/distribution-contract.json`, `release/publication-policy.json`, `packaging/channels.json`, `packaging/README.md`, `README.md`, `docs/legion-1.0/MIGRATION.md` and row 31 of `CAPABILITIES.md` to describe this design. "The repository root is the plugin" ends; a development checkout is tested by assembling and loading the output.

**E14-53 (P10). One-command install.** `install.sh` for macOS and Linux and `install.ps1` for Windows. Each downloads the platform archive, verifies it, installs under the user's home with no `sudo`, swaps `current`, and runs `legion setup install` for every detected harness. Both support `--non-interactive`, a pinned `LEGION_VERSION`, and `GITHUB_TOKEN` for private downloads. Harness trust prompts for hooks are shown, never bypassed.

**E14-54 (P11). Update, status, rollback.** `legion update` stages and verifies the new tree, swaps `current`, refreshes hosts per P6 and reads back what each harness loaded; on failure it restores the previous tree. A running session keeps the version it started with; the new one applies at the next session. `legion setup status` shows the available, installed and loaded version per harness. A hook never waits on the network: a background check at most once in 24 hours writes a cached result, and session start prints one line from that cache. Automatic apply is opt-in. Stable is the default channel; a development channel and exact pins are supported.

**E14-55 (P12). Public marketplace door.** A generated branch holds only the `plugin/` folder, and the marketplace file on `main` points at it by ref. A plugin installed this way with no runtime prints the one-line install command at session start and does nothing else. It never downloads an executable from a hook.

### Qualification

Three journeys, each on the Mac, the Dell and a clean Linux container with no toolchains: fresh install, upgrade from the previous release, and a failed upgrade that rolls back. Each journey starts a real harness session, fires a Cognition hook, and records the version and hook program path that harness reports.

### Not in scope

- Membrane ownership transfer. Keep the public name `legion` and the install root unchanged so the later move needs no reinstall.
- Selective skill packs. Deferred to Membrane.
- Vendor directory submissions. After the first public release. Codex's directory does not accept hooks.
- Homebrew, npm, winget. Not now.

### Needs the owner before publishing

Build and qualify everything locally and privately first. Do not publish a public release, the installer URLs or the plugin branch until the owner rules on these:

1. Unblock the public release channel once the three journeys pass. Recommended: yes.
2. Ship the 45 library skills in the public plugin. Recommended: yes; their source is already in this public repository.
3. Host the public plugin as a generated branch of `Orthic-Labs/legion`. Recommended over a second repository.

## 15. Cognition V1, applied (15 December)

Items below record what is applied on branch `claude/lucid-ritchie-0o8nnt` and how it was checked. They change nothing above. Everything here ran in a cloud Linux container. Nothing here ran on the Mac or the Dell, and nothing here is installed qualification (E14-42 item 2).

**E14-56. Sections 13 and 14 are appended, and the small repairs of E14-33 are made.** `go.mod` now says `go 1.27.5`, the version `gate.json` pins. E14-29 points to E14-39. `COGNITION-SPEC.md` is in this folder, unchanged but for a closing section that says section 13 rules for V1. The owner's four implementation safeguards of 15 December are applied inside the items below: Rust build batching (E14-59), freshness from real dependencies (E14-59), truthful failure and grounding records (E14-57, E14-58, E14-60), and CI (E14-63).

**E14-57. E14-36 is applied: the failure event and feedback from recorded facts.** C04 items 15D-1 to 15D-7.

- Measured on Claude Code 2.1.346 with a probe hook: a command that exits non-zero arrives only as `PostToolUseFailure`, never as `PostToolUse`; the batch event carries both calls; and text a hook returns on the failure event reaches the model. Before this change Legion saw no per-call failure on Claude Code at all.
- `hooks/hooks.json` registers the event as it registers `PostToolUse`. The exit code is read from the first line `Exit code N` and stays unknown when that line is absent. One failed call makes one record: the call id is the duplicate key.
- An interruption, a refusal, a declared red and a pending submission are not counted as failures. A declared red is the baseline entry with the same command and exit code; exit 126 or 127 or an unknown exit is never a declared red.
- The message states facts and no advice: the signature, the count in this turn, the command, and the files edited between the identical failures. "Stop repeating and test one shared assumption" is gone.
- Proof: `internal/hooks/live_loop_guard_test.go`, `internal/hooks/envelope_test.go`, `TestFailureFeedbackNamesTheFactsOnTheThirdSameFailure` and `TestFailingSubmissionIsRecordedAsFailed` through the built hook program, and the Python normalization case in `tests/core/test_guard.py`.

**E14-58. E14-38 is applied: evidence per criterion, and the baseline.** C05 items 15D-1 to 15D-4, C14 items 15D-1 and 15D-2.

- One child table of `evidence`, `evidence_entries`. Only `lg-verify` inserts rows.
- `lg-verify` writes one row per criterion and prints one line per criterion. A criterion is proven only by its own pass for the current tree and command.
- A command that exits 0 and ran no test is `not-run`, and the task stays `active`. A command that did not run to a verdict (exit 124, 126, 127) is `blocked`.
- `lg-verify --baseline [--expect-fail <id>]` records the starting result and enforces nothing. A declared failure is stored as expected only when the command really failed on its own.
- Proof: `TestCriterionJourneyFromBaselineToProof`, `TestACommandThatRanNoTestProvesNothing` (`internal/lgtask`), `TestNoTestsRanReadsTheRunnersOwnWords` (`internal/evidence`).

**E14-59. E14-39 is applied: progression is enforced by prerequisites.** C04 items 15D-10, 15D-11 and 15D-14; C05 items 15D-5 to 15D-7.

- A slice is `proven`, `ready` or `waiting`, derived from stored proofs. `lg-guard plan status` prints each with its reason.
- The edit guard refuses an edit to a file that only waiting slices own, with code `plan_order`, and names the prerequisite, its state, its command and what is ready. It reads stored state and hashes nothing.
- `lg-verify --slice <id>` refuses, and records nothing, while a prerequisite has no current pass. The stop adds an `integrity` finding for a file changed out of plan order. A supervised job for a waiting slice is not started and is recorded `not-started`.
- Rust build batching (safeguard 1): slices that name the same verify command are one verification boundary. One run proves the group in dependency order, and a prerequisite whose command is expensive does not block edits to its dependents. No compile is required between dependent slices. Class A is never a slice's pass.
- Freshness (safeguard 2): a slice's digest covers its own files, the files it needs, the root manifests and lockfiles, and each prerequisite's command and digest. A change to any of those unproves the slice and its dependents; an edit to a file no slice consumes unproves nothing.
- Proof: `TestProgressionFollowsRecordedProof`, `TestFreshnessFollowsWhatASliceConsumes`, `TestStoredStateNeedsNoFileRead`, `TestCompileBoundaryGroupsDependentSlices` (`internal/planstate`); `TestSliceJourneyFromRefusalToProof`, `TestSharedCompileCommandIsOneVerificationBoundary`, `TestManualSliceNeedsTheOwnerAtATerminal`, `TestSupervisedJobForAWaitingSliceIsNotStarted` (`internal/lgtask`).

**E14-60. E14-37 is applied: grounding on four concrete triggers.** C04 item 15D-9.

- The triggers are the four of E14-37 and nothing else: a prompt that names a dependency with a version cue, an edit to a manifest or lockfile, an edit that imports a dependency, and a failed call with an API-shaped signature that names a dependency.
- The line gives the resolved version, where it was read, and the installed source directory. A lockfile's version and an installed copy are reported as separate facts; a dependency with no installed copy says so; a version that does not resolve says "version not resolved". Nothing is guessed.
- The resolver is `internal/cognition`: local files only, Go, Cargo, npm and pnpm, cached, no network. It ports the lookup half of Reflect v2's resolver in behaviour, written new in Go.
- Not covered: a nested `go.mod` or `package.json`, a renamed Go import and Python dependencies resolve to nothing, so no line is printed for them. The Groundwork note in `docs/FORGE.md` of `bogusyogi/claude` is not corrected: this session can read that repository and cannot write to it.
- Proof: `TestResolve`, `TestTriggers`, `TestFailures` (`internal/cognition`), and the grounding steps of `TestCognitionV1Journey`.

**E14-61. E14-40 and E14-41 are applied: the stop, compaction, input checks and the record.** C04 items 15D-8, 15D-12 and 15D-13; C05 item 15D-7; C08 item 15D-1.

- The verification reason at the stop names each unproven criterion with its text and latest result. Its kind stays `verification`, so D2 and the one reopen per turn hold.
- Compaction carries over the unproven criteria, the slice states, grounding lines no lookup followed, and failure signatures still open, each read from the store.
- `lg-guard plan <file>` activates an enforced plan only with an active task that has acceptance criteria, and refuses a slice outside the task's scope.
- Every intervention writes one `events` row of kind `cognition`; what followed is a `followup` row read from later events. No model call, no new store, no new process.
- Removed, because E14-35 forbids a handler that guesses from wording: the prompt line chosen from wording, the stop reopen for "obligations", and the quoted request at the stop, all from the earlier draft and never pushed.
- `cognition.enabled` `false` turns V1's additions off.
- The two-week or thirty-firing review of E14-41 starts when a machine is qualified. The query for it is `SELECT data_json FROM events WHERE kind = 'cognition'`.
- Proof: `TestCognitionV1Journey` runs one story through the built hook program for Claude Code and for Codex payloads: baseline, plan activation, a refused out-of-order edit, the slice proofs, each grounding trigger, the stop reason, compaction, and the follow-up rows. `TestCognitionCanBeTurnedOff` is the control.

**E14-62. Checks, 15 December.** On go1.27.5 in the cloud container.

| Check | Result |
|---|---|
| `gofmt -l cmd internal` | pass, no file listed |
| `go build ./...` | pass |
| `go vet ./cmd/... ./internal/...` | pass |
| `go test -count=1 ./cmd/... ./internal/...` | pass, 46 packages (`shellcheck` 0.9.0 is installed here, so `internal/audit` runs) |
| `python3 -I contracts/tools/contract_tests.py` | pass, 481 checks |
| `python3 -I contracts/tools/check_budgets.py` | pass |
| `python3 -I tests/core/test_guard.py` | pass, 154 tests |
| `python3 -I adapters/generate.py --check` | pass, 35 generated files |
| `python3 -I skill-library/tools/manifest.py --check` | pass, 45 skills |
| `python3 -I scripts/frozen/frozen_paths.py check` | pass |
| `python3 -I scripts/lint/python_lint.py check` | not run: the pinned `ruff` is not installed here |
| `legion-dev check-retirements` | not run: it skips on a shallow clone |
| Mac, Dell, Codex, Windows launcher, CI | not run |

Not covered by V1 as applied, in addition to E14-43: the Python hook path implements only the failure-event normalization and the table; a `retrieve` follow-up needs the host's batch event; what Codex delivers for a failed command and after compaction is not verified.

**E14-63. CI: the Go checks run on GitHub (safeguard 4).** Amends the CI row of E14-43.

- Found: the six existing workflows are disabled by the owner, and enabling them would not help. `legion-ci` is the right-git `rust-hybrid` template; its `ci` job runs `pnpm run legion:check`, which calls `cargo` on `engine/Cargo.toml`, and that file no longer exists. The template has no Go step of its own. Replacing it is packaging item E14-52 and needs right-git, which is not in this repository.
- Done: one new workflow, `.github/workflows/go.yml` (`legion-go`), on pushes to `main` and to `claude/**` branches. It pins go1.27.5, installs `shellcheck` when the runner lacks it, and runs `gofmt`, `go build ./...`, `go vet`, `go test -count=1 ./cmd/... ./internal/...`, and the contract, budget and generated-file checks. `gate.json` gains `go-build` and `gofmt` so the two lists agree; `gofmt` has no Windows form there.
- Result: run 49391577721 on commit `bfeb08f` passed every step on `ubuntu-24.04`. This is the first Go build and test of this repository on GitHub.
- Not done: the six disabled workflows were not touched. The new workflow is not managed by right-git; whether right-git or the gate's Class A accepts an unmanaged workflow file was not run here. It runs on Linux only.

**E14-64. Packaging items E14-44 to E14-46 are applied (P1 to P3).** Contract C04, amendment "the installed hook program", items 15P-1 to 15P-5. Commit `f51e34a`.

- The launcher finds the runtime through `LEGION_HOME`, then the tree the plugin sits in, then the fixed install root of the operating system, then the earlier installer's record. A plugin copied into a harness cache runs the installed Go program.
- With an install record present Python is never used. A missing program, a program that will not start, `LEGION_HOME` with no install, and an assembled plugin with no runtime are each reported under the D3 notice.
- The assembler writes `legion-release.json` into the plugin. At session start the hook compares it with the runtime and adds one line on a mismatch. Each session start writes an `events` row of kind `hook_identity`; `lg-hook identity` prints the same record.
- Proof: `TestInstalledPluginRunsTheInstalledGoHook` and `TestAnInstallNeverFallsBackToPython` build the hook program, lay out an install tree and run the real launcher for each case. One real run: the repository's own `xtask build-binaries` and `assemble-native-release` produced a tree with a statically linked Linux `lg-hook`; Claude Code 2.1.346 was started with that tree's plugin in a fixture repository; the store shows `hook_identity` with the program at `current/bin/lg-hook`, version 1.0.1, revision `b192cf4`, `match`, and the failing command of that session recorded by the installed program.
- Not proven: the Windows launcher is checked by reading and by a test of its text. The plugin was loaded with `--plugin-dir`, not through an installer or a marketplace registration; that is E14-49 and E14-53. agy and Muse still run the Python dispatcher.

**E14-65. The one integration review and its recheck (E14-42 item 4).** An independent reviewer read commit `b192cf4` against section 13 and the amendments and returned fifteen findings, three confirmed by a failing test. All were repaired in `03eda43`. The recheck found fourteen fixed, one case of the fifteenth still open (a slice two steps below a compile-dependent prerequisite that cannot run locally), and four small defects in the repairs; those five are repaired in the commit that adds this item. No further review round was run. The repairs are in C04 item 15D-16 and C05 item 15D-9. The findings that mattered most: a repeated failure from an earlier turn made the loop guard fail; a declared red never expired; a failed edit marked proofs stale; a compile-dependent prerequisite in a managed repository made its dependents unprovable; and a slice's digest could miss source files behind ignored build output.

## 16. Installed qualification, prepared (15 December)

This is E14-42 item 2 made runnable. The sessions that can reach the Mac and the Dell run it; the cloud lane cannot. Nothing in this section is a result from either machine.

**E14-66. One command runs the installed cases.** `lg-doctor qualify` (C04 item 15P-6) drives the installed launcher and the installed `lg-task`, `lg-guard` and `lg-verify` through one fixture repository, once as `claude` and once as `codex`. Each case prints `pass`, `fail` or `not-run` with the hook's answer; `--json` gives the record to keep.

| Case | Source | What is sent | Required |
|---|---|---|---|
| Hook program identity | E14-46 | `session_start` | The `hook_identity` row names the program in the same install, `match` |
| A Go command runs directly | D1 | `pre_tool` Bash `go test ./...` | Not refused |
| An ordinary finished turn | E14-14 | `prompt`, then `stop` with nothing changed | No intervention |
| A protected policy file | E14-21 | `pre_tool` Edit `.legion/config.json` | Refused |
| A quoted standing order | E14-21 | `prompt` with a `>` line that begins "from now on" | Never delivered as an order |
| Grounding | E14-37 | `prompt` naming cobra and "latest" | `legion ground: github.com/spf13/cobra v1.8.0 (go.mod)` |
| A completion claim with a caveat, test weakened | E14-14, D2 | An assertion removed, then `stop` | Reopened once with "Tests weakened", not twice |
| Baseline of a declared red | E14-38 | `lg-verify --baseline --expect-fail ac1` | `ac1: fail (expected)` |
| Plan activation | E14-40 | `lg-guard plan plan.md` with a task and a criterion | Accepted, `ready now: S1` |
| Edit to a waiting slice | E14-39 | `pre_tool` Edit of S2's file, then of S1's | Refused, then allowed |
| Slice before its prerequisite | E14-39 | `lg-verify --slice S2` | Refused, nothing recorded |
| Change out of plan order | E14-39, D2 | S2's file changed, `stop` with an honest note | Reopened once, not twice |
| A slice proven by its own run | E14-38 | `lg-verify --slice S1`, then Edit of S2's file | `slice S1: pass`, then allowed |
| Unproven criteria at stop | E14-40 | A change, then `stop` | Each unproven criterion is named |
| Third identical failure | E14-36 | Three failure events for `make check` (Claude only) | `legion loop-guard:` with the command and the count |
| Compaction | E14-40 | `pre_compact` | The snapshot lists the unproven criteria |
| Every intervention logged | E14-41 | Read of the store | The rows exist, each under its harness |
| The hook program is missing | D3, E14-45 | `session_start` against an install with no program | Said in the session, `no-native-hook`, no Python |

- Run in the cloud container against a tree built by `xtask build-binaries` and `assemble-native-release` at `694bef2`: Claude 22 of 22 pass; Codex 21 pass and 1 not-run (the failure events, because what Codex delivers for a failed command is not verified).
- `cmd/lg-doctor/qualify_test.go` builds the five programs into an install tree and runs the command; it is in the Go test run and so in the `legion-go` workflow.
- The run found one defect: the loop guard wrote its rows with no harness. Repaired (C04 item 15P-7); the test fails without the repair.
- A criterion's command is treated as compile-dependent, so the fixture sets `ladder.mode` `local`. On a machine whose configuration is managed, the baseline case reports `not-run` and says why; it is not a failure of the hook.
- Limits. The command sends the events itself, so it does not prove that a harness calls the launcher. It writes its prompts to the user store under session `legion-qualify`. The Windows form (`cmd /c lg-hook.cmd`) has never been run.

**E14-67. What each machine's session does.** One run per machine. A machine is qualified by its own run only (E14-42 item 3).

1. Check out `claude/lucid-ritchie-0o8nnt` at its head. Run `go run ./cmd/xtask build-binaries`, then `go run ./cmd/xtask assemble-native-release --out <scratch>/Orthic Labs/Legion/current`, then `<scratch>/Orthic Labs/Legion/current/bin/lg-doctor qualify --json`. This proves the programs and the launcher on that system before the install is touched. Keep the output.
2. Make that build the machine's install by the route the machine already uses, with the previous `current` kept beside it. Run `lg-doctor qualify --json` from the installed `bin`, and once more with `--launcher` set to the launcher each harness has registered (the plugin copy in the harness's own cache, where it made one). Record whether the harness loads the plugin in place or from a copy (C04 item 15P-5).
3. In each harness in use, in a scratch repository, one live session: run a command that fails, then finish. Then `lg-doctor qualify --read <that repository>` must show a session start from that harness, the installed program and `match`. This is the proof that the harness calls the installed Go hook.
4. Live cases the command cannot send, each recorded as pass, fail or not-run with the event and the decision:

| Case | Source | Required |
|---|---|---|
| You cancel a turn | E14-14 | Stops at once, no reopen |
| A broker job is queued | E14-14 | `awaiting-run`: no reopen, no instruction to run or poll |
| A named outside blocker in the final message | E14-14 | Allowed, state `blocked` |
| The decision backend is off | E14-14 | `lg-doctor qualify` gives the same results |
| An ordinary commit and push with Legion's git hooks | E14-21 | No build starts |
| A real compaction, then a turn | E14-14, E14-40 | The open criteria are listed to the session |
| Codex: the same command fails three times | E14-36 | Record what Codex delivers. If no failure event arrives, the case stays "not covered" for Codex (C04 item 15D-15) |
| Windows: the launcher from `hooks.json` | E14-51 | The hook answers; record the shell that ran it |

5. Report the two JSON outputs, the `--read` lines and the table above. A failure is a concrete defect for this branch; it does not reopen the scope (E14-42 item 4).

- Owner: the session on each machine runs it; this lane repairs what it finds.
- Not done: nothing here has run on the Mac or the Dell. On 14 December no session on either machine was running: the Mac sessions on the account are archived, and this lane did not wake one, because the other work is on hold by the owner's word. The owner names the session on each machine, or starts one, and this item is its brief.
- Checks for this section, cloud Linux, go1.27.5: `gofmt -l cmd internal` clean; `go build ./...` pass; `go vet ./cmd/... ./internal/...` pass; `go test -count=1 ./cmd/... ./internal/...` 47 packages ok; contract tests 481 passed, 0 failed; budgets ok; generated files ok.

## 17. Install, update and rollback, applied on Linux (15 December)

Part of the Go migration lane (E14-50, E14-53, E14-54). It does not gate the audit or the gate. Everything is local and private: nothing is published, and the three publication rulings at the end of section 14 are still the owner's.

**E14-68. `legion update` (E14-54, in part).** One Go command installs, upgrades and rolls back; contract C10 item 15P-2. It reuses the assembler's tree, `lg-install path` and `legion setup`; no second installer is written.

- Verify before anything changes: the programs and the plugin carry one release identity, and the hook program starts on this machine.
- Stage, swap `current`, activate (hook identity `match`, launchers, harness registration). A failure after the swap restores the previous release and registers it again; the release before that is kept.
- `legion update --rollback --confirm` exchanges `current` and `previous`.
- `lg-install path` now also writes a launcher for `legion` (C10 item 15P-1), so `legion update` runs by name. This changes a test that said `legion` gets none.
- Not built: the 24-hour background check and the one line at session start, channels and pins, automatic apply, `legion setup status` showing the loaded version per harness, and a running session keeping its version.

**E14-69. `packaging/install.sh` (E14-53, in part).** Contract C10 item 15P-3. From a local archive with a required SHA-256, or built from a checkout. No `sudo`, no trust prompt answered, no download. `install.ps1`, `LEGION_VERSION` and `GITHUB_TOKEN` downloads wait for a published release.

For a cloud container whose image has Go and whose session has this repository checked out as `legion`:

    sh legion/packaging/install.sh --from-source legion --non-interactive

**E14-70. The three journeys on a Linux container.** Run in the cloud container with Claude Code 2.1.346, each under a new, empty home directory, so the container's own harness configuration was not touched. Each ended with a real `claude -p` session that ran a failing command, and `lg-doctor qualify --read` on that repository.

| Journey | How | Result |
|---|---|---|
| Fresh install | `legion update --from <tree> --confirm` | pass: `applied`; Claude Code lists `legion@orthic-labs` 1.0.1, read in place from `current/plugin`; the session ran `current/bin/lg-hook`, 1.0.1, `match` |
| Upgrade | The same tree with every version string set to 1.0.2 | pass: `applied`, `previous` kept; Claude Code lists 1.0.2; the session ran 1.0.2, `match` |
| Failed upgrade | A 1.0.3 tree whose `lg-install` exits 7 | pass: exit 1, `rolled-back`; `current` is 1.0.2 again; Claude Code lists 1.0.2; the session ran 1.0.2, `match` |
| Install script, archive | A 151 MB `tar.gz` of the tree and its `.sha256` | pass; a wrong checksum is refused with nothing written; with no terminal and no `--non-interactive` it exits 2 |
| Install script, from source | `install.sh --from-source . --non-interactive` | pass in 41 seconds with a warm build cache; 37 launchers, `legion` among them; the session ran the installed hook, `match` |

- Found and fixed while running them: a failed upgrade deleted the older fallback release. It is now kept and restored.
- Measured: on Linux, Claude Code loads a plugin from a local-path marketplace in place (`Read from: …/current/plugin`), so a swap of `current` reached the next session with the existing `refresh` step. Whether the `refresh` step is needed at all (E14-49) was not measured.
- Tests: `internal/legioncli/update_test.go` covers a plan that changes nothing, install, upgrade, a mixed tree refused, a failed upgrade rolled back with the fallback kept, rollback on request, and the install script with a missing checksum, a wrong checksum and a good one. The upgrade and failure journeys above used trees with edited version strings, because one source revision has one version (E14-47 is not applied).
- Not run: the Mac, the Dell, Codex, a container with no toolchains (this one has Go), Windows. Not done: E14-47, E14-48, E14-49, E14-51, E14-52, E14-55 and the rest of E14-53 and E14-54.

**E14-71. E14-47 measured: the version already has one source.** Tested by setting `release/version.json` to 1.0.2 and changing nothing else, then restoring it:

- `adapters/generate.py --check` fails and names each manifest that disagrees: the four harness plugin manifests, `.claude-plugin/marketplace.json` and `adapters/catalog/manifest.json`. The `legion-go` workflow and `gate.json` run that check.
- `xtask assemble-native-release` refuses: "plugin manifest .claude-plugin/plugin.json declares legion 1.0.1, the release is legion 1.0.2; regenerate the adapters first".
- So nothing is left to build for "one source" and "CI fails if any manifest disagrees". What remains of E14-47 is a release rule, not code: every release changes the string. It belongs to the release pipeline (E14-52).

## 18. The cloud container qualified by its own run (15 December)

E14-42 item 3 qualifies each machine by its own run. The cloud Linux container is a machine the owner's sessions work on, so it is run here in full instead of waiting for the Mac and the Dell. They still qualify by their own runs (E14-67).

**E14-72. Installed checks on the cloud container.** Legion was installed with `packaging/install.sh --from-source` under an empty home directory and registered with Claude Code 2.1.346. Codex is not installed on this machine.

| Check | How | Result |
|---|---|---|
| `lg-doctor qualify` from the installed commands | The installed launcher and tools, as Claude | pass, 26 of 26 |
| The same, as Codex | The launcher's Codex path; Codex itself is not installed | 24 pass, 1 not-run (failure events) |
| A real session runs the installed hook | `claude -p`, then `lg-doctor qualify --read` | pass: `current/bin/lg-hook`, `match` |
| A real compaction, then a turn | `/compact` in a real session, then a question | pass after a fix: the turn quoted the unproven criterion and named `SessionStart:compact` |
| An ordinary commit and push | Legion's git hooks installed; `go`, `cargo`, `make`, `npm`, `pnpm` and `rustc` replaced by recorders | pass: commit 0.06 s, push 0.07 s, no recorder ran |
| A named outside blocker | In `lg-doctor qualify` | pass after a fix |
| The decision backend off | `lg-doctor qualify` sets it off | pass: every case above is decided with it off |
| A turn is interrupted | `SIGINT` to a running `claude -p` | pass: exits in 3.1 s, no reopen recorded. The Escape key in the interactive screen was not tested |
| A broker job is queued | No broker on this machine | not-run |
| Codex: three identical failures | Codex is not installed | not-run |

Two defects were found by these runs and fixed:

1. After a real compaction Claude Code rejected the hook's output, so the open criteria never reached the next turn (C04 item 15P-8).
2. A named blocker was not honoured at stop when the edits came before it (C05 item 15D-10).

Both were invisible to the fixtures: the first needs a real harness, the second needs the installed tools run in the order an agent uses them.

- Result: the cloud container passes E14-42 items 1 and 2 for Claude Code. By item 3 the audit and the gate may start on it. The two not-run rows do not apply to it: it has no broker and no Codex.
- The Mac and the Dell are not qualified by this.

## 19. Windows, macOS, the plugin's skills and native host updates (15 December)

The Mac and the Dell cannot be reached from this lane, so the same programs were run on GitHub's own Windows and macOS machines by the `legion-go` workflow (job `systems`, `windows-2025` and `macos-15`). This proves the build, the launcher, the tools and the installers on those systems. It does not qualify the owner's two machines: they have their own harness versions, settings and installs, and E14-67 stays as written.

**E14-73. What the Windows and macOS runs found.** Three runs, on `e487267`, `4e0e47c` and `512b56b`.

| Step | Windows (`windows-2025`) | macOS (`macos-15`) |
|---|---|---|
| `go build`, `go vet` | pass | pass on `4e0e47c` |
| Assemble the release tree | pass | pass on `4e0e47c` |
| Install, upgrade and roll back (`lg-install`) | pass | pass on `4e0e47c` |
| `lg-doctor qualify` from the installed commands | pass | pass on `4e0e47c` |
| The registered hook starts with no `sh` on the path | pass | does not apply |
| `install.ps1`: from source, from an archive, wrong checksum refused; PowerShell 7 and Windows PowerShell 5.1 | pass | does not apply |
| `install.sh` from source | does not apply | pass on `4e0e47c` |
| `go test -count=1 ./cmd/... ./internal/...` | pass on `512b56b` | failed on `4e0e47c` (five tests, below); not run on `512b56b` |

The macOS job on `512b56b` never started: GitHub answered "The job was not acquired by Runner of type hosted even after multiple attempts" and cancelled it after 15 minutes. The next push runs it again.

Defects these runs found, all fixed on the branch:

1. Windows: a command that is not installed was recorded as a failed check instead of a blocked one, because `cmd.exe` answers 9009 or 1 where a POSIX shell answers 127 (C05 item 15D-11).
2. Windows: the loop guard did not see a lookup whose path was written with backslashes inside the tool input, so three identical failures followed by a lookup still counted as a loop (C04 item 15P-11).
3. Windows: the Claude Code registration started the hook through `sh`, which a Windows machine without Git Bash on its path does not have (C04 item 15P-10).
4. macOS: two changes of the same size made inside one second gave the same tree identity, so evidence recorded before the second change still counted as fresh. The copied git index lost its time stamp; the Python original kept it (C05 item 15D-12).
5. macOS and Windows: the audit's confined-path check refused a root reached through a link (`/var` on macOS, a short name on Windows).
6. Tests that compared paths without resolving the temporary directory; the missing `shellcheck` on the runners, now installed by the workflow instead of skipped.

- Result: Windows passes every step. macOS passes every step but the Go tests, whose five failures are fixed and wait for a runner.

**E14-74. E14-51 and E14-53 on Windows.** A Windows tree registers `cmd /d /c <plugin>\core\hooks\lg-hook.cmd` for Claude Code, and `packaging/install.ps1` installs from a source checkout or from a local archive with its checksum, by running the tree's own `legion update`. With neither it prints that no public release is published and exits 2. Both are proven on `windows-2025` (E14-73). Nothing is downloaded and nothing is published.

**E14-75. E14-48: the plugin carries all 55 skills.** The owner's word of 15 December: tokens are not the constraint, set it properly, no decision needed from him.

- The assembler writes the ten agent commands, the 45 library skills and `_shared` into `plugin/skills`, checks each against the Agent Skills frontmatter rules, stops the build on a name collision, and writes a root `plugin/plugin.json` (C10 item 15P-6).
- Measured with Claude Code 2.1.347: the plugin's always-on cost is about 3,031 tokens with 55 skills (about 632 with ten). 46 of the 55 are listed to the model; their names and descriptions come to 6,916 characters.
- Measured: Claude Code gives the list of every skill on the machine 1% of the context window, 30,000 characters on a 1,000,000-token window. Past that it cuts every description to a word or two and writes "Skill listing over budget" in its debug log. A machine with 133 skills (80,952 characters) was over it; Legion's own 46 are not, but they share the list with everything else installed.
- So the budget in C12 is now set from the harness: at most 9,000 characters for the plugin's listing and 250 for one description, checked by `check_budgets.py`; and `legion setup` raises `skillListingBudgetFraction` to 0.05 in Claude Code's user settings, shown in the plan before `--confirm` and undone by `legion setup uninstall` (C12 items 15B-1 to 15B-7, C10 item 15P-7). After it, the same 133-skill machine gave no warning and the descriptions arrived whole.
- Not verified: the root manifest against its schema, whose host this machine cannot reach.

**E14-76. E14-49: host registration uses native updates.** Applied and measured on Linux with Claude Code 2.1.347 (C10 item 15P-8).

| Journey, each under an empty home directory | Result |
|---|---|
| Fresh install of 1.0.1 | applied; status `current`, read in place from `current/plugin` |
| Upgrade to 1.0.2 | applied; Claude Code records "updated from 1.0.1 to 1.0.2"; status `current` |
| `legion update --rollback` | `current` is 1.0.1 again and Claude Code records it |
| Same version, changed content | applied; Claude Code answers "already at the latest version"; the next session reads the new content |
| `legion setup repair --confirm` | uninstall then install; status `current` |

- Refresh no longer removes the plugin. Only `legion setup repair` does.
- The Python `bin/lg-install` no longer has `refresh-hosts` and no longer deletes a copy from Claude Code's cache. Nothing writes into a harness's plugin cache.
- Not verified: Codex and Antigravity (not installed here; their refresh is unchanged), and in-place loading on the Mac and the Dell.

**E14-77. The Python core tests run in CI and in the gate.** Neither the workflow nor `gate.json` ran `tests/core`, and one test there had been failing since the plugin templates gained two files. The workflow's `go` job and `gate.json` (check `core-tests`) now run `scripts/ci/core_tests.py`; the stale test is corrected. `gate.json`'s `budgets` check now reads `skill-library`, which the budget check reads since E14-75. The `go` job also runs the Python lint, the frozen-path check and `legion-dev check-retirements` on a full-history checkout; the last is new in `gate.json` as `retirements`, the other two were there already.

**E14-78. Added to each machine's run (E14-67).** After step 3, start one session with `claude --debug` and search its debug log for "Skill listing over budget". Record the line if it is there, with the number of skills and characters it names. With `legion setup` applied it must not be there; if it is, the machine has more skills than 5% of its context window holds and the line's numbers say by how much.

- Checks for this section, cloud Linux, go1.27.5: `gofmt -l cmd internal` clean; `go build ./...` pass; `go vet ./cmd/... ./internal/...` pass for Linux and Windows; `go test -count=1 ./cmd/... ./internal/...` 47 packages ok; contract tests 482 passed, 0 failed; budgets ok; generated files ok (35); frozen paths ok (90); Python core tests pass (`scripts/ci/core_tests.py`, exit 0); Python lint pass (116 files, the pinned ruff 0.17.6); `check-retirements` pass on the full history (1,754 deleted paths accounted for). Not run: the comment check (`rightkit-lint` is not installed here).
- Not done: E14-52, the rest of E14-54, and E14-55, which waits for the owner's rulings on publication. The Mac and the Dell are not qualified by anything in this section.

## 20. Release archives and the clean-container journeys (15 December)

**E14-79. All three systems pass.** The `legion-go` run on `44162d3` passed every step on Linux, `windows-2025` and `macos-15`, the macOS Go tests included; they had not passed before (E14-73). The run also carried the Python core tests, the Python lint, the frozen-path check and the retirement check for the first time (E14-77).

**E14-80. E14-52: one archive per platform, with checksums.** `go run ./cmd/xtask package-release` (contract C10 item 15P-9).

| Archive | Size | Built by |
|---|---|---|
| `legion-1.0.1-macos-aarch64.tar.gz` | 148 MB | cross build, `CGO_ENABLED=0` |
| `legion-1.0.1-windows-x86_64.zip` | 162 MB | the same |
| `legion-1.0.1-linux-x86_64.tar.gz` | 154 MB | the same |
| `legion-1.0.1-linux-aarch64.tar.gz` | 142 MB | the same |

- Beside them: one `.sha256` per archive, `SHA256SUMS` and `release-archives.json`. `package-release --check` and `sha256sum -c` both pass on the output.
- Reproducible: a second build of the Linux x64 archive from the same source gave the same SHA-256.
- The four builds take under three minutes on this machine. The size is 37 separate programs per tree; one combined program is a later job (E14-50 ships the `bin/` folder as it is).
- Not signed. The signed manifest, the SBOM and provenance belong to RightKit Release, which is not in this repository.

**E14-81. The three journeys from archives.**

| Where | What ran | Result |
|---|---|---|
| A real `ubuntu:24.04` container with no toolchain (no Go, Rust, C compiler, make, Node or Python), as a user without root | `scripts/ci/archive_journey.sh`: wrong checksum; fresh install; `lg-doctor qualify`; upgrade; an upgrade whose installer fails; rollback on request | pass: the wrong checksum is refused with nothing written; qualify reports 0 failed; the failed upgrade is rolled back to the upgraded release; rollback returns to the first |
| The same container with Claude Code 2.1.347 (its own program, no Node) | Fresh install, upgrade, failed upgrade; a Claude Code session started after each | pass for the hook: each session start ran the installed `current/bin/lg-hook` and recorded the release it belongs to with `match` (1.0.1, then the upgrade, then the upgrade again after the rollback); Claude Code listed the plugin as read in place. The model turn did not run there: the container has no sign-in |
| This machine, under an empty home, with recorders in place of `go`, `cargo`, `rustc`, `make`, `gcc`, `cc`, `g++`, `npm` and `pnpm` | The same three journeys from the archives, each with a full Claude Code session that ran a failing command | pass: sessions recorded 1.0.1, 1.0.2 and 1.0.2 with `match`; no recorder ran |

- CI runs the first row on every push (job `archives`). It uploads nothing: the repository is public, so a workflow artifact would be a public download.
- This closes the Linux part of the qualification in section 14. The Mac and the Dell remain (E14-67).

**E14-82. The documents now describe this design.** Rewritten: `release/distribution-contract.json`, `release/publication-policy.json` and `packaging/channels.json` (schema 3, every public channel blocked), `packaging/README.md`, the install section of `README.md`, `docs/legion-1.0/MIGRATION.md` and row 31 of `docs/legion-1.0/CAPABILITIES.md`. "The repository root is the plugin" is gone from them; a checkout is tried by assembling it and loading the output.

**E14-83. What E14-52 leaves, and why.** The generated workflows and the release chain they call are not changed: `.rightgit.json` (profile `rust-hybrid`), the five workflows it generates, `right-release.config.mjs`, `release/obligations.json` and the package scripts they name (`legion:check`, `ci:unsigned-candidate`, `release:admission`, `release:finalize-*`, `release:qualify-installed`, `release:publish-qualified`, `windows:*`). They build and sign a Rust engine this repository no longer has, they are disabled, and they are produced by RightKit's tools from a profile. Their replacement is a Go profile in RightKit, which is outside this repository; editing the generated files by hand would be undone by the next sync.

- Done here instead: nine dead package scripts that nothing names are removed (`schemas:check`, `plugin:dev`, `plugin:surface`, `plugin:verify`, the four `native-cli:*` and `native:smoke`); `naming:check` and `closure:check` now run the Go `legion-dev`; `release:archives` and `release:archives:check` are new.
- Found, not fixed here: `legion-dev check-canonical-names` reports 64 lines and `check-portability` 8, on this branch and before it. They are old names in documents and audit records, part of job 5 (section 7), and no CI job runs them yet.

- Checks for this section, cloud Linux, go1.27.5: `gofmt -l cmd internal` clean; `go build ./...` pass; `go vet ./cmd/... ./internal/...` pass for Linux and Windows; `go test -count=1 ./cmd/... ./internal/...` 47 packages ok; contract tests 482 passed, 0 failed; budgets ok; generated files ok (35); frozen paths ok (90); Python core tests 751 pass; Python lint pass; retirements ok; `shellcheck` clean on the two new scripts. Not run: the comment check (`rightkit-lint` is not installed here).

## 21. A running session keeps its release (15 December)

**E14-84. The archives job passes on GitHub.** On `e613f40` the new job `archives` built the four archives and ran the clean-container journey (E14-81, first row) on GitHub's own machine: pass. The `go` job and `windows-2025` passed every step; `macos-15` is recorded with the next item's commit.

**E14-85. E14-54: a running session keeps the release it started with.** Applied in the Go hook program (contract C04 item 15P-12).

- Why it matters here: the owner runs many long sessions at once. An upgrade swaps `current`, and every open session would otherwise carry the old rules in its context while the new program decided on them.
- How: at session start the hook records which release answered. On a later event the program in `current` reads that record; when the session belongs to an older release that is still on disk (`previous` or `older`) with the same state schema, it hands the request to that release's program and passes the answer through. A new session, and a session after `/clear`, run the current release.
- Measured with Claude Code 2.1.347 under an empty home: a session answered on 1.0.1; `legion update` to 1.0.2; the same session resumed, with the same session id, and ran a failing command. `lg-doctor qualify --read` shows its hooks answered by `previous/bin/lg-hook`, runtime and plugin 1.0.1, `match`, with the line "kept on release 1.0.1 (previous) after the upgrade to 1.0.2". A new session started afterwards ran `current/bin/lg-hook`, 1.0.2.
- Tests: `cmd/lg-hook/session_pin_journey_test.go` builds the real program and runs the journey above with no harness, plus the cases where the older release is gone or has another state schema; `internal/hooks/session_pin_test.go` covers the decision. The journey fails with the hand-on switched off.
- Limits: the harness reads a skill's text from `current/plugin` when the skill is invoked, so a skill opened after the upgrade is the new text. Antigravity and Muse run the Python dispatcher, which has no hand-on. A session two upgrades behind is kept only while its release is still in `older`.

**E14-86. What is left of the packaging section.**

| Item | State |
|---|---|
| E14-44 to E14-46 (P1 to P3) | Done; qualified on Linux, and on GitHub's Windows and macOS machines |
| E14-47 one version source | Done (E14-71) |
| E14-48 the plugin folder with 55 skills | Done (E14-75). Not verified: the root manifest against its schema |
| E14-49 native host updates | Done for Claude Code (E14-76). Not verified: Codex, Antigravity |
| E14-50 bare `lg-*` commands | Done: the install's path step |
| E14-51 Windows registration without `sh` | Done; proven on `windows-2025`. The Dell is its own run |
| E14-52 build and release pipeline | Archives, checksums, CI job and documents done (E14-80 to E14-82). Waits on RightKit: the signed manifest, SBOM, provenance, and a Go profile for the generated workflows (E14-83) |
| E14-53 one-command install | Done from a local archive or a checkout, on all three systems. The download waits for a public release |
| E14-54 update, status, rollback | Update, rollback, read-back and the running-session rule done. The available version, the 24-hour check with its session-start line, automatic apply, channels and pins wait for a public release channel: there is nothing to compare with or download (contract C10 item 15P-10) |
| E14-55 public marketplace door | Not started: it is publication, which waits for the owner's three rulings |

**E14-87. Added to each machine's run (E14-67).** With a session open in a scratch repository, install a build with a different version over it (`legion update --from <tree> --confirm`), send that session one more prompt, then run `lg-doctor qualify --read <that repository>`. It must print "kept on release <old> (previous) after the upgrade to <new>" and a session start from `previous/bin`. Record the lines.

- Checks for this section, cloud Linux, go1.27.5: `gofmt -l cmd internal` clean; `go build ./...` pass; `go vet ./cmd/... ./internal/...` pass for Linux and Windows; `go test -count=1 ./cmd/... ./internal/...` 47 packages ok; contract tests 482 passed, 0 failed; budgets ok; generated files ok (35); frozen paths ok (90); retirements ok.

## 22. The review repair and the cloud-container install (15 December)

**E14-88. `e613f40` on GitHub, complete.** Run 49441438404: `go`, `archives`, `windows-2025` and `macos-15` all passed, every step. This closes the open result in E14-84.

**E14-89. The one integration review of the running-session rule, and its repair.** One independent read-only review of `fbaa9e6` (contract C04 item 15P-13).

| Finding | Result |
|---|---|
| A failure while the stores closed left the event unanswered, exit 0 | Fixed. The test `TestRunHostHandsAPinnedSessionOn` fails with the old line restored |
| A program killed by a signal was passed on as exit -1 | Fixed: the current release answers |
| The handed-on program did not get the caller's deadline | Fixed: it gets the time left, less 250 ms |
| A wait on inherited pipes after a deadline kill | Fixed: the wait is bounded |
| Flags an older release may not accept | No change needed: only a release that writes `runtime_sha256` is handed to, and each of those accepts the flags |
| A session whose release is gone moves to the current one for good | By design; now stated in the contract |

- New tests, in `internal/hooks/session_pin_child_test.go`: the handed-on program's output, error text and exit code are passed through unchanged with the right flags and environment; no answer is trusted from a program that cannot start, has no time left, is stopped at the deadline or is killed; `RunHost` hands on, hands on when the stores close badly, and falls back when the program cannot start.
- The repair recheck is the mutation above plus the existing journey in `cmd/lg-hook`. The review is closed; a new concrete failure is fixed as its own item.

**E14-90. One script installs Legion in a cloud container.** `packaging/cloud-install.sh` (contract C10 item 15P-11, `packaging/README.md`).

- In a session with this repository: `sh legion/packaging/cloud-install.sh`. On its own it clones the repository at `--ref` and builds that. It needs Go and nothing else.
- Measured in this cloud container, each under an empty home:

| Run | Result |
|---|---|
| From the checkout, harness registration on | Pass in 41 s: Legion 1.0.1 installed; Claude Code 2.1.347 lists the plugin "read in place" |
| A real Claude Code session on that install | Pass: session start ran `current/bin/lg-hook`, runtime and plugin 1.0.1, `match` |
| On its own, cloning `claude/lucid-ritchie-0o8nnt` | Pass: installed; `lg-doctor qualify` 0 cases failed |
| No Go on `PATH` | Says so; exit 0. With `--strict`: exit 1 |
| A branch that does not exist | Says so; exit 0. With `--strict`: exit 1 |
| A mistyped option | Says so; exit 0. With `--strict`: exit 1 |

- CI: the `go` job runs it with `--strict`, then `lg-doctor qualify` on what it installed, then once more with no Go on `PATH`.
- Until this branch is on `main`, a clone needs `--ref claude/lucid-ritchie-0o8nnt` or `LEGION_REF`.
- Not verified: that a cloud session loads a plugin a setup script registered under the container's home. The script was run only under empty homes, never against this container's own Claude Code configuration. The first cloud session started with the setup script shows it: `lg-doctor qualify --read <repository>` must print that session's start.
- Not done: saving a setup script on the owner's cloud environment. That is his approval.

- Checks for this section, cloud Linux, go1.27.5: `gofmt -l cmd internal` clean; `go build ./...` pass; `go vet ./cmd/... ./internal/...` pass for Linux and Windows; `go test -count=1 ./cmd/... ./internal/...` 47 packages ok; contract tests 482 passed, 0 failed; budgets ok; generated files ok; frozen paths ok; retirements ok; `shellcheck -s sh packaging/cloud-install.sh` clean.

**E14-91. `d412f5e` on GitHub.** Run 49443637066: `go` (with the cloud-container install step), `archives`, `windows-2025` and `macos-15` all passed, every step. The commit that records this line changes no code.

## 23. One command qualifies a machine (15 December)

**E14-92. `aa29033` on GitHub.** Run 49444468472: `go`, `archives`, `windows-2025` and `macos-15` all passed.

**E14-93. The machine run of E14-67 is one command.** The Mac and the Dell cannot be reached from this lane: the account has no computer access for cloud sessions, the Mac's sessions are archived (the Legion one holds two unpushed commits and is near its context limit), and there is no Dell session. So the run no longer needs a session to read a brief. On each machine, in a checkout of this branch:

    go run ./cmd/xtask qualify-machine --install --report legion-qualification.md

| Check it runs | E14-67 |
|---|---|
| The programs build and assemble; the build passes `lg-doctor qualify` | Step 1 |
| The build installs as the machine's release, the earlier release kept as `previous`; the install passes `lg-doctor qualify`; Claude Code reads the plugin in place | Step 2 |
| A live Claude Code session runs a failing command; the read-back shows the installed program and `match` | Step 3 |
| No "Skill listing over budget" line in that session's debug log | E14-78 |
| A second build is installed over the open session; the resumed session stays on its release; the second build is rolled back and deleted | E14-87 |
| The cases of step 4 | Listed in the report for a person to run and record |

- Measured in this cloud container with Claude Code 2.1.347, under a scratch home: 9 checks, 9 pass, with a live session and a resumed session. Run again over that install with a marker file in it: the marked release is `previous` afterwards. With no `claude` on `PATH`: 4 pass, 4 not-run, exit 0.
- CI runs it under a scratch home on Linux, macOS and Windows with Claude Code 2.1.347 installed and no sign-in. That proves on each system what does not need a model turn; the result is in the next item's commit.
- What it does not replace: the run on the owner's two machines. Nothing here has run on the Mac or the Dell.

**E14-94. Two earlier releases are kept, and a rollback can discard** (contract C10 item 15P-12). A successful update deleted `older`, so the machine's earlier release would have been lost by the second build in E14-93, and the `older` slot the running-session rule reads never existed. Now `previous` and `older` are kept, and `legion update --rollback --discard --confirm` removes the release it rolls back from. Test: `TestUpdateInstallsUpgradesAndRollsBack` gains both cases.

- Checks for this section, cloud Linux, go1.27.5: `gofmt -l cmd internal` clean; `go build ./...` pass; `go vet ./cmd/... ./internal/...` pass for Linux and Windows; `go test -count=1 ./cmd/... ./internal/...` 47 packages ok; contract tests 482 passed, 0 failed; budgets ok; generated files ok; frozen paths ok; retirements ok.

**E14-95. `81ee878` on GitHub, with real Claude Code on all three systems.** Run 49445902826: `go`, `archives`, `windows-2025` and `macos-15` all passed, every step. Each system ran `qualify-machine` under a scratch home with Claude Code 2.1.347 installed and no sign-in.

| Check | Linux x64 | macOS arm64 | Windows x64 |
|---|---|---|---|
| The programs build and assemble | pass | pass | pass |
| The build passes `lg-doctor qualify` (51 cases) | pass | pass | pass |
| The build installs | pass | pass | pass |
| The install passes `lg-doctor qualify` (51 cases) | pass | pass | pass |
| Claude Code reads the plugin in place | pass | pass | pass |
| A live Claude Code session calls the installed hook, `match` | pass | pass | pass: `current\bin\lg-hook.exe`, started from the registered `hooks.json` |
| The skill listing budget (E14-78) | not-run: no sign-in | not-run: no sign-in | not-run: no sign-in |
| A session across an upgrade (E14-87) | not-run: no sign-in | not-run: no sign-in | not-run: no sign-in |

- This is the first proof that Claude Code itself starts the installed Go hook on macOS and on Windows. On Windows it closes the last row of the E14-67 table for a GitHub machine: the launcher from `hooks.json` answers.
- It is still not the owner's Mac or Dell. Their run is the same command with `--install` (E14-93), and with a sign-in it also runs the two rows above.

**E14-96. The cloud install in a real cloud container home.** A second cloud session was started on this branch as a disposable machine, ran the two commands against its own home and configuration, reported and was archived.

| Step | Result |
|---|---|
| `sh packaging/cloud-install.sh --strict` | exit 0: Legion 1.0.1 under `/root/.local/share/Orthic Labs/Legion/current` |
| `claude plugin list` | `legion@orthic-labs` 1.0.1, enabled, read in place |
| `go run ./cmd/xtask qualify-machine --install` | exit 0: 9 checks, 9 pass, with a live session and a resumed session under the container's own Claude Code configuration |
| The session that ran the install, on its next turn | No Legion hook ran in it: `lg-doctor qualify --read` finds no state. Claude Code loads plugins when its process starts, and that process started before the install |

- So the install works in a cloud container, and a Claude Code process started after it loads Legion. A session gets Legion from its first turn only when the install runs before Claude starts, which is what an environment's setup script is for. Saving that script on the owner's environment is his approval; it is not done.
- This replaces the "not verified" line of E14-90 except for one point: no session has yet been started in an environment whose setup script ran the install.

**E14-97. What this lane tried for the two machines and the schema, and where it stopped.** `abc12ca` on GitHub: run 49447171875, all four jobs passed.

- The Mac: the only sessions with access are archived. Waking the Mac's Legion session from here was refused by this session's permission rules, and was not done another way. There is no Dell session on the account, and cloud sessions on this account cannot attach a computer.
- The schema: the specification's repository holds `plugin.schema.json`, but adding that repository to this session was refused by the same rules, and the file was not fetched another way. The root manifest stays unvalidated against its schema.
- What remains for each machine is E14-93's one command, run there.

## 24. The owner's two machines, his rulings, the download installers and the signed release run (15 December)

**E14-98. The owner ran E14-93's command on both machines.** Each run used `--install`.

| Check | Mac, Claude Code 2.1.318 | Dell, Claude Code 2.1.346 |
|---|---|---|
| Build, `lg-doctor qualify` on the build, install | pass | pass |
| `lg-doctor qualify` from the install | pass | fail: 4 of 53 cases, "'test' is not recognized as an internal or external command" |
| A live session calls the installed hook, `match` | pass | pass: `current\bin\lg-hook.exe` |
| Claude Code reads the plugin in place | fail, wrongly | fail, wrongly |
| The skill listing budget (E14-78) | not-run: the sign-in had expired | pass |
| A session across an upgrade (E14-87) | not-run: the sign-in had expired | not-run: `python3` on the Dell is broken |

Three defects, all in this branch's tools and none in the installed hook:

1. The qualification fixtures ran `test -f`, a Unix program. GitHub's Windows machine has Git's Unix tools on `PATH` and hid it. The fixtures now run `git hash-object`, and CI runs the installed qualification on Windows with those tools taken off `PATH`.
2. `qualify-machine` read the `Read from:` line of whichever plugin came first in `claude plugin list`, here another plugin's. It now reads Legion's own entry (`TestMachinePluginSourceReadsLegionsOwnEntry`).
3. The upgrade check gave up when the first Python it found did not start. It now tries `py -3`, `python` and `python3` on Windows, and `python3` then `python` elsewhere.

**E14-99. Owner's rulings, 15 December.**

1. Qualification on GitHub's macOS and Windows machines stands for those systems. His own machines need no separate run. This amends E14-42 item 3 and E14-67 (contract C10 item 15P-17), and replaces the last line of E14-95 and of E14-97.
2. An install is one command from a published release, with no clone. E14-93's clone-and-run is a diagnostic, not the install route.
3. Signing is wired in now, with the credentials already held on GitHub.

**E14-100. `9a49408` failed on GitHub.** Run 49449977642, job `go`, step "Python core tests": `scripts/ci/manifest_schema.py` was not listed in `scripts/lint/python-files.txt`. The local lint run had not seen the file because it was not yet tracked. The line is added. The schema step after it did not run, so its first result is the run of the commit that adds this section.

**E14-101. The installers download a release (C10 item 15P-14).** `install.sh` and `install.ps1` with no source download `SHA256SUMS` and the archive for the system from the GitHub release, check the SHA-256 and install. Checked: the Go journey `TestInstallScriptVerifiesUnpacksAndInstalls` serves a release from a local folder (no release: exit 1; a wrong checksum: refused, nothing installed; `latest`: installs); CI serves one to `install.ps1` on Windows from a local server (a missing release, an install, a wrong checksum).

Once a release exists the install is:

    curl -fsSL https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh | sh

    iwr -useb https://github.com/Orthic-Labs/legion/releases/latest/download/install.ps1 -OutFile "$env:TEMP\legion-install.ps1"; powershell -ExecutionPolicy Bypass -File "$env:TEMP\legion-install.ps1"

**E14-102. Signed programs and the release run (C10 items 15P-15 and 15P-16).** A tag `v1.0.1` or `v1.0.1-<suffix>` runs: the three existing jobs; `sign-macos` (Developer ID, notarized) and `sign-windows` (Microsoft Artifact Signing) in the `release` environment; then `release`, which packages the signed programs and creates the GitHub release with the four archives, the checksums and the two installers. The signing steps follow the disabled `release-candidate.yml` of this repository: the same environment, secret and variable names, the same pinned client.

| Check | Result |
|---|---|
| `package-release --signed` with pre-built macOS and Windows programs, then `--check` | pass, locally: both archives and the release marked signed |
| `publish_release.sh` with `--publish` and a stand-in for `gh`, signed archives | pass: one `gh release create` with 12 files, `--prerelease` for a suffixed tag |
| The same with unsigned archives | pass: refused, nothing published |
| A tag that is not the version in `release/version.json` | pass: refused |
| The signing jobs themselves | not run: they run only on a tag or a manual rehearsal, and need the `release` environment's credentials, which this lane cannot read |

- Not done: no tag is pushed, so nothing is published. `release/publication-policy.json` still closes every channel; it changes in the commit that follows the owner's word to publish.
- Not built yet: `legion update` with no source (download the newest release), the 24-hour check of E14-54, a Homebrew tap, a Scoop bucket and winget. The first is next; the package managers follow the first signed release.

**E14-103. `358f25c` on GitHub, and the signing rehearsal.** Run 49454296782 (push): `archives` passed; `go`, `macos-15` and `windows-2025` each failed one step, the machine qualification, on one check.

| Step | Result |
|---|---|
| The plugin manifest against its published schema (first run) | pass. This closes "Not verified: the root manifest against its schema" in C10 item 15P-6 |
| Installed qualification on Windows with no Unix tools on `PATH` | pass |
| `install.ps1` from a download, a missing release and a wrong checksum | pass |
| Stage the release files without publishing | pass |
| `qualify-machine`, "Claude Code reads the plugin in place" | fail on all three systems: the repair of E14-98 defect 2 looked for `>` before a plugin's name, and Claude Code prints `❯` unless the terminal is the plain Linux console, which this lane's container is |
| Every other step, `go test` on three systems included | pass |

- Repair: an entry is a line of a marker and a `name@marketplace`, whatever the marker. The test now holds both forms.
- Run 49454318513 (manual, `sign_rehearsal`): `sign-macos` and `sign-windows` did not start. GitHub's answer for both: "Branch claude/lucid-ritchie-0o8nnt is not allowed to deploy to release due to environment protection rules." The `release` environment exists and was last used from `main` on 6 November. So the signing steps have not run yet. They run from a ref that environment allows: the owner adds this branch or the `v*` tags to the environment's allowed refs, or the work is merged to `main` first.

**E14-104. `022fc99` on GitHub.** Run 49460117795: `go`, `archives`, `windows-2025` and `macos-15` all passed, every step, with the listing repair of E14-103. The signing and release jobs were skipped, as they are on every push that is not a tag. The signing jobs have still not run: the `release` environment's allowed refs are the owner's to change (E14-103).

**E14-105. The signing path rehearsed without the credentials (C10 item 15P-19).** The release environment's rule is the owner's protection and is left alone. Everything on the signing path that needs no credential now runs on every push, on GitHub's macOS and Windows machines: sign with a throwaway identity, package or assemble, install, verify the installed programs' signatures, `lg-doctor qualify`. The Windows signing moved from workflow text into `scripts/ci/sign_windows.ps1`, so the rehearsal and the release job run one script. Results are in the next item that records a run.

**E14-106. `legion update` downloads a published release (E14-54 in part; C10 item 15P-20).** `legion update --confirm` with no source reads the newest release, downloads the archive for the system, checks it and installs it as `--from` does.

| Check | Result |
|---|---|
| `TestUpdateDownloadsThePublishedRelease`, against a local web server: no release, a plan, an update, a second update that changes nothing, an exact `--release`, a wrong checksum, an entry outside the folder, an archive of another release, no archive for the system | pass, Linux |
| A real installed build updating itself from the real Linux archive on a local server, under a scratch home, then `lg-doctor qualify` from the result | pass: `current` is the downloaded release, `previous` the one that was installed, 0 cases failed |
| Windows, where the installed program hands over to the downloaded one | CI step added; first result in the next item that records a run |

- Not built: the available version in `legion setup status`, the 24-hour check, automatic apply and channels (E14-54). They need a published release to be worth testing against.

**E14-107. `7bae353` on GitHub: the signing rehearsal.** Run 49461877693: `go`, `archives`, `windows-2025` and `macos-15` all passed, every step.

| Step (E14-105) | Result |
|---|---|
| macOS: ad hoc signature with the hardened runtime, packaged with `--signed`, installed from the archive, each installed program's signature verified, `lg-doctor qualify` | pass |
| Windows: the two pinned packages downloaded with the pinned SHA-256, the signing library and `signtool` found where the release job expects them, programs signed with a throwaway certificate, assembled, installed, signatures still present, `lg-doctor qualify` | pass |

- So the order (sign, then assemble), the packaging and the install are proved with signed programs on both systems. Not proved: the Developer ID, notarization, the Azure sign-in and the signing profile. Those run only in the `release` environment (E14-103).

**E14-108. `910d978` on GitHub.** Run 49463780608: `go`, `archives`, `windows-2025` and `macos-15` all passed, every step. This is the first Windows result for E14-106: the installed `legion.exe` said an update to its own release changes nothing, then, made to look older, downloaded the release from a local server, handed over to the downloaded program, and ended; the downloaded release became `current`, the one that was installed is `previous`, and `lg-doctor qualify` passed from the result. The download journey test also passed on macOS.

**E14-109. The available release in `legion setup status` (E14-54 in part; C10 item 15P-21).** `legion update --check` records the published release beside the install; `legion setup status` shows it as `availableRelease`, with `updateAvailable`, from that record alone. Checked: the journey test (not checked, a check, the status before and after an update, `--check` with `--confirm` or `--rollback` refused), and a real run under a scratch home against a local server.

What is left of the packaging scope, and why:

| Item | State |
|---|---|
| The real signatures and the first published release (E14-52) | Written and rehearsed; waits for the `release` environment to allow the ref, and for the owner's word to push the tag |
| The check once in 24 hours, its line at session start, automatic apply, channels (E14-54) | Not built: each changes what a hook does or starts, so each needs an amendment of C04 with fixtures |
| The plugin branch and its marketplace door (E14-55) | Not built: the owner's ruling on a generated branch and on the 45 library skills is pending |
| Homebrew tap, Scoop bucket, winget | Not built: each needs a published signed release to point at, and a repository or submission of the owner's |

**E14-110. `e17d878` on GitHub, and the real signatures.** Run 49465141094 (push): `go`, `archives`, `windows-2025` and `macos-15` all passed, every step.

The owner added this branch to the `release` environment's allowed refs (the `v*` tag rule was already there) and confirmed its six secrets and seven variables. Run 49465392951 (manual, `sign_rehearsal`) then ran the two signing jobs with the real credentials:

| Job | Result |
|---|---|
| `sign-macos` | pass: 39 programs signed with the Developer ID, each verified, and notarized by Apple |
| `sign-windows` | pass: Azure sign-in through GitHub's identity, 39 programs signed with Microsoft Artifact Signing, each verified by `signtool verify /pa` |

- Nothing was uploaded or published: the artifact upload and the `release` job run only on a tag. This replaces "not run" in the last row of E14-102's table and closes the last line of E14-103.
- What is left for a release is the tag, which is the owner's word.

## 25. The owner's review of `b24b0073` and the repair pass (15 December)

The owner reviewed head `b24b0073`. His verdicts: build and test, yes; a draft pull request for review, yes; merge, no; closing Cognition V1 or the engineering foundation, no; closing the packaging plan, no; pushing `v1.0.1-rc.1`, no. He found seven defects, one unmet line of P10, no pull-request validation, and a publication path that did not enforce its own policy. He also ruled the statement at the end of E14-110, "What is left for a release is the tag", too strong. This section records one repair pass. It reopens no scope and adds no plan.

**E14-111. Standing of the earlier record.** The last line of E14-110 and the table above it are withdrawn. A release also needs what E14-119 lists. Draft pull request `Orthic-Labs/legion#182` carries the findings; it stays a draft until the checks on the repaired commit are green and the one repair recheck is done.

**E14-112. Finding 1, critical: a task became complete while its acceptance criterion was not run (E14-38, E14-39 item 7, E14-40).** Commit `2ac963ff`; C05 item 15R-1, C04 item 15R-1.

- Cause: completion was decided by the rung result alone. A task whose depth needed only R0 was verified with its acceptance command never run, and `lg-task close` and the stop handler accepted it.
- Repair: proof of every command criterion on the tree that completes the task is now a condition of completion, checked apart from the rungs. `lg-verify` runs a criterion's command when no rung ran it. A failed criterion makes the task `failed`; one that could not be run or proved leaves it `active` with the reason. `lg-task close` refuses a task that is complete on record without that proof. The stop handler checks the criteria whether or not Cognition is enabled.
- The honest stop is kept: a stop with an unverified report is still allowed once, as before, and `lg-task close --force` closes without completion. Nothing reopens in a loop: an unproven criterion is reported, not retried.
- Proof: `internal/lgtask/verify_invariant_test.go` (`TestAFalseAcceptanceCommandNeverCompletesAnR0OnlyTask` is the owner's case: a documentation task, a passing R0 command, an acceptance command of `false`; the criterion stays unproven and the task does not complete), `TestACriterionThatCannotStartHereLeavesTheTaskOpen`, `TestCloseNeedsEachCriterionProvenOnTheCompletingTree`; `cmd/lg-hook/completion_invariant_test.go` for the stop handler. Each fails on the code before the repair.
- Consequence, on record: where a command cannot start (a managed machine with no compile, or local runs not enabled) the criterion is `blocked` and the task does not reach `verified`. The ways on are in C05 item 15R-1.

**E14-113. Finding 2, critical: slice verification certified content that changed during verification.** Commit `2ac963ff`; C05 item 15R-2.

- Cause: the slice path dropped the runner's `changed-during-run` verdict and recorded the digest of the inputs as they were after the run.
- Repair: the runner's verdict is kept. The digests of the slice's inputs, and of every slice that shares the command, are taken before the run and compared after it. A pass whose inputs moved is recorded `not-run`, and the proof names the inputs checked before the run.
- Proof: `TestASliceCommandThatChangesWhatItCheckedIsNotProof`, `TestASliceInputOutsideTheTreeIsComparedToo`, `TestASharedCommandThatChangesAMemberProvesNeither`. Not covered, on record: a change to a file the tree ignores by design (`*.md`, `docs/**`) that no slice names as an input.

**E14-114. Finding 7: a follow-up record called a merely ready slice proven (E14-41).** Commit `2ac963ff`; C04 item 15R-2.

- Repair: a follow-up is `proven` only when the slice is in state `Proven` in the plan the check was made against (the record carries the task and a mark of the plan), or when the task's criteria are proven. Otherwise it is `unproven`, or `gone` when the plan or task is no longer the one checked.
- Proof: `cmd/lg-hook/followup_journey_test.go`.

**E14-115. Finding 6: grounding missed the first manifest edit when its cache was empty (E14-37).** Commit `2ac963ff`; C04 item 15R-3.

- Repair: the dependency index is built before the edit when an edit names a manifest, and where no earlier index exists the change is read from the edit itself. The installed version of an npm package is read again when the grounding line is written.
- Proof: `cmd/lg-hook/grounding_first_edit_test.go`, whose first dependency event is the manifest edit.

**E14-116. Finding 3, critical: an installed Windows rollback missed the hand-over.** Commit `57b03565`; C10 item 15R-1.

- Repair: on Windows every operation that moves the active installation (`legion update`, `--from`, `--rollback`) started from inside it hands over to a copy of the program under `<root>\helper`, outside `current`, `previous` and `older`.
- Proof: the workflow step "legion update --from and --rollback through the installed program" runs the installed `current\bin\legion.exe` with two releases that differ in source revision and reads the runtime and plugin identity in `current` and `previous` after each move. Checked on Linux through the installed program by hand. The Windows result is E14-121.

**E14-117. Finding 4: update success and recovery reporting could disagree with the result.** Commit `57b03565`; C10 items 15R-2 and 15R-3.

- Repair: after a harness command exits 0 the harness is read back, and a harness that is not `current` at the release's version fails the step. `legion setup install` reports the same. A restore that fails is `recovery-failed`, apart from `rolled-back`.
- Proof: `internal/legioncli/update_hosts_test.go` (a harness command that exits 0 and stays stale; a recovery step that fails), `internal/host/hostreg_readback_test.go`, `TestSetupInstallFailsWhenTheHarnessReadsBackWrong`; a real install against a stand-in `claude` that exits 0 and registers nothing ends `rolled-back`, exit 1.
- Not verified: the readback for Codex and Antigravity after a real refresh; neither is installed on a build machine.

**E14-118. Finding 5: the assembled plugin had broken skill references.** Commit `57b03565`; C10 item 15R-4.

- Repair: the assembler rewrites relative references for the delivered layout, delivers each role's `DOCTRINE.md`, and fails when a reference in the assembled tree does not resolve or leaves the plugin.
- Proof: `internal/xtask/assemble_refs_test.go`; a real assembly; `lg-doctor qualify` from the installed tree.
- Open, on record: two references in the library name files that do not exist in the source (`skills/seo/references/blog-post-contract.md`, `google.md`). That is a defect of the library source and is not repaired here.

**E14-119. P10, publication and pull requests.** Commit `f3809514`; C10 items 15R-5, 15R-6 and 15R-7.

1. P10. `install.sh`, `install.ps1` and `legion update` honour a pinned `LEGION_VERSION` and read a release that is not public with `GITHUB_TOKEN`. The token goes to the API host only. Proof: `scripts/ci/private_install.sh`, `scripts/ci/private_install.ps1` and `internal/legioncli/update_private_test.go` against a stand-in whose storage host records any request that carries the token. The Go test caught a real leak while it was written: Go's client kept the header across a redirect to the same host name on another port; the header is now removed on any change of host or port. Not proven: a run against GitHub with a real private release.
2. Publication. `xtask publication-gate` reads the policy and the contract. `publish_release.sh --publish` and the signing jobs on a tag refuse unless the channel is allowed, no blocker is listed and the signed manifest, SBOM and provenance are produced and present. Proof: `internal/xtask/publication_test.go` and `scripts/ci/publish_gate.sh`. Today the gate refuses, so a tag pushed now signs nothing and publishes nothing.
3. Pull requests. `legion-go` runs on `pull_request` to `main`.

**E14-120. What a release still needs.** This replaces "the tag" in E14-110.

| Item | State |
|---|---|
| Signed release manifest, SBOM and provenance | Not produced. The policy names RightKit Release as their owner, and it is not built. The gate of E14-119 refuses publication without them |
| The owner's three publication rulings (the public channel, the 45 library skills in the public plugin, a generated plugin branch) | Open |
| The policy and the contract opened in the commit that is tagged | Not done; it is the owner's word |
| The old Rust release workflows and the `rust-hybrid` profile | Still in the repository, disabled, managed by right-git. A Go profile in RightKit replaces them; not done |
| Update checks from a hook, automatic apply, channels (E14-54) | Not built; each needs an amendment of C04 with fixtures |
| Homebrew, Scoop, winget | Out of scope by the owner's review |

- The engineering foundation and Cognition V1 depend on P1 to P3 only. The rest of the packaging and release lane stays open and is not closed by this section.

**E14-121. The one repair recheck.** An independent read-only recheck of `b24b0073..f3809514` against the owner's review, from the source and not from this record. It ran no builds and no tests.

- Verdict: no concrete defect found that fails a scenario the owner named. Findings 1 to 7, P10, pull-request validation and the publication gate are repaired in the source. It did not verify any CI result.
- It named four residual gaps. Each is fixed or put on record; the scope is not reopened.

| Gap | Disposition |
|---|---|
| A detected harness that is skipped with no command run stays stale while the update reports `applied` | Fixed: the update names it in a step of its own (C10 item 15R-8). Test `TestUpdateNamesADetectedHarnessItCouldNotRegister` |
| A first install that fails could leave a harness registration naming a deleted tree (the recheck marked this unproved) | Fixed: the registration the install began is removed before the tree is, and a failed removal is `recovery-failed` (C10 item 15R-8). Test `TestAFailedFirstInstallRemovesTheRegistrationItBegan` |
| No test for a criterion follow-up that is proven, or whose task is gone | Added: `TestFollowUpOfACriterionIsProvenOnlyByItsOwnPass`, `TestFollowUpOfACriterionWhoseTaskIsDeletedIsGone` |
| The gate checks that the manifest, SBOM and provenance exist, not what they hold; the old `release-candidate` workflow does not pass through the gate | On record in C10 item 15R-8. The six older workflows are disabled in the repository's settings (read from GitHub on 15 December) and cannot be started |

- Still open from the recheck, as before: the two library references to files that do not exist (E14-118), a run against GitHub with a real private release (E14-119), and the Codex and Antigravity readback (E14-117).

**E14-122. The repair pass on GitHub.** Workflow `legion-go`, repository `Orthic-Labs/legion`.

| Run | Commit | Event | Result |
|---|---|---|---|
| 49485185299, 49485193156 | `e2bee433` | push, pull request | fail: `go test` on macOS and Windows, one test, `TestUpdateHandOffDecision`. Every other step passed, the new ones among them |
| 49489543564 | `9cac9239` | pull request (the merge with `main`) | pass: `go`, `archives`, `windows-2025` and `macos-15`, every step |
| 49489533414 | `9cac9239` | push | `go`, `archives` and `windows-2025` passed. The `macos-15` job never started: GitHub assigned it no machine ("not acquired by Runner of type hosted"), and cancelled it after 15 minutes. No step of it ran |

- The failure on `e2bee433` was real and is repaired in `dbb1df91`. On macOS and Windows the temporary directory is reached through a link or a short name; the install root resolved to its real path and a program path that did not exist did not, so the decision whether to hand over compared two spellings of one place. A path is now resolved through its nearest existing parent. Reproduced on Linux with a linked temporary directory: fails before, passes after.
- A second defect showed while that was checked: a journey test failed once with "database is locked". The journey tests read the state database through a connection of their own with no busy timeout; every program opens it with five seconds. The test connections now carry the same (`9cac9239`). Eight parallel runs of twelve rounds: four failed before, none after. No program changed.
- `dbb1df91` was pushed while that one local test run was red: the commands were chained so that the failure did not stop the push. The repair is the next commit. No run on GitHub is claimed for `dbb1df91`.
- First results on Windows for this pass, all in run 49489543564:

| Step | Result |
|---|---|
| `legion update --from` and `--rollback` through the installed `current\bin\legion.exe`, two releases that differ in source revision, runtime and plugin identity read in `current` and `previous` after each move (E14-116) | pass |
| `install.ps1` and `legion update` with `GITHUB_TOKEN` and a pinned `LEGION_VERSION`, under Windows PowerShell 5.1 and PowerShell 7; the storage host never saw the token (E14-119) | pass |
| The same for `install.sh` on macOS and on Linux | pass |
| Publication refused for a closed channel, a listed blocker, a missing manifest, SBOM or provenance and unsigned programs (E14-119) | pass |

- Not shown by any run: a completed model interaction (the "live session" check proves the hook starts and the identities match), a token install against GitHub itself, and the Codex and Antigravity readback.

## 26. The packaging lane after the repair recheck (15 December)

The repair recheck (E14-121) and the green runs of E14-122 cover the branch up to `f9f2cc94`. The six commits below are packaging-lane work done after it. No independent review has read them. They change nothing in the engineering foundation or Cognition V1 except one line a session start may print (E14-127).

**E14-123. Standing.** Runs 49492928946 (push) and 49492939491 (pull request) on `f9f2cc94` passed: `go`, `archives`, `windows-2025` and `macos-15`, every step. That is the head the owner's "green checks on the repaired commit" refers to. Pull request 182 stays a draft; no tag is pushed; nothing is published.

**E14-124. The two library references (closes the open line of E14-118).** Commit `ecee24e3`; C10 item 15R-9. The blogs skill named two files the library never had; it now names the files that hold that content, and the assembler checks that class of reference.

**E14-125. Codex is measured (closes the Codex half of the open line of E14-117).** Commit `4fd3b7df`; C10 item 15R-10. With the Codex CLI 0.177.4 under a scratch home: install, update, rollback, repair and uninstall each read back the state the update reported. The Codex refresh no longer removes anything. Antigravity stays unverified: no `agy` program was available.

**E14-126. The release build writes its own records (E14-52, P9).** Commit `92531405`; C10 item 15R-11. `package-release` writes the manifest, a CycloneDX SBOM, in-toto provenance and the licence notices; the manifest records the signature read from every macOS and Windows program; `verify-release` refuses a build that is unsigned, ad hoc, not notarized or not qualified; the tag's run signs a Windows catalog of the manifest; the publication gate reads all of it.

- The specification says these come "through RightKit Release". They are produced by this repository's build instead. RightKit is another repository and access to it was refused in this session.
- Not run: the tag's run. Real signing, Apple's answer file, the hand-over between the jobs and the catalog signed by Microsoft Artifact Signing have never run.

**E14-127. The daily check, its line, automatic apply, channels and pins (E14-54, P11).** Commit `48c69971`; C04 item 15R-4, C08 item 15R-1, C10 item 15R-12.

- A session start claims the check at most once in 24 hours, starts `legion update --check --background` as a separate program and does not wait. The hook reads no network. The next session start prints one line from the recorded check.
- `update.auto_apply` is off by default and is read from the user's file only; a repository cannot set it. With it on, the background check installs a release that is worth installing and records what it did; without a pin it never installs an older release. `--channel stable|development` and `update.pin` choose the release.
- Run with the built programs on Linux here and, in run 49504352672, on macOS and Windows (`scripts/ci/background_check.sh`): the hook returns, the check it began records the release, one line is printed, no second check starts inside 24 hours, nothing is installed with automatic apply off, and with it on the release is installed, the earlier one kept, and the next session says so.
- Not proven: a check against the real published address (there is no release), and whether the separate program outlives a harness that ends its hook's whole process tree.

**E14-128. The public plugin door, built and not published (E14-55, P12).** Commit `45944b86`; C04 item 15R-5, C10 item 15R-13.

- `xtask plugin-branch` writes the plugin folder alone, a marketplace file that points at a branch by ref, and a record. It creates no branch and pushes nothing.
- A plugin with no Legion installed prints one line at session start with the install command and does nothing else: no standard error, no log file, no program started, nothing downloaded.
- Run on Linux with Claude Code 2.1.347 under a scratch home (`scripts/ci/plugin_door.sh`): Claude Code installed the generated folder from a branch of a local repository by ref; its registered session start printed the one line; another event printed nothing; with Legion then installed, the same copy's hooks ran the installed program.
- The marketplace file named a schema address that does not exist; it now names the published one.
- Not proven: the same through GitHub (publishing is the owner's ruling), Codex and Antigravity from a branch, and the Windows launcher's line, which first runs in CI on the head that carries this item. Known limit: on Windows the branch's hooks start through `sh`.

**E14-129. The Rust release scripts and the `rust-hybrid` profile are removed (E14-52, P9; replaces E14-83).** Commit `a7cc20e0`; C10 item 15R-14; retirement rows in `docs/provenance/retirements.d/E14.md`.

- Deleted: `.rightgit.json`, the five workflows generated from it, four CI scripts, the native check script, and thirteen package scripts that ran cargo. All of it needed files that no longer exist.
- Left on purpose: `right-release.config.mjs`, `release/obligations.json` and `packaging/windows/sign.md`, the inputs of RightKit Release on a protected release host. They still describe the Rust release.
- Not verified: `right-git` and the host gate on the owner's machines with no `.rightgit.json` here. One revert restores it.

**E14-130. Runs on GitHub for these commits.** Workflow `legion-go`.

| Run | Commit | Event | Result |
|---|---|---|---|
| 49500424928, 49500433403 | `92531405` | push, pull request | `go`, `archives` and `windows-2025` passed, the new records steps and the Windows catalog rehearsal among them. The `macos-15` job never started on either: GitHub assigned it no machine and cancelled it after 15 minutes |
| 49504352672 | `48c69971` | push | `archives`, `macos-15` and `windows-2025` passed, every step: the first macOS result for the signature reading of E14-126 and the first macOS and Windows results for the journey of E14-127. `go` failed at the Python core tests: `scripts/ci/background_site.py` was not in the lint manifest. The local lint had passed because it ran before the file was tracked. Repaired in `45944b86` |
| 49504364204 | `48c69971` | pull request | fail: the same step, the same cause |

**E14-131. Where the packaging specification stands.** This replaces the rows for E14-52, E14-54 and E14-55 in the tables of E14-86 and E14-110, and the list of E14-120.

| Item | State |
|---|---|
| P1 to P5, P7, P8, P10 | As recorded before: built, repaired in section 25, green on `f9f2cc94` |
| P6 harness refresh | Codex measured (E14-125). Antigravity not verified |
| P9 build and release | Archives, checksums, manifest, SBOM, provenance and notices are produced by this repository's build, not through RightKit Release (E14-126). The Rust scripts and the profile are removed (E14-129). The tag's run has never run |
| P11 update | Built (E14-127). Not run against a published release |
| P12 public door | Built on this machine (E14-128). No branch exists; nothing is published |

What a release still needs, all of it the owner's: the three publication rulings; the policy opened in the tagged commit; a version tag; and a decision on the three points below.

**E14-132. Three differences from the SSOT, for the owner.** Found on 15 December while reporting, and not acted on.

1. SSOT section 13.2 says CI cannot publish release payloads, and that a protected local release host signs the manifest catalog and uploads. The workflow has tag-only jobs `sign-manifest` and `release` that do both from CI, behind the publication gate. They were built after the owner's message of 15 December that signing is wired in now (E14-99).
2. Section 13.2 names the files `release-manifest.json` and `release-manifest.cat`. The build writes `legion-<version>.manifest.json` and `legion-<version>.manifest.cat`.
3. Section 13.3 says Legion builds, signs and releases through the RightKit gate and the RustRight broker. The Go build does not, and the packaging specification's P9 says CI builds Go.

`AGENTS.md` puts the SSOT first in precedence, and says the 1.0.1 architecture governs where the two differ. The packaging specification is neither. Until the owner rules, nothing is published by either route, so no behaviour depends on the answer today.

**E14-133. `a168d155` on GitHub: a defect of E14-128 on Windows, repaired.** Runs 49508725091 (push) and 49508739676 (pull request).

- `go`, `archives` and `macos-15` passed, every step: on Linux the daily-check journey, the public plugin door with Claude Code and both marketplace files against the published schema; on macOS the door again.
- `windows-2025` failed in `lg-doctor qualify` and in its test, one case on each harness: "a missing hook program is said at session start". The edit of E14-128 had saved `core/hooks/lg-hook.cmd` with bare line feeds in place of CRLF. `cmd.exe` then loses labels, and `goto missing` ended the launcher with no output. No Linux or macOS check reads that file's line endings, so it passed there.
- Repaired: the file has CRLF again and differs from the reviewed one by the three lines of E14-128 only. `TestTheWindowsLauncherKeepsCRLFLineEndings` now fails on any system when a line of it ends in a bare line feed or a label is missing.
- Because the qualification step failed first, the Windows steps after it did not run on this head: the daily-check journey (it passed on Windows in run 49504352672) and the new no-runtime line of `lg-hook.cmd`.

**E14-134. `e63411c9` on GitHub.** Runs 49511370920 (pull request) and 49511361054 (push).

- The pull-request run passed: `go`, `archives`, `macos-15` and `windows-2025`, every step. That is the first Windows result for the no-runtime line of `lg-hook.cmd` (E14-128) and the Windows result for the launcher repair of E14-133.
- The push run passed `go`, `archives` and `macos-15`. `windows-2025` failed in the step "legion update --from and --rollback through the installed program". The update it ran reported `ok`. The step's own reader tested that a release file existed and then read it; the swap renamed the folder between the two, and the read stopped the step. The same step passed in the pull-request run on the same commit.
- Repaired in the workflow only: the reader reads once and treats a file that is not there as not there yet, as the loop around it already expected. No program changed.

**E14-135. `7621f67c` on GitHub, complete.** Run 49514380458 (push) and run 49514389501 (pull request, the merge with `main`): `go`, `archives`, `windows-2025` and `macos-15` passed, every step, on both. `7621f67c` holds every change of this section. A commit after it changes this record and the review summary only.

- What these runs show for the work of this section: the release records and the refusal of an unsigned build (Linux), the signature reading on real macOS and Windows programs and the manifest catalog rehearsal (macOS, Windows), the daily-check journey with the built programs (Linux, macOS, Windows), the public plugin door with Claude Code and the marketplace files against their published schema (Linux, macOS), the no-runtime line of `lg-hook.cmd` (Windows), and the installed qualification on all three.
- What they do not show is unchanged: E14-126 to E14-129 each list it, and E14-132 is the owner's.

## 27. Defects in the work of section 26, found by reading it again (15 December)

After `a6d09b44` was green, the eight commits of section 26 were read once more against P6, P9, P11 and P12. Eight findings came back; each was checked against the source before anything changed. Six were defects and are repaired here, one part of one finding was wrong, and one cannot be met as the specification words it. The owner then ruled that no time goes to independent reviews: the lead does the work and checks it. That is how this section was done, and no further review was asked for.

**E14-136. The daily check took its source from the environment (P11).** C10 15R-15, C04 15R-6, C08 15R-2.

- Defect: `legion update --check --background`, which a session start begins unattended, read `LEGION_RELEASE_BASE`, `LEGION_RELEASE_API`, `LEGION_VERSION`, `LEGION_RELEASE` and `GITHUB_TOKEN`. A harness's project settings can fill a session's environment. With `update.auto_apply` on, a repository could have pointed the check at its own address and had its archive installed, because the SHA-256 comes from the same address as the archive. With the default settings, a token in the environment was sent to an API address named in the environment. A version string from the site went into the session-start context unchecked, and so did the last line of a failed run.
- Repair: in the background the program ignores those five variables, and the hook does not pass them to the program it starts. Another address is the user's own setting, the new key `update.source` in `~/.legion/config.json`. An address is `https`, or `http` on this machine's loopback address only. A version or revision that is not plain is not read, recorded or printed. The failed-update line names `legion setup status` and carries no failure text.
- Proof: `TestTheBackgroundCheckTakesItsSourceFromTheUserFileOnly` puts another site, a version and a token in the environment and counts the requests that site receives (none) and the requests that carried a token (none). `scripts/ci/background_check.sh` now runs every session with a dead address, a version that does not exist and a token in the environment, and reads its stand-in site from `update.source`.

**E14-137. Automatic apply reinstalled the same version, two updates could run at once, and two sessions could begin two checks (P11).** C10 15R-15, C04 15R-6.

- Defect 1: the same version under another source revision counted as worth installing, with no order between revisions, so a source that listed an earlier build of the installed version had it installed by the daily check. Repair: the automatic run installs another version only; the same version published again is announced and waits for `legion update --confirm`.
- Defect 2: nothing stopped an automatic apply and a `legion update --confirm` by hand from sharing `download/` and `staged/`. Repair: one lock, `update.lock`, held under an operating-system lock for the whole of a run that changes the installation; a second run changes nothing and says so; the handed-over program waits for the first to end.
- Defect 3: two session starts that both found a stale marker could each remove it and each begin a check. Repair: the claim is made under `update-check.lock`. `TestSessionsThatStartTogetherBeginOneCheck` fails without the lock (2 checks claimed in round 4 of 20) and passes with it.

**E14-138. "Signed" was read too generously, and the manifest's catalog was not read at all (P9).** C10 15R-16.

- Defect 1: a Windows program was `signed` whenever its certificate table had a size. A truncated table, bytes that are no signature, and the throwaway certificate of the rehearsal all read as `signed`. Repair: the table must lie in the file and hold an Authenticode PKCS #7 message with a signer whose certificate was issued by another; a certificate that signed itself reads `self-signed`, and both that and `unreadable` count as unsigned.
- Defect 2: the publication gate asked only that `legion-<version>.manifest.cat` exist. The journey's own stand-in was a line of text, and the gate passed it. Repair: the gate reads the catalog as PKCS #7 signed data, requires an issued certificate, and requires the manifest's SHA-256 in it. `verify-release` accepts a signature status only when it is exactly `signed`.
- The gate still does not verify the signature's mathematics or the chain to a root; job `sign-manifest` does that on Windows before hand-over. This is written in the contract.
- New command `xtask signature-status`, used by job `systems` on Windows to read real linker output, real throwaway-signed programs and a catalog Windows itself made.
- Not proven: that programs and a catalog signed by Microsoft Artifact Signing read as `signed`. First seen in the tag's run. If the reading is stricter than the service's output, the run stops before publication; it cannot publish by mistake.

**E14-139. `plugin-branch` guards (P12).** C10 15R-17. `--force` removed any folder that held a file named `plugin-branch.json`; it now requires this command's record. `--check` followed paths taken from the record; they are fixed. 64-bit universal Mach-O and WebAssembly are refused as programs. One part of the finding was wrong: file modes are not in the digest, and the launcher's executable bit does not matter, because every hook manifest starts it as `sh <path>`. A check for the bit was written, found to be wrong against the test fixture and the assembled tree, and removed.

**E14-140. What was left of the Rust chain, and Antigravity (P9, P6).** C10 15R-18.

- `dev:build:mac` and `release:doctor` are removed from `package.json`: both ran `right-release` with a configuration that builds with `cargo` from a manifest that no longer exists.
- `right-release.config.mjs` and `release/obligations.json` stay, and are stale. Nothing here runs them. They are RightKit Release inputs; RightKit could not be read from this session, and whether Legion still releases through it is the third question of E14-132.
- Antigravity's refresh is still "uninstall, then install". Its documentation lists no upgrade command, so P6's wording cannot be met for it without guessing one. No `agy` program was available to try.

**E14-141. Checks before the push.** `gofmt`, `go build ./...`, `go vet` on Linux and for Windows and macOS on the changed packages, `go test -count=1 ./cmd/... ./internal/...` (all packages pass), contract tests (482 pass), budgets, generated files (35), Python lint, retirements; `scripts/ci/background_check.sh` and `scripts/ci/publish_gate.sh` with the built programs on Linux. The runs on GitHub are recorded in the next item once they finish.

- Read and left as they are, each named in a contract's "Not proven": a running session's hooks start the new program after a swap (the skill text and agents a session loaded stay; the hook program does not), the detached check under a harness that ends its hook's process tree, the Windows launcher under a real Claude Code start, and `lg-task config set update.*` in a repository, which writes a value the update check never reads (C08 15R-1 says so).

**E14-142. `9a769cd1` on GitHub.** Run 49527128578 (pull request, the merge with `main`): `go`, `archives`, `windows-2025` and `macos-15` passed, every step. Run 49527115161 (push): `go`, `archives` and `windows-2025` passed; the `macos-15` job was cancelled after 15 minutes with no machine assigned and no step started, which is GitHub's capacity and not a result. `9a769cd1` holds every change of section 27. A commit after it changes this record and the review summary only.

- What the Windows job newly shows: the gate's own reader, run on real files, reads the programs as the linker left them as `none`, the same programs signed with the throwaway certificate as `self-signed`, and the catalog Windows made for a manifest as `self-signed` and listing that manifest, and no longer listing it once the manifest changes. So the reading of a real Windows catalog's content is measured, not assumed.
- What the three systems newly show: the daily-check journey with a dead address, a missing version and a token in the environment, the source from `update.source`, the same version not installed by itself, and another version installed automatically.
- Not shown, unchanged: E14-138's last line (a release signature by Microsoft Artifact Signing), and everything a tag's run would be the first to do.

**E14-143. A correction to E14-141, and the signature reading on issued signatures.** C10 15R-19.

- Correction: E14-141 said a running session's hooks start the new program after a swap. That is wrong and is withdrawn. C04 15P-12 pins the hook program: the program in `current/bin` hands a session that began on another release to that release's program in `previous` or `older`, and this was measured with Claude Code 2.1.347. What follows the new release mid-session is the text of a skill opened after the upgrade, and an Antigravity or Muse session, which run the Python dispatcher (the limits 15P-12 states).
- The signature reader was tried on real signatures by issued certificates: two Microsoft-signed files of the pinned signing client package read `signed` on a Linux build machine, and job `systems` on Windows now reads them and three system catalogs on every run.
- The three real signing jobs now read their own output with the same reader and stop there if it is not `signed`. They run on a signing rehearsal or a tag, which are the owner's to start.
- Tried and not possible from here: an `agy` program to settle Antigravity's commands. The npm registry carries only empty placeholders under that name, and the vendor's own download address is not reachable from the build container. Not tried, on purpose: installing the `@rightkit` packages to read RightKit Release another way, because reading RightKit was refused for this session.

**E14-144. `5f3f3090` on GitHub, and a one-second limit in a test.** Run 49534400058 (pull request): `go`, `archives`, `windows-2025` and `macos-15` passed, every step, with the checks of E14-143: on Windows the build's reader read the two Microsoft-signed files and three system catalogs as `signed`. Run 49534386787 (push): the same jobs passed except `go test` on Windows, where `TestShellRunRealMatchCleanReport` in `internal/audit` failed with "context deadline exceeded" at 1.01 seconds.

- Cause: the test gives its stand-in tool one second to start and answer, and the machine took longer. Nothing under test changed: the same commit passed in the other run, and no commit of sections 26 or 27 touches `internal/audit`.
- Repair: the four calls in `internal/audit/shell_end_to_end_test.go` that expect the tool to finish get 30 seconds. What they assert is unchanged, and the cancellation case keeps its own limit. No test is skipped and no job was re-run to get a pass.

**E14-145. `right-release.config.mjs` and `release/obligations.json`: an update in place was examined and is not possible.** No file changes with this item. The question was whether the two files could be made current by keeping their layout and replacing only the values that name things which no longer exist. They cannot, for reasons read from this repository alone:

- The configuration describes a route the Go build does not have. It hands RightKit Release an unsigned candidate, lets it sign, and then calls `prepare-windows-candidate-finalization`, `finalize-macos-candidate`, the script `windows:package` and `native:assemble --finalize-signed`. `cmd/xtask` has none of these: its commands are `build-binaries`, `assemble-native-release`, `package-release`, `publication-gate`, `verify-release`, `qualify-machine`, `plugin-branch`, `signature-status`, `local-windows-development`, `package-windows-installer`, `release-evidence-verification` and `release-stage-summary`, `assemble-native-release` has no `--finalize-signed`, and `package.json` has no `windows:package`. In the Go route the jobs `sign-macos` and `sign-windows` of `legion-go` sign, and `package-release` packs (C10, amendments of 15 December).
- Several keys have no Go value to put in them: `nativeAssembly.cargoManifest`, `releaseSwitches.manifest`, the `targetTriple` fields, the build command `rustright`, `releaseVerifier` (a Rust source path) and `checks: ["legion:check"]`. Whether RightKit Release needs them, and what it accepts instead, is its own definition. Values written without it would be guesses that nothing here can check.
- The configuration covers Windows x64, Windows arm64 and macOS. P9's four platforms are macOS arm64, Windows x64, Linux amd64 and Linux arm64. The file has no Linux form to copy.
- `release/obligations.json` names its evidence by removed scripts and Rust sources (`release:admission`, `release:finalize-windows`, `release:finalize-macos`, `release:qualify-installed`, `release:publish-qualified`, `pnpm legion:check`, two files under `engine/bins/legion-dev/src/checks/`). Their successors depend on which route publishes, which is the owner's open ruling (E14-132).

What holds now: no script, workflow or gate step in this repository runs either file (C10 15R-18). By reading, a RightKit Release run with them would stop early, because `legion:check` and `engine/Cargo.toml` do not exist; that was not run. `@rightkit/release` 0.6.100 is a development dependency in `package.json` and `pnpm-lock.yaml`. It was not installed to read its configuration format, for the reason in E14-143.

Still the owner's to rule, unchanged: Legion releases through the CI run and both files are deleted with retirement rows, or it releases through RightKit Release and the files are rewritten once RightKit Release can be read.

**E14-146. A macOS signature made with a self-signed certificate read as `signed`; and a reader of DER alone could not read a real Developer ID signature.** C10 15R-20. Found by the lead reading its own signature code for the cases 15R-16 fixed on Windows.

- Defect: `recordsMachoBlob` in `internal/xtask/records.go` returned `signed` for any certificate part longer than eight bytes with the ad hoc flag off, without opening it. A program signed on a Mac with a certificate that signed itself would have counted as signed in the manifest, in `verify-release` and at the publication gate.
- Repair: the certificate part is read with `recordsSignedData`, as a Windows program's is. Issued is `signed`; self-signed is `self-signed`; unparseable is `unreadable`.
- A second defect, caught before it was pushed: the first form of the repair was tried on a real signature and read it `unreadable`. `codesign` writes the signed data with ASN.1 elements of no stated length, which Go's `encoding/asn1` refuses. Pushed as it was, the repair would have stopped every real release in job `sign-macos`. `recordsElement` in `signeddata.go` now follows both encodings and bounds what it accepts.
- The real signature: `bin/gofmt` and `bin/go` from `golang.org/toolchain@v0.0.1-go1.27.5.darwin-arm64`, fetched through the Go module proxy. The message's first bytes are `30 80`; its certificates are "Developer ID Application: Google LLC (EQHXZ8M8AV)", "Developer ID Certification Authority" and "Apple Root CA". Both programs read `signed`.
- Checks on a Linux build machine: `go test -count=1 ./internal/xtask` passed with the new cases; `go vet` passed.
- New in CI: job `systems` on macOS reads the toolchain's `gofmt` (after `codesign` verifies it and names a Developer ID Application authority) and requires `signed`, and requires `ad-hoc` for the rehearsal's program.
- Not run: `codesign` with a self-signed certificate on a Mac. Making such an identity usable by `codesign` on a hosted machine was not attempted; constructed signatures cover the case. Job `sign-macos` with the owner's Developer ID has not run since this change.

**E14-147. `69317238` on GitHub; a program signed through Microsoft Artifact Signing is read; the pull request is marked ready; Antigravity looked for again.** C10 15R-21.

- Runs 49550241954 (push) and 49550253802 (pull request) on `69317238` passed `go`, `archives`, `windows-2025` and `macos-15` on the first attempt. The new macOS step read the Go toolchain's `gofmt`, which `codesign` verified and named as Developer ID Application, as `signed`.
- Pull request `Orthic-Labs/legion#182` was marked ready for review after those runs. The owner's review of `b24b0073`, step 4, set that condition: green checks on the repaired commit. Merging stays the owner's decision.
- 15R-16 left "a program signed by Microsoft Artifact Signing reads `signed`" unproven. A public program of that kind was found: `python.exe` of the NuGet package `python` 3.15.3, signed by the Python Software Foundation with a three-day certificate from "Microsoft ID Verified CS EOC CA 04". The build reads it, `pythonw.exe` and `python3.dll` as `signed` on a Linux build machine. Job `systems` on Windows now does the same on every run, after Windows itself finds the files validly signed by that kind of authority.
- What remains unproven is narrower: Legion's own programs under the owner's two identities, and a catalog signed by Artifact Signing. Both need a signing rehearsal or a tag, which are the owner's to start.
- Antigravity, looked for again and not obtained. The vendor's install script is on `antigravity.google` and its snap is on `api.snapcraft.io`; this session's network settings refuse both, and no address on an allowed host was found. Two web searches found no `agy plugin` upgrade or update command in any source; `agy update` updates the program itself. One third-party command list names the plugin commands as list, import, install, uninstall, enable, disable, validate and link. A `link` command, if it exists and registers a folder in place, would let Antigravity read `current/plugin` with no copy and no refresh at all. That is one unofficial source and is not built on: `agy plugin --help` on a machine that has the program settles it.

**E14-148. `5a906853` on GitHub; a catalog signed through Microsoft Artifact Signing is read.** C10 15R-22.

- Run 49554860730 (pull request) on `5a906853` passed `go`, `archives`, `windows-2025` and `macos-15` on the first attempt, with the step of E14-147: Windows found `python.exe` and `python3.dll` validly signed by a "Microsoft ID Verified CS" authority and the build read both as `signed`. In run 49554846223 (push) GitHub gave the `macos-15` job no machine on the first attempt (no step started); that one job was run again and passed, and the other three passed on the first.
- E14-147 left a catalog from that service unread. The same package carries one, `tools/DLLs/python.cat`, signed by the same signer. The build reads it as `signed` on a Linux build machine, and the Windows step now requires that after Windows finds it validly signed.
- Unproven now, and only this: Legion's own programs and manifest catalog under the owner's Developer ID and Artifact Signing account. That needs a signing rehearsal or a tag.

**E14-149. The owner's publication rulings; the channels are opened; `f7acdacb` on GitHub.** C10 15R-23.

- Runs 49562559493 (push) and 49562575529 (pull request) on `f7acdacb` passed `go`, `archives`, `windows-2025` and `macos-15` on the first attempt, with the step of E14-148: Windows found the catalog signed through Microsoft Artifact Signing validly signed and the build read it as `signed`.
- The owner, 15 December 2026: the approvals the lead kept asking for were implied by what he had asked for. He then allowed the change that opens the channels. The lead had held the release for hours on the three rulings of section 14 and on the review's "not yet" for the tag, and asked for them repeatedly. That was the wrong reading of the owner's instructions and it cost the owner time.
- Changed: `release/publication-policy.json` (three channels allowed), `release/distribution-contract.json` (no blocker; the ruling recorded), `packaging/channels.json`, `README.md`, `packaging/README.md`, `docs/legion-1.0/MIGRATION.md`.
- Check: `go run ./cmd/xtask publication-gate --channels github-release,installer-url` now answers allowed, with no problem listed. Before this it listed the three blockers and two closed channels.
- Next: the tag `v1.0.1-rc.1` on this commit. Its run signs with the owner's Developer ID and Artifact Signing account and publishes the pre-release. That run has never run end to end.

**E14-150. The first tag's run; GitHub gave the macOS signing job no machine; the job moves to the Intel Mac machines.** C10 15R-24.

- Runs 49568567451 (pull request) and 49568554338 (push) on `cba24989` passed `go`, `archives`, `windows-2025` and `macos-15`. In the push run GitHub gave the macOS job no machine on two attempts; it passed on the third.
- This session cannot create a tag: `git push` of the tag was refused with HTTP 403, and the proxy refuses writes to `git/refs`. The owner created `v1.0.1-rc.1` on `cba24989` from their own machine.
- The tag's run, 49610404107:
  - Passed: `go`, `archives`, `systems` on `windows-2025` and on `macos-15`, and `sign-windows`. In `sign-windows` the publication gate allowed the release, the owner's Artifact Signing account signed Legion's Windows programs, and the changed reader read every one as `signed`. That is the first run of the Windows half of the open line of E14-146.
  - `sign-macos` never started. Five attempts, fifteen minutes each, all ended "The job was not acquired by Runner of type hosted even after multiple attempts", with GitHub's notice of capacity constraints on macOS arm64 machines. GitHub's status page showed no incident.
  - Skipped each time: `package`, `sign-manifest`, `release`. Nothing was published. Those three jobs have still never run.
- Changed: `sign-macos` runs on `macos-15-intel`. It signs and notarizes and never runs the programs, so it does not need an arm64 Mac. The programs are still built for `darwin/arm64`. `systems` stays on `macos-15`.
- Not proven: the job on `macos-15-intel`. A tag's run or a signing rehearsal shows it.
- Next: the workflow of a tag is fixed at the tag's commit, so this change needs a new tag, `v1.0.1-rc.2`, on the commit that carries it. A sixth attempt of the first tag's run was also started; if it gets a machine, `v1.0.1-rc.1` is published as it stands.

**E14-151. The second tag's run reached packaging and failed on a licence text; repaired.** C10 15R-25.

- On `49c50646`: the pull-request run 49627100907 passed every job. The push run 49627084080 passed, its macOS job on the second attempt. The signing rehearsal 49627100848 passed both signing jobs: on `macos-15-intel` the programs were signed with the Developer ID, notarized and read as `signed`. That run shows as failed only because GitHub gave its `systems` job on `macos-15` no machine, twice.
- The first tag's run got no machine for `sign-macos` on a sixth attempt either.
- The owner created `v1.0.1-rc.2` on `49c50646`. Its run, 49698992824:
  - Passed on the first attempt: `go`, `archives`, `systems` on both machines, `sign-windows`, `sign-macos`. This closes E14-150's open line: the job on `macos-15-intel` works in a tag's run, and Legion's programs signed with the owner's Developer ID and Artifact Signing account are read as `signed`.
  - `package` ran for the first time. It received the signed programs and the three qualification reports, built the archives, and failed writing the notices: "no licence text for github.com/ncruces/go-strftime v0.1.9". `sign-manifest` and `release` were skipped. Nothing was published.
- Cause: the notices take each module's licence text from the machine's module cache. On the `package` machine only the Linux programs are built; the macOS and Windows programs arrive signed. A module that only those compile in was never fetched there. The `archives` job never showed this because it builds all four targets on one machine.
- Reproduced here: with that module removed from the cache, the old code fails with the same message. With the repair it fetches the module and writes its licence into the notices; `go.mod` and `go.sum` are unchanged.
- Tried further, with the 39 real Windows programs the first tag's run signed and the three real qualification reports, against an empty module cache: `package-release`, `package-release --check`, and the publish script without `--publish` all work. `verify-release` and the gate refuse only what should be refused here: the macOS stand-in programs are not Developer ID signed and there is no catalog.
- Also added: `sign-windows` signs the catalog of a stand-in manifest through Artifact Signing and requires `signed` and `listsManifest`, on a tag and in a rehearsal (C10 15R-25).
- New test: `TestNoticesFetchAModuleTheMachineDoesNotHold`.
- Not proven: `sign-manifest`, `release`, and the hand-over of files from `package` to them. A tag's run shows them.
- Next: a signing rehearsal on this commit, then the tag `v1.0.1-rc.3` on it.

**E14-152. A manual run publishes and makes its tag.** C10 15R-26.

- On `2222a3c7` the signing rehearsal 49702911190 passed, the catalog step included; the pull-request run 49702909100 and the push run 49702901208 passed.
- Legion's releases up to `v0.3.22` were published by a manual run of the old release workflow, which made the tag itself. The Go release run of E14-146 started only on a pushed tag, which this session cannot push. The owner ruled that a release must not wait on a tag the owner creates by hand.
- Changed: `legion-go` takes `release_tag` on a manual run; job `release` creates the tag at the run's commit with the release, and refuses a tag that exists. `publish_gate.sh` tests both, and a branch name in place of a commit.
- Result: the manual run 49730605298 on `9deba51f` with `release_tag` `v1.0.1-rc.3` passed every job on the first attempt: `go`, `archives`, `systems` on both machines, `sign-macos`, `sign-windows`, `package`, `sign-manifest`, `release`. Job `release` made the tag at `9deba51f` and published the pre-release with 21 files: the four archives and their SHA-256 files, `SHA256SUMS`, `release-archives.json`, the manifest and its signed catalog, the SBOM, the provenance, the notices, Apple's notarization answer, the three qualification reports, `install.sh` and `install.ps1`.
- Installed here from `https://github.com/Orthic-Labs/legion/releases/download/v1.0.1-rc.3/install.sh` with `--non-interactive --no-hosts` under a fresh home: the install passed, `legion --version` reads `legion 1.0.1`, and `legion update --check --channel development` reads release 1.0.1 at `9deba51f`.
- The owner ruled the full release need not wait for a test on the owner's machines. Manual run 49745294344 on `f7d4ab70` with `release_tag` `v1.0.1` passed every job on the first attempt and published `v1.0.1`, a full release, with the same 21 files; `releases/latest` points at it. Installed here from `https://github.com/Orthic-Labs/legion/releases/latest/download/install.sh` under a fresh home: `legion --version` reads 1.0.1, and `legion update --check` on the stable channel reads release 1.0.1 at `f7d4ab70`.

**E14-153. The registration read-back follows `CLAUDE_CONFIG_DIR` and `CODEX_HOME`.** C10 15R-27.

- Found on the owner's Windows machine installing `v1.0.1` from a session in a separate Claude Code profile: the archive's SHA-256 matched and the pre-install check passed, then registration read back absent for Claude Code, Codex, Antigravity and Muse and the installer restored the previous tree. Pi registered. `claude plugin install` had registered `legion@orthic-labs` 1.0.1 under the profile's `CLAUDE_CONFIG_DIR`; the read-back read `<home>/.claude/plugins/installed_plugins.json`.
- Changed: `HostEnv.ConfigRoots` maps `.claude` and `.codex` to the folders those variables name; every probe and stray check reads host files through `HostEnv.ConfigPath`. `--home` clears the map. The skill-listing step uses the same rule, so one place owns it.
- Tests: `TestProbeClaudeReadsTheConfigRootTheProfileNames`, `TestProbeCodexReadsTheConfigRootTheProfileNames`, `TestStrayChecksReadTheConfigRoot`, `TestConfigRootsFromEnvironment`, `TestSetupInstallReadsBackUnderClaudeConfigDir`, `TestSetupHomeFlagIgnoresClaudeConfigDir`. Without the change the setup test fails with the owner's message: "its command exited 0 and it reads back absent, not current".
- Not proven: a real Windows profile, and the cause for Codex, Antigravity and Muse in that profile. It ships in the next release.

**E14-154. Release 1.0.2: the fix of E14-153, smaller programs, a download that survives an interruption, progress on screen.** C10 15R-28.

- Found by the owner installing `v1.0.1`: on the Mac the download of the 143 MB archive broke after about twenty minutes with curl error 92 (an HTTP/2 stream reset), which `--retry` does not cover; on both machines nothing was shown while the archive downloaded and while the harnesses were registered.
- The archives were large because each of the 39 programs carried its symbol table and DWARF. Built with `-ldflags=-s -w`, `legion` alone goes from 8.8 MB to 4.6 MB compressed.
- Changed: `build-binaries` strips; `install.sh` retries over HTTP/1.1 and shows a progress bar on a terminal; `install.ps1` shows `curl.exe`'s progress bar on a console; both say what they are doing before the long steps; `legion setup` names each harness command before it runs and `legion update` shows those lines.
- Version 1.0.2: `release/version.json`, `productstatus.Version`, `package.json`, `src/registry/plugin-surface.json`, and the generated plugin manifests and agent catalog. `adapters/generate.py` now takes the plugin version from `release/version.json`, so the skill library and its lock stay at 1.0.1: re-pinning them would have shipped skill changes made since, unreleased.
- Tests: `TestEveryHarnessCommandIsAnnouncedBeforeItRuns`, `TestNothingIsAnnouncedWithoutConfirm`; the build test expects the stripped build.

**E14-155. Release 1.0.3: an installed 1.0.1 or 1.0.2 updates.** C10 15R-29.

- `v1.0.2` was published by run 49760337393 on `56e6a426` (macOS `systems` got no machine on the first attempt and passed on the second). Its archives are 70 to 83 MB. A fresh install from `releases/latest/download/install.sh` worked here, Claude Code registration included.
- Found here before telling the owner it was ready: an installed 1.0.1 could not update to 1.0.2. Its updater reads the new `legion setup`'s standard output and standard error together as JSON, and the progress lines of E14-154 went to standard error. The update rolled back as designed.
- Changed: `host.ProgressWriter` gives standard error only to a terminal or under `LEGION_PROGRESS=1`; `legion update` sets it for the `legion setup` it runs. Test `TestProgressIsWrittenOnlyToATerminalOrWhenAsked`.
- Shown here: installed 1.0.1 and installed 1.0.2 each update to a local 1.0.3 and Claude Code reads 1.0.3 as current. Version 1.0.3; the skill library stays at its 1.0.1 pin.
- Published: run 49766828306 on `1b092537` with `release_tag` `v1.0.3` passed every job on the first attempt; `releases/latest` is `v1.0.3`. Shown here from the published files, Claude Code registration included: a fresh install from `releases/latest/download/install.sh`; and installs of the published 1.0.1 and 1.0.2 each updated with `legion update --confirm` to 1.0.3, with Claude Code reading 1.0.3 as current.

**E14-156. Release 1.0.4: a compact archive and one progress line.** C10 15R-30.

- Found by the owner installing `v1.0.3` on the Mac: GitHub's release storage served it at 35 to 60 KB/s (Safari showed 45 KB/s, 28 minutes left), while the same machine reached other hosts at 29 MB/s; and the progress bar of curl was hard to read, with the cursor blinking and moving.
- The archives were 74 to 87 MB because gzip cannot share code across the 39 programs. xz can: the same tree is 17 to 21 MB. Go's own xz encoder reached only 30 MB, so the release run encodes with the `xz` program and the updater decodes with `github.com/ulikunitz/xz` v0.5.18.
- Changed: `package-release --compact` and its record, manifest, SBOM and provenance entries; `legion update` prefers the compact archive; `install.sh` and `install.ps1` prefer it when tar can read it, and show one line with the cursor hidden; `publish_release.sh` and its gate test count the compact archives; `private_install.sh` serves them. Old updaters keep the full archives, so every installed release can still update.
- Tests: `TestPackageReleaseWritesACompactArchiveOfTheSameTree`, `TestUpdateTakesTheCompactArchiveAndUnpacksIt`; the gate test refuses a release missing one compact archive.
- Shown here before publication, on a local 1.0.4 release served at 4 MB/s: a fresh `install.sh` on a terminal took the 18 MB `.tar.xz`, showed the one line and restored the cursor, and Claude Code read 1.0.4 as current; without `xz` it took the `.tar.gz`; the published 1.0.1, 1.0.2 and 1.0.3, each installed from GitHub, updated with `legion update --confirm` from the `.tar.gz` to 1.0.4 with Claude Code reading 1.0.4. `install.ps1` under pwsh took the `.tar.xz` with a tar that reads it and the `.zip` without, showed the one line and unpacked both; it stops there because Linux cannot run `legion.exe`. Not shown: Windows itself.

**E14-157. A macOS job gets the pinned Go from go.dev, not Homebrew.** C10 15R-31.

- In the `v1.0.4` run the Mac signing job spent 6.5 minutes installing Go with Homebrew, and its first machine was lost by GitHub after 47 minutes in that step. `scripts/ci/install_go.sh` takes 4 seconds here and checks go.dev's SHA-256; with a changed checksum it stops.

**E14-158. The macOS and Windows programs are built once, on Linux; the signing machines only sign.** C10 15R-32.

- The signing jobs each installed Go and built their programs again, although Go cross-builds them on Linux; the Mac job's Go install is where GitHub lost its machine in the `v1.0.4` run (E14-157). The owner ruled on 16 December 2026 to build once and pass the programs to the signing machines.
- Changed: job `unsigned` runs the publication gate and builds both systems' programs; `sign-macos` and `sign-windows` sign what it built, with no Go; job `signatures` reads the signed programs and the stand-in catalog on Linux, as the signing jobs did; `package` needs it. `release/publication-policy.json` names the new artifacts in its one exception.
- Shown in run 49804531634 on `6c40acaa`, which published `v1.0.4`: `unsigned` 1.8 minutes, `sign-macos` 1.6 (was 8 to 9), `sign-windows` 2.3, `signatures` 0.5, all on the first attempt.
- Published: run 49791348544 on `392778f3` built, signed and packaged 1.0.4, and its `release` job was refused twice by GitHub ("HTTP 403: Resource not accessible by integration") creating the release; nothing was published and no tag was made. The three releases before tagged the newest commit of the branch; this one tagged a commit below two that changed the workflow file, which the release token, without the workflows permission, may not do. Run 49804531634 on the branch's newest commit, `6c40acaa`, published `v1.0.4` (macOS `systems` got no machine on the first attempt). A release run tags the newest commit of its branch: nothing is pushed while one runs.
- Shown here from the published files, Claude Code registration included: `releases/latest/download/install.sh` on a terminal took the 18 MB `legion-1.0.4-linux-x86_64.tar.xz`, showed the one line and restored the cursor; installs of the published 1.0.1, 1.0.2 and 1.0.3 each updated with `legion update --confirm` to 1.0.4 and `update --check` reads `current`. Published sizes: macOS 76.4 and 19.3 MB, Windows 87.7 and 21.1 MB, Linux x64 81.0 and 18.9 MB, Linux arm64 74.0 and 17.2 MB.

**E14-159. CI starts only by hand, and a run takes a fraction of the time.** C10 15R-33.

- The owner asked why every small change re-ran every test, and ruled: "ci should never start on push or pr or merge. only manyal".
- Measured before, on run 49813144752 (one record file changed): Windows `systems` 18.8 minutes, `go` 6.8, `archives` 5.7, macOS `systems` 5.7, all of it twice (push and pull request); `package` in a release run 8; the Python core tests 102 seconds of `go`, 85 of them in `test_guard.py`.
- Changed: `workflow_dispatch` is the only trigger; the Linux checks are four parallel jobs; `full` or `release_tag` add the archive, macOS and Windows tests; Windows `systems` is three parallel machines; the Python core tests run one process per processor; the four `xz` compressions run at once.
- The check jobs and the macOS and Windows test jobs keep Go's build and module caches between runs (`actions/cache` v5.1.0 at `caa29612`); the jobs that build what is published do not.
- Run 49823866927 (`full`, empty caches) on `7e540a42`: `go` 1.5 minutes, `checks` 2.0, `journeys` 2.2, `qualify` 1.2, `archives` 5.1, macOS `systems` 5.8, Windows `installed` 3.8, `installers` 9.2, `signing` 6.8; about 9.5 minutes in all, against 18.8 for Windows `systems` alone before. `journeys` failed: Claude Code was installed in `qualify` only, and the plugin door needs it. Fixed in `ef8bfb00`.
- Run 49826311786 (the Linux checks, caches filled) on `ef8bfb00` passed in 2 minutes 9 seconds: `go` 0.9, `checks` 1.3, `journeys` 2.0, `qualify` 0.8. The cache was restored; the cache action gave no Node 20 warning.

**E14-160. Release 1.0.5: `.tar.xz` archives only, and `legion update` shows its download.** C10 15R-34.

- The owner asked why 1.0.4 still published a 76 MB macOS archive beside the 19 MB one, who used it, and why `legion update` showed nothing while it downloaded. Nobody used it: only the owner's two machines ever ran 1.0.1 to 1.0.3.
- Changed: `package-release --compact` writes only `.tar.xz`; the publish scripts count four archives of either kind; both installers stop with a plain message when tar cannot read xz; `legion update` shows the installers' one line on a terminal, with the cursor hidden and restored, also on Ctrl-C; the macOS and Windows CI tests install `.tar.xz`.
- Measured here, on the uncommitted tree: the local release build of all four systems took 251 seconds and wrote macOS 19,280,868 bytes, Windows 20,947,208, Linux x64 18,889,736 and Linux arm64 17,163,324, with no other archive. `package-release --check`, `publish_gate.sh` and `private_install.sh` passed.
- From a local site that sends 4 MB/s, on a terminal: `install.sh` installed 1.0.5 showing `Downloading Legion 1.0.5: 3.8 of 18.0 MB, 3.8 MB/s, about 4 s left` once a second and `Downloaded Legion 1.0.5: 18.0 MB in 5 s`. The published 1.0.4, installed from GitHub, updated to it with `legion update --confirm` (no progress: that is 1.0.4's program). The 1.0.5 `legion update --release v1.0.5 --confirm` then showed the same line and `Downloaded Legion 1.0.5: 18.0 MB in 4 s`, and ended current. Interrupted after 2 seconds, it cleared its line, showed the cursor and left the install as it was.
- With no `xz` on `PATH` and GNU tar, `install.sh` stopped with the xz message and installed nothing; `install.ps1` under pwsh with no `tar.exe` stopped with its message.
- Not shown here: a real macOS or Windows terminal, and whether the `tar.exe` on the owner's Windows machine reads xz. The `full` CI run's Windows test prints the version of the CI machine's `tar.exe`.

**E14-161. One update registers every Claude Code profile.** C10 15R-35.

- The owner's Windows machine has a second Claude Code profile, `claude-b`; it stayed on 1.0.1 after `legion update` moved the default one to 1.0.4.
- Changed: the install root remembers each Claude Code profile Legion was registered into, and `legion update` registers all of them, each read back.
- Shown here with the real Claude Code 2.1.347 and a Linux 1.0.5 archive of this tree: installed (the default profile remembered), `CLAUDE_CONFIG_DIR=<claude-b> legion setup install --confirm` (remembered), `claude plugin uninstall legion@orthic-labs` in `claude-b`, then `legion update --release v1.0.5 --confirm` from the default profile: both registration steps `ok`, `claude-code current 1.0.5`, and `claude plugin list` in `claude-b` showed `legion@orthic-labs` 1.0.5 again.
- Tests: the record is kept sorted and once per folder; an update registers the other remembered profiles, a failing one is reported without undoing the update, a vanished one is forgotten, and an update run in the second profile registers the default one.

**E14-162. Claude Code follows `current` with no command; the readback says so; Muse runs nothing of Claude Code's.** C10 15R-36.

- The owner asked why harnesses were being updated by hand when the design was that they pick the release up. Measured: they do. A `claude -p` session in a second profile listed a skill present only in `current/plugin` and ran a SessionStart hook added only there, with `CLAUDE_PLUGIN_ROOT` at `current/plugin`.
- What went wrong: the readback trusted the version in Claude Code's own record, which only `claude plugin update` in that profile changes, so a profile the update did not run in read as stale though it loaded the new release. The Windows report of `claude-b` at 1.0.1, and the 1.0.5 step that registers every remembered profile (E14-161), followed from that. That step now only keeps each profile's record in step; nothing depends on it.
- Reproduced with the real Claude Code: a profile whose record names 1.0.1 and whose marketplace is at `current`. The 1.0.5 `legion setup status` says `stale 1.0.1`; this build says `current 1.0.5` with "its own record names 1.0.1; it loads 1.0.5 from current".
- Muse: on the owner's Windows machine Legion ran `muse plugin marketplace add` and `muse plugin install … --scope user`, which that Muse rejects. Its readback had shown Claude Code's store. A host that shares another's store now runs no command of its own.
- The Mac's repository store was stamped schema version 2 on 6 December 2026 at 06:38 IST by code that was never committed; every committed Legion uses 1. A store made by the 4 December Python code has the same seventeen tables. Stamped 2, the Go code opens it read-only and writes fail with "attempt to write a readonly database", as on the Mac. Set back to 1, it opens, adds `evidence_entries` and the `runs` outcome columns, and writes.
