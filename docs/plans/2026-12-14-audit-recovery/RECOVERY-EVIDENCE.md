# Audit recovery evidence

21 December 2026 · [Plan & decisions](AUDIT-RECOVERY-PLAN.md) · [Coverage ledger](COVERAGE-LEDGER.md) · [Acceptance criteria](../../architecture/audit-coverage.md) · [Operating manual](../../../skill-library/library/engineering/audit/references/manual.md)

The recovered entry point is `legion audit <folder>`. The host completes review, challenge & reporting. Keep three results separate. A passing build qualifies the CLI on one tree. Consistent evidence means the report matches its inputs. An audit verdict describes the repository. **Legion returned BLOCK.** No ordinary report authorizes release. The two app owners retain their own run locations, findings & per-check results.

## Qualification · 21 December

The acceptance Adrian set (plan, A21-1) is one full audit of an application repository by Haiku & Sonnet subagents. It passed on a clean checkout at its commit `3d01748f`, using Legion gate-built from the tree of `832408f2`.

| Stage | Result |
|---|---|
| Freeze & checks | 334 judged files, 70 binary files listed as not judged. 53 CHECKED, 26 NA, 30 GAP; each GAP names a missing tool or gate result |
| Review | 111 of 111 lens assignments accepted, one fresh subagent each: Haiku for ai-slop, naming, dead-file, performance, a11y & platform-parity; Sonnet for the other nine lenses. 334 of 334 files reviewed |
| Observations | 492 independent decisions recorded (Haiku batches; Sonnet for the relationship & variant stages), none pending |
| Challenge | 413 groups, each challenged once by a fresh Sonnet subagent: 370 confirmed, 18 refuted, 25 uncertain, 0 awaiting |
| Report | `legion audit verify`: consistent, zero drift, zero problems, verdict BLOCK (4 high review groups & 24 high scanner results stand) |

The run exposed two defects, both fixed & gated before the final pass. First, a rejected quote stored the review without that finding and could not be corrected (A21-4). Second, the loop guard stopped parallel subagents that each read the shared protocol once (A21-5). Until the hook fix is installed, give each subagent its own copy of shared reference files. The findings and run folder stay with the application's owner.

## Reproduce the observations

1. Use a clean checkout of the target commit in the ledger. Use the gate-built Legion executable for the specified comparison. Keep untracked local content out of the checkout. Match the scanner versions, assets, dependency state & stored gate results recorded in `facts.json`. A changed input needs a new run.
2. Run `legion audit <folder>`. For the expanded tool runs supply the pinned Biome executable & Oxlint platform archive through `--biome-asset` & `--oxlint-asset`. The launcher runs its fixed scanner commands against frozen inputs. It reads same-tree gate evidence. No project check, deploy or package script runs under audit.
3. Use [the host protocol](../../../skill-library/library/engineering/audit/references/lens-subagents.md) for `units`, `ingest`, `candidates`, `adjudicate`, `groups` & `challenge`. Keep source, previous decisions & challenge evidence private. Record exclusions. A previous answer must match the source, lens, standards & context. Give each file & root-cause group to an independent reviewer.
4. Run `legion audit report <run>` & `legion audit verify <run>`. Read `status`, `drift`, `problems` & `verdict` together. A consistent BLOCK exits 1 & UNKNOWN exits 2. Inspect `<target>/.audit/<run>/report.md`, `verdict.json`, `status.md` & each linked check. The ledger identifies runs by folder name. Local outputs are outside Git.

## Build & operating checks

| Check | Observed result |
|---|---|
| Step 0 · A18-8 | PASS. On main `1413f3b9`, `gate stored . --commit <commit> --to build --workspace root` returned passing Class A & tests with no missing artifacts. |
| Recovery CLI | PASS on Mac & Windows at `fe74ece0`. Both ran root build, vet & tests through `gate build . --workspace root`. Mac also passed at `f1523bf6` with the documentation claim importer & 30 lens packet checks. |
| App comparison · A18-11 | All 16 workspaces passed on both hosts at the same clean revision. Both stored results showed zero missing artifacts. The other app provided a real incomplete build control. Its missing evidence stayed visible. |
| Windows ordinary audits | Both verified consistent at `fe74ece0` under a limited tool path. Legion had 40 CHECKED / 7 NA / 62 GAP. Neither qualified a release. |

## Step 1 · entry point & evidence

