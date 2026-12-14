# Engineering skills and hooks: the refit

Status: proposed, 14 December 2026. Nothing here is applied except where a line says so.
Scope: the 20 non-audit engineering skills, the 5 core skills, the commands and the hooks.
It replaces rule E14-6 in `ENGINEERING-FIRST.md`, which named Go only.

Every "read" below means read in full on 14 December at `fbcf7fe` plus this branch.
"Not verified" means I did not read the code or the source.

## 1. The answer for Rust

The rule is the same for every language. Each change gets the fastest real check its
toolchain allows, at the moment of the change. A check that needs a heavy build runs at the
earliest point the build system admits. Nothing is reported green that did not run.

What differs is which checks are heavy. Four moments, per language:

| Language | At the edit | Before the slice's commit | After a group of slices | At delivery |
| --- | --- | --- | --- | --- |
| Go | `gofmt -l`, `go vet` on the package | `go build ./...`, `go test -count=1` on the package | vet and tests of every workspace in `gate.json` | the built binary runs the user's journey |
| Python | lint and compile the file | the module's tests | contract tests and budgets | the command runs for real |
| TypeScript | lint the file | type check, the file's tests | full tests | the built app runs the journey |
| Rust under the gate | format check and the non-compiling Class A checks | Class A for the slice; tests written first, their red reported `not-run`; commit locally | one admitted job through the broker on that commit; never polled | qualification on the exact commit, then the installed build |

For Rust under the gate, three facts from the gate rules shape the row:

1. The gate builds a committed snapshot and never reads uncommitted changes. So a Rust slice
   is committed locally before it can be checked.
2. One root build runs per host at a time. So workers cannot each compile, and the compile
   check is shared.
3. A timed-out client never reruns a build. The broker keeps the request and its receipt.

So the Rust loop is: edit, Class A, local commit, next slice. When a dependency level of
slices is committed, or three slices wait, the integration owner submits one job. Work
continues on the next ready slices while it queues. A failed job stops only the slices that
depend on it, and the after-failure record comes before the next submission.

Late compile feedback is paid for in design, and the skills should say so:

- Keep logic in small crates with few dependencies, so a slice touches few crates.
- Keep pure logic apart from input and output, so most tests sit in leaf crates.
- Let types carry the invariants. The compiler is the cheapest test once it runs.
- Test at a crate's public interface. Keep integration tests in few test binaries.
- Every broker failure a static rule could have caught adds that rule to Class A.

Open, yours to rule (decision R1 in section 8): Rust in a cloud container. The gate rules
say Linux needs no broker. The workspace rules say a cloud container compiles only on a
cache hit.

## 2. What is wrong today, in order of damage

| # | Defect | Where | Effect |
| --- | --- | --- | --- |
| 1 | The live shell hook refuses raw build and test commands when `gate.raw_build_owner` resolves to `legion` | `core/hooks/bash_gate.py:496-507`, `core/lib/checks.py:1520` | An agent is denied `go test` by the hook, whatever the rules say. Which repositories resolve to `legion`: not verified |
| 2 | One check batch after all coding, for every language | `plan/SKILL.md:20`, `plan/references/modes.md`, `build/SKILL.md` step 4, `build/references/parallel.md`, `verify/SKILL.md` step 2, `skills/alchemist/SKILL.md` | Errors from every slice surface together at the end. Correct for Rust compiles only |
| 3 | The plan stops for approval every time | `plan/SKILL.md` step 6 | Conflicts with the lead's doctrine: "Plans describe execution; they add no permission gate" |
| 4 | No per-language ladder in any skill | `build`, `tdd`, `verify` | A Rust slice is told what not to run and never what to run |
| 5 | Four to six tests per behaviour by rule | `tdd/references/test-quality.md`, "What one test covers" | Test count grows without a requirement behind each test |
| 6 | A flaky label permits a CI rerun, and the skill waits with a watch command | `ci-fix/SKILL.md` | Reruns to get green; polling |
| 7 | Nothing records that a test was seen failing | `tdd` | Ruling EA2 (expected red) was approved on 6 December and never built |
| 8 | The Go tree does not build and no workflow runs Go | head commit; all six workflows disabled | The Go hook port is unproven code. The live hooks are Python |
| 9 | Workers share one checkout, and the role says "Each worker has one workspace" | `roster/alchemist/DOCTRINE.md:49` against `build` step 4 | Two rules that cannot both hold (decision R2) |

## 3. Skill by skill

Verdicts: keep (no change), edit (exact change given), stale (wording only).

