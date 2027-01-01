# Legion — Canonical System Architecture SSOT

**Status:** CANONICAL — permanent root system-architecture source of truth  
**Repository:** `Orthic-Labs/legion`  
**Adopted:** 19 August 2026  
**Supersedes as active architecture authority:** `docs/provenance/LEGION-CANONICAL-SSOT-v2.md`, `docs/architecture.md`, `docs/provenance/canon-map-archived.md` (architecture-authority claims)

**1.0.1 note (4 Dec 2026):** `docs/legion-1.0/ARCHITECTURE.md` governs where it differs from this file. Roles live in `roster/<role>/` (three files each). Where a path below names `legion-hook` or `engine/bins/legion-hook/**`, that is the 0.3.23 Rust hook, whose successor is the Go `legion hook` (`cmd/lg-hook`, `internal/hooks`); the Python `core/hooks/run.py` that followed it was retired on 18 December 2026. Moved paths are mapped in `docs/legion-1.0/MIGRATION.md`. Unified Agent Architecture R5.2 lines are proposals until Adrian rules.

This file is the **one permanent root system-architecture SSOT** for Legion. It owns system
architecture, ownership boundaries, global invariants, orchestration semantics,
capability/authority/effect relationships, canonical-owner delegation, and globally binding
architectural decisions.

It delegates specialist method rather than duplicating it. Where a concern has a specialist
owner, this file states the owner, boundary, invariant, and canonical path — not a second copy of
the method.

## 1. Status, scope, precedence

Locked control-plane V5 governs Arcane Delivery, Workorder, skill experiments and the separation of operational state from history. See [Delivery](legion-1.0/DELIVERY.md) for the implementation boundary, evidence and rollout holds. Legion owns its control-plane methods and coordinator contracts. The product ownership boundary below supersedes historical proposals to transfer the skill library to Membrane or to embed independent engines in the product. It is an architecture boundary, not proof of an installed implementation or permission to enable a new route.

### Current product ownership boundary

Legion remains one independently versioned product, repository, CLI and plugin. Its packaged method library and role doctrine remain in Legion; generated harness projections and compatibility aliases are delivery surfaces, not another owner. The eight canonical skill families remain Architect, Workorder, Debug, Review, QA, Audit, Writing and Designer, as defined by the [skill-flow consolidation](legion-1.0/SKILL-FLOW-CONSOLIDATION.md). Roles and their authority are distinct from methods. [Cognition](plans/2026-12-14-engineering-first/COGNITION-V1-FINAL.md) remains the existing lifecycle/event-oriented design; this ownership amendment adds no hook, lifecycle automation or new agent role.

| Boundary | Responsibility |
|---|---|
| Prana | User-facing composition root. Hosts supported surfaces and pins independently qualified engine artifacts. It is responsible for product integration, supervision of approved services, and downstream synchronization; it does not acquire a second execution or memory authority by hosting them. |
| Legion | Skills, roles, existing hook/Cognition lifecycle, Arcane Route and Delivery contracts, and application-neutral work/evidence methods. Arcane is a deterministic routing/scheduling mechanism, not a model role or skill. |
| CodeRight | Independent coding harness, model/tool execution and session runtime. Uses explicit bounded host authority; a routing or wake event alone grants no new capability. |
| Blueprint | Independent repository graph and evidence source. Workorder may consume its exact revision/generation-bound dependency information when available. The repository graph informs planning; it is not the execution graph, queue, work-order owner or scheduler. Stale, missing or incomplete graph evidence remains explicit. |
| Membrane | Independent context, memory and run-history ingestion. It consumes retained local observations/receipts through the supported history boundary; it does not own Legion skills, automatically admit work, or decide delivery completion. |
| RightKit and Gate | RightKit retains shared foundations and existing plugin/tooling interfaces; Gate owns mechanical qualification and authoritative build results. Product-specific engines evolve independently, not through duplicate copies of engine state. |

Operational work-order/run SQL owns current delivery state and evidence, including leases and settlements. Local telemetry capture and run-history ingestion are separate observational stores. Membrane ingests observations and Prana synchronizes supported downstream history; no history copy, sync event, or telemetry record may advance work, create authority or substitute for the required immutable Gate/qualification evidence. Preserve existing recorders and compatibility contracts until replacement parity is demonstrated.