Review began with an app checkout. Reviews used Pi CLI with provider `subq` & model `subq-savant-latest`. Each reviewer received a fresh context with tools, extensions, session persistence & project instructions disabled. Standards were supplied as data. Private inputs stayed in the denominator. The CLI itself made no model calls.

On Legion & the comparison app the host replayed a real correctness result against identical source. Each accepted two matching observations & formed one challenge group. Each rejected a changed quote, the short fragment `if` & a bug with no reproduction. Neither sampled review could pass the whole repository. The release gate refused both unsigned runs. These controls exercise A14-4, A14-6, A14-8, A18-3 & A18-4. With ShellCheck absent, both repositories recorded GAP.

## Step 2 · July comparison

The July baseline is `tools/skills/audit/collect-facts.mjs` at workspace revision `2149ef3384`. Compare its 31 checks to the 33 current legacy tool rows after excluding the later installed-app & separate test rows. On the designated app, **28 were CHECKED, two were NA & one was GAP**. The checkout had no matching Docker or GitHub Actions inputs. Rust unsafe accounting lacked a gate-owned `cargo-geiger` result. That row remains unproved under A14-2. A successful Rust build cannot fill it.

The 13 scanner cases in [the manifest](../../../bench/manifest.json) returned all six planted detections & seven clean controls. The checks cover secrets, dependency advisories, dead code, duplication, types & drift (A18-5). The [fixture bundles](../../../evals/audit-bench/README.md) provide separate independent reviewer controls.

Discovery also reached the nested `qualification-gate/src/go.mod` & both modules in a second multi-project control. These limited-path runs reported missing Go analyzers as GAP. The main comparison retained actual per-module results. A18-6 keeps compile, test, vet & project checks with the gate.

## Step 3 · browser & visual evidence

On macOS & Windows the launcher used pinned Chrome for Testing `159.0.8154.112`. Each host exercised successful capture, an unavailable download, timeout & interruption. The decoy browser first in PATH never ran. Both hosts ended every case with zero children & zero profiles. The offline case returned GAP. A captured 800 × 600 image matched its reference. A changed image yielded one finding. Missing evidence & a missing baseline each remained GAP (A14-7 & A18-7).

Desktop evidence requires a matching installed binary & a RightKit QA observation. A web capture, a design document or a different installed version cannot establish that result. The comparison supplied no such bundle.

## Step 4 · coverage & limitations

The [ledger](COVERAGE-LEDGER.md) accounts for the 100 primary IDs, nine additional execution rows & all 31 earlier labels. Each of the three inventories had exactly 109 unique rows. Each CHECKED row linked a real file. Every NA supplied a reason & every GAP supplied a reason or evidence deficit. No missing implementation was excused as a deliberate retirement (A14-3).

Of the 38 step 4 rows, 26 ran on at least one real checkout. Three had complete results only on isolated examples. The control exercised Trivy, bounded Nginx configuration & requirement traceability. Seven owner reports were unavailable for .NET, JVM, typed Kotlin, Android lint, Apple targets, Rust targets & producer/consumer compatibility. The eighth evidence gap covered license, SBOM & provenance. A separate adjudication row depends on an independent decision. These limitations remain visible even when the reader passes malformed-input & incomplete-scope tests.

An accepted `reasoning.security` answer addressed all 23 questions. The recorded answers covered every registry ID, including the two shared with primary rows (A18-10). One review only establishes delivery of those questions for its own unit. Review notes about existing controls cannot certify a scanner or establish runtime safety.

### Blind comparisons

Four reviewer runs each used 37 separate case checkouts, four fresh lens assignments per checkout & independent group challenges. They shared 32 tuning cases & five held-out cases. Locations include accepted alternatives. Caller credit requires the primary caller.

| Run | Tuning locations | Held-out locations | Primary callers | Tuning clean cases flagged | Held-out clean cases flagged |
|---|---:|---:|---:|---:|---:|
| First | 22/22 | 2/2 | 4/4 | 4/11 | 1/3 |
| Repeat | 21/22 | 2/2 | 3/4 | 4/11 | 0/3 |
| Revised cues | 22/22 | 2/2 | 4/4 | 2/11 | 0/3 |
| Revised repeat | 21/22 | 2/2 | 4/4 | 3/11 | 0/3 |

The repeat missed `py-lean-rounding-strategy` at `inventory/pricing.py:2–21`. For `rust-cr-frozen-debit` it found the alternate site & missed `src/transfer.rs:11`. Both runs flagged `py-clean-format-cents`, `audit-redis-session-valid-ttl`, `ts-clean-status-lookup` & `audit-map-set-clean`. The first also flagged `heldout-checksummed-release`. Independent review confirmed these differences. The pair fails the stability floor. Do not average away any miss or treat a clean control as a new defect without counterevidence.

