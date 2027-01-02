# V5 skill-flow consolidation (pre-index)

This amendment records the settled workflow decisions that refine the original locked V5 control-plane design. The base specification hash is `63769fc7515f7b6c346f082f3d1bb75e92b7ff0e71538e4b06bda3f2482c0760`, as referenced by [Delivery](DELIVERY.md). The consolidated owner-review record is frozen at SHA-256 `545d05030ce92e6c47ffb48c0aeddc4bdabc1770fabdb84aada7756eae056e54`. This public summary intentionally excludes private project materials and raw benchmark inputs. Do not infer proof or deployment authority from the decision record.

This is the pre-index scope. Progressive stage indexes, context replacement, new stage-session handoffs and any claimed cost optimization are separate experiments. No substantive method is removed. The later owner decision retires redundant family entries into their canonical methods; installed discovery and rollback remain release qualification.

## Workflow

```mermaid
flowchart TD
    I["Request or goal"] --> A["Architect: approved behavioral contract"]
    I -->|Existing contract or issue backlog| W["Workorder: bounded assignments and frozen acceptance"]
    A --> W
    W <-->|Define and freeze pass/fail| T["Test: canonical executable checks"]
    W -->|Explicit authorization| DL["Delivery: callable operator entry"]
    DL --> S["Arcane: deterministic scheduler"]
    S --> H["Scratch only: verify declared file hashes. HOLD for unsupported tests or execution."]
    W -->|Separately authorized implementation| X["Alchemist or specialist: implementation and PR"]
    X --> G["Integration owner runs frozen checks during delivery via Gate"]
    G --> R["Review: scoped change scrutiny and integration decision"]
    R --> C["Combined candidate and exact Gate evidence"]
    C --> Q["QA: integrated journey, UX, UI and evidence integrity"]
    Q --> D{"Required proof accepted?"}
    D -->|Yes| M["Authorized merge / completion"]
    D -->|No| W
    R -->|Confirmed defect| W
    AU["Audit: broad assessment and historical coverage"] -->|Confirmed gap| W
    DB["Debug: unknown-cause failure"] -->|Proven cause| W
    W -.-> SP["Optional Designer / Writing / specialist"]
    SP -.-> X
```

Small direct authorized tasks and non-code work use proportionate outcome and evidence, not mandatory ceremony.

## Canonical families and boundaries

| Decision | Family | Responsibility and outcome |
|---|---|---|
| LSF-01 | Architect | Clarify actual ambiguity, examine code and prior art, decide technical shape, boundaries and numbered observable behavioral contract. Absorb Grill and Spec; settle design before Workorder. Visual design belongs to Designer. |
| LSF-02 | Workorder | Consume approved contract/backlog; use Blueprint graph where exact and available, otherwise source evidence; bounded independent slices, stable IDs, one permanent implementation owner per file, exact prerequisites, frozen pass/fail acceptance, host/authority/budget. Absorb Plan, Build and Dispatch; invoke Test to freeze acceptance. A worker cannot weaken its own check. Prepare only unless explicitly authorized; scheduling belongs to Arcane. |
| LSF-03 | Debug | Diagnose an actual unknown-cause failure, gather discriminating evidence, and identify bounded correction or architectural escalation. QA and test-and-qualify requests are not Debug merely because a prior failure exists. |
| LSF-04 | Review | Scoped risk-tiered diff or PR assessment of contract fidelity, defects, simplification and integration. Own combined candidate and integration/qualification decision; actual authorized actor merges only after required machine and QA proof. Oracle semantic reading is a separate role. Never use a whole-repo audit in place of a PR review. |
| LSF-05 | QA | Check exact existing test evidence and frozen check integrity/coverage; run only missing, stale, inadequate or invalidated proof. Real integrated user journeys, UX and rendered UI. Absorb Audit Visual; Test owns component tests, new tests, legacy testing and regression, not QA. Use real declared route with isolated profiles & approved read-only product interfaces for real observations, matching Gate artifacts, manifest check, journey execution and verification. A missing route holds only the applicable proof; unit/integration and eligible non-OS work remain independent. No installed/live-profile substitute, fabricated pass, or unauthorized physical effect. |
| LSF-06 | Audit | On-demand read-only whole system/subsystem assessment and historical regression coverage, explicit denominator, findings and gaps. Consume QA receipts where visual/runtime evidence is needed. Specific corrective tests use Test with Workorder freezing acceptance; journey regression belongs to QA. |
| LSF-07 | Writing | Directly invocable prose and editing specialist; appropriate genre/voice and precision, anti-slop, no unrelated text changes or unauthorized publication. |
| LSF-08 | Designer | Directly invocable visual/UI/interaction design specialist, relevant target and approved brief, rendered design evidence and platform-specific guidance. Brand identity remains a specialist; no extra mandatory stage. |
| LSF-09 | Test | Author and run bounded observable checks, assess legacy suites and replay bounded regressions. Workorder calls Test before execution; preserve frozen assertions and exact machine evidence. |
| LSF-10 | Delivery | Explicit operator entry for frozen, authorized scratch Workorders; uses existing Arcane admission and receipts, not Commit or a release. Missing host capability holds the requested effect. |