The R5.2 common proposal (docs/architecture/unified-agent-architecture.md) and its handoff, earlier implementation plan and earlier Cognition proposal remain historical decision evidence; their conflicting skill or graph ownership directions are superseded, not pending actions. Preserve the common pack byte-for-byte as provenance, and use the current ownership boundary plus the final Cognition and skill-flow documents. The ownership amendment does not change the frozen tagged contract schemas or grant authority.

All product effects continue to obey host-owned permissions and explicit approved scope. No install, ordinary prompt, message, hook, graph refresh or history import activates delivery. The supported rollout and evidence boundaries remain in [Delivery](legion-1.0/DELIVERY.md); independent engine hosting or source-ownership changes do not change release authority or enable unqualified routes.

**Scope.** Legion-wide system architecture, orchestration, capability/authority boundaries,
execution substrate, deterministic effect enforcement, adversarial challenge, independent
completion assurance, routing/discovery architecture, progressive context loading, and canonical
ownership.

**Precedence.**

```text
this root SSOT
    >
AGENTS.md (live operational constitution, constrained by this SSOT)
    >
roster/<role>/ (agent.yaml and SOUL.md for identity and authority; DOCTRINE.md for delegated method)
    >
skills/<id>/SKILL.md (packaged capability/entrypoint semantics)
    >
generated projections (never semantic owners)
```

When a specialist file conflicts with this document about ownership, authority, orchestration,
effect semantics, or another subject governed here, this document wins. Inside a delegated
specialist method, that specialist's canonical owner wins unless it violates a global invariant
defined here.

**Provenance.** `docs/provenance/migrations/LEGION-SEMANTIC-DECISIONS-v1.1.md`,
`docs/provenance/migrations/LEGION-PHASE-B-v1.0.md`, and
`docs/provenance/LEGION-CANONICAL-SSOT-v2.md` are migration provenance, not co-equal architecture
authorities. They must not remain active normative loading paths.

## 2. Legion system model

```text
USER INTENT
    ↓
LEGION — always-on orchestrator
    ↓
WORK GRAPH — work units: capabilities, operations, effects, dependencies,
             authority only where required
    ↓
CAPABILITIES (domain / workflow / context) and ENTRYPOINTS
    ↓
TOOLS / ENGINES / HOST CAPABILITIES
    ↓
ARCANE — cognitive control plane
    ↓
GUARD — deterministic effect enforcement
    ↓
ORACLE COMPLETION VALIDATION — when requested or justified by concrete outcome/safety risk
    ↓
DELIVERY

COUNCIL — optional bounded adversarial challenge beside the work graph
```

Primary rules:

1. **Legion is the only always-on orchestrator.** All other components — Sage, Alchemist,
   Oracle, Sentry, Council, Audit, Architect, Debugger, Arcane, capabilities — are selected/attached
   concerns, not peer orchestrators.
2. **Capabilities describe expertise and method; roles do not contain skills.**
3. **Capabilities own routine domain judgment. Sage is design,
   reassessment, and adjudication authority when a material choice exceeds routine capability judgment.**
4. **Authority is attached to the work that requires it, not statically to a domain, capability,
   operation, or effect.**
5. **Effects are explicit, and deterministic effect enforcement belongs to the Guard.**
6. **Evaluation methodology is not independent assurance.**
7. **Complexity carries the burden of proof.**
8. **Oracle reviews work Legion did not produce.** Use Oracle for any independent review or verification of others' work; never its own fix. Routine replies & read-only answers need no Oracle.

## 3. Canonical ownership model

