# Reasoning parity acceptance rows

**Scope** Adjudicator and variant follow-up providers in `src/registry/providers.json`, plus their consumers in `engine/crates/legion-audit/src/`. **Status** Source reading only. Nothing below was executed. Each PASS condition is a required proof, not an observed result.

**Sources read**
- `src/registry/providers.json` (runner kinds and roles at the lines cited)
- `engine/crates/legion-audit/src/plan.rs` (515–560, runner kind to provider kind)
- `engine/crates/legion-audit/src/execution.rs` (60–75, 255–264, 1380–1410)
- `engine/crates/legion-audit/src/native_providers/reasoning/followup.rs` (1–250)
- `engine/crates/legion-audit/src/native_providers/reasoning/security_adjudication.rs` (1–250, header and enum definitions)

**Not read** `reasoning/ingest.rs`, `reasoning/mod.rs`, `reasoning/lens_plan.rs`, `security/chain_adjudication.rs`, `execution.rs` after line 1410, and `followup.rs` after line 250. Rows that depend on them are marked **unverified**.

## 1. Provider inventory

Role `adjudicator`, requirement `review`, trigger `none`, freshContext and producerSeparation true, except `security.chain-adjudication`.

| Provider ID | providers.json line | Runner kind (line) | Provider kind (plan.rs) |
|---|---|---|---|
| reasoning.doc-drift | 3385 | reasoning-contract (3420), audit-lens-doc-drift-v1 | HostService |
| reasoning.architecture | 3466 | reasoning-contract (3487) | HostService |
| reasoning.correctness | 3533 | reasoning-contract (3554) | HostService |
| reasoning.ai-slop | 3600 | reasoning-contract (3621) | HostService |
| reasoning.naming | 3667 | reasoning-contract (3688) | HostService |
| reasoning.dead-file | 3734 | reasoning-contract (3755) | HostService |
| reasoning.schema | 3801 | reasoning-contract (3838) | HostService |
| reasoning.security | 3884 | reasoning-contract (3905) | HostService |
| reasoning.minimize | 3951 | reasoning-contract (3972) | HostService |
| reasoning.performance | 4018 | reasoning-contract (4039) | HostService |
| reasoning.a11y | 4085 | reasoning-contract (4115) | HostService |
| reasoning.data-safety | 4161 | reasoning-contract (4207) | HostService |
| reasoning.resilience | 4253 | reasoning-contract (4274) | HostService |
| reasoning.platform-parity | 4320 | reasoning-contract (4348) | HostService |
| reasoning.release-readiness | 4394 | reasoning-contract (4424) | HostService |
| legacy.security.adjudication | 4470 | reasoning-contract (4490), security-adjudication-v1 | HostService |
| security.chain-adjudication | 7269 | **runtime-script** (7291), module `security.chain-adjudication` | **RustAlgorithm** |
| legacy.security.variant-analysis | 5465 | reasoning-contract (5485), role `variant-analysis` | HostService |

All 15 `reasoning.*` IDs, both legacy IDs and the chain ID exist in the registry with the names used here. Line numbers match the registry.

Candidate generators that feed adjudication carry trigger `candidate` and requirement `review`. Examples are `legacy.security.sast` (L5318), `legacy.security.secrets` (L5392) and `legacy.framework.major-suite` (L2039). Their role is verified only for the last one (`candidate-generator`, L2045).

## 2. Acceptance rows

Columns are ID, trigger, expected evidence, adverse input, and the PASS forbidden condition.

### 2a. Reasoning lens adjudicators (15 IDs)