Test is a directly callable canonical method (new ninth family), invoked by Workorder to define frozen executable checks before delivery; the authorized integration owner runs those checks during implementation via the declared runner. Arcane scratch verifies file hashes only. A Workorder requiring executable checks must HOLD on that route. Test owns new test authoring/execution, legacy suite assessment and regression methods. QA is integrated customer flows, UX and visual UI, not component or test-only authoring. Audit is read-only and consumes Test regression receipts; neither Audit nor QA substitutes for Test. Retire the separate exposed TDD and Regression source skills; their substantive methods live inside Test and the existing historical regression CLI/engine remains. Build, Plan, Dispatch, Tasklist, Grill, Spec and Audit Visual are retired public entries. Legacy names in prompt text resolve to the canonical method only. They expose no public command or execution authority. Their useful procedures are internal references under Workorder, Architect and QA; native CLI commands and historical formats remain. Verify exposed names, method parity & rollback before retiring installed entries. Keep the prior signed release available for rollback. Ten canonical workflow families: the nine library families plus Delivery, a thin user-invoked plugin operator over explicit existing Arcane scratch authority. No new execution route is activated. Preserve all existing execution/tooling constraints; do not alter the release lock during source work.

Arcane is deterministic scheduling and execution-state machinery, not a model role or semantic reviewer. Alchemist is an implementation role; Sage, Oracle, Scout and Council preserve their separate doctrines. Gate owns mechanical proof. Legion owns skills and control-plane source, not Membrane. Restore conditional Membrane tool guides as specified in V5; no skill ownership transfer. Project inputs are durable principles, ranked measurable goals and empirical evidence/decisions, supplied as relevant context rather than three more compulsory public skills.

## Consumer qualification is app-agnostic

Every applicable app must declare its qualification entry point in its repository contract, even when no Legion skill is invoked. A request to qualify existing issues maps testable requirements to the lowest genuinely sufficient proof layer, named checks, supported target and exact evidence; only OS-dependent or actual rendered/wired behavior needs its relevant native journey. Use the existing RightKit runner and manifest, not a parallel runner or an installed/live-profile substitute. Missing isolation or an invalid manifest blocks the dependent journey; unrelated eligible component or Linux checks remain available. The runner decides mechanical pass/fail and retains receipts; explicit closure authority and the full issue contract govern closure.

## Qualification order

The later skill-family boundaries above supersede conflicting names, routing and ownership in V5. They do not relax V5's admission, effect authorization, cancellation, recovery or proof contracts. Qualify each independent obligation at its lowest sufficient layer: document/manifest checks, disposable script fixtures and contract checks can run before a full-product build. Component tests of Go implementation still require its compiled code; a standalone OS fixture proves the underlying mechanism, not that Legion invokes it correctly. Use an existing exact-revision artifact when available, without installing or signing it. Cross-compile portable Go targets on Linux using the named unsigned Gate workspaces; execute only OS-dependent checks on their native targets. The final integrated candidate still requires exact-revision Gate evidence. Signing, notarization, packaging and publishing are separate release operations through the existing release workflow, not prerequisites for disposable qualification.

## Evidence and qualification limits

The historical controlled comparisons are decision evidence, not qualification of these exact PR binaries. Frozen private inputs, model outputs, adjudication and receipts are preserved in the private evidence archive; the public repository records aggregate findings and their provenance instead of disclosing other projects' source or owner information.

| Area | Historical comparison | Scope limit |
|---|---|---|
| Architect | Existing and consolidated methods tied 298/300 across three blind briefs. | No proven installed discovery or performance winner. |
| Workorder | Combined method scored 29/30 on held-out planning requirements against 23/22/21; earlier broad comparison did not establish a unique winner. | Planning quality, not executable graph qualification. |
| TDD | Six approaches passed 24/24 independent repeat checks; prewritten tests vs exact frozen acceptance 9/9 each. | Freeze meaningful checks; no mandate to prewrite every possible test file. |
| Review | Five methods found 5/5 historical targets plus two supported extras. | Small source-only trial, not blanket code-review superiority. |
| QA | Three evidence-admission methods tied 24/27 outcome fields; no false native pass. | Evidence-admission only; actual integrated native journey qualification remains separate. |
| Retained methods | Debug, Audit, Writing and Designer retained as substantive methods. | Later index/context tests are outside this amendment. |

Consolidation report SHA-256: `444c54c3bba3edda2561901afb0b37fedaba749db9c2cdfdace6c28d2f0367b1`.

Observed historical Gate pass at `5c84bd8d` does not qualify the later source changes. [V5 acceptance](../../bench/delivery-v5/ACCEPTANCE.md) specifies disposable verification and limits. The final combined candidate must pass exact Gate qualification, review, host discovery/compatible profile validation and authentic rollback before activation. A real native QA run, installed product, release, or general live Alchemist-to-PR route is not proven by a scratch fixture or source assertion. Scratch/production, evidence/landing and release scopes remain separate.

## PR mapping

- [#307](https://github.com/Orthic-Labs/legion/pull/307) V5 foundations and scratch qualification.
- [#308](https://github.com/Orthic-Labs/legion/pull/308) LSF-01 Architect.
- [#309](https://github.com/Orthic-Labs/legion/pull/309) intermediate Test/QA/refactoring; the final LSF-02/05/06 disposition takes precedence. The later Test decision supersedes the earlier intermediate QA absorption; canonical Test is directly callable.
- [#310](https://github.com/Orthic-Labs/legion/pull/310) final Workorder, QA/Review/Audit and compact profile (eight families at that historical revision); retained Debug, Writing, Designer. Scope checks and rollback must pass together.
- [#304](https://github.com/Orthic-Labs/legion/pull/304) / [#305](https://github.com/Orthic-Labs/legion/pull/305) earlier overlapping Delivery prototypes; preserve useful unique evidence/requirements while retaining stronger V5 evidence and effect guards, not independent competing merges.