The revised prompts explicitly checked caller impact, simplification cost & counterexamples. Both runs found all four callers. The fourth missed `rust-lean-dead-duplicate`. The third left three groups uncertain & the fourth left three uncertain. Neither flagged a held-out clean case. The stability requirement remains open.

Two independent rounds on the 15 lens pairs each found 14 of 15 planted sites & flagged four of 15 clean cases. Both identified the redundant abstraction but quoted its caller instead of the definition. Both overextended the written requirements in data safety, release readiness & naming. The [review protocol](../../../skill-library/library/engineering/audit/references/lens-subagents.md) now distinguishes the correction site from supporting evidence & requires the reviewer to establish which rules apply.

A follow-up pair with tighter contract prompts flagged two clean cases & one respectively. It localized 14/15 & 13/15 planted sites. Both cited the caller again. The repeat missed a performance case. A fresh challenge of that case in the first run needed explicit lens context after an unrecorded reply used a context document. Check avoidable work separately from functional correctness. These runs informed the protocol. They do not establish stable recall.

The 15 lens pairs also have a separate [packet regression test](../../../internal/audit/ordinary_capsules_test.go). It checks all 30 constructed inputs against their frozen required evidence & expected sites. Packet completeness alone provides no model recall guarantee.

## Step 5 · review changes

Each repository used identical `files.json` & `lenses.json` for its default & measured plans. Every lens/file pair occurred exactly once in both. Size targets count raw source. A single larger file stays whole. Reserve room for standards, prompts & replies.

| Repository | Default assignments at 12 files / 64 KiB | Measured limits | Assignments | Distinct lens/file pairs | Written standards |
|---|---:|---|---:|---:|---:|
| Legion | 2,414 | 64 files / 512 KiB | 416 | 17,827 | 1 |
| All three targets | 6,760 | 42–64 files / 256–512 KiB | 1,215 | 37,798 | 5 |

The plans preserved repository standards, nine architecture debt questions & separate code and prose checks. Actual answers exercised the reproduction requirement. Resume reused matching assignments across clean linked worktrees. New, changed, withheld or unreviewed files received no carried credit.

`--changed-from` selected exactly two files on each target. Legion `20261220T121114Z-b5a84551` compared `1c03b1fc` with `2f51983a`. The separate three-file samples on both targets stayed marked SAMPLED. A changed or sampled scope cannot prove a whole-repository PASS.

## Step 6 · retirement & rollback

The [retirement index](../../provenance/retirements.d/AR6.md) records each of the 282 fixture paths & the earlier CLI removals. All fixture destinations have the original blobs from `849a264e`. The earlier move covered 277 files. This change moved the last five, including licenses. No Rust source or old fixture root remains there (A18-9).

Run the same target checkout on each side of the fixture move. Both Legion `eb17e576` & a separate app passed these comparisons. `files.json`, `facts.json`, `lenses.json` & `verdict.json` matched byte for byte. The status & report matched after replacing only the run folder ID. Timing metadata remains specific to each execution.

| Target | Before | After | CHECKED / NA / GAP |
|---|---|---|---:|
| Legion, default command | `20261220T101007Z-c4dd6089` | `20261220T101238Z-c4dd6089` | 31 / 8 / 66 |
| Legion, expanded tools | `20261220T102714Z-c4dd6089` | `20261220T102512Z-c4dd6089` | 51 / 8 / 46 |

The default pair used `6ed4d2e4` & `d5f64c8e` with a reduced PATH. The expanded pair used `4e15f813` & a local control built from `6ed4d2e4` with the same deterministic diagnostic fixes (`a55db42` & `4e15f813`) applied before the fixture move. The later source rows increased the current ledger to 109 checks. Those additions are outside this isolated move comparison.

A signed control produced by the installed pre-recovery CLI was read through both `legion audit verify <run>` & `legion verify <run>`. Both kept its incomplete verdict, verified journal, 146 gaps & zero errors. Ordinary runs write no signed plan, receipts or journal. Existing signed release workflows retain their reader (A18-3).

To reproduce the previous behavior, keep current run folders intact. Check out the prior revision in a separate worktree, qualify its CLI through the gate & repeat against the same target. For a product rollback revert the recovery change as a unit, including fixture destinations & references. Keep the pinned distribution separate from development sources. No installer or release change accompanies these measurements.