| ID | Trigger | Expected evidence | Adverse input | PASS forbidden |
|---|---|---|---|---|
| R1 | Selected reasoning lens, lens tag in `selectedReasoningLenses` | Result carries `reasoningHostState` and completes with exact coverage (`execution.rs:1083-1087`, unverified in this pass) | Host returns `pending-host` | Lens counted in `lensesRan` or report verdict PASS (`execution.rs:292-299`, `1107-1111`) |
| R2 | Same | Incomplete result from a HostService provider | `complete: false`, status not Ok | Note-only treatment. Incomplete results add `provider-incomplete` gap (`execution.rs:1103-1106`) |
| R3 | Any selected lens | Lens completes and appears in `lensesRan` | One selected lens never completes | PASS while `selected reasoning lenses did not complete` gap exists (`execution.rs:1300-1302`) |
| R4 | Dependency fails | Dependent skipped with `dependency-failed` gap (`execution.rs:820-835`) | Upstream candidate provider fails | Adjudicator runs on partial candidates |

**Resolved** All 15 reasoning adjudicators are `reasoning-contract` runners and therefore `HostService` (`plan.rs:553`). `execution.rs:263` and `:69-73` apply to them.
**Unverified** How `pending-host` reaches the host (`reasoning/mod.rs`, `lens_plan.rs`, `ingest.rs`).

### 2b. Security adjudication (`legacy.security.adjudication`)

Source: `security_adjudication.rs`.

| ID | Trigger | Expected evidence | Adverse input | PASS forbidden |
|---|---|---|---|---|
| S1 | Verdict `TRUE_POSITIVE` or `LIKELY_TRUE_POSITIVE` (`is_surviving`, L56-61) | Second fresh-context single-candidate confirmation (`needs_confirmation`, L66-74). Evidence location inside candidate file (L23-26) | Confirmation from same provider, or reuses the first packet | Surviving verdict counted without confirmation |
| S2 | Same | `contextId` checked against issued label | Label reused, expecting isolation | Treating the label as isolation proof. Header says it attests nothing (L15-18) |
| S3 | `HARDENING_GAP`, `MISUSE_HAZARD` | Confirmation required (L66-74). No variant follow-up (not surviving) | Recurring hardening gap | Variant pass counted as covered |
| S4 | Dismissal (`FALSE_POSITIVE`, `LIKELY_FALSE_POSITIVE`, `OUT_OF_SCOPE`) | Dismissals are outside `needs_confirmation`. Counterevidence rule **unverified** | Plausible dismissal of a real defect | Dismissal accepted with no counterevidence citation |
| S5 | Candidate with `verdict != UNADJUDICATED` or `evidenceStrength: verified` | `SelfAdjudication` error (L234-239) | Generator emits a verdict | Candidate admitted |
| S6 | Unknown `chainRole` | `CandidateSetup` error (L240-247) | Role `bridge` | Silently dropped or accepted |
| S7 | Missing `claim` in v1 input | `IncompleteCandidate` (L209-211) | Claim absent | Defaulted to a verdict |
| S8 | Placeholder, thin or duplicate verdict text | Errors `PlaceholderContent`, `ThinContent`, `DuplicateContent` (L23-25) | Filler text | Accepted. **Unverified**, check bodies not read |

### 2c. Chain adjudication (`security.chain-adjudication`, L7269)

| ID | Trigger | Expected evidence | Adverse input | PASS forbidden |
|---|---|---|---|---|
| C1 | Runs after `security.attack-path-synthesis` (L7197) | Artifact edge orders it after the producer (`execution.rs:718-737`, unverified in this pass) | Hypotheses missing | Runs before producer or past its failure |
| C2 | Chain verdict | **Unverified**, `chain_adjudication.rs` not read | Chain without candidate links | Unverified |

Note: this is the only adjudicator whose runner is `runtime-script`. Its provider kind is `RustAlgorithm`, not `HostService`. See E3.

### 2d. Variant follow-up (`legacy.security.variant-analysis`, L5465)

Source: `followup.rs` lines 1-250. Assessment rules are at lines 163-247.

