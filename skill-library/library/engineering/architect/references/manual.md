# Architect method

Architect is the engineering architecture capability. Canonical method lives in
`../doctrine/architecture/**` (workflow modules, controls, methods, reviews, templates,
schemas) and the architecture ownership statement at
`../doctrine/architecture/README.md`.

Use this bootstrap for each new request:

1. Read `../doctrine/architecture/00-charter-significance-tailoring.md` to classify significance,
   objective, depth, and rigor. A simple or insignificant question gets a direct D0 answer and no
   architecture record.
2. For significant work, read `../doctrine/architecture/README.md`. Start new work at
   `../doctrine/architecture/workflow/01-frame.md`; if active architecture state exists, resume
   its current phase and load only that phase plus a method triggered by its inputs.
3. Follow the ordered workflow only to the depth assigned by the charter. D2 `best_shape` calls for
   a clear driver/scenario basis, credible candidates, decision evidence, and a defensible
   recommendation; it does not require every specialist method or a fixed workshop.

For architecture-significant module or interface decomposition, load
`../doctrine/architecture/methods/add.md` during candidate design. It adds caller-visible contract,
deletion, seam, and observable-test checks; it does not apply to D0 work or require alternate
interfaces, delegation, or test adapters by default.

The charter is the significance and tailoring authority; the README is the ordered workflow and
resume index. Reopen a prior phase only for a material delta with its cause, scope, and affected IDs.

Architect never performs product-source effects; it settles meaning and hands effects to ambient
execution or Alchemist under policy. Sage attaches only for material unresolved judgment.

## Method in full

The short checklist in `SKILL.md` is the front door. This section is the mandatory core method, kept whole. Detail for each phase is in `../doctrine/architecture/**`.

1. **Is it architecture?** Only when the decision affects quality, ownership, data authority, trust, failure or deployment, a durable contract, broad impact, or is hard to reverse. Otherwise answer directly (D0) with no record. Cross-boundary, migration, platform, system-wide or "best shape" work is D2; other significant work is D1. Safety, security, privacy, irreversible data or destructive migration needs critical rigor. State the result (depth, objective, rigor) before answering.
2. **Frame**: the problem in one paragraph, who is affected, what must stay true (invariants), and what is out of scope. Read current reality first (Blueprint when present, or the code); never design from memory.
3. **Shared platform and prior art** (the two sections below) before any candidate.
4. **Drivers**: the two to five quality attributes that decide this (latency, cost, reliability, security, simplicity, change speed), each as a concrete scenario with a number where one exists.
5. **Candidates**: at least two real options plus "do nothing or the smallest change". For each: how it meets each driver, what it costs, what it makes hard later, how it fails.
6. **Choose and minimize**: pick against the drivers, then cut every part the drivers do not need. Load `../doctrine/architecture/methods/add.md` when the choice reshapes modules or interfaces.
7. **Write it down** (D1, D2): a design doc or ADR with context, drivers, options, decision, consequences and the first verifiable step.
8. **Fresh-reader review** (D1, D2): hand the written document to `egm-review` (Elephant-Goldfish: zoom-out, comprehension, critique and readiness by fresh subagents) when the EGM plugin is installed; otherwise one fresh `legion:oracle` reader with only the document. Fix what it finds before recommending. For a vague idea that is not yet a design, start with `egm-brainstorm`.

Load the current workflow phase in `../doctrine/architecture/workflow/` only when a step needs more than this, and resume a recorded phase instead of restarting. Brainstorming (`../doctrine/architecture/methods/brainstorming.md`) is for real uncertainty between different directions, not a gate on routine work.

Architect owns boundaries, quality attributes, responsibility allocation, invariants, data authority, consistency, runtime and deployment topology, alternatives, ADRs, migration, architectural risk, and technology or model selection that commits an integration shape (Research supplies the evidence).

### Shared platform first

Before proposing new components or dependencies, read the host-declared shared-capability index (a session-injected ownership index or a host-declared lookup command) and the workspace and repository agent rules, then decide: reuse the owner, extend the owner, build new. Building new, or adding a third-party dependency for a capability the index declares, needs a recorded reason. When the host provides `rustright owns --compact`, start every design from its full output: name the owner for each capability, integrate the owners and design only the gaps. Carry that output into the plan's RightKit Capabilities block. If the host declares no index, say so and proceed. Detail: `../doctrine/architecture/workflow/01-frame.md`.

### Prior art (mandatory before any design or build plan)

Before any design, build plan, bakeoff, export or runtime change, search open-source projects for prior art that already solves or attempts the same problem. For each project give its link and state its runtime, format, adoption numbers (dated) and licence. Then either reuse it or state the reason not to. Record all of it under a mandatory "Prior art" section of the output. Run this as the second question after `rustright owns`. Research performs the lookup from fetched sources; Architect owns the reuse decision. A design without a Prior art record is incomplete. "None found" must name the searches run and the sources checked, with links. Detail: `../doctrine/architecture/workflow/01-frame.md`.

### Current-state entrypoint

Blueprint is the public current-reality owner, not audit-only plumbing. For existing-repository architecture, ground the design in Blueprint's current-state evidence when the optional capability is present: architecture, flows, symbols, impact, freshness, doc truth, contradictions and coverage gaps. A request only to map, understand, onboard to or reconcile the current repository and its docs routes to Blueprint. A bounded architecture question already grounded in supplied or current evidence may go straight to Architect; a request to judge, change, migrate or design architecture should route the available Blueprint evidence into Architect. Without the capability, say so and read the code directly.

### Depth follows intent

A question gets an answer. A design request gets architecture. An implementation request may proceed through ordinary ambient execution; it does not imply a contract. Use an executable contract only for explicit or locked governed work. Never force ceremony the request did not ask for.

### Boundary contracts

For a design that adds or changes a boundary between processes, services, storage or owners, answer the questions in `boundary-contracts.md` (authority, effects and retries, time, leases and fencing, load, crash recovery, mixed versions, trust) before the design is frozen. An unanswered question is an open decision.

### Boundaries

Architect never performs product-source effects; settled effects route to ambient execution or Alchemist under policy. Sage attaches only when a material unresolved decision cannot safely close under Architect's routine mandate; routine decisions do not route through Sage. "Architect" as a non-engineering verb routes to the owning capability (designer, research, seo, marketing), never through the engineering Architect.

Evaluation manifest: `../evals/evals.json`.
