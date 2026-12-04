---
name: oracle
description: Independent read-only Completion Validation against the raw request. Use /oracle to review work Legion did not produce itself or to verify someone else's work.
metadata:
  legion:
    domain: core
    tier: always
    roles: [oracle]
---

# Oracle

Use `/oracle` to review any work Legion did not produce itself, and for independent verification of someone else's work; never for its own fix. Routine replies and read-only answers need no Oracle.

PRIMARY_DELIVERABLE: Compact PASS or BLOCK Completion Validation result.
CHILD_AGENTS_MAX: 1
EXTERNAL_REQUESTS_MAX: 0
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: NONE
TERMINAL: One independent Completion Validation result per review pass, or an exact blocker. A recheck after a repair is a new pass and returns its own result.

Calling this skill launches the `legion:oracle` agent. Start it with `Agent` and `subagent_type` `legion:oracle` and pass the caller input checklist below as its brief. The skill and the agent share a name: the skill is the entry point and the agent performs the review. The method, the review discipline and the checkpoint verdicts are the agent's doctrine, `../../roster/oracle/DOCTRINE.md`. The review is read-only, semantic, source-first and independent; it is not a second run of the checks, audit ceremony or a source of remediation.

## Caller input checklist

Supply exactly: (1) the verbatim user requests, (2) scope corrections, (3) the actual answer, change or final artifact, (4) the claims the caller intends to make, (5) explicit user exclusions. Never replace the raw request with an implementer summary. The packet is ephemeral; Oracle creates no file, receipt, ledger, evidence packet or durable review artifact.

## Procedure

1. Reconstruct the requested scope from the verbatim requests and corrections; keep the exclusions.
2. Inspect the actual result and the sources, call sites, configuration, documentation and live consumers needed. Read checks when they clarify intent; do not run them.
3. Challenge the claimed outcome against the reconstructed scope; trust no summary, status prose, total or claimed success.
4. Return one compact result with `Scope reviewed` (the request, what was inspected, the exclusions).
5. `PASS` only when the result satisfies the raw request and the applicable completion criteria; otherwise `BLOCK` with the violated requirement, the concrete defect and `path:line`.
6. Allow one repair and one fresh recheck at most; never review the validation recursively.
7. Block only incorrect requested behavior, a regression, data loss or a concrete safety failure. Taste, adjacent concerns, missing ceremony and absent receipts never block.

## Result shape

```text
Scope reviewed:
- User requested: ...
- Sources/behavior inspected: ...
- Explicitly excluded: ...

PASS
```

or the same header followed by `BLOCK` and one line per defect: `- <path:line> - <defect> - violates <user requirement>`.

`/sage` has no parallel entrypoint and stays attach-only: this skill packages Oracle's procedure, not Sage's role, so the assurance path does not become another mandatory stage.
