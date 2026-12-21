# Audit recovery plan

**Qualified 21 December 2026.** Adrian set the bar: "can an agent do the audit normally? yes or no, that's all that matters. use haiku and sonnet subagents and have them audit [an application repository]. that's all the qualification it needs." It passed: Haiku and Sonnet subagents reviewed all 334 judged files of that repository and challenged every group, and the report verified consistent (section 13). The [coverage ledger](COVERAGE-LEDGER.md) tracks all 100 primary checks & 31 earlier labels. [Recovery evidence](RECOVERY-EVIDENCE.md) has the runs.

**Corrected the same day.** A second session repeated the run in section 3, checked this plan against the source and added section 11. A line that section 11 changes carries a mark such as "[corrected, A14-1]".

**Revised 18 December.** Gemini and GPT reviewed this plan. The Legion session checked each of their claims against the source at `849a264e`, and the claims that held are in section 12. A line that section 12 changes carries a mark such as "[corrected, A18-1]". Section 12 also lists the claims that did not hold.

**Implementation.** Steps 1–3 landed in #224, #227 & #222. Steps 4–6 connect the remaining checks, extend review & move the last five fixtures. The [ordinary manual](../../../skill-library/library/engineering/audit/references/manual.md) describes current commands. A working entry point does not establish parity for an unobserved target or an unreviewed file.

## 1. What this file is

One plan for getting a working audit. Until today the audit was described in five places that disagree, and none of them was approved as the plan:

| Where | What it says | Why it is not enough |
|---|---|---|
| [audit-design.md](../../architecture/audit-design.md), 12 Dec, proposal | The target design and a first slice | The first slice compares against an engine that was removed the next day |
| [audit-coverage.md](../../architecture/audit-coverage.md) and [audit-provider-map.md](../../architecture/audit-provider-map.md), 12 Dec, proposals | The coverage floor, and a destination for each of the 100 checks | Sound, but they give no build order |
| [GO-MIGRATION.md](../../architecture/GO-MIGRATION.md) rows K to R | Outcomes for the audit port | No step ends with an audit you can use |
| GPT's reset plan and coverage baseline | A build order and a checklist | Outside the repository, written before your browser ruling, not reconciled with the three files above |
| README, "Audit engine" | Described the removed engine | Stale; corrected on this branch |

If you approve this file it becomes the audit plan. It replaces the first slice and migration order in audit-design.md, and it gives the order for GO-MIGRATION rows K to R. It keeps the coverage floor and the provider map as they are. The per-check status is in [COVERAGE-LEDGER.md](COVERAGE-LEDGER.md).

## 2. Your rulings this plan is built on

| Date | Your words |
|---|---|
| 14 Dec | "the shortest path to have a working audit system, one that's as easy to use as my June/July version but has wider coverage like current/pre rust + any additions from gpt and skills on the market" |
| 14 Dec | "i don't want any rust, legion will be a single go binary" |
| 14 Dec | "I need audit visual too." |
| 14 Dec | "we shouldn't start chrome on the machine, it should use chrome for testing fully contained, started and sotpped once the process ends" |
| 14 Dec | "engineering first since that completely decides if the audit and gate work gets done properly" |

## 3. Baseline on 14 December

Measured in a cloud container on 14 December at commit `fbcf7fe`, by building `cmd/legion` and running it on Legion itself.

| Fact | Value |
|---|---|
| Checks in the registry (`src/registry/providers.json`) | 100: 50 scripts, 33 tool checks, 17 reviewer contracts |
| Checks the Go program has code for | 12 that `legion audit` runs. Code for 11 more, some of it partial, exists in `internal/audit/` but nothing in the ordinary audit calls it [corrected, A18-1] |
| `legion audit .` with no flags | Lists 3,158 files and stops: "provider-plan-unavailable". It needs `--out <folder>` |
| `legion audit . --out <folder>` | 5 seconds, exit 2 (incomplete). It signs a plan, then writes facts, execution, report, SARIF, inventory, receipts and a journal |
| Result of that run | 88 checks selected. 3 complete, 9 ran but did not finish, 60 have no Go code, 16 wait for a reviewer. 0 findings |
| `legion verify <folder>` | Runs and reports "incomplete" |

