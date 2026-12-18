# Audit lens routing

Read this file before Stage 2 of `/audit` or every iteration of `/audit-fix`.

## Execution boundary

Lenses run as fresh subagents, one per unit of files, launched by the orchestrating chat; results are
accepted only through `legion audit ingest`, which checks every quote against the frozen files. The
steps, brief and result format live in [lens subagents](lens-subagents.md). Audit is the method;
Alchemist owns execution. `legion audit run-reasoning` belongs to the signed route and stops with
`reasoning-host-unavailable` in the Go build; its lifecycle lives in
[reasoning runtime](reasoning-runtime.md).

## Staged execution and model routing

Run deterministic inventory and provider checks first. Deterministic host gathering reads the frozen
snapshot without model calls. If source selection needs semantic assistance, an optional cheap Alchemist
gathering call may plan reads/searches; admit it only within the fixed call and token limits. Do not force
one gather call per author or lens. Semantic authors receive exact RAW source bytes; lenses bundled into
one call must share those exact bytes while keeping independent lens questions, contracts, and result IDs.
Never substitute summaries for source evidence or claim review of unexamined paths. `dead-file` remains a
cheap, single-stage survey.

| Work | Role | Tier |
|---|---|---|
| `ai-slop`, `naming`, `dead-file`, `performance`, `a11y`, `platform-parity` | `alchemist` | `mechanical-cheap` (Haiku / Luna) |
| `architecture`, `security`, `schema`, `correctness`, `minimize`, `doc-drift`, `data-safety`, `resilience`, `release-readiness`, security adjudication | `alchemist-specialist` | `balanced-executor` (Sonnet / Sol) |
| Fresh verification of high and critical findings | `oracle` | `frontier-judgment` |

These are per-call assignments; Oracle is used for independent finding verification, not as the bulk
Audit executor. The orchestrator may separately validate findings with Astra, Fable, or Opus; that
optional check does not route bulk Audit work to frontier models. Model IDs come from
`src/config/model-tiers.json`; no second mapping belongs here. `--model` accepts only canonical
Alchemist execution models, cannot downgrade semantic/security review, and rejects frontier models.
`--reasoning-effort low|medium|high` defaults to `high`. If the native host lacks required model or
effort control, keep the run incomplete; do not inherit a host setting or silently substitute.


The read-only lenses are `doc-drift`, `architecture`, `correctness`, `ai-slop`, `naming`,
`dead-file`, `schema`, `security`, `minimize`, and `performance`, plus conditional `a11y`,
`data-safety`, `resilience`, `platform-parity`, and `release-readiness`. The frozen provider plan
determines eligible lenses. Pattern cards only refine matching existing lenses; see
[pattern cards](pattern-cards.md). They do not add broad domains or bypass scope/applicability.

## Input contract

For each lens, pass the lens question, its redacted `facts.json` slice, the scoped file excerpts it
needs, and the report schema from `SKILL.md`. The native runner redacts secrets in logs. The
security lens receives scanner summaries and safe excerpts, never raw `.env` or key material.

**Excerpt compression:** use skeleton excerpts for `naming` & `dead-file` surveys.
Whole original files up to 4 KiB use RAW excerpts instead, preserving complete small contracts &
implementation bodies. Charge their full redacted size against ordinary packet budgets; larger
files retain skeleton mode regardless of chunk size.
Keep RAW, secret-redacted excerpts for `architecture`, `ai-slop`, `doc-drift`, `security`,
`schema`/contract-drift, `correctness`, `performance`, & `minimize`: semantic review needs
implementation bodies & exact citations. Never skeletonize these lanes (`minimize`/ponytail judges
`yagni`/`delete` — a one-impl trait vs a real DI seam, a wrapper that only delegates vs one that
adds logic — which a skeleton strips out; guessing from a skeleton is exactly the false-positive
trap `references/ponytail-lens.md` forbids).
When Blueprint Phase 2 exists, pass `understanding.json.architecture.coverageGaps` to the
`architecture` lens. Under an explicit best-shape/completeness request, every material
`partial|missing|undetermined` flow must appear in the lens output with its evidence and an
`architect` handoff; absence of a code file is the evidence for a documented-but-missing flow.

## Semantic routing

When explicit specifications or standards are present, preserve two independent contracts:

- Route SPEC fidelity to `correctness`, with only exact requirements, acceptance criteria, public
  contracts, applicable ADR consequences, and scoped implementation evidence. Preserve per-
  requirement `satisfied|partial|wrong|missing|unrequested|unproven` status and exact citations.
- Route STANDARDS to `ai-slop`, with repository-local standards, config/lint policy, documented
  exceptions, and relevant code shape. Its verdict and report stay separate from SPEC. Do not
  substitute generic taste for a missing standard.

Absent spec/standards input is typed `unproven` unless whole-repo non-applicability is explicitly
justified with searched scope and reason. Present but incomplete or inaccessible input is typed
`unproven` with missing evidence. Neither is silently clean, and one axis never closes the other.

## Model selection

The stage and tier routing above is normative. Capability preflight must pass before execution. An
unavailable binary/model or missing safe control leaves reasoning incomplete; see
[reasoning runtime](reasoning-runtime.md).
- `minimize` reads raw bodies and `references/ponytail-lens.md`; a skeleton alone cannot distinguish
  dead abstraction from a real DI, test, or extension seam.
- Semantic lanes read [semantic review](semantic-review.md) for test-quality, design-smell,
  attribution, and change-risk rules; preserve DI seams and framework conventions.

## Glob-routed rubric packs

Beyond the lens cues in [lens-cues.md](lens-cues.md), give each lens the short rubric pack whose glob
matches the files in its scope. A pack adds concrete checks; it never widens the frozen provider
plan, and a pack that matches no scoped file is simply not loaded.

| Glob | Pack | Primary lenses |
|---|---|---|
| `**/*.rs` | [rubrics/rust.md](rubrics/rust.md) | `correctness`, `security`, `resilience`, `performance` |
| `**/*.swift` | [rubrics/swift.md](rubrics/swift.md) | `correctness`, `security`, `resilience`, `platform-parity` |
| `.github/workflows/*.y{,a}ml` | [rubrics/github-workflow.md](rubrics/github-workflow.md) | `security`, `release-readiness` |
| `**/Cargo.toml` | [rubrics/cargo-toml.md](rubrics/cargo-toml.md) | `security`, `release-readiness`, `minimize` |
| `**/*.{ts,tsx,mts,cts}` | [rubrics/typescript.md](rubrics/typescript.md) | `correctness`, `security`, `resilience`, `performance` |
| `**/*.{tsx,jsx}` with `react` in the package manifest | [rubrics/react.md](rubrics/react.md) | `correctness`, `security`, `performance`, `a11y` |
| any source file in a package that depends on `@builder.io/qwik` or `@qwik.dev/core` | [rubrics/qwik.md](rubrics/qwik.md) | `correctness`, `security`, `performance` |

## Finding verification

Every high or critical finding is sent to a fresh `legion:oracle` subagent with only the finding, its
anchor and the source file, never the author's conversation. It must uphold with frozen-source anchors and
a concrete case, contradict with anchored counterevidence, or remain unresolved. Unresolved and
unverified findings are retained; they are not silently withdrawn. This verifier is separate from any
later product-level reproduction.

## Reconciliation

The runtime ingests verified lens output, then recomputes the report. The final report remains
authoritative; incomplete runtime, snapshot, scanner, or verification evidence prevents completion.
