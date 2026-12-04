---
name: audit
description: "Diagnose a whole repository through Legion's frozen Audit provider plan. Use for /audit or repository-wide read-only health, security, runtime, & evidence review."
metadata:
  legion:
    domain: engineering
    tier: always
    version: 1.0.1
    effects: [source-read, process-exec, artifact-write]
    host_requirements: [legion]
    phone_capable: false
---

# Audit

```text
PRIMARY_DELIVERABLE: Re-runnable audit report with bounded findings.
SPECIALIST_REFS_MAX: 5
EXECUTION: Lenses run as subagents, one per packet part (references/lens-subagents.md).
EXTERNAL_REQUESTS_MAX: 0
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: BLUEPRINT, ARCHITECT, AUDIT-VISUAL
TERMINAL: Frozen provider plan reconciles to evidence or typed degradation.
```

[Execution contract](references/execution-contract.md) is normative. Full procedure: [manual](references/manual.md), "Procedure detail".

1. Freeze root, scope, revision, dirty state, mode, and coverage mode (`auto`, `exhaustive`, `risk-sampled`).
2. Read [provider architecture](references/provider-architecture.md). Graph grounding only via the optional `blueprint-grounding` method in [route resources](references/route-resources.json).
3. Run `legion audit <root> --out <run-dir>` (`<run-dir>` under `<root>/.audit/`), then `legion verify <run-dir>`. Empty providers or lenses, or `native-provider-composition-partial` is degradation, never "no findings". If the runner is unavailable, record `audit-runner-unavailable`, stay `incomplete`, and run no direct fallback.
4. External tools run only through the host-owned `<state>/audit-owner-policy.json`. Without it, record `native-owner-admission-unavailable`.
5. Read `plan.json` before `facts.json`. Each enumerated failure is `UNPROVEN` and keeps the audit incomplete.
6. Read [engine interface](references/engine-interface.md).
7. Run lenses as subagents ([lens subagents](references/lens-subagents.md), [pattern cards](references/pattern-cards.md)): `legion:alchemist` for mechanical lenses, `legion:alchemist-specialist` for judgment lenses, never in the orchestrating chat. Ingest each result with `legion audit ingest --run <run-dir> --provider <id> --result <file>`. `legion:oracle` verifies high and critical findings.
8. Apply [semantic review](references/semantic-review.md) only when the repository supplies explicit specs or standards.
9. Adjudicate each security candidate; no generator closes its own finding. Change finding state with `legion audit findings resolve|dismiss`.
10. Finalize through the execution contract so `report.json`, `report.sarif`, and receipts reconcile to the frozen plan. Incomplete coverage is never clean.

Return gate vector, coverage, findings with evidence loci, rerun commands, receipts, and typed degradation. `quality_gate` stays separate from `coverageMode`. A risk-sampled run is labelled "whole-repository risk-sampled audit" with `qualityGate: sampled`.

Gate: `legion audit gate --run <dir> [--profile pre-pr|repository|release]` returns `eligible`, `blocked-findings`, or `incomplete` (exit 0, 1, 2; 5 integrity). Profiles and limits: [execution contract](references/execution-contract.md#production-assurance-profiles-cli).

**Final answer rule.** Quote the gate JSON verdict and its `reasons` verbatim. Never call an incomplete or blocked run done or clean.

Frozen provider order, real `file:line` evidence, secret redaction, and no mutable external rulesets remain mandatory.
