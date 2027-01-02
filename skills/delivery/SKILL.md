---
name: delivery
description: Start or control an explicitly authorized frozen Workorder through existing local scratch Delivery; not Commit or a release.
disable-model-invocation: true
metadata:
  legion:
    domain: core
    tier: user-only
---
# Delivery

A directly callable operator entry, invoked with `/legion:delivery` for an already frozen, authorized Workorder. Ordinary prompts do not load this user-only entry. A route hint, skill load, approval to plan, or a bare command is not permission to start. Never infer authority, request identity, budget, repository, or run state.

1. Require the approved scratch Workorder graph, exact repository and base, approved authority reference, request ID, budget and private coordinator directory outside the checkout. Resolve the actual directory & repository paths before invoking any control. Refuse equal, nested or unverifiable coordinator paths. The CLI does not enforce this separation. A file hash verifies bytes only. Hold before start if acceptance needs executable tests the scratch runner cannot perform. Test supplied the frozen acceptance in Workorder. Confirm required host artifacts and immutable prepared patch inputs are available through the existing documented route. Missing prerequisites, ambiguous authority, production/live targets, or unqualified host adapters mean **HOLD**, not a workaround. Read `docs/legion-1.0/DELIVERY.md` where available; if unavailable, use the actual installed CLI help.
2. From the approved disposable repository run `legion workorder revalidate GRAPH.json`. Only if it succeeds and the user explicitly authorizes this exact execution: `legion delivery start GRAPH.json --request ID --authority REF --budget-micros N --dir DIR`. The supported CLI is scratch-only, applies already prepared declared patches and checks frozen evidence; it does not spawn general coding agents, execute arbitrary test commands, or authorize live PRs, merges, publication or remote effects. If the user's requested delivery needs that missing capability, report it, retain the Workorder and stop. Do not substitute Commit or raw commands.
3. Report only the returned run ID and actual state. Use `legion delivery status RUN --dir DIR` for an explicitly requested inspection. Existing controls: `pause|resume|cancel RUN [--order ID] --dir DIR`, `amend RUN --graph GRAPH.json --expected REV --authority REF --dir DIR`, `supervise RUN --dir DIR` for authorized restart reattachment. Reuse identical request inputs on lost response. Never start a second run to recover an existing one.
4. Separate worker claim, frozen check receipt, combined candidate, Gate qualification, Review and applicable real QA. Deliveries requiring executable component tests not implemented by the scratch runner remain held until the exact approved test runner evidence exists; do not invent a passing check. Review owns integration and authorized merge; QA owns customer journeys and visual evidence; release remains separate.

Arcane is deterministic coordination, not a role, reviewer or implementation method. This entry adds no authority or new runtime; no ordinary prompt, generated hook, import or routed message starts a run.