| Skill | Verdict | Change |
| --- | --- | --- |
| grill | keep | Already asks one blocking question at a time, with a recommendation, and resolves contradictions |
| spec | edit | Each criterion cites the user's words it comes from. The final report prints the criteria from `lg-task show` with evidence. The criterion-to-command contract is already there |
| architect | edit | Add one checklist item, the unproven assumption: when the design rests on something nobody has run, run the smallest experiment that could disprove it before the plan, and record the command and result. No experiment: list it as unproven and make slice 1 test it |
| plan | edit | Replace line 20's sole-checker sentence with the ladder in section 1. Replace step 6 with: stop for approval only for a choice that cannot be undone, a conflict with the request, or a plan-only request; otherwise show the table and start slice 1. Each slice names its language and its check commands for the four moments |
| explore | keep | |
| blueprint | keep | Needs a host tool that is not installed here; it already reports that honestly |
| foundation | keep | Outside the build loop |
| build | edit | Step 4: a worker runs the edit and slice checks of its own files where the toolchain's check is direct, and returns the command and exit status. A failure citing a file outside its scope is reported, never fixed. Step 5: point to the ladder. Step 10: the owner checks after each group of slices, not once at the end |
| tdd | edit | Record the red: command, exit status and the assertion line, in the slice record. For Rust under the gate keep `not-run` |
| tdd reference | edit | Replace "What one test covers": one test per acceptance criterion at the public interface, plus one per past failure. Boundary and invalid-input cases only where the contract names them. No tests for generated code, pass-through code, private helpers or what the types already guarantee |
| prune | keep | |
| debug | keep | Already holds: no fix without root cause, two failed fixes name the shared assumption, three stop. One table should state the counts once for `build`, `debug` and the worker role |
| ci-fix | edit | Flaky: never rerun to get green. Reproduce with the failing test id over repeated runs and treat it as real until a cause is named. A rerun needs the owner's word. Replace the watch command with one event wait |
| resolve | keep | |
| review | keep | Already has the spec question, the simplify pass and at most two rounds per tree |
| verify | edit | Step 2: the ladder replaces "verification runs once". Step 3: name the journey. Add `verify.journeys` to `.legion/config.json`: the commands that drive the real artifact, run as the last rung |
| qa | keep | Typed format, enforced by `tests/core/test_roster.py` |
| commit | keep | Already reports only reached states, from local-validated to verified-in-production |
| android, ios, macos | stale | Not re-read today. The iOS and macOS skills still name a Rust tool of Legion's |
| decide | keep | Matches ruling L04. In Go, `cmd/lg-decide` is wired to deciders that answer "unavailable" |
| guard | keep | |
| handoff | keep | |
| learn | edit | It encodes a lesson well, and nothing triggers it. At stop, when the loop guard tripped or a stop was reopened this session, add one line naming those events |
| terse | keep | |
| alchemist, oracle, council, watchdog, wake | keep | The alchemist command repeats the worker limits; change it with `build` |

Gap for your two builds: there is no Go or Rust reference. Add `build/references/go.md` and
`build/references/rust.md`, each one page: the ladder commands and the design rules in
section 1. No new skills.

## 4. Hooks

Read first-hand: the event list, module sizes, the Guard doctrine, and the lines cited here.
The module-by-module behaviour is not verified.

| Rule | Owner today | State |
| --- | --- | --- |
| Destructive, publishing and guard-loosening commands | `bash_gate.py` | exists; behaviour not verified |
| Raw build admission | `bash_gate.py:496-507` | Refuses raw build and test under owner `legion`. Must become: Rust compile on a brokered host only |
| Scope, protected files | `edit_guard.py` | exists |
| Test weakening at the edit | `edit_guard.py:52-72` | Verified: denies deleting a test file, removing assertions, adding a skip marker, adding an assertion that cannot fail |
| Completion claim without fresh evidence | `stop_verify.py`, `stop_arbiter.py` | exists; doctrine says reopen once per human turn |
| Repeated failure | `loop_guard.py` | exists; thresholds not verified |
| Fast check after an edit | none | Missing. Ruling RS9 asks for the cheapest check first, at the edit. Add: format and lint of the changed file, hard time limit, never a compile |
| Recorded red | none | Missing (EA2) |
| Go port | `internal/hooks` | Does not compile at head. Used only when release files exist |

Order for the hooks: replay recorded events through the Python hooks and write down each
decision; fix the paths that allow when they should deny; only then repair the Go port
against the same replays.

Decision model: unchanged from ruling L04. No model and no network on a hook event. With
ScaleDown as the only backend, the general `lg-decide` commands refuse it by design and the
skills fall back to plain search. The skills name roles and tiers, never a model.

## 5. Tests and debt

A test exists for one of three reasons: an acceptance criterion, a past failure, or a
boundary the contract names. Legion's skills are prose, so test the tools and the hook
decisions, and judge a skill by replaying recorded failures with and without it (RS4).

Debt: each change's report lists what it left behind, where, and the issue. No debt engine.

## 6. Where the other two reviews were wrong

| Claim | Fact |
| --- | --- |
| Gemini: 23 non-audit engineering skills | 20. Its table counts three audit skills |
| Both: add spec and quality axes to review | Already in `review` step 3 and the Oracle doctrine |
| GPT: add a delivery boundary to commit | Already in `commit` step 7 |
| GPT: add requirement traceability to spec | The criterion-to-command contract exists; only the source and the final table are missing |
| Gemini: add work trees | Your workspace rules ban them. See decision R2 |
| Either: claims about outside projects | Not verified. The check was stopped before it reported |

GPT was right on: the plan's approval pause, the feasibility experiment, the flaky rule,
fixing fail-open hook paths before adding rules, and not growing 20 skills to 60.

## 7. Order of work

1. Make the Go tree build (seven compile errors) and explain or fix the six failing test
   packages.
2. Fix defect 1, the shell hook's build refusal, and prove it with replayed events.
3. Apply the skill edits in section 3, one commit per group, and regenerate the manifest.
4. Add the post-edit check and the recorded red.
5. Replay real failures against the result.

Then the audit, then the gate.

## 8. Decisions for the owner

- R1. Rust in a cloud container: compile directly, or only on a cache hit?
  Recommended: directly. The container is disposable, has one agent and no broker.
- R2. Parallel workers: one shared checkout with file scopes, or one workspace each?
  Recommended: one shared checkout, with the scoped worker checks in section 3.
- R3. Remove the plan's approval pause as written in section 3? Recommended: yes.

## 9. Not verified

Hook behaviour per module; which repositories resolve to owner `legion`; loop-guard
thresholds; every claim about outside skill systems and enforcement tools; the three
platform skills; the Go port beyond its compile errors; anything on macOS or Windows.
