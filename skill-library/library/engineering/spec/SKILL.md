---
name: spec
description: "Compatibility command: write an engineering specification using Architect’s observable acceptance procedure."
disable-model-invocation: true
argument-hint: "[brief path | --issue]"
metadata:
  legion:
    domain: engineering
    tier: user-only
    triggers: [write a spec, acceptance criteria]
    version: 1.1.0
    effects: [source-read, artifact-write, process-exec, network-request]
    host_requirements: [lg-task, github-cli, lg-verify]
    phone_capable: false
---
# spec: compatibility entry to Architect acceptance

Load `legion:architect`; run its acceptance procedure in spec-only mode with `$ARGUMENTS`. It owns numbered observable acceptance, source selection, and the existing `.legion/specs/<slug>.md` artifact. No new interview or design ceremony.

Preserve the explicit command's task-contract behavior when task management is available and consistent with project policy: use `legion task new "<title>" --accept "<criterion> :: <command that proves it>" ... --scope "<glob>"` for a new contract; do not overwrite an existing locked contract. Explicit amendments require the user's approval. If tools are unavailable, retain the acceptance IDs, scope and checks in the spec. `legion verify` is optional; no new automatic stop gate.

With `--issue` and a working `gh`, file the spec only when authorized: `gh issue create --title "<title>" --body-file .legion/specs/<slug>.md`. For a public repository, show the draft and ask once first. Return the issue URL if filed. Stop at the spec/authorized issue; use Workorder for separately requested breakdown, or the legacy plan if Workorder is not available.
