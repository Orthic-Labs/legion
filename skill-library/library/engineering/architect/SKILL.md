---
name: architect
description: "Before building something whose shape is unsettled: boundaries, interfaces, technology choice, migration, ADR. Gives a recommendation with alternatives and trade-offs."
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [design, architecture, ADR, migration, choose a technology, how should I structure]
    roles: [sage]
    version: 1.0.1
    effects: [source-read, artifact-write]
    host_requirements: []
    phone_capable: true
---
# Architect

Settle boundaries, interfaces and types before code that crosses one. Architect owns architecture craft and routine architecture judgment; Sage attaches only when a material choice cannot safely close here. It performs no product-source effects. "Architect" as a non-engineering verb goes to the owning capability.

## Checklist

1. **Caller first**: write the 3 to 10 lines that use the new thing from its main call site. If they read awkwardly, redesign now.
2. **Data first**: get the core types right, make illegal states unrepresentable, validate at the edges, keep core logic pure.
3. **Depth**: a small interface hiding a lot of behavior. Reject pass-through layers, wrappers with one caller and flags that serve one case. `rg` for an existing module before adding one. A new dependency, service, table or option needs a named requirement the current design cannot meet.
4. **Blast radius**: list every caller of what changes; plan "migrate callers, then delete the old API" in one change, with no long-lived shims.
5. **Alternatives**: at least two real options plus "do nothing or the smallest change": how each meets the drivers, what it costs, what it makes hard later, how it fails. Pick, then cut what the drivers do not need.
6. **ADR** when the decision is hard to reverse or surprising: `docs/adr/NNNN-<title>.md`, Context, Decision, Consequences, at most 20 lines.

Output: the caller sketch, the type or interface sketch, the blast-radius list, the decision.

## Method (full text: `references/manual.md`, `doctrine/architecture/**`)

- **Is it architecture?** Only when it affects quality, ownership, data authority, trust, failure or deployment, a durable contract or broad impact, or is hard to reverse; else answer directly (D0), no record. Cross-boundary, migration, platform or "best shape" work is D2, other significant work D1; safety, security, privacy or irreversible data needs critical rigor. State depth, objective and rigor first.
- **Frame, from current reality** (Blueprint when present, or the code): the problem, who is affected, the invariants, what is out of scope. Never design from memory.
- **Shared platform first**: reuse the owner, then extend the owner, then build new; new components, or a dependency for a declared capability, need a recorded reason.
- **Prior art before any design or build plan**: search open-source projects that solve the same problem, with link, runtime, format, dated adoption and licence, then reuse or state why not. No "Prior art" section, or a "None found" without the searches and sources, is incomplete.
- **Drivers**: two to five quality attributes, each a scenario with a number.
- **Write it down** (D1, D2): context, drivers, options, decision, consequences, first verifiable step. Then a fresh-reader review (`egm-review`, else one fresh `legion:oracle` given only the document); fix what it finds. A vague idea starts with `egm-brainstorm`.

A question gets an answer, a design request architecture; an implementation request needs no contract. Never force ceremony.