| Semantic concern | Permanent canonical owner | Derived / consumer only |
|---|---|---|
| System architecture and ownership boundaries | `docs/LEGION-CANONICAL-SSOT.md` | all architecture summaries/maps |
| Live Legion constitution | `AGENTS.md` | `docs/agent-rules.md` (the same package-rules text; the repository carries no `CLAUDE.md`), harness context projections |
| Historical capability inventory (frozen 2026-09-02, not authoritative) | `docs/provenance/canon/**`, `docs/provenance/pending/**` | none; current ownership is this table |
| Legion routing/orchestration reference | `roster/legion/DOCTRINE.md` | generated summaries |
| Sage identity / authority / tier | `roster/sage/` | `roster/sage/`, doctrine method |
| Alchemist identity / authority / tier | `roster/alchemist/` (+ variant `roster/alchemist-specialist/`) | `roster/alchemist/` (mechanical-cheap), `roster/alchemist-specialist/` (balanced-executor), doctrine method |
| Oracle identity / authority / tier | `roster/oracle/` | `roster/oracle/`, doctrine method |
| Sentry coordination identity / tier | `roster/sentry/` | `roster/sentry/`, doctrine method |
| Sage / Alchemist / Oracle role architecture | `docs/provenance/pre-1.0/architecture/{sage,alchemist,oracle}.md` | role-specific architecture summaries |
| Sentry coordination architecture | `docs/provenance/pre-1.0/architecture/sentry.md` | role-specific architecture summary |
| Council challenge standing | `roster/council/DOCTRINE.md` | `roster/council/`, entrypoint |
| Architecture craft | `library/engineering/architect/SKILL.md` + its `references/` (0.3.23: `skills/architect/doctrine/architecture/**`, archived in `docs/provenance/pre-1.0/architect-doctrine-archived/`) | old Sage Architect bundle |
| Diagnosis craft | `library/engineering/debug/SKILL.md` (0.3.23: `skills/debugger/SKILL.md`, now the alias stub) | old Sage Diagnose bundle |
| Audit method | `library/engineering/audit/**` (0.3.23: `skills/audit/**`) | Oracle may consume evidence |
| Audit Fix workflow | `skills/audit-fix/**` | no authority owner implied |
| Rendered-state visual evaluation | `skills/audit-visual/**` | Oracle may consume evidence |
| Functional/browser/runtime QA | `skills/qa/**` | Oracle may consume evidence |
| Qualitative design craft | `skills/designer/**` | Audit Visual may provide evidence |
| Hash-bound handoff transcript normalization, continuity & receipts | `engine/crates/legion-handoff` + `skills/handoff/**` | installed native CLI; no external Membrane runtime |
| Capability/entrypoint semantics | `skills/<id>/SKILL.md` | catalogs/manifests/projections |
| Host capability availability | `src/registry/capabilities.json` | SKILL `hostRequirements` |
| Public distribution and client integration | `docs/provenance/pre-1.0/architecture/LEGION-DISTRIBUTION-AND-CLIENT-INTEGRATION.md` | release policy, bootstrap, host adapters |
| Explicit aliases | `src/config/capability-aliases.json` | resolver/projections |
| Semantic effect vocabulary | this root SSOT | SKILL declarations |
| Cognitive control plane and response policy | `roster/arcane/DOCTRINE.md` | host delivery surfaces |
| Stop decision (may Claude stop) | `roster/guard/DOCTRINE.md` (seed: `engine/bins/legion-hook/**`) | receipts/projections |
| Executable work-unit materialization | Legion + producing capability | contract runtime |
| Independent Completion Validation | Oracle (`roster/oracle/` + `roster/oracle/DOCTRINE.md`) | Audit/QA evidence may be inputs |

No row has two independent semantic owners.

The two meanings of "capability" are permanently disambiguated:

```text
DOMAIN CAPABILITY
expertise / method / packaged procedure, owned by skills/<id>/SKILL.md
examples: architect, audit, research, designer, seo

HOST CAPABILITY
externally supplied execution or tool facility the package does not contain,
declared in src/registry/capabilities.json
examples: blueprint-graph, web-search
```

Unqualified "capability" in this document means **domain capability**. Host capabilities are
always named as such.

## 4. Work units and work graphs

Legion decomposes non-trivial work into a work graph of work units. A work unit expresses:

```text
capabilities
operations
effects
dependencies
authority state only where required
bounds/checkpoints only where required
```

Work is modeled by what must happen, not by which role name matched first.

```yaml
id: competitor-evidence
capabilities: [research]
operations: [analyze]
effects: [source-read]
depends_on: []
authority: auto
```

