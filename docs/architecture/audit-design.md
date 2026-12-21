# Audit design & migration

**Historical proposal.** The [December recovery plan](../plans/2026-12-14-audit-recovery/AUDIT-RECOVERY-PLAN.md) supersedes the first slice & migration order below. Use the [Go audit manual](../../skill-library/library/engineering/audit/references/manual.md) for commands & [recovery evidence](../plans/2026-12-14-audit-recovery/RECOVERY-EVIDENCE.md) for current results.

**Current direction** — [A–Z Go migration](GO-MIGRATION.md) makes Go the target. Preserve existing evidence & consumers until the Go reader proves parity.

**Proposal · 12 December 2026 · [Legion #175](https://github.com/Orthic-Labs/legion/issues/175)**

[System architecture](legion-system.md) · [Disposition of all 100 registered providers](audit-provider-map.md)

**Migration requirement** — Preserve all useful deterministic, model-based & integration coverage under the [stack comparison criteria](audit-coverage.md). The default static report is a distinct view. Existing repository & release modes remain available until their replacements demonstrate parity.

**Audit answers one question. What can we establish about this repository at this revision, within this declared scope?** Keep evidence collection, independent judgment & coverage accounting. Stop making a static diagnosis carry the burden of release qualification.

## User-facing contract

| Entry point | Subject & responsibility | What a clean outcome means |
|---|---|---|
| `/review` | Interactive review of selected work against intent | Selected work meets reviewed requirements within stated limits |
| `/pr-review` | Proposed automated review of an exact base, merge base & head | No confirmed P0 regression or required gap. P1 findings may remain. |
| `/audit` | Repository inventory, applicable checks & semantic review | Declared repository scope satisfies required checks |
| `/oracle` | Independent completion review against raw request | Producer's completion claim is supported under Oracle doctrine |
| `/council` | Optional perspectives on a genuinely unresolved decision | Advisory recommendation only |
| Gate | Build, tests, runtime, artifacts, release policy | Only the gate can qualify the artifact |

Keep the first three entry points distinct. Reuse one finding format & coverage calculation. Keep Oracle read-only, with its existing response contract. The caller records unanswered requirements as gaps, even if a reviewer returned PASS. No automatic Council or six-model quorum.

The existing [profiles](https://github.com/Orthic-Labs/legion/blob/40289fd54feef4261ee254fbc9d06fac2c578d36/engine/crates/legion-audit/src/profiles.rs) bind repository checks to applicable build & test evidence. [Filtered audits](https://github.com/Orthic-Labs/legion/blob/40289fd54feef4261ee254fbc9d06fac2c578d36/engine/bins/legion/src/commands/audit.rs#L131) cannot meet the full gate. Keep these semantics for legacy consumers. Introduce the proposed static report under a distinct schema. Never feed its PASS to an existing release or full-audit gate.

## Smallest useful implementation

1. **Freeze scope.** Resolve revision, inventory, policy, applicable checks & exact units each must cover before reading their results.
2. **Collect evidence.** Reuse current scanner results where identity matches. Collect gaps explicitly. Read project requirements & inspect relevant code.
3. **Review behavior.** Follow a requirement through consumer, implementation & failure path. Compare baseline for PRs. Separate specification from engineering preferences.
4. **Challenge findings.** Seek counterexamples, verify citations, resolve duplicates & record unresolved obligations. Independently review material findings.
5. **Reconcile & render.** Compute coverage & verdict mechanically. Render the same canonical result to Markdown or optional SARIF.

| Component | Owns until the final move | Owns after the final move | Keep out |
|---|---|---|---|
| Audit skill & engine | Procedure, risk questions, examples, scanners, inventory, input identity, validated imports, reconciliation, report output. Legion `skills/` for the Rust engine & the Go module `internal/audit/` for the port. | Membrane, with commands, scripts, evals, aliases, packaging, hooks & tools | Agent roles, authority, doctrine, permissions granted through PR-controlled content |
| Legion roles | Agent roles, cards, authority, SOUL, doctrine (Oracle's Completion Validation, Sage, Alchemist) | Same, Legion only | Scanner implementations, verdict arithmetic, model-provider SDKs |
| Host (Prana) | Tool admission, isolated review sessions, model-provider access, deadlines, actual execution | Same | Deciding which review omissions count as complete |
| Project | Trusted review policy, product invariants, mapping of required checks to applicable paths | Same | Permissions granted through PR-controlled content |
| Gate | Build, tests, runtime, artifacts, release policy | Same | Audit verdicts that stand in for release qualification |

There is one verdict implementation. It lives in the audit engine and nowhere else. Until the final move, the engine stays in Legion. No part moves earlier. Start with one local reader for an existing result. Add an adapter only where a real tool cannot already emit an accepted format. Keep raw evidence in its owner's store. No new daemon, plugin marketplace, signing scheme or general workflow engine.

## Scope before results

Use one frozen list of obligations. An obligation pairs a required question with an exact unit, such as a shell script, exported API, migration or tested product behavior. The inventory also lists excluded units & why.

- **Repository default.** Inventory the whole tree. Run applicable static checks over their full declared inputs. Name the subset selected for semantic inspection. With sampling, label the entire result `SAMPLED` & state what remains unexamined.
- **Exhaustive request.** Require every declared unit. A budget ceiling yields gaps. Never downgrade silently to sampling.
- **PR.** Freeze trusted policy from base, changed paths from merge base to head, pre-change evidence for removed code & head evidence for additions. Preserve renames, deletions, binary files & ambiguous attribution. Read affected callers & tests where they bear on a claim.
- **Local changes.** Include a content digest of relevant staged, unstaged & untracked inputs. A commit SHA alone cannot identify a dirty tree. Recheck inputs before finalizing.
- **Large changes.** Partition by behavior or dependency. Keep cross-partition contracts as explicit units. Combine results only against the frozen list. Missing partitions stay visible.

Use `REVIEW.md` for product invariants, evidence requirements & accepted exclusions. Use `CODING_STANDARDS.md` for engineering questions. Follow authoritative existing contracts by reference. A style preference requires a demonstrated consequence before it can become a defect. Missing mandatory policy leaves a gap.

## Evidence contract

One versioned report can contain the following records. These are proposed fields. The migration reader translates existing records without changing them.

| Record | Required data |
|---|---|
| Run | Job ID, revision generation, unique attempt ID, previous attempt if retried, host identity, start & finish, active or superseded state |
| Subject | Repository identity, scope kind, revision or tree digest, applicable base & head, policy digest, inventory digest, requested depth |
| Obligation | Stable ID, unit, check, required flag, applicability evidence, required proof kind |
| Observation | Obligation ID, producer, tool or model version, rule/config digest, input digest, attempted units, actually examined units, status & evidence reference |
| Execution provenance | Originating run ID, issuer, admission decision reference, authorization scope & validity at execution, receipt reference & verification outcome for each imported execution |
| Candidate | ID, reviewer, requirement or standard, location at revision, trigger, causal path, impact, attribution & proposed remedy |
| Decision | Candidate ID, independent reviewer where required, disposition, counterevidence considered, resolvable citations, linked finding or gap |
| Result | Scope label, counts by status, exclusions, confirmed findings, outstanding gaps, verdict, execution limits |

The host validates issuer & receipt against its own trusted records. Retain references only, never tokens. Imported observations keep their original run ID alongside the consuming attempt. Source-only observations identify the read snapshot & do not claim execution. Missing required provenance is a gap. A superseded run cannot finalize a newer generation.

**Citations must resolve.** A source citation identifies packet digest, path, side, exact line span & text digest. A tool citation identifies immutable output, record ID & covered inputs. Validate references mechanically. An independent reader must still judge whether the evidence establishes the claim. A valid line number alone proves nothing about causation.

An import must match the subject, relevant inputs, tool identity, policy, configuration, selectors & required evidence kind. Include environment, target, ruleset & advisory database freshness when relevant. Expired, partial, untrusted or mismatched imports cannot satisfy a required check. Preserve existing trusted receipts where authenticity matters. A hash identifies content. It does not establish who ran a tool.

**No implicit execution.** Treat repository code, configuration, plugins & PR text as untrusted data. Never run project scripts to complete a static review. Import compile-dependent results from authorized runs. An unavailable scanner, denied execution, timeout, truncated output, parse error or unexpected empty input leaves affected obligations open. No network fallback. Redact sensitive evidence before model input or publication.

## Reconciliation

Each required obligation ends in exactly one state.

| State | Rule |
|---|---|
| `CHECKED` | Matching evidence addresses the unit. Defects can still exist. |
| `NA` | An explicit applicability rule & evidence show why the unit is outside this check. |
| `GAP` | Proof is missing, partial, conflicting or bound to different inputs. |

Reject duplicate IDs, unknown units, impossible counts & stale evidence. Compare sets of required IDs, not just totals. No result for a required ID means GAP. No applicable checks means UNKNOWN for a requested assurance claim. Optional omissions remain visible. A reviewer cannot mark their own assignment optional.

Every candidate receives one disposition. `CONFIRMED` needs a concrete consequence & verified evidence. `DUPLICATE` links to a canonical confirmed finding. `DISPROVED` cites counterevidence. `UNRESOLVED` creates a gap when a required question remains unanswered. Suppress speculation. An adjudicator's new candidate gets its own ID & independent challenge before promotion.

**P0** means a demonstrated material failure of requested behavior, an applicable contract, safety or data integrity. For PRs it must be introduced or newly exposed by the change. **P1** means a confirmed lesser defect with an actionable remedy. It never blocks. Preferences stay out of the verdict. Uncertain attribution of a possible material regression leaves a required gap.

| Priority | Condition | Result |
|---|---|---|
| 1 | Confirmed material P0 in scope | **BLOCK**. Also show any coverage gaps. |
| 2 | Required gap, invalid evidence for the claim, missing required review or no applicable proof | **UNKNOWN**. Name the exact missing evidence. |
| 3 | All required obligations reconciled, no P0 | **PASS** for the declared scope. Keep actionable P1 findings. |

Only valid, current findings can block. A global identity failure invalidates the entire result. An unrelated gap cannot erase a valid blocker. In sampled mode always display `PASS · SAMPLED`, `BLOCK · SAMPLED` or `UNKNOWN · SAMPLED`. Never project a sampled result to full coverage.

### Example report

Illustrative data only.

> **UNKNOWN · repository static · sampled semantic review**
>
> 12 required units · 10 checked · 1 justified exclusion · 1 gap
>
> **Gap** — Typed Kotlin analysis lacks the classpath for the release variant. Source checks completed.
>
> **P1** — The settings dialog drops its retry message after a failed save. See the attached revision-bound trace.
>
> **Next evidence** — Import the matching typed analysis result. No build or runtime check ran.

## Reviewer allocation

For routine interactive changes, start with one independent reviewer. Full Audit retains every applicable lens, required packet & independent challenge. Add specialist review for material risk such as irreversible migration, cross-component compatibility or data loss. Split large assignments by genuinely distinct questions. Each reviewer receives the same immutable evidence for overlapping scope, their own brief & no peer conclusions. Use a fresh adjudicator for contested or blocking findings. A required reviewer who fails leaves a gap unless reassigned & completed.

The supplied PR prototype has a useful freeze, challenge & verdict sequence. Its `review.py` accepts any truthy gap resolution & permits findings with no candidate IDs. Require evidence references for each closed gap & a complete chain from candidate to decision to finding. Treat a tool-free model's coverage statement as a claim.

For GitHub, keep publication in a separate trusted adapter. Recheck both base & head, omit stale results, deduplicate retries & publish only if authorized. Default to advisory output. Never grant merge authority, send secrets to the reviewer or execute untrusted PR content.

## First migration slice

**Pilot `security.scanner-shellcheck` in read-only comparison mode.** This already calls a scanner. It tests whether a much smaller reader can preserve evidence semantics without changing detection.

**Start with a real negative case.** None of the 28 local `.audit/**/plan.json` files examined on 12 December contained ShellCheck. The local `2026-08-27-goal-final-v4/report.json` identifies itself as schema 4, incomplete. Use this historical run to demonstrate that unsupported or missing evidence stays UNKNOWN. Keep the run local. It cannot establish ShellCheck parity.

The first implementation belongs in Legion’s Go module under `internal/audit/` with a thin `cmd/lg-audit-compare/` entry point. Accept a frozen run directory & one requested provider ID, return one comparison on stdout, leave the source untouched. Use the Go standard library. Existing Python parity utilities provide comparison behavior only. Map [the producer's evidence](https://github.com/Orthic-Labs/legion/blob/40289fd54feef4261ee254fbc9d06fac2c578d36/engine/crates/legion-audit/src/native_providers/security/scanner_tools.rs#L279) from `selectedPaths`, `applicablePaths`, `examinedPaths`, `sourceDigests`, `runs`, `gaps` & both ledgers. Never count the last receipt as proof of every batch.

1. Locate an existing authorized run with shell files, a frozen plan, scanner records & report. If unavailable, record the missing baseline. No parity claim until genuine evidence exists.
2. Derive expected units from the [registry selector](../../src/registry/providers.json#L6914) & frozen inventory. Preserve actual exclusions, per-batch paths, configuration identity, exit status, parser limits & receipt links from [scanner_tools.rs](https://github.com/Orthic-Labs/legion/blob/40289fd54feef4261ee254fbc9d06fac2c578d36/engine/crates/legion-audit/src/native_providers/security/scanner_tools.rs#L201).
3. Read the same evidence once through the proposed importer. If existing output lacks file-level proof, extend the producer's export first. Never infer examined paths from a blank diagnostic list.
4. Compare old & new path sets, findings, locations, unresolved evidence & dispositions side by side. Existing output stays authoritative during comparison. Investigate every disagreement against source.
5. Accept only after observed cases cover clean input, a real diagnostic, missing tool, invalid or truncated output, partial batch, mismatched revision & justified non-applicability. Missing cases remain unverified. No fabricated scanner receipts.
6. Require zero unexplained dropped units, zero false PASS outcomes, zero duplicate executions & a working fallback to the old reader. Disable the new path on any discrepancy.

Next compare `code.kotlin.detekt-source` with `code.kotlin.detekt-typed` to prove that weaker evidence cannot satisfy stronger requirements. Then exercise a semantic review with a disputed finding. Expand the Go reader one proven evidence family at a time.

## Migration order

Each step needs its gate before the next step starts. Keep all development in Legion through step 3. Independent work may run in parallel.

1. **Pilot in Legion.** Run the ShellCheck comparison from the slice above. The temporary active source is Legion's `skill-library/`, the former Membrane skill library. Existing `skills/`, the Rust engine and all tooling stay in Legion. The old reader stays authoritative. Gate is slice steps 5 & 6 passing.
2. **Evidence families, one at a time.** The order is ShellCheck, then `code.kotlin.detekt-source` against `detekt-typed`, then a disputed semantic review. Require parity evidence & a retirement entry for each family before removing its old implementation.
3. **Complete the Go port.** Move the last Rust producer family only after its Go reader holds parity. Every removed skill file, script, hook or command gets its row in the retirement ledger first.
4. **Final move, last.** Only after the whole Go port is complete, move all skill assets to Membrane, including commands, scripts, engine, evals, aliases, packaging, skill hooks & tools. Legion keeps agent roles, cards, authority, SOUL & doctrine. Prana is the host runtime. The shared install stays pinned & the former Pulse skill source stays frozen until this step. Each asset moves with its retirement rows.

## Retirement criteria

Track scanner invocations, review calls, elapsed time, confirmed findings missed, false blockers, false clean results & duplicate work against the same real inputs. Record previous & proposed scopes separately. Lost useful coverage stops retirement. Deliberate reductions are outside this migration.

Before removing code, identify all consumers of CLI flags, JSON, SARIF, reports, stored runs, gate projections & registry aliases. Keep historical reports readable. Record required retirements in [Legion's retirement ledger](../provenance/retirements.md). Remove one family per reversible change after evidence & consumer migration. No numerical deletion target substitutes for equivalent outcomes.
