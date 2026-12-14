# Audit recovery plan

For Adrian, from the Legion cloud session, 14 December 2026. Status: **proposed**. No audit code has been changed. Nothing here starts until you say so, and it starts after the engineering work in [ENGINEERING-FIRST.md](../2026-12-14-engineering-first/ENGINEERING-FIRST.md), as you ruled today.

**Corrected the same day.** A second session repeated the run in section 3, checked this plan against the source and added section 11. A line that section 11 changes carries a mark such as "[corrected, A14-1]".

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

## 3. Where the audit stands today

Measured in a cloud container on 14 December at commit `fbcf7fe`, by building `cmd/legion` and running it on Legion itself.

| Fact | Value |
|---|---|
| Checks in the registry (`src/registry/providers.json`) | 100: 50 scripts, 33 tool checks, 17 reviewer contracts |
| Checks the Go program has code for | 12 |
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
| 0 | Nothing in the audit. `main` builds, its tests pass and a machine checks both (engineering file, jobs 1 and 2) | Trust that a commit compiles | `go build ./...` and `go test ./cmd/... ./internal/...` exit 0 in a fresh container | none |
| 1 | `legion audit <folder>` with no flags: picks a run folder under `.audit/`, runs what Go can run, writes `facts.json` and a status table with the command to re-run each line. No signing, receipts or journal on this path. A short `/audit` skill drives the reviewers over units, checks every quote with `ValidateReasoningAnchors`, runs the challenge and writes `report.md` | Run `/audit` and get real findings from reviewers, with honest gaps for the rest | On Legion and on one app repository: every applicable check appears exactly once as CHECKED, NA or GAP; with ShellCheck absent the shell check is GAP; an altered quote is rejected; the planted defects in `bench/manifest.json` are found or listed as missed [corrected, A14-1] | K, Q, R |
| 2 | One tool table in Go: check, tool, command, how to read the output, install hint. It holds July's 31 checks, whose successors are among the 32 `legacy.*` tool rows, and Go's own checks (`go vet`, staticcheck, govulncheck) | Scanner coverage at least equal to July | On the app repository each of July's 31 checks is CHECKED or GAP with a reason [corrected, A14-2]; removing a tool turns its row to GAP | L, M, N |
| 3 | `/audit-visual` on a contained Chrome for Testing: Legion downloads one pinned build and checks its SHA-256, starts it as a child process with a throwaway profile and a pipe, and stops it and deletes the profile when the command ends, on error and on Ctrl-C as well. No installed browser, no environment variable that points at another one (legion#127). Capture moves from the Node runner behind `bin/lg-qa` into Go; `visual_core.go`, `visual_pixels.go` and `visual_runtime.go` stay. Desktop windows stay with RightKit QA on the installed build; their results are imported or shown as GAP | Screenshots, pixel comparison and accessibility checks in the same report | After exit no Chrome process and no profile folder remain [corrected, A14-7]; with a fake `chrome` first in PATH the fake is never started; with the download unavailable the result is GAP | P |
| 4 | The 38 script checks with no Go code (19 existed in August, 17 are newer, 2 were extensions): each is ported, folded into a reviewer lens, or marked `gap by design` with a reason [corrected, A14-3], as the provider map says. The 29 earlier labels are settled: 19 security topics are already in `src/registry/security-lenses.json` and must be shown used, 5 follow existing rows, `code.go` becomes the Go checks of step 2, and 4 need a row or a retirement | No check is missing without a written reason | The coverage floor in audit-coverage.md holds on `bench/` and `evals/audit-bench/`; every ledger row has left `open` | M, O |
| 5 | The additions in section 6 | Faster repeat audits and better findings | Each addition has its own real-repository check, written when it starts | none |
| 6 | Retirement: the signed plan, receipts and journal leave the ordinary audit; branch `claude/gallant-darwin-09cjqd` is not merged; fixtures move from `engine/crates/legion-audit/` to Go `testdata` folders; README and manuals describe the command as it is; one retirement row per removed file | One audit path, described once | `legion audit <folder>` on both repositories gives the same report as before the removal | Y (audit part) |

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

## 8. Decisions for you

**D1. What `/audit` may run from the project itself.**
A. Everything, as in July, including build and tests.
B. Nothing; results are imported only. This is what audit-design.md says: "No implicit execution."
C. Everything except commands that compile Rust. Those results come from the gate, or the row is GAP with the command.
I recommend C [corrected, A14-5: C is too wide]. It follows your ruling of today that the compile hold covers Rust builds only, and it keeps July's ease of use for Go, TypeScript and Python projects.

**D2. Where Chrome for Testing lives.**
A. In Legion's own folder. One extra download per machine. Matches invariant 9 in the 1.0.1 architecture: "Self-contained."
B. In the folder RightKit QA already keeps, shared.
I recommend A.

**D3. The second real repository for the proofs.** Legion is the first. Name one app repository this session may read.

## 9. Not verified

- No audit code was changed. The numbers in section 3 come from one run in one Linux container. [repeated by the second session, with the same counts]
- The mapping of July's 31 checks to the 32 `legacy.*` rows comes from reading both lists, not from a run.
- Chrome for Testing was not downloaded or started.
- This clone is shallow, so I did not confirm that the reference commit `f5fa8d9d` named in GO-MIGRATION.md is reachable.
- The Blueprint graph was not queried; its tool is not installed in this container.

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