`authority: auto` means the capability proceeds under its normal mandate unless global policy or
discovered evidence requires escalation. There is **no mandatory global**
`capability → authority → execution` pipeline. The work graph may discover a new authority need
later (for example, Debugger evidence reveals two materially different valid semantics →
Debugger + Sage).

**Invariant:** capability identity never statically determines authority. Authority is attached
independently to the work that requires it and may change when evidence changes.

Simple requests may execute directly without durable work-unit artifacts.

## 5. Capabilities and entrypoints

Canonical owner of capability/entrypoint semantics: `skills/<id>/SKILL.md`.

Minimal semantic taxonomy:

```text
kind: capability | entrypoint

when kind: capability
  capabilityClass: domain | workflow | context

discoverability: public | explicit | internal
```

Meaning:

```text
capability/domain    → specialist expertise/method
capability/workflow  → reusable user-facing procedure/stateful workflow
capability/context   → reusable contextual input/provider
entrypoint           → explicit compatibility or orchestration invocation surface,
                       not peer semantic expertise
```

Do not add a larger ontology. Domains (`engineering | research | commercial | editorial |
design | null`) are optional grouping metadata only — never a routing hierarchy.

Capabilities own routine domain judgment: Architect decides routine architecture trade-offs;
Debugger evaluates routine root-cause hypotheses; Designer decides routine design hierarchy and
craft; Research selects routine evidence methods; Marketing makes routine marketing strategy
decisions; Audit adjudicates findings inside its method. Judgment alone is not an authority
trigger.

Entrypoint targets are semantically explicit:

```text
/alchemist → authority:alchemist
/council   → challenge:council
/commit    → workflow:commit
```

Only `kind: entrypoint` may carry a `target` field. No ordinary capability has a static
authority owner.

## 6. Authority model

Authority attaches to work, not to a domain tree or skill parent. The authority identities and
their detailed mandate, boundary, inputs, outputs, and interactions are delegated to
`docs/provenance/pre-1.0/architecture/{sage,alchemist,oracle}.md`; this SSOT retains their cross-role relationships.
Sentry is a mechanical coordinator without semantic or effect authority; its method is delegated
to `roster/sentry/DOCTRINE.md`.

| Authority | Cross-role responsibility |
|---|---|
| Sage | cross-cutting design, reassessment, and adjudication of material unresolved meaning; never a routine domain owner or product-state executor |
| Alchemist | controlled bounded transformation of settled meaning; never an independent semantic decision-maker |
| Oracle | independent, read-only Completion Validation; never an implementer or self-certifier |
| Sentry | mechanical checkpoint evidence collection and transport; never semantic judge, scope owner, implementer, or certifier |

Sage does not own architecture, debugging, research, design, marketing, SEO, ordinary strategy,
or contract compilation as a discipline. "Engineering decision authority", "Sage Architect",
"Sage Diagnose", and "Execution Compile" as Sage routes are retired.

Executable-contract authorship is orchestration, not Sage authority: the producing capability
settles routine meaning, Legion materializes the executable work unit/contract, and Sage
participates only when an item remains genuinely OPEN and requires adjudication.
Alchemist applies settled bounded work; Oracle independently validates the delivered result.

Council is not an authority. It is optional, bounded, advisory, read-only, policy/user-triggered,
not the default reviewer, and without disposition/effect authority. It does not join the
authority roster.

## 7. Operations and effects

Operations, effects, and authority are independent axes:

```text
operations → what the work is doing
effects    → what state interaction occurs
authority  → exceptional responsibility/permission attached to this work
```

Canonical operation vocabulary (only values with actual runtime consumers are kept):

```text
route | analyze | diagnose | decide | produce | evaluate | execute
```

Canonical semantic effect-class vocabulary:

```text
source-read
artifact-write
repository-write
process-exec
network-request
```

Mapping from the semantic classes (declared in SKILL `effects:`) to the runtime
`legion-contracts::EffectClass` values. The enum is the
runtime authority; this table only prevents the two vocabularies from drifting apart:

