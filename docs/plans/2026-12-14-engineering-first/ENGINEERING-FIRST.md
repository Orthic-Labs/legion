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

**E14-29. The plan check is a program (R14-7).** `lg-guard plan <file>` now refuses a plan that fails the check and names every defect; `lg-guard plan check <file>` runs the check and changes nothing. A plan carries one table under `## Slices` with the columns `id, goal, files, needs, depends, parallel, verify, criteria, final`. Refused: a missing verify command, an unknown, self or cyclic dependency, parallel slices that write one file (globs and directories included), a needed file that nothing earlier writes and that does not exist, a final slice that does not wait for every other, and, with a task active, a criterion no slice proves or a criterion the task does not have. The accepted slices are stored as guard key `plan_slices`, which the progression control (E14-31) reads. Go only: `internal/lgtask/planvalidate.go`, 28 table cases and one end-to-end case through `RunGuard`; tried by hand on a good and a cyclic plan. The `plan` skill teaches the table and the command. A plan without the table can no longer be activated.

**E14-30. Local-only mode for the decision client (E14-19).** `decide.local_only`, or `LEGION_DECIDE_LOCAL_ONLY=1`, which can only turn it on (C08 item 14D-2). With it on, only `systemone` at a loopback address is used; every other backend, an oversized request, a proxy, a redirect and a dial to another host are refused before any connection. Proof on loopback test servers only: with cloud keys present an oversized request makes zero connections and the long-context backend is never chosen (`internal/decide/local_only_test.go`). The Python reference client sends nothing at all while the setting is on. Nothing was sent to any provider.

**E14-31. D2 is applied: an honest note excuses only the verification reason.** Contract C04 item 14D-5. Before, any closing message with a phrase such as "tests not run" ended the turn whatever else the stop checks had found. Now such a message removes the reason of kind `verification` and nothing else: weakened tests, a change outside the freeze or the plan, changed gates, added suppressions, a named skill not called, and the progress and designer reasons still reopen the turn. One reopen per human turn stays (C04-R17). `core/hooks/stop_arbiter.py`, `internal/hooks/live_stop_checks.go`. Proof: a weakened test with an honest note is reopened with "Tests weakened" and without "Verification:", and the second stop is allowed (`tests/core/test_guard.py`, 152 tests pass; `internal/hooks/live_stop_checks_test.go`).

**E14-32. D3 is applied: a missing hook program is reported.** Contract C04 items 14D-6 and 14D-7, which carry the table of E14-22. The launcher logs, writes to standard error on every event, and at session start tells the session that nothing is being checked and that nothing may be reported as verified. It also covers a case the old launcher did not: the release files name the native binary and the binary is absent. Proof: the shell launcher run with no interpreter and with a missing binary (`tests/core/test_guard.py`, class `Launcher`). Not proven: the Windows launcher `lg-hook.cmd` was changed the same way and checked by reading only; it runs on the Dell in the installed qualification (E14-14). Not proven on any host: that Codex adds the session-start line to the session as Claude Code does.
