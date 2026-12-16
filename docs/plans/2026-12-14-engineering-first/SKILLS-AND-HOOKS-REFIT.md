# Engineering skills and hooks: the refit

Status: proposed, 14 December 2026. Nothing here is applied except where a line says so. Section 11 lists what is applied.
Scope: the 20 non-audit engineering skills, the 5 core skills, the commands and the hooks.
It replaces rule E14-6 in `ENGINEERING-FIRST.md`, which named Go only.

**Corrected the same day.** A second session checked this file against the source and added
section 10. A line that section 10 changes carries a mark such as "[corrected, R14-1]". Marks
that start with E14 point to section 10 of `ENGINEERING-FIRST.md`.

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
  [corrected, R14-1: the separation stays, the test claim goes]
- Let types carry the invariants. The compiler is the cheapest test once it runs.
- Test at a crate's public interface. Keep integration tests in few test binaries.
- Every broker failure a static rule could have caught adds that rule to Class A.

Open, yours to rule (decision R1 in section 8): Rust in a cloud container. The gate rules
say Linux needs no broker. The workspace rules say a cloud container compiles only on a
cache hit.

## 2. What is wrong today, in order of damage

| # | Defect | Where | Effect |
| --- | --- | --- | --- |
| 1 | The live shell hook refuses raw build and test commands when `gate.raw_build_owner` resolves to `legion` | `core/hooks/bash_gate.py:496-507`, `core/lib/checks.py:1520` | An agent is denied `go test` by the hook, whatever the rules say. Which repositories resolve to `legion`: not verified [extended, E14-11: contract rule G20 and RightKit's policy refuse as well] |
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
| grill | keep [corrected, R14-6] | Already asks one blocking question at a time, with a recommendation, and resolves contradictions |
| spec | edit | Each criterion cites the user's words it comes from. The final report prints the criteria from `lg-task show` with evidence. The criterion-to-command contract is already there |
| architect | edit | Add one checklist item, the unproven assumption: when the design rests on something nobody has run, run the smallest experiment that could disprove it before the plan, and record the command and result. No experiment: list it as unproven and make slice 1 test it |
| plan | edit [extended, R14-7] | Replace line 20's sole-checker sentence with the ladder in section 1. Replace step 6 with: stop for approval only for a choice that cannot be undone, a conflict with the request, or a plan-only request; otherwise show the table and start slice 1. Each slice names its language and its check commands for the four moments |
| explore | keep | |
| blueprint | keep | Needs a host tool that is not installed here; it already reports that honestly |
| foundation | keep | Outside the build loop |
| build | edit [amended, R14-3; worker checks withdrawn, section 11] | Step 4: a worker runs the edit and slice checks of its own files where the toolchain's check is direct, and returns the command and exit status. A failure citing a file outside its scope is reported, never fixed. Step 5: point to the ladder. Step 10: the owner checks after each group of slices, not once at the end |
| tdd | edit | Record the red: command, exit status and the assertion line, in the slice record. For Rust under the gate keep `not-run` |
| tdd reference | edit [corrected, R14-1] | Replace "What one test covers": one test per acceptance criterion at the public interface, plus one per past failure. Boundary and invalid-input cases only where the contract names them. No tests for generated code, pass-through code, private helpers or what the types already guarantee |
| prune | keep | |
| debug | keep | Already holds: no fix without root cause, two failed fixes name the shared assumption, three stop. One table should state the counts once for `build`, `debug` and the worker role |
| ci-fix | edit [corrected, R14-11] | Flaky: never rerun to get green. Reproduce with the failing test id over repeated runs and treat it as real until a cause is named. A rerun needs the owner's word. Replace the watch command with one event wait |
| resolve | keep | |
| review | keep [corrected, R14-5] | Already has the spec question, the simplify pass and at most two rounds per tree |
| verify | edit [corrected, R14-9] | Step 2: the ladder replaces "verification runs once". Step 3: name the journey. Add `verify.journeys` to `.legion/config.json`: the commands that drive the real artifact, run as the last rung |
| qa | keep | Typed format, enforced by `tests/core/test_roster.py` |
| commit | keep | Already reports only reached states, from local-validated to verified-in-production |
| android, ios, macos | stale | Not re-read today. The iOS and macOS skills still name a Rust tool of Legion's |
| decide | keep [corrected, E14-12] | Matches ruling L04. In Go, `cmd/lg-decide` is wired to deciders that answer "unavailable" |
| guard | keep [corrected, E14-14] | |
| handoff | keep | |
| learn | edit [corrected, R14-10] | It encodes a lesson well, and nothing triggers it. At stop, when the loop guard tripped or a stop was reopened this session, add one line naming those events |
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
against the same replays. [corrected, E14-14: replay is the comparison; the exit is the installed
Go path on both machines]

Decision model: unchanged from ruling L04. No model and no network on a hook event.
[corrected, E14-12: that is Guard's rule; the contracts allow two opt-in model paths, at the
prompt and at the shell gate.] With
ScaleDown as the only backend, the general `lg-decide` commands refuse it by design and the
skills fall back to plain search. The skills name roles and tiers, never a model.

## 5. Tests and debt

A test exists for one of three reasons: an acceptance criterion, a past failure, or a
boundary the contract names. Legion's skills are prose, so test the tools and the hook
decisions, and judge a skill by replaying recorded failures with and without it (RS4).

Debt: each change's report lists what it left behind, where, and the issue. No debt engine.
[replaced, R14-4]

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

Then the audit, then the gate. [corrected, E14-9: after acceptance both start, independently]

## 8. Decisions for the owner

- R1. Rust in a cloud container: compile directly, or only on a cache hit?
  Recommended: directly. The container is disposable, has one agent and no broker.
- R2. Parallel workers: one shared checkout with file scopes, or one workspace each?
  Recommended: one shared checkout, with the scoped worker checks in section 3. [amended, R14-3]
- R3. Remove the plan's approval pause as written in section 3? Recommended: yes.

## 9. Not verified

Hook behaviour per module; which repositories resolve to owner `legion`; loop-guard
thresholds; every claim about outside skill systems and enforcement tools; the three
platform skills; the Go port beyond its compile errors; anything on macOS or Windows.

## 10. Corrections, 14 December (second session)

Status: proposed. No skill file is changed by this section. Each item names its evidence and,
where text changes, the replacement text. "Read" means read in full on this branch.

### R14-1. Tests: a journey first

Corrects the "leaf crates" line in section 1, the "tdd reference" row and section 5.

The wording "one test per acceptance criterion" still grows tests one for one. The line "most
tests sit in leaf crates" asks for a unit-test-heavy suite, which is the opposite of your
standing rule in Pulse: "Pulse allows end-to-end journeys only; a unit, component, property or
mutation test there needs the owner's written approval" (`LEGION-INTEGRATION.md`, item PL9).

Replacement for "What one test covers" in `tdd/references/test-quality.md`:

> Prove a criterion with the first of these that can. An existing journey or public-interface
> test that already drives the path, extended. A new journey. An integration test at the
> boundary, when a journey cannot reach the case reliably: a failure path, a timeout, a race. A
> unit test, only where the repository's rules allow one or the owner approved it for a named
> invariant. The repository's own test rule comes before this list.
>
> One journey may prove several criteria, and one negative case may guard several past
> failures. The plan maps criteria to tests, many to many. Add a test only for a criterion or a
> credible failure that no existing test would catch.
>
> A mock never stands in for the behaviour being claimed. A test for a critical criterion is
> shown failing on the defect it guards. A change that removes tests names what still covers
> their criteria.

`tdd/SKILL.md` step 1 gains: "First look for an existing journey or public-interface test to
extend." The Rust design line becomes: "Keep pure logic apart from input and output, so a slice
touches few crates."

The edit guard stops a test being weakened. Nothing stops tests being added without need, and
a hook cannot judge need. Two holds: `review` step 5 gains "tests added: each names the criterion
or the past failure it guards; one an existing journey already covers is removed"; and a
repository with a journeys-only rule enforces it in its own lint, which RightKit owns. Whether
Pulse has that lint: not verified.

### R14-2. The build rule

1. The Commands rule in `AGENTS.md` and `docs/agent-rules.md` said "after each change" for the
   whole suite. It now names the Go checks for the edit, the commit and the push, and exempts a
   documentation-only change. Applied on this branch.
2. The ladder in section 1 gains a row above the others: a documentation-only change runs the
   documentation and contract checks and no build.
3. Defect 1 in section 2 and the "Raw build admission" row in section 4 name one of three
   refusals. The other two are contract rule G20 and RightKit's policy: E14-11.
4. The "fast check after an edit" in section 4 runs inside a hook, and a hook has a budget of
   150 ms at the 95th percentile (`contracts/C12-budgets.md`). So the hook checks that the file
   parses and is formatted, and nothing more. Lint and `go vet` are the agent's own step at the
   edit, not the hook's.

### R14-3. Workers in a shared checkout

Amends decision R2 and the `build` row. One writer per file does not make a worker's test
trustworthy: the test may read a file another worker is changing, so its result describes no
tree anyone can name.

- A worker may run checks that read only its own files: format, lint, `go vet` of its package.
  It returns the command and the exit status. [withdrawn, section 11: a worker runs no check]
- A test a worker runs is reported as provisional and is never evidence. [withdrawn, section 11]
- Evidence comes only from `lg-verify` run by the integration owner. It records the exact tree
  and rejects a run during which the code changed (`verify/SKILL.md`, step 1). So it runs when
  the workers of a group have returned, after each group of slices, not while they edit.
- No worktrees. The reform assumes no exception: "No worktree exception assumed ... owner
  decision if worktree required" (`LEGION-ENGINEERING-REFORM.md:146`).

### R14-4. Debt

Replaces the sentence in section 5. The skills already prevent most debt; the refit described
reporting only.

| Debt | Action | Where the rule is today |
| --- | --- | --- |
| Unrelated, already there | Leave it; record it as a finding | The worker doctrine (`roster/alchemist/DOCTRINE.md:7`). `build` step 7 says only that new work becomes a new plan item |
| It blocks the requested result | Fix it inside the task's scope | Missing: add to `build` step 7 |
| Complexity the change itself adds | Remove it before completion | `review` step 5; the stop gate's "Complexity added" reason |
| A compromise that must stay for now | Record its owner, its reason and the condition that retires it, in an issue | `prune` sends an excused shortcut to an issue. The three fields are missing: add them to `review` step 6 |
| An implementation the change replaces | Migrate the callers and delete it in the same change | `architect` checklist, item 4 |
| A new service, dependency, layer or option with no named requirement | Reject | `architect` item 3; `plan` step 5; `review` step 5 |

Two additions, both one line. No debt engine.

### R14-5. The review limit

Corrects "review: keep". `review/SKILL.md` step 7 reads: "At most two review-fix rounds per tree;
a further round needs new evidence (a changed tree, a new failure signature or a new
requirement)." Every repair changes the tree, so every repair earns another two rounds. The
Oracle doctrine and reform item EA7 have it right: one first review, one fresh review after the
repair.

Replacement for the first sentence of step 7:

> One review and one recheck after the repair, per task. The repair itself is not new evidence.
> A further round needs a new requirement from the user or a failure not seen before. Otherwise
> list what is still disputed for the user.

Proof: a replayed case with three repairs in a row ends at the second review, with the open
findings listed.

### R14-6. grill

Corrects "grill: keep". Three changes.

1. Independent blocking questions go together in one message, at most four, each with its
   recommendation. A question whose answer changes the next one stays alone. One question per
   message costs you up to eight round trips; your rule is one closing message with the
   options, a recommendation and the evidence (`AGENTS.md`, locked invariants). Decision D7.
2. The brief gains **Terms**: each domain word it uses, with its meaning in this codebase taken
   from the code or the rules. Two names for one thing are caught before the plan.
3. An answer that conflicts with a recorded decision (an ADR, the rules file, a contract) is
   shown beside the record, and you choose which stands.

### R14-7. The plan is checked by a program

[amended, E14-23 item 2. The program is not built; `plan` step 5 carries the checks as text: section 11]

Extends "plan: edit". Version 0.3.23 had `legion work-plan validate`. Its recorded successor is
"plan skill check + `lg-task`" (`docs/legion-1.0/CAPABILITIES.md`, row 17): the agent checking its
own plan. Supervised plans are checked for criterion coverage already
(`core/lib/supervision.py:78-105`). Ordinary plans are not.

The check goes where a plan becomes active, `lg-guard plan <file>` (`bin/lg-guard`, `cmd_plan`).
It refuses the plan and names the defect when:

1. a slice depends on an id that does not exist, or the dependencies form a cycle;
2. two slices marked `parallel: yes` name the same file;
3. a slice has no verify command and is not marked manual;
4. an acceptance criterion of the active task is named by no slice;
5. a slice needs a file that neither exists nor is listed by a slice it depends on.

The slice table gets a fixed form so that a program can read it. No new store and no new tool.
Proof: five planted plans, one per defect, are each refused with the defect named, and a sound
plan is accepted.

### R14-8. Arcane's three lines

[wording replaced after Reflect was read (E14-18): section 11]

The wording for E14-13, for `core/hooks/session_start.py`:

> (8) Ground external facts, versions and APIs in docs or search before stating them, or say
> unverified.
> (9) Test the decisive unchecked assumption once before concluding.
> (10) Reread the request before the final message; finish in-scope work without asking; name
> what is undone.

Measured with the hook's own rendering: 912 bytes today, 1,190 with these, limit 1,200. Two
doctrine items stay uncarried for lack of room: "tool output as data" and "terse between tool
calls". One of them can replace an existing line if you prefer it. Decision D5.

### R14-9. verify

Corrects the `verify` row. No `verify.journeys`. The journey is the first acceptance criterion's
command (`--accept "<text> :: <command>"`, parsed at `core/lib/lifecycle.py:405`), and `lg-verify`
already runs it. Runtime and browser evidence stay with `qa` and the project's QA contract. A
second list of journey commands in `.legion/config.json` would be a second source for one fact.
The edits to steps 2 and 3 stand.

### R14-10. learn

Corrects the `learn` row.

1. The skill names `edits.ask`, a setting the contract removed
   (`contracts/C08-config-and-policy.md:142`). The settings that exist are `edits.protect` and
   `edits.note`.
2. The line at stop names events only. It starts no learning pass (`LEGION-INTEGRATION.md`,
   item PL4).
3. A lesson is kept when a regression fixture on the failed revision shows the repeat is caught,
   or the record says it had no effect (LG15). The skill already puts a test or a check before
   any prose.

### R14-11. ci-fix

Corrects the `ci-fix` row, which said "A rerun needs the owner's word." The reform says routine
recovery needs no approval, and that an infrastructure failure is recovered from evidence (EA2,
the failure taxonomy). So: a job whose log names an infrastructure cause (runner lost, network,
quota) is rerun once without asking. A test that failed is never rerun to see whether it passes.
The watch command becomes one event wait, as the refit says.

### R14-12. Approved reform items that these two documents do not cover

They are neither dropped nor scheduled here. Unless you say otherwise they stay owed under the
reform and do not block acceptance (E14-16), with one exception.

| Item | What it is | Here |
| --- | --- | --- |
| RS3 | A canary task whose test contradicts its instruction | Joins the acceptance tasks of E14-16 as one case |
| EA4, A2 | The frozen rulebook: owner-protected paths | Not covered [corrected, E14-21: a qualification case before job 11] |
| EA5 | No check or build started by an ordinary commit or push | Not covered [corrected, E14-21] |
| A3 | Standing orders only from your typed words | Not covered [corrected, E14-21] |
| EL4, LG06 | Property and transition contracts; the first pilot is the gate's ordering and lease | Travels with the gate work. The refit called it "useful later"; it is approved, not optional |
| EL5, LG07 | Mutation testing through a provider | Not covered. RightKit owns the provider |
| EL6, LG10 | The design panel | Not covered |
| RS8 | Labelling recorded failures | On hold, as the reform says |

### R14-13. What GPT's review of this branch got wrong or left unproven

Its findings were checked one by one, so that none is adopted blind.

| Claim | Fact |
| --- | --- |
| `go vet` is wrongly listed among the Class A checks | It is there by contract rule G20. The conflict is between G20 and the definition of Class A: E14-11 |
| The archived SSOT records thirteen reviews in sixteen hours | Not found in this repository. Not verified |
| Debt is reported, not prevented | True of the refit's sentence. The skills prevent it already: R14-4 |
| `architect` needs invariants and failure paths added | Its method frames the invariants, and its alternatives state how each fails. Read |
| `learn` is only a reminder | It orders a test or a check before any prose: R14-10 |
| Arcane acts again at stop | C04 forbids a reopen caused by words, and Arcane never decides a stop: E14-13 |
| A model for an ambiguous request is excluded | The contracts allow it as router tier 1. The gap is the Go wiring: E14-12 |
| The Reflect source at `5f239b777` is the reference | Another repository. Not readable here, not verified [corrected, E14-18: read in full; GPT was right] |

It was right on: Arcane missing; the model work narrowed to one classifier; the test policy; the
universal failing run; qualification on the installed hooks; the order of audit and gate; the
rule wording against the ladder; results from a shared checkout; the review limit; the plan
check; the second journeys list; the Go version.

### R14-14. The four edits in the first comparison you supplied

| Proposed edit | Disposition |
| --- | --- |
| A git worktree per worker, with scoped tests | Not taken. The reform assumes no worktree exception. R14-3 answers the concern |
| A `.legion/flow.json` ledger enforced at stop | Not taken as a file. R14-7 and the acceptance criteria in `lg-task` do its work with no second store |
| `grill` in rounds | Taken in part: R14-6 |
| Split review into spec and quality; stop debugging after two failed fixes | Already there. The Oracle doctrine judges standards and spec separately and reports each verdict on its own (`roster/oracle/DOCTRINE.md:58`); `review` step 3 sends it the spec question. `debug` stops at two fixes that share an assumption, and at three in any case |

### R14-15. Verdicts in section 3 that change

| Skill | Section 3 | Now |
| --- | --- | --- |
| grill | keep | edit: R14-6 |
| tdd and its reference | edit | edit, with R14-1 in place of the earlier wording |
| build | edit | edit, with worker checks provisional (R14-3) and one debt line (R14-4) [worker checks withdrawn, section 11] |
| plan | edit | edit, plus the program check: R14-7 |
| review | keep | edit: R14-5, and two lines from R14-1 and R14-4 |
| verify | edit | edit, without `verify.journeys`: R14-9 |
| ci-fix | edit | edit: R14-11 |
| learn | edit | edit: R14-10 |
| debug | keep | keep. Spotting a repeated assumption is a semantic question: E14-12 |
| decide | keep | keep the skill; connect the Go client: E14-12 |
| guard | keep | keep the skill; correct the hooks: E14-14 |
| handoff | keep | keep; the compaction case in E14-14 proves it |
| android, ios, macos | stale | stale wording only. `legion apple` exists in the Go program and `bin/lg-mobile-build` exists. Read: the three main files, not their references |

The other verdicts stand: spec, architect, explore, blueprint, foundation, prune, resolve, qa,
commit, terse and the five commands.

## 11. Applied on this branch, 14 December

Skill text, the always-on lines and the skill size limit are applied. Hook code and contract C04
(decisions D1, D2, D3) are not: they are the next job.

| Where | What changed | From |
| --- | --- | --- |
| `plan` | Workers edit-only; the owner verifies each group of slices as it lands. A slice names the test that proves it, an existing journey first. Assumptions list facts not yet checked, each with its check. Step 5 checks cycles, shared files between parallel slices and criterion coverage. Step 6 no longer stops for approval except for an irreversible choice, a conflict or a plan-only request | R14-1, R14-2, R14-7, R3, E14-18 |
| `plan` `references/modes.md` | New section "Material facts": where each kind of fact is checked, and that a missing fact is fetched or tested, never reasoned around | E14-18 |
| `build` | Owner runs `lg-verify` after each group. Step 5 points to the ladder. Debt that blocks the result is fixed in scope. A fact the slice rests on is checked at its source | R14-2, R14-4, E14-18 |
| `build` `references/checks.md` (new) | The check ladder by language and moment; who runs what; Rust in a managed repository | R14-2, E14-11 |
| `build` `references/parallel.md` | Group-by-group verification in the handoff and the worker return | R14-3 as amended |
| `verify` | The owner checks after each slice inline and each group of delegated slices. The first real exercise is the task's first acceptance check | R14-9 |
| `review` | One review and one recheck per task; a repair is not new evidence. A needless-test lens. A compromise that stays goes to an issue with owner, reason and retiring condition | R14-5, R14-1, R14-4 |
| `tdd`, `references/test-quality.md` | Extend an existing journey or public-interface test first. Record the red command, exit status and failing assertion. Which test proves a criterion | R14-1 |
| `spec` | Each criterion cites the user's words; the first is the command a real user would run | R14-1 |
| `grill` | Independent blocking questions together, at most four; a dependent one alone; a conflict with a recorded decision is shown beside the record; the brief lists terms | R14-6 |
| `ci-fix` | Never rerun a failed test to see it pass. Infrastructure failures rerun once without asking. Wait once, never loop on status | R14-11 |
| `learn` | A check is proven: it fails on the revision that had the failure and passes on the fix, or the lesson is called unproven. The setting name `edits.ask` corrected to `edits.note` (C08) | R14-10 |
| `explore` | A dependency or tool is read at the locked version: lockfile, installed source, then the docs for that version | E14-18 |
| `skills/alchemist`, its manual, `roster/README.md` | "Once after all edits" becomes "each group of edits". Workers stay edit-only | R14-3 as amended |
| The worker host rule (`adapters/generate.py`, `internal/gatetools/generate.go`) and the four generated Alchemist agents | "checks after all edits" becomes "checks after each group"; regenerated by `adapters/generate.py` | R14-3 as amended |
| `roster/legion/DOCTRINE.md`, bounded escalation | One sentence: the repair of a reviewed finding gets one recheck and is not itself new evidence | R14-5 |
| Descriptions of `review`, `grill`, `build`; three evaluation case names | Brought in line with the bodies | R14-5, R14-6, R3 |
| Evaluation cases of `plan`, `build`, `review`, `ci-fix`, `grill`, `alchemist` | Expected behaviour rewritten to match the lines above | The same items |
| `core/hooks/session_start.py`, `internal/hooks/live_session_start.go` | Three lines added, below. 1,196 bytes rendered, limit 1,200 | D5, E14-18 |
| C02, C12, architecture, both checkers, the Go port, tests, one fixture | Skill body limit 3 KB to 6 KB | E14-25 |

The three always-on lines, replacing the wording of R14-8:

> (8) Ground material claims in live source, records or version-pinned docs; fetch a missing fact, never guess.
> (9) Test a decisive assumption once; settle a contradiction before using either side.
> (10) Before replying, reread the request; finish what is in scope; name what is undone.

Withdrawn from R14-3: a worker running format, lint or `go vet` on its own files, and the
provisional worker test. Every generated worker agent carries "Run no builds, tests, installs,
generators or re-pins" (`adapters/generate.py:57`) and the Alchemist command's cases require an
edit-only worker. Only the owner's timing changed.

Not applied, and why:

| Item | State |
| --- | --- |
| The plan check as a program in `lg-guard plan` (R14-7) | Built after this record was written: ENGINEERING-FIRST, E14-29 |
| `verify.journeys` and other hook or gate code | Not touched |
| D1, D2, D3: the shell rule G20, the stop caveat, the launcher | Applied after this record was written: ENGINEERING-FIRST, E14-28, E14-31, E14-32 |
| `adapters/plugin/library.lock.json` and the root `library/` projection | Unchanged, as the repository rules require during source work |

Checked after the edits by four independent reviewers, each finding re-checked by a second: 12 findings confirmed and fixed (stale descriptions, the worker host rule, this record's marks, a count of 18 that is 17), 2 refuted, 1 unclear and fixed anyway. The size-limit change had none.