| Semantic class | Runtime `EffectClass` |
|---|---|
| `source-read` | none (non-effect observation) |
| `artifact-write` | `FILE_WRITE`, `FILE_MOVE` |
| `repository-write` | `FILE_WRITE`, `FILE_DELETE`, `FILE_MOVE`, `VCS_COMMIT`, `VCS_PUSH` |
| `process-exec` | `COMMAND_EXEC`, `PROCESS_SPAWN`, `DEPENDENCY_INSTALL`, `CREDENTIAL_ACCESS` |
| `network-request` | `NETWORK_EGRESS`, `PUBLISH`, `EXTERNAL_SIDE_EFFECT` |

Never infer:

```text
diagnose → Sage
execute → Alchemist
effect X → capability Y
```

Never infer effect safety from a mode label. Effects are declared explicitly; tool permissions
are enforced by the host's own settings, not by Legion.

## 8. Cognitive control and deterministic effect-enforcement boundary

```text
Legion  = orchestration control
Arcane  = cognitive control plane
Guard   = the Stop decision
```

Arcane owns cognitive processing shape and response policy, including Brief/Minimize,
ending-shape discipline, and Bounded Falsification; its detailed method is delegated to
`roster/arcane/DOCTRINE.md`. The Guard owns the Stop decision (whether Claude may stop, and when a
model audit is required), the evidence ledger it reads, and enforcement health; its detailed
method is delegated to `roster/guard/DOCTRINE.md`.

Cross-boundary invariants:

- Arcane does not decide Stop or keep Guard receipts. Its cognitive route is
  ephemeral. The `legion-arcane` crate name is historical: it holds contract-lifecycle, budget, and
  receipt-store runtime used by governed work, and none of that is an effect-decision receipt.
  Receipt kinds stay distinct: contract/runtime receipts, handoff
  receipts, and the Oracle completion-validation receipt.
- Oracle is not a stop gate (principle 8). The one place a typed `verificationRequirement` may demand an
  Oracle receipt at Stop is a requirement set by a route or completion producer for a concrete
  outcome or safety risk; absent such a requirement, Stop never demands Oracle.
- Brief/Minimize and `BUDGET_STOP` are Arcane policy delivered through Guard's Stop surface. No
  separate enforcer process is part of the package.
- The Guard may deliver Arcane-owned cognitive policy through a host lifecycle surface such as
  the Stop event, but it never becomes the owner or enforcer of that cognitive policy.
- Owner decision (3 November 2026, repeated 18 and 22 December 2026; L6 in `orthic/OWNER-DECISIONS.md`): the host's
  own settings own permissions. No later document overrides this; the 1.0.1 rebuild did so by mistake.
- The Guard decides only Stop, not tool calls or semantic capability labels. The exceptions are edits to Legion's own
  state, frozen files, weakened tests and a worker's scope (L9), and writes while the gate runs in a folder (OD-20). Enforcement failures fail
  closed; mandatory authorization/security gates may never silently no-op; blocking surfaces are
  minimal and effect-scoped; gates must be earnable.

## 9. Routing and discoverability

Natural-language routing is semantic over the flat compact catalog:

1. Legion interprets intent;
2. classifies against the compact complete semantic catalog;
3. selects zero, one, or many capabilities;
4. derives operations/effects/dependencies;
5. attaches authority only if required.

Slash aliases and deterministic explicit commands remain deterministic. Natural-language semantic
classification is performed by the always-on Legion orchestration model from the compact catalog
in context — not by a regex table, stop-word scorer, BM25, embeddings, vector lookup, graph
router, local classifier model, or a second JavaScript classifier service. The deterministic
runtime only validates/loads selected capability IDs and resolves explicit aliases.

At the current ~20–30 semantic entries, no retrieval infrastructure (RAG, embeddings, vector
search, graph routing, RDF/JSON-LD, hierarchical retrieval) is added. Add retrieval only after
measured discovery failure. Blueprint graph infrastructure remains unrelated to capability routing.

Explicit-only entrypoints (`alchemist`, `council`, `commit`) are excluded
from automatic natural-language capability selection; explicit user intent resolves them.

Dispatch is a public workflow capability: natural-language delegation intent selects it
semantically, while `/dispatch` remains a deterministic explicit invocation of the same capability.

