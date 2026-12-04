# Legion: where the shape and the decisions are recorded

For Adrian, 4 Dec 2026, so you can validate the final shape. All paths are in `Orthic-Labs/legion` unless another repository is named.

## 1. Read in this order

| # | Document | What it holds | Status |
|---|---|---|---|
| 1 | `docs/architecture/unified-agent-architecture.md` (R5.2) | The cross-repository shape: Legion is the agent system (roles), Membrane owns skills and context, Prana, CodeRight and RightKit own the rest. Your 4 Dec answers are quoted in its "Adrian's answers" table. Identical copy in RightKit, Pulse and CodeRight | Proposal for ratification. Section 18 lists 5 rulings still open |
| 2 | `docs/legion-1.0/ARCHITECTURE.md` | Legion 1.0.1 itself: roles, skill library, router, Guard hooks, verification ladder, tools, harness adapters, budgets. Amended for R5.2; every line that waits on an R5.2 ruling says "ruling pending" | Governs Legion (`AGENTS.md`: the architecture wins over the SSOT) |
| 3 | `contracts/C01`–`C14` | The frozen contracts every lane builds against (481 checks pass) | Frozen at L00 (`86fe6ef2`), amended for R5.2 (`a49d80a0`) |
| 4 | `docs/plans/2026-12-04-legion-1.0.1-decision.md` | Why 1.0.1 was adopted, the four corrections made before freezing, and four questions for you (section 4) | Decided, except section 4 |
| 5 | `docs/plans/2026-12-04-legion-1.0.1-final-plan.md` | The twelve changes to the zip's plan and the lanes L00–L14 | Proposed; lanes since run |
| 6 | `docs/legion-1.0/IMPLEMENTATION-PLAN.md`, `CAPABILITIES.md`, `MIGRATION.md`, `MIGRATION-LEDGER.csv` | How 0.3.23 becomes 1.0.1: every old capability and its successor, and one row per file | Reference |
| 7 | `docs/plans/2026-11-30-grok-bots-recovery-upstream-plan.md` | The Grok review, checked against the code, and your decisions D1–D7 of 30 Nov | Committed with this file; not folded into 1 or 2 (section 5) |
| 8 | `docs/plans/2026-11-30-skill-system-recovery-plan.md` | Skill telemetry, audit and per-skill benchmarks (issue #152) | Committed with this file |

## 2. The zip you sent

- `legion-1.0.1.zip` (uploaded 4 Dec) was the proposal. It is not stored in the repository. Its content was taken in at L00 (`86fe6ef2`) as `docs/legion-1.0/` and `contracts/`, with the four corrections from the decision record applied first.
- It was built on tightloop 1.2.0. The tightloop zip and the two reviews (`legion-1.0.1-review.md` from rightkit-fe, `legion-1.0.1-review-2026-12-04.md` from Gemini) are in your Downloads on E, which agents do not read. The decision record summarizes both reviews.
- Nothing from either zip was run. Gemini's byte-for-byte ledger match came from running the zip's own script on the Dell, and nobody else reran it.

## 3. Improvements in 1.0.1 over 0.3.23

From the decision record, section 1, and the final plan:

- **Events instead of memory.** Hooks act when a command, edit, claim, commit or compaction happens.
- **Real boundaries.** Git hooks and the broker enforce again where hook text matching can be bypassed.
- **Evidence tied to its inputs.** Evidence records revision, tree, criteria, toolchain and environment, and a relevant edit invalidates it. Reruns are keyed on input files.
- **One stop arbiter.** It reopens a turn at most once per human turn.
- **A smaller always-on context.** At most 1,000 tokens, against about 2,655, and the MCP server is deleted.
- **One engine for every harness.** Claude, Codex, agy, Muse and CodeRight share it, and Windows is a first-class target.
- **Your twelve changes to the zip's plan:**
  - Class A is the R0 check, and the full gate run is R3.
  - A failed broker run halts further runs for that work.
  - A pending build never reopens a turn.
  - Receipts are asynchronous, and the plan states what a receipt can and cannot prove.
  - Rule changes need your signature, and there is no self-waiver.
  - Standing orders come only from your typed words.
  - Windows is first-class.
  - Each hook rule has one owner.
  - Legion carries Blueprint's status line without owning Blueprint.

## 4. Prune (decided 4 Dec)

| Decision | Recorded in |
|---|---|
| Enforcement lives once, in `@rightkit/lint`: `rightkit-lint comments` and `rightkit-lint docs`. Every app gate runs it without Legion installed | `ARCHITECTURE.md` section 11; RightKit `packages/lint/README.md` and `CHANGELOG.md` (0.2.0–0.2.2); bogusyogi/rightkit#2054 |
| Legion's `prune` skill is the fixer: `prune comments`, `prune docs`, report and ablate | `library/engineering/prune/SKILL.md`; `docs/provenance/retirements.d/L06.md` (delete-comment becomes prune) |
| The Rust `legion comments` command is retired | `contracts/C09-rust-keep-list.md` C09-R05; `contracts/C12-budgets.md`; retirement row in L06 |
| Comments that recorded decisions are kept as ADRs, never in code | `docs/architecture/adr/2026-12-04-*` |
| Pulse, CodeRight and Legion all use the one lint | CodeRight `1968644bd` on 0.2.2; Legion on 0.2.2; Pulse told, no reply yet |

## 5. Where the records disagree (please rule)

1. **Grok D2 against 1.0.1.** On 30 Nov you decided the hook, Guard and MCP server stay in Rust (Grok plan 7.2). 1.0.1 moves the hooks to Python and deletes the MCP server, and the Rust `legion-hook` stays only until the Python hooks meet their latency budget on both machines. Neither R5.2 nor `ARCHITECTURE.md` mentions D2. Recommendation: 1.0.1 supersedes D2 for hooks and the MCP server; Apple and browser control stay in Rust.
2. **Who ships the skills.** R5.2 moves the skill library to Membrane ("skills at the end of the day are context"). The Legion installed today still ships all 55 skills, because rulings 1, 4 and 5 are open. Grok D1 ("everything, in two forms") also assumed Legion exports the skills.
3. **The Grok bot work is not in the final shape.** The Linux `legion` release (D3), the bot skill library, and the private export (D4) appear only in the 30 Nov plan.
4. **Stale lines in `ARCHITECTURE.md`.** Line 94 ("engine … + comments") and line 550 (which still lists `comments` as a kept Rust command) predate this morning's retirement. I fix these in the same commit as this file.

## 6. Open rulings

| Source | Question | Recommendation recorded |
|---|---|---|
| R5.2 section 18, ruling 1 | Skills public or private | Packaged skills public; personal and proprietary ones never |
| R5.2 ruling 2 | Checker presets | The `verifier` profile, once RightKit enforces the read-only shell on macOS and Windows |
| R5.2 ruling 3 | Prana's numbers | Hop limit 4; 5 standalone messages a day, the rest in a digest |
| R5.2 ruling 4 | Amendments to approved documents | Approve with R5.2's corrections (Legion: agents only, skills leave) |
| R5.2 ruling 5 | Delivery | P1's route for the agent catalog and skill library, with version leases |
| Decision record section 4, A | 14 lanes in worktrees despite the no-worktree rule | Scoped exception for the 1.0 lanes. No answer is recorded |
| Decision record, B | Hold L09 and integration builds | Hold. Overtaken: you approved builds and installs, and Legion now compiles |
| Decision record, C | A verified CI qualify run counts as R3 | Yes. No answer is recorded |
| Decision record, D | Push the 26 local commits before the rebase | Overtaken: Legion's main is pushed |
| Section 5 above, 1–3 | Grok D2 against 1.0.1; who ships skills; the Grok bot work | As stated in section 5 |

## 7. What is installed now

Legion 1.0.1 at `e51508da` is installed on both machines:
- Claude, in every profile;
- Codex, agy and Muse;
- the `lg-*` tools.

The session-level checks (agents loading, hooks firing) are not verified yet.