Two things follow. The Go audit is honest: it reported nothing as passed. And it is not yet useful: it found nothing in a tree whose `main` does not compile (see the engineering file), because 85 of 88 checks do not finish and no reviewer runs.

## 4. End state

You type `/audit` or `/audit-visual` in a repository. You get one report.

1. **Freeze.** Legion records the file list it will judge.
2. **Check.** Every check that applies ends as `CHECKED`, `NA` or `GAP`. A missing tool is `GAP` with the command that installs it.
3. **Review.** The host's own subagents read the code in units, one lens at a time. No outside model API is called.
4. **Challenge.** A second agent tries to refute each finding. A finding whose quoted lines do not match the file is dropped. [corrected, A14-6]
5. **Report.** One Markdown report: verdict `BLOCK`, `UNKNOWN` or `PASS`, the label `SAMPLED` when not every file was read [corrected, A14-4], the findings, and each gap with the command that closes it.

It will not have: a database, a queue or a lease; signing or receipts for an ordinary audit [extended, A14-8]; any outside model API; any Rust in Legion; any use of a browser installed on the machine.

**It is not a return to July.** July gives the shape: one command, one facts file, one report. Today's registry gives the coverage: all 100 checks stay, each with a row in the ledger. The 29 labels from earlier versions that have no row today are listed in the ledger too. Section 6 adds what other skill systems do better.

## 5. Steps

Each step ends with something you can run, and with a proof on a real repository. The proof command is written first and seen failing before the work starts.

