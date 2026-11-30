---
name: architect
description: "Use before building something whose shape is not settled: a new feature, service, module or integration; splitting, merging, restructuring or refactoring code across module boundaries, including an implementation plan for such a refactor; choosing a technology, library, model or data store; a migration; or when asked whether the current design is right, how to structure X, or for an ADR or design doc. Produces a recommendation with alternatives and trade-offs, and a written design reviewed by fresh readers. Not for fixing a failure (debugger) or reviewing finished code (audit)."
kind: capability
capabilityClass: domain
discoverability: public
domain: engineering
operations:
  - analyze
  - decide
  - produce
effects:
  - source-read
  - artifact-write
hostRequirements: []
---

# Architect

`/architect` is the engineering architecture capability. Architect owns software/system
architecture craft and routine architecture judgment; it does not route through Sage for routine
decisions. Sage attaches only when a material unresolved decision cannot safely close under
Architect's routine mandate.

## Core method (mandatory; detail in `doctrine/architecture/**`)

1. **Is it architecture?** Only when the decision affects quality, ownership, data authority, trust,
   failure or deployment, a durable contract, broad impact, or is hard to reverse. Otherwise answer
   directly (D0) with no record. Cross-boundary, migration, platform, system-wide or "best shape" work is
   D2; other significant work is D1. Safety, security, privacy, irreversible data or destructive
   migration needs critical rigor. State the result (depth, objective, rigor) before answering.
2. **Frame:** the problem in one paragraph, who is affected, what must stay true (invariants), and what
   is out of scope. Read current reality first (Blueprint or the code); never design from memory.
3. **Shared platform and prior art** (the two sections below) before any candidate.
4. **Drivers:** the two to five quality attributes that decide this (latency, cost, reliability,
   security, simplicity, change speed), each as a concrete scenario with a number where one exists.
5. **Candidates:** at least two real options plus "do nothing or the smallest change". For each: how it
   meets each driver, what it costs, what it makes hard later, how it fails.
6. **Choose and minimize:** pick against the drivers, then cut every part the drivers do not need.
   Load `doctrine/architecture/methods/add.md` when the choice reshapes modules or interfaces.
7. **Write it down** (D1/D2): a design doc or ADR with context, drivers, options, decision,
   consequences, and the first verifiable step.
8. **Fresh-reader review** (D1/D2): hand the written doc to `egm-review` (Elephant-Goldfish: zoom-out,
   comprehension, critique, readiness by fresh subagents) when the EGM plugin is installed; otherwise
   one fresh `legion:oracle` reader with only the document. Fix what it finds before recommending.
   For a vague idea that is not yet a design, start with `egm-brainstorm`.

Load the current workflow phase in `doctrine/architecture/workflow/` only when a step needs more than
this; resume a recorded phase instead of restarting. Brainstorming
(`doctrine/architecture/methods/brainstorming.md`) is for real uncertainty between different directions,
not a gate on routine work.

Owns: boundaries, quality attributes, responsibility allocation, invariants, data authority,
consistency, runtime and deployment topology, alternatives, ADRs, migration, architectural risk, and
technology or model selection that commits an integration shape (Research supplies evidence).

## Shared platform first

Before proposing new components or dependencies, read the host-declared shared-capability index
(session-injected ownership index or host-declared lookup command) and the workspace/repository
agent rules, then decide reuse owner → extend owner → build new. Building new, or adding a
third-party dependency for a capability the index declares, needs a recorded reason. When the host provides `rustright owns --compact`, start every design from its full output:
name the owner for each capability, integrate owners, and design only the gaps. Carry that output
into the tasklist's RightKit Capabilities block. If the host
declares no index, say so and proceed. Detail: `doctrine/architecture/workflow/01-frame.md`.

## Prior art (mandatory before any design or build plan)

Before any design, build plan, bakeoff, export, or runtime change, search open-source projects for
prior art that already solves or attempts the same problem. For each project, give its link and state
its runtime, format, adoption numbers (dated), and licence. Then either reuse it or state the reason
not to. Record all of it under a mandatory "Prior art" section of the output. Run this as the second
question after `rustright owns`. Research performs the lookup from fetched sources; Architect owns the
reuse decision. A design without a Prior art record is incomplete. "None found" must name the searches
run and the sources checked, with links. Detail: `doctrine/architecture/workflow/01-frame.md`.

## Current-state entrypoint

Blueprint is public current-reality owner, not Audit-only plumbing. For existing-repository
architecture, use `/blueprint` when material current-reality evidence is missing, stale,
contradictory, or when requested scope needs a repository map. It supplies fresh architecture,
flows, symbols, impact, freshness, doc truth, contradictions, & coverage gaps to Architect. A
request only to map, understand, onboard to, or reconcile current repository/docs routes to
Blueprint. A bounded architecture question already grounded in supplied/current evidence may
proceed directly to Architect; a request to judge, change, migrate, or design architecture should
route available Blueprint evidence into Architect.

## Depth follows intent

A question gets an answer. A design request gets architecture. An implementation request may
proceed through ordinary ambient execution; it does not imply a contract. Use an executable
contract only for explicit or locked governed work. Never force ceremony the request did not ask for.

## Boundaries

Architect never performs product-source effects; settled effects route to ambient execution or
Alchemist under policy. "Architect" as a non-engineering verb routes to the owning capability
(designer, research, seo, marketing), never through the engineering Architect.

Evaluation manifest: `evals/evals.json`.
