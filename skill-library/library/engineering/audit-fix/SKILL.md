---
name: audit-fix
description: "Apply bounded remediation from a frozen Legion Audit report, then rerun its same provider plan. Use only for /audit-fix after /audit evidence exists."
metadata:
  legion:
    domain: engineering
    tier: always
    version: 1.0.1
    effects: [source-read, repository-write, process-exec]
    host_requirements: [legion]
    phone_capable: false
---

# Audit Fix

```text
PRIMARY_DELIVERABLE: Bounded fixes plus reconciled rerun evidence.
SPECIALIST_REFS_MAX: 0
EXECUTION: Lenses rerun as subagents, one per packet part (../audit/references/lens-subagents.md).
EXTERNAL_REQUESTS_MAX: 0
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: NONE
TERMINAL: Every applied fix is verified by the same frozen provider contract or remains explicitly UNPROVEN.
```

`/audit-fix` is a thin mutation loop over shared `/audit` provider architecture. It never selects providers, creates a second scanner registry, or reinterprets the original denominator. It is not Oracle and not Alchemist merely because it writes; its effects stay under host permissions.

1. Require prior `plan.json`, `facts.json`, `report.json`, and the security adjudication result.
2. Verify repository binding, provider set, and denominators before editing: `legion verify <run-dir>`. Preserve any Blueprint grounding evidence the source plan used. An unsigned plan runs but records an `unsigned-plan` gap, so its verdict is not clean and fixes cannot verify against it. Stop on drift and create a new `/audit` plan.
3. Fix only unambiguous findings. Never auto-fix manual findings, unadjudicated security findings, or visual findings lacking acceptance evidence.
4. Do not install tools, fetch mutable rules, or alter provider selection.
5. After each bounded batch, rerun `legion audit <root> --out <run-dir>` with identical scope and evidence. Rerun applicable lenses as subagents ([lens subagents](../audit/references/lens-subagents.md)), ingesting each with `legion audit ingest`. A lens part left unrun or a rejected result keeps the fix unverified. Then `legion verify <run-dir>`. Read `../audit/references/lens-routing.md` and `../audit/references/execution-contract.md` before every iteration. A fix is verified only when the same frozen plan and the ingested lenses that raised it come back clean.
6. Cap the loop at four batches. Stop earlier on no progress, regression, drift, or a new high or critical finding.
7. Return changed files, closed and open findings, regressions, rerun commands, and the report path with `report.sarif`. `legion report <run-dir>/report.json --format md` renders the human report. `legion fix --plan <sealed-remediation-plan>` only validates a plan; this skill makes the edits.