Domains never decide routing. Generated registries (`skill-library/library/manifest.json` and the
release's `registry/index.json`, which `internal/xtask/assemble_catalog.go` builds from the skills)
are projections only: fix source, regenerate projection; never hand-edit projection semantics.

## 10. Context loading

Always-on Legion context contains only what is needed for: constitution, compact semantic catalog,
global invariants, routing. Then load progressively:

```text
catalog
→ selected SKILL.md
→ required specialist references/tools
```

The root SSOT is authoritative without being injected wholesale into every turn. Semantic
correctness does not require prompt bloat.

## 11. Evaluation, challenge, assurance, and review ownership

Review ownership is concern-specific. There is no generic Review authority.

```text
capability self-verification → method-local correctness
Audit                        → systematic evaluation methodology
Council                      → adversarial challenge
Oracle                       → independent assurance
Arcane                       → cognitive processing shape and response policy
Guard                        → deterministic effect enforcement
Legion                       → integration and delivery ownership
```

Ownership boundaries:

- **Audit** (`skills/audit/**`) owns scope freeze, audit planning, provider/check selection,
  evidence collection, coverage accounting, candidate generation, methodological adjudication,
  finding classification, deduplication, typed degradation, reports/SARIF, rerun/reproducibility,
  evidence loci, and completeness accounting. Methodological independence ("a generator cannot
  close its own finding") is an Audit method invariant, not Oracle authority.
- **Audit Fix** (`skills/audit-fix/**`) is a workflow capability attached to a frozen Audit
  result: bounded remediation of admitted findings, preservation of the frozen Audit plan,
  same-plan rerun, remediation lifecycle. It is not Oracle; it is not Alchemist merely because it
  writes; actual effects remain under host permissions.
- **Audit Visual** (`skills/audit-visual/**`) owns rendered-state enumeration, screenshots/
  baselines/regression evidence, visual-state coverage, clipping/overlap/missing-state findings,
  deterministic visual evaluation.
- **Designer** (`skills/designer/**`) owns qualitative design craft: hierarchy/composition/
  typography/interaction, design direction, remediation craft.
- **QA** (`skills/qa/**`) owns functional/behavioral QA, deterministic browser/runtime checks,
  mocks, contract tests, viewport capture as QA evidence.
- **Oracle** (`roster/oracle/DOCTRINE.md` delegated from `roster/oracle/`) owns independent
  assurance and Completion Validation; it may consume Audit/QA/Audit Visual evidence but does not
  own their methods.
- **Council** (`roster/council/DOCTRINE.md`) owns bounded adversarial challenge, advisory only.
- **Arcane** (`roster/arcane/DOCTRINE.md`) owns the cognitive processing shape and response policy.
- **Guard** (`roster/guard/DOCTRINE.md`; seed `engine/bins/legion-hook/**`) owns the Stop decision.

Shared capture machinery (screenshots/browser engines) is an internal primitive, not a semantic
owner.

## 12. Ambient vs governed execution

Legion dispatches independent ready work per repository or bounded change within real host
capacity, budgets, ownership, & safety limits. At each lead turn, compare ready open issues with
active assignments & fill missing assignments; broad serial lanes must not hide ready changes.
Dependencies come from consumed outputs, shared write ownership, or required effect order.
Assistant-authored step order never adds an authorization gate. Preconditions, failed checks,
broker queues, & policy gates block only affected operations & their actual dependents; unrelated
authorized work continues. Coding proceeds while admitted builds queue or run. Integration,
HEAD/index changes, receipts, & delivery retain one owner per repository; required verification
still precedes claims for its exact artifact.

Ordinary explicit, reversible, in-scope effects may execute directly under Legion/capability
control when Guard policy permits them (ambient execution). Alchemist is used only where policy,
locking, explicit contracting, or risk requires it. `execute` does not imply Alchemist.

Controlled/contracted execution requires the appropriate executable contract; ordinary permitted
ambient work does not acquire contract ceremony solely because it mutates or delegates. Ordinary
delegation uses a self-contained inline assignment with fresh context, owned paths, current
constraints & expected result. Typed terminals,
numeric budgets, same-failure stop, checkpoints, and resumability are execution substrate used
where justified: locked/governed work, contracted work, expensive/retry-prone
work, resumable long-running work. Ambient routine work does not require the full ceremony.

## 13. Host/runtime and projection boundary

Canonical semantics are host-neutral; harnesses are not. Host adapters are renderers, not second
semantic owners: they translate the canonical projection into a harness's native format and never
hand-author capability or role content.

```text
CANONICAL (host-neutral)
library/<domain>/<name>/SKILL.md, skills/<id>/SKILL.md, roster/<role>/{agent.yaml, SOUL.md, DOCTRINE.md},
src/registry/capabilities.json, `roster/arcane/DOCTRINE.md`, `roster/guard/DOCTRINE.md`,
`engine/bins/legion-hook/**` (0.3.23; 1.0.1 successor `core/hooks/run.py`, retired on 18 December 2026; now `internal/hooks`)

    ↓ projection (generated, one direction only)

HOST-SPECIFIC
.claude/**, .codex/**, .gemini/**, AGENTS.md, plugin packages
```

Canonical semantic ownership defined by this SSOT remains authoritative. Target product topology
and native runtime lifecycle are described in the native Rust runtime architecture.
Public distribution, activation transactions, Agent Plugins packaging, and exact client boundaries
are owned by `docs/provenance/pre-1.0/architecture/LEGION-DISTRIBUTION-AND-CLIENT-INTEGRATION.md`. Thin target adapters preserve
collision-safe/reversible installation, truthful fidelity, legacy-writer quarantine, and
conformance/safety guarantees without preserving descriptor-driven semantic hosting. Legacy
`.claude`, `.codex`, `.gemini`, and equivalent projections are migration/compatibility surfaces
only and have no target-runtime semantic authority.

Host projection may be deliberately lossy for compatibility: source `kind=capability` +
`discoverability=public` projects as a public projectable capability row (using the legacy
compatibility `kind` the host consumer requires); source `kind=entrypoint` does not project as
public host skill membership. That compatibility projection is not read back as canonical
taxonomy.

### 13.1 Installed product versus development execution

Legion has two explicit execution origins:

```text
installed   → production harness/PATH/hooks/MCP/client activation bind only to
              %LOCALAPPDATA%\Orthic Labs\Legion\current\bin\legion.exe
development → explicit repository commands with isolated development state
              roots, ports, process identity, and client overrides
```

Production bindings to repository, `dist`, `target`, or `node_modules` executables are
prohibited. Default development commands must not mutate global harness configuration, PATH,
startup registration, the stable `current` target, or installed state; tests use temporary roots.
Bootstrap is the sole authority that stages immutable versions, journals integrations, switches
the stable `current` target, and activates clients. Setup/status must report
`origin=installed|development`, executable, install root, and generation. Production status fails
closed whenever any binding escapes the stable `current` executable. Private workspace content is
excluded from installed releases, client projections, and production bindings.

Client activation is structural & offline. Client authentication, model invocation, & live MCP
qualification never gate setup repair or setup status completeness. `legion setup qualify` refreshes
that separate health evidence; status reports `qualified`, `partial`, `not_run`, or `stale` without
conflating it with installed projection state.

### 13.2 Public CI & protected release boundary

Public `Orthic-Labs/legion` GitHub Actions owns compile, test, candidate/package qualification, package smoke, SBOM,
provenance, candidate production, Windows Azure OIDC signing, & macOS Developer ID
signing/notarization from protected environment secrets. Package smoke stages each supplied candidate
into an isolated product-root `current` tree before exercising installed-boundary runtime resolution on
its target OS. CI cannot publish release payloads.

Protected local release hosts consume exact candidate & evidence digests. They own post-sign
installed-artifact qualification, release sealing, manifest-catalog signing, & upload to immutable
GitHub Releases & approved bootstrap publication; they do not rebuild candidates. Private repositories run same RightKit pipeline locally with zero
GitHub Actions; public & private differ only by runner, authentication, & spend boundary. Release trust
binds `release-manifest.json` to `release-manifest.cat`, a Windows Authenticode catalog. An unsigned CI
candidate is not a published release.

### 13.3 RightKit is optional for Legion

Decision, Adrian, 2026-11-26T06:28:08Z, typed in the Legion lead chat: "Legion can use a few Rk
packages and crates but no mandatory and doesn’t have to." Earlier the same day: "I had said that
legion doesn’t belong in rightkit, since it’s different."

Legion is a tool, not one of the Right apps. It follows that:

- Legion may depend on a RightKit package or crate where that serves Legion. No RightKit package,
  crate, or capability owner is mandatory for Legion.
- RightKit's mandatory set, its dependency ownership allowlist, and its per-app exception records
  do not bind Legion. A RightKit check that judges Legion against them may advise; it never
  blocks a Legion build, package, or release.
- Legion's own rules and limits live in Legion (`legion-dev` checks, hooks, skills, this file).
  None is recorded in a RightKit rule file.
- Legion still builds, signs, and releases through the RightKit gate and the RustRight broker
  (§13.2). That is the build route, not a dependency obligation.

## 14. Model policy

Model policy is tiered; concrete models are host configuration. Canonical architecture, role
identity, and generic capability doctrine use abstract model classes/tiers where model strength
matters; the role-specific policy is delegated to `docs/provenance/pre-1.0/architecture/{sage,alchemist,oracle,sentry}.md`.

Concrete provider/model IDs belong to host/runtime configuration.

## 15. Complexity / simplicity / retirement rules

Global order of preference:

```text
remove
→ reuse
→ inherit
→ adapt
→ add
```

Any new boundary/mechanism must pass: real driver; reuse test; one-fewer-moving-part test;
retirement test. No replacement is complete while its superseded mechanism remains an active
peer. Useful method is re-homed before its old owner is retired; retirement is never
delete-first. Historical documents may remain archived as provenance.

Capability federation: adding a capability should normally be additive
(`new capability package + canonical metadata + generated projections/evals`). The orchestration
kernel does not special-case capability identities unless a generic seam demonstrably fails;
identity-based switches are a smell and require justification.

## 16. Compatibility surfaces

Compatibility preserves interface, not ontology. A compatibility alias may preserve a slash
command, external invocation path, legacy packet/schema reader, or migration surface — it may not
preserve incorrect semantic ownership. Compatibility shims are not capabilities merely because
they have a SKILL package. Explicit shims may remain until consumers disappear.

Deterministic slash aliases may invoke internal concerns without changing ownership.

## 17. Revisit triggers and architecture-change policy

Architecture changes to this SSOT require a real driver and must pass the complexity tests in
§15. No change may silently create a second owner for a concept owned here. A bare
`G<number>` has no surviving normative authority; surviving rule meanings are owned prose under
their subject's canonical owner. Historical/external plan references are provenance only unless
this SSOT explicitly delegates authority to them.

This migration is an execution manifest, not an invitation to optimize Legion. If implementation
reveals a better architecture, it is recorded separately and the frozen migration is finished
first.

## 18. Delegated canonical owners

```text
Legion operational constitution    → AGENTS.md
Historical capability inventory     → docs/provenance/canon/** (frozen, not authoritative)
Legion routing reference           → roster/legion/DOCTRINE.md
Role identity/authority/tier       → roster/{sage,alchemist,oracle,sentry}/agent.yaml and SOUL.md
Role architecture                  → docs/legion-1.0/ARCHITECTURE.md section 5 (0.3.23: docs/provenance/pre-1.0/architecture/{sage,alchemist,oracle,sentry}.md)
Role method                        → roster/{sage,alchemist,oracle,sentry}/DOCTRINE.md
Council challenge seat             → roster/council/DOCTRINE.md
Architecture craft                 → library/engineering/architect/SKILL.md + its references/
Diagnosis craft                    → library/engineering/debug/SKILL.md + library/engineering/debug/references/method.md
Audit method                       → skills/audit/**
Audit Fix workflow                 → skills/audit-fix/**
Rendered-state visual evaluation   → skills/audit-visual/**
Functional/browser/runtime QA      → skills/qa/**
Design craft                       → skills/designer/**
Capability/entrypoint semantics    → skills/<id>/SKILL.md
Host capabilities / ref classes    → src/registry/capabilities.json
Explicit aliases                   → src/config/capability-aliases.json
Cognitive control plane             → roster/arcane/DOCTRINE.md
Stop decision                      → roster/guard/DOCTRINE.md + engine/bins/legion-hook/**
Executable work-unit materialization → Legion orchestration + producing capability
Independent Completion Validation  → Oracle (roster + roster/oracle/DOCTRINE.md)
```