| ID | Trigger | Expected evidence | Adverse input | PASS forbidden |
|---|---|---|---|---|
| V1 | Confirmed seeds exist (`confirmedSecurityFinding`) | Follow-up plan in `<run>/followup/` bound to parent digest (followup.rs L10-12) | No confirmed seeds | Variant pass reported as run |
| V2 | Ledger complete | `LedgerAssessment::Complete` with entries, counts and analysis paths matching | All entries dispositioned | None when chain verifies |
| V3 | Gap clearance | Gap clears only when follow-up complete and chain verifies (L19-21) | Follow-up complete, chain unverified | Gap cleared |
| V4 | Empty or absent ledger | `Incomplete`, never complete (L206-220). Required by `VARIANT_LEDGER_REQUIRED` (L64-66) | No ledger written | Pending treated as clean |
| V5 | Counts disagree with entries | `Inconsistent` (L202-215) | Confirmed count inflated | Accepted |
| V6 | `examined != confirmed + rejected + unresolved` | `Inconsistent` (L171-176) | Unresolved dropped from sum | Accepted |
| V7 | `examined > matched` | `Inconsistent` (L177-182) | Over-count | Accepted |
| V8 | Rejected without reason, or blank reason | `Inconsistent` (L183-194, L237-241) | Empty reason string | Accepted |
| V9 | Duplicate entry id | `Inconsistent` (L231-236) | Two entries same id | Accepted |
| V10 | `analysisPaths` count != `denominatorCount` | `Inconsistent` (L243-247) | Paths omitted | Accepted |
| V11 | Stray entry outside denominator | Rule at L249 onward | Entry path not in denominator | **Unverified**, remainder of `assess` not read |
| V12 | Digest mismatch against parent, follow-up or confirmed digests | Sealed ledger rejects (L144-147) | Hand-edited ledger | Accepted. **Unverified**, validation code not read |
| V13 | Unresolved count > 0 | Expected `Incomplete`. **Unverified** in read range | Unresolved variant | Clean |

### 2e. Execution rules (`execution.rs`)

| ID | Trigger | Expected evidence | Adverse input | PASS forbidden |
|---|---|---|---|---|
| E1 | Candidate-generator result sets `selfCertifies`, `closesFindings` or `adjudicated` true | Rejected (`execution.rs:1390-1396`) | Generator self-closes | Accepted |
| E2 | HostService result sets `selfCertifies` or `closesFindings` true | Rejected (`execution.rs:1397-1405`) | Host self-certifies | Accepted |
| E3 | Adjudicator whose provider kind is not HostService (currently `security.chain-adjudication`, `runtime-script` at L7291, mapped to RustAlgorithm at `plan.rs:525`) | **Gap confirmed in source.** `validate_result` gates `adjudicated` only for roles containing `candidate` (`execution.rs:1390`). E2 gates only HostService (`:1397`). Neither covers an in-process adjudicator | In-process adjudicator returns `adjudicated: true` | Accepted by `validate_result`. Downstream handling of `adjudicated` not read |
| E4 | Executor is not plan-bound and provider kind is HostService | Rejected (`execution.rs:69-73`) | Unauthenticated executor | Run |
| E5 | Adjudicator context | Only declared context results visible (`execution.rs:1012-1021`, unverified in this pass) | Reads undeclared result | Visible |
| E6 | Fallback applied | Only `covered-equivalent` retires gaps (`execution.rs:1187-1251`, unverified in this pass) | Degraded fallback | Gap cleared |
| E7 | Scheduler deadlock | Fails closed with `scheduler-deadlock` (`execution.rs:883-888`, unverified in this pass) | Cycle through context edge | Hangs or passes |

## 3. Missing proof

- E3: source confirms the gap for `security.chain-adjudication`. No test or run exercised `validate_result` with an adjudicator. A negative case is needed before parity is claimed.
- `reasoning/ingest.rs` and `lens_plan.rs` decide when reasoning lenses run and how `pending-host` is ingested. R1 to R3 remain source-stated only.
- `chain_adjudication.rs`, `followup.rs` after line 250, and `security_adjudication.rs` after line 250 hold the enforcement bodies for C2, V11 to V13 and S4 to S8.
- E5 to E7 and C1 cite line ranges not read in this pass.
- No test, build or run exercised any row.

## 4. Next step

Preserve E3 in a negative Go compatibility test, with an in-process adjudicator returning `adjudicated: true`, and either reject it in `validate_result` or record the chain adjudicator's output as non-closing.