| Step | What is built | What you can do when it lands | Proof on a real repository | GO-MIGRATION rows |
|---|---|---|---|---|
| 0 | Nothing in the audit. `main` builds, its tests pass and a machine checks both (engineering file, jobs 1 and 2) | Trust that a commit compiles | `gate preflight .` and `gate build . --workspace root` pass on `main` [corrected, A18-8] | none |
| 1 | First the inventory: each existing piece of audit code is wired into `legion audit` or retired, and the nine audit programs are folded in [A18-2]. Then `legion audit <folder>` with no flags: picks a run folder under `.audit/`, runs what Go can run, writes `facts.json` and a status table with the command to re-run each line. No signing, receipts or journal on this path. A short `/audit` skill drives the reviewers over units, checks every quote with `ValidateReasoningAnchors` once it is tightened [A18-4], runs the challenge and writes `report.md`. `audit-fix`, `legion verify` and `legion audit gate` move to this run in the same step [A18-3] | Run `/audit` and get real findings from reviewers, with honest gaps for the rest | On Legion and on one app repository: every applicable check appears exactly once as CHECKED, NA or GAP; with ShellCheck absent the shell check is GAP; a host reviewer's result is ingested; an altered or too-short quote is rejected; a sampled review gives no PASS for the whole repository. The `bench/manifest.json` detectors are proved in the step that wires them [corrected, A18-5] | K, Q, R |
| 2 | One tool table in Go: check, tool, command, how to read the output, install hint. It holds July's 31 checks, whose successors are among the 32 `legacy.*` tool rows, and the Go checks the gate does not run (staticcheck, govulncheck). Results the gate owns, such as compile, test and `go vet`, are imported, not run [corrected, A18-6] | Scanner coverage at least equal to July | On the app repository each of July's 31 checks is CHECKED or GAP with a reason [corrected, A14-2]; removing a tool turns its row to GAP; each `bench/manifest.json` detector this step wires finds its planted entry and stays clean on its negative control [A18-5] | L, M, N |
| 3 | `/audit-visual` on a contained Chrome for Testing: Legion downloads one pinned build into its own folder and checks its SHA-256 itself, with no RightKit at run time [corrected, A18-7], starts it as a child process with a throwaway profile and a pipe, and stops it and deletes the profile when the command ends, on error and on Ctrl-C as well. No installed browser, no environment variable that points at another one (legion#127). Legion's Go program owns the browser's whole process tree (a Job Object on Windows, a process group elsewhere). Capture moves from the Node runner behind `bin/lg-qa` into Go; `visual_core.go`, `visual_pixels.go` and `visual_runtime.go` stay. Desktop windows stay with RightKit QA on the installed build; their results are imported or shown as GAP | Screenshots, pixel comparison and accessibility checks in the same report | After exit no Chrome process and no profile folder remain [corrected, A14-7]; with a fake `chrome` first in PATH the fake is never started; with the download unavailable the result is GAP | P |
| 4 | The 38 script checks with no Go code (19 existed in August, 17 are newer, 2 were extensions; the ledger now shows which have unused code [A18-1]): each is ported, folded into a reviewer lens, or marked `gap by design` with a reason [corrected, A14-3], as the provider map says. The 29 earlier labels are settled: 19 security topics are already in `src/registry/security-lenses.json` and must be shown used, 5 follow existing rows, `code.go` becomes the Go checks of step 2, and 4 need a row or a retirement | No check is missing without a written reason | The coverage floor in audit-coverage.md holds on `bench/` and `evals/audit-bench/`; every ledger row has left `open` | M, O |
| 5 | The additions in section 6 | Faster repeat audits and better findings | Each addition has its own real-repository check, written when it starts | none |
| 6 | Retirement: the signed plan, receipts and journal leave the ordinary audit, with a reader kept for old runs [A18-3]; branch `claude/gallant-darwin-09cjqd` is already gone from GitHub; the 282 fixture files left in `engine/crates/legion-audit/` move to Go `testdata` folders [corrected, A18-9]; README and manuals describe the command as it is; one retirement row per removed file | One audit path, described once | `legion audit <folder>` on both repositories gives the same report as before the removal | Y (audit part) |

Steps 1 to 3 give you the working audit. Steps 4 to 6 widen it and clean up.

## 6. Additions from other systems

Sources are as named in GPT's baseline and in the skill packs reviewed on 14 December.

| Addition | Source | Step |
|---|---|---|
| Review in small units, then a fresh challenge of each finding by an agent that did not write it | Cloudflare's review notes | 1 |
| Reviewers are the host's own subagents, so no key or outside API is needed | Alibaba's host-delegated design, and your July version | 1 |
| Every CHECKED row links the output that proves it | Superpowers, "evidence before claims" | 1 |
| The visual audit only reports; it never edits the project | gstack browser QA | 3 |
| A bug finding carries a command or test that shows the bug | pstack | 5 |
| The audit checks code against the repository's own written standards when they exist | Matt Pocock's skills | 5 |
| Nine debt dimensions as a reviewer checklist | Tech Debt Audit | 5 |
| More questions for the existing `reasoning.ai-slop` lens, for code and for prose | AI Codebase Audit, Avoid AI Writing | 5 |
| Changed-files mode, resume from the files of an earlier run, duplicates merged by root cause, unit size set from measurements | GPT's plan | 5 |

## 7. Tests

Few. Other skill systems ship almost none, because a skill is text. Legion's audit also has a Go program, and a program that reports on other programs must never report a check it did not run. So the tests guard that and nothing else:

1. A missing tool gives GAP, never CHECKED.
2. A tool that fails or prints output Legion cannot read gives GAP, never "0 findings".
3. Every applicable check appears exactly once in the result.
4. A finding whose quote does not match the file is rejected.
5. Any GAP in a required check makes the verdict UNKNOWN, never PASS.
6. The same input gives the same `facts.json`.
7. The browser leaves no process and no profile behind, and is never the installed one.

Plus the two journeys in step 1, kept as the acceptance for every later step.

## 8. Decisions recorded on 18 December

**D1. What `/audit` may run from the project itself.** Ruled 18 December [A18-6].
In a repository with a `.gate.toml`, compile, test, vet and the repository's own checks come from the gate's result for the same tree and scope. A missing or stale result is GAP, with the gate command that produces it. The audit never runs them itself. Audit-only scanners, which the gate does not run, run from Legion's own tool table: fixed arguments, read only, on the frozen files. In a repository without the gate, the table also runs the linters. The audit never runs `verify.commands`, a project script or a build. A reviewer never certifies a scanner row. This replaces C and A14-5.

**D2. Where Chrome for Testing lives and who starts it.** Ruled 18 December [A18-7]: A, with Legion's own Go launcher. Legion has no RightKit dependency at run time and keeps none. Release and packaging tooling are the only exception. Legion's Go program downloads one pinned Chrome for Testing build into Legion's folder, checks its SHA-256 against Legion's own pin, starts it with a pipe and a throwaway profile, and owns its whole process tree: a Job Object on Windows, a process group elsewhere. It uses no browser installed on the machine and no other copy of Chrome for Testing. The Node runner behind `bin/lg-qa` and `@rightkit/qa-chrome` are retired. The cost is one extra download on machines that already have RightKit's copy.

**D3. The second real repository for the proofs.** Ruled 18 December [A18-11]: Prana. RustRight and RightKit are discovery cases for nested Go modules and mixed-language workspaces. Prana (`bogusyogi/prana`) is the shipped app audited end to end. It has Rust and Swift with a rendered UI, so it exercises more lenses than HeardRight, which is Rust and Python. Both have a `.gate.toml` and neither has a `.legion/config.json`.

## 9. Unverified at the time of the proposal

- No audit code was changed. The numbers in section 3 come from one run in one Linux container. [repeated by the second session, with the same counts]
- The mapping of July's 31 checks to the 32 `legacy.*` rows comes from reading both lists, not from a run.
- Chrome for Testing was not downloaded or started.
- This clone is shallow, so I did not confirm that the reference commit `f5fa8d9d` named in GO-MIGRATION.md is reachable.
- The Blueprint graph was not queried; its tool is not installed in this container.
- 18 December: every claim in section 12 was checked against source. No audit code was built or run, and no browser was started.
- Open: `verify.commands` in `.legion/config.json` is a shell string that Legion's verify ladder runs. A18-6 keeps it out of the audit, but it conflicts with the workspace rule against shell commands in config. That belongs to the ladder, not to this plan.

## 10. Sources

`src/registry/providers.json`, `src/registry/security-lenses.json`, `internal/audit/scope_languages.go`, `internal/legioncli/audit_run.go`, `bench/manifest.json`, `evals/audit-bench/`, the three files in `docs/architecture/` named above, GO-MIGRATION.md, and GPT's coverage baseline of 14 December (uploaded to the session, not in the repository).

## 11. Corrections, 14 December (second session)

Status: proposed, for when the audit work starts. They correct what counts as done; the direction stands. The run in section 3 was repeated on this branch: 88 checks planned, 3 complete, 9 partial or failed, 60 with no executor, 16 waiting for a reviewer, 0 findings, and 12 more excluded for an empty denominator.

| Id | Where | Was | Now |
|---|---|---|---|
| A14-1 | Step 1, proof | Planted defects are "found or listed as missed" | Listing a miss is honest accounting, not a pass. Before the run, name the entries of `bench/manifest.json` (13, each with its detector) whose detector step 1 delivers. Each of those is found, or the step fails. The others are listed as not yet covered |
| A14-2 | Step 2, proof | Each of July's 31 checks is "CHECKED or GAP with a reason" | With its tools installed, each of the 31 is CHECKED on the app repository. GAP is accepted only where the machine lacks the tool, and that row counts as not restored there |
| A14-3 | Step 4 and the ledger | A check may be marked `gap by design` with a reason | Each such row needs your approval by name. It retires behaviour, and "behavior can't be retired silently" (`docs/legion-1.0/CAPABILITIES.md`) |
| A14-4 | Section 4, item 5 | The label `SAMPLED` beside the verdict | A review that read a sample gives no PASS for the whole. The report prints `reviewed N of M files`. PASS covers the files read; the rest is UNKNOWN unless you asked for a sample |
| A14-5 | Decision D1 | C: everything except commands that compile Rust | Too wide: a project script can deploy or write to a database in any language. The audit runs only the commands in its own tool table (step 2) and the project's declared check commands (`verify.commands` in `.legion/config.json`). Never a deploy, publish or migration script. Rust compile results come from the gate |
| A14-6 | Section 4, item 4 | A second agent tries to refute each finding | Group findings by file and root cause, and challenge each group once, reusing the quoted source. One agent per finding multiplies cost and adds no independence |
| A14-7 | Step 3, proof | "After exit no Chrome process and no profile folder remain" | No process of Legion's own browser process tree remains, and its profile folder is gone. Other browsers on the machine are neither touched nor counted |
| A14-8 | Section 4, last paragraph | No signing or receipts for an ordinary audit | Agreed. `facts.json` still records the commit and tree, and for each tool its version, command, exit status and output path, so every CHECKED row can be traced |
| A14-9 | Opening line | "it starts after the engineering work" | It starts when engineering is accepted ([ENGINEERING-FIRST.md](../2026-12-14-engineering-first/ENGINEERING-FIRST.md), E14-16), independently of the gate (E14-9) |

Not verified in this pass: the mapping of July's 31 checks, Chrome for Testing, the second repository, and every claim about another skill system in section 6.

## 12. Corrections, 18 December (after the Gemini and GPT reviews)

Status: proposed, as the rest of the plan. Each row was checked against the source at `849a264e`, or against this branch where it says so.

| Id | Where | Was | Now |
|---|---|---|---|
| A18-1 | Section 3 and the ledger | "Checks the Go program has code for: 12". The ledger read "no Go code runs it" for 60 checks | 12 is what `legion audit` dispatches (`internal/legioncli/audit_native.go:309-369`). `internal/audit/` holds 139 code files and 132 test files. Code for 11 more checks, some of it partial, exists with no caller outside its tests or a separate `lg-audit-*` program, for example `AnalyzeArchitecture`, `PlanRustObligations` and the npm-outdated reader. The ledger now records four facts per check: Go code, callable by, run by `legion audit`, proved on a real repository |
| A18-2 | Step 1, start | Build `legion audit <folder>` first | Inventory first. Each existing piece is wired, folded into a lens, or retired with a retirement row before new code is written. Every folder under `cmd/` ships and is signed in each release (`internal/xtask/assemble.go:302-319`). That includes seven `lg-audit-*` programs, `lg-compare-providers` and `lg-receipt-check`. Fold them into `legion` or into test-only packages, with retirement rows |
| A18-3 | Steps 1 and 6 | The signed plan, receipts and journal stay until step 6 | `/audit` and `audit-fix` require `plan.json`, `audit-owner-policy.json` and `legion audit ingest` (`audit/SKILL.md:31-34`, `audit-fix/SKILL.md:28-32`). `legion audit gate` reads `plan.json` (`internal/legioncli/audit_gate.go`). They move to the new run in step 1, together. A reader keeps old signed runs readable. An unsigned ordinary report never counts as release approval |
| A18-4 | Step 1, quote check | Every quote is checked with `ValidateReasoningAnchors` | The check accepts the quote anywhere on the named line (`internal/audit/reasoning_ingest.go:194-210`), so a short quote such as `if` passes on most lines. Before step 1 relies on it, a quote must equal whole lines, starting at the named line and ignoring only leading and trailing space, and must have a minimum length. Tests cover a short quote, a quote from another line, and a quote with its spaces changed |
| A18-5 | Step 1, proof (replaces A14-1) | The planted defects in `bench/manifest.json` are found in step 1 | The manifest has 13 scanner cases: 6 planted defects and 7 negative controls, one of each per detector (secrets, deps_cve, dead_code, duplication, types, drift). Step 1 wires none of those detectors. Step 1 proves the frozen inventory, host ingestion, the quote check, the CHECKED, NA and GAP accounting, and that a sampled review gives no PASS for the whole repository. Each detector is proved in the step that wires it: its planted defect is found and its negative control stays clean. A reviewer lens never certifies a scanner case |
| A18-6 | Decision D1 (replaces C and A14-5) | The audit runs its tool table and the project's `verify.commands` | See D1. "Legion runs no static scans of its own" (ARCHITECTURE.md, rungs section) is about the verification ladder. The gate runs no secrets, CVE, duplication or dead-code scanner. So the audit keeps a tool table for audit-only scanners. It imports everything the gate owns and runs no project command |
| A18-7 | Decision D2 and step 3 | A Chrome for Testing in Legion's own folder; the reviews proposed RightKit's shared copy | A, with Legion's own Go launcher (see D2). The reviews' option B would add a RightKit dependency at run time, and Legion keeps none. RightKit offers nothing Legion could call anyway: `@rightkit/qa-chrome` falls back to `/Applications` and the Puppeteer and Playwright caches, and `rightkit-browser` is a Rust library that only `right-ctl` uses, behind a feature flag. Until the step 3 proof passes, visual rows are GAP |
| A18-8 | Step 0, proof | `go build ./...` and `go test ./cmd/... ./internal/...` | `gate preflight .` and `gate build . --workspace root`. Builds and tests run only through the gate. Gate 0.6.5 refuses a build that names no workspace |
| A18-9 | Step 6 | Branch `claude/gallant-darwin-09cjqd` is not merged; fixtures move from `engine/crates/legion-audit/` | The branch no longer exists on GitHub. The folder still holds 282 fixture files and no Rust, so they move from the tree as written. PR 191 keeps `tests/qualification/audit_parity.py` |
| A18-10 | Ledger, label table | 29 labels; 19 security topics "already listed"; `generic.source-accounting` and `native.family-suite` have "no row today" | `security.high-consequence` is not a lens in `src/registry/security-lenses.json` and was removed. `security.smart-contract`, `security.embedded-iot` and `security.ics-ot` were added. All 23 lenses now have a row. The two runtime extensions are registered in `src/registry/providers-runtime.json`; the ledger still needs their rows. The table now has 31 labels |
| A18-11 | Decision D3 | Name the app: HeardRight or Prana | Prana. See D3 |

**Review claims that did not hold**

- **`ValidateReasoningAnchors` skips blank lines and checks a newline character.** True, but harmless: a non-empty quote cannot match there, and a blank line holds no quote. The real weakness is A18-4.
- **`engine/crates/legion-audit/` was deleted, so the fixtures must come from git history.** The folder is still there (A18-9).
- **88 rows of the ledger have no Go code.** The plan said one run selected 88 checks, 60 of which had no code that ran (A18-1).
- **`run-reasoning` launches a model command.** It validates the signed plan and returns `incomplete:reasoning-host-unavailable` without starting anything (`internal/legioncli/audit_reasoning.go:72-118`).

## 13. Corrections, 21 December (qualification on an application repository)

| Id | Where | Was | Now |
|---|---|---|---|
| A21-1 | Acceptance for steps 4 to 6 | Model stability on the blind benchmark under the coverage floor in `audit-coverage.md` (zero lost regression cases across repeats) | Adrian's ruling, quoted above: one full audit of an application repository by Haiku and Sonnet subagents qualifies it. The benchmark results stay in the evidence as measurements, not as a gate |
| A21-2 | Step 6, "one audit path" | Retire the signed plan, receipts & journal from the ordinary audit | Done for the ordinary path: `legion audit <folder>` writes none of them. `legion audit <folder> --out <dir>` stays as the separate signed route that release workflows read ([execution contract](../../../skill-library/library/engineering/audit/references/execution-contract.md)). It is never needed for an ordinary audit |
| A21-3 | Step 2, A14-2 | Each of July's 31 checks is CHECKED on Prana | 30 of 31: `legacy.security.rust-unsafe` needs a `cargo-geiger` report from the gate, which the gate does not produce. It stays GAP & counts as not restored until the gate supplies one |
| A21-4 | Step 1, ingest | A result with a bad quote is stored without the rejected finding, and the stored record cannot be corrected | Ingest stores nothing when any finding is rejected, lists each rejection & exits 2; the reviewer fixes the quote & submits again. 9 of 111 reviews in the qualifying run lost findings under the old rule |
| A21-5 | Hooks (outside the audit) | The loop guard counted every subagent's calls in one history per session | It keys the history by subagent too. Parallel reviewers that each read the same protocol file once were stopped as a loop |

