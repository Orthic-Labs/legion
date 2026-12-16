# Cognition V1: frozen scope

**For the implementing agent.** Agreed by the GPT, Gemini and Claude reviews, with the owner's final decisions of 15 December 2026. Written against `Orthic-Labs/legion`, branch `claude/lucid-ritchie-0o8nnt`, commit `e7a56ff`.

## How to use this

1. Append section 13 below to `docs/plans/2026-12-14-engineering-first/ENGINEERING-FIRST.md`, after section 12, unchanged. It is the delivery boundary for Cognition V1 and replaces `COGNITION-V1-DELIVERY.md`. Where `COGNITION-SPEC.md` differs, section 13 rules for V1.
2. Continue from the live head. Check E14-33 against it first, and do not redo what is applied.
3. Proceed with implementation and installed qualification. No further architecture review and no new plan (E14-26).

## What changed from the V1 delivery document

| V1 delivery document | Here |
|---|---|
| Grounding instruction chosen from the wording of the prompt | A closed list of concrete triggers, each with a real version lookup (E14-37) |
| Failure correction as "expected against observed" | Feedback built from recorded facts, and the missing failure event registered (E14-36) |
| A matched model sample as part of acceptance | Fixtures and installed checks release; behaviour is measured in real work (E14-41) |
| Both machines before any start | Each machine starts when it passes (E14-42) |
| Amendment memos, acknowledgments, a reconciliation slice | Contract, code and fixture in one commit, and one deferral table (E14-43) |
| Seven disposition values | The three that V1 produces (E14-35) |
| A separate input contract | Checks in `lg-task` and the plan check (E14-40) |

Unchanged from it: progression is enforced, not reported; proof is per criterion; baseline recording; the corrected stop; the decision-model lane stays off the critical path with its local-only protection.

---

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
