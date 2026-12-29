# Legion repository

The workspace rules and the Legion identity apply here; this file adds only the rules for developing the Legion package. Role doctrine lives in `roster/<role>/` (`agent.yaml`, `SOUL.md`, `DOCTRINE.md`) and agent-command method in `skills/<name>/`. During the Go port shared skill development lives in `skill-library/`. See `docs/architecture/GO-MIGRATION.md` for current ownership. The 1.0.1 architecture is `docs/legion-1.0/ARCHITECTURE.md`.

> `docs/agent-rules.md` mirrors the Package Rules section below. Edit both together.

# Legion Package Rules

## Purpose
Legion provides shared routing, execution, and independent semantic validation as an installable package.

## Canonical sources
- Precedence: `docs/LEGION-CANONICAL-SSOT.md` > `AGENTS.md` > `roster/<role>/*` & `docs/legion-1.0/ARCHITECTURE.md` > `skills/<name>/SKILL.md` and the pinned skill library > generated projections. Where the SSOT and the 1.0.1 architecture differ, the architecture governs, except on anything Adrian has decided: his recorded decisions stand above every document here.
- Read the Legion rows (L1 onward) of `orthic/OWNER-DECISIONS.md` in the workspace before you advise on, design, port or rebuild anything here. Never offer a decided point as an open choice. A document or code that contradicts a decision is a defect to fix.
- Read `docs/legion-1.0/ARCHITECTURE.md` for system architecture, routing (section 7) and ownership boundaries. Read `docs/LEGION-CANONICAL-SSOT.md` for the global invariants it still carries.
- Read `roster/legion/DOCTRINE.md` for the lead's routing reference.
- Read `roster/<role>/SOUL.md` and `roster/<role>/DOCTRINE.md` for role identity, authority, trigger boundary and method. Oracle's Completion Validation method is in `roster/oracle/DOCTRINE.md`; Sage's in `roster/sage/DOCTRINE.md`; Alchemist's in `roster/alchemist/DOCTRINE.md`.
- `docs/provenance/**` (including `docs/provenance/canon/` & `docs/provenance/pending/`) is frozen history that cites deleted code. It is not authoritative and not a pending-work index.

## Commands
- Run Go module fetch, preflight, `go vet`, and `go test` through the Go `gate` (`gate fetch .`, `gate preflight .`, `gate build . --workspace root`; the gate refuses a build that names no workspace); never bypass the gate's `native/go` guard or run raw `go build/test` outside the gate. A documentation-only change needs no Go build. GitHub CI qualifies; it never discovers compile errors.
- Releases go through the Go archive path only (`packaging/README.md`, "Release"): build `legion`, sign that one file per platform, package, verify. Publish from the Mac by "Local release" in that file when both machines are free. When the gate is busy or fails on timing under load, never wait on it or rerun it: start a cloud chat that builds and tests the commit, then sign and publish through the `legion-go` workflow (L18). The native Windows and macOS installers are retired.
- The contract, budget, generated-file, frozen-path and Python-lint checks are Go tests of the root workspace, so `gate build . --workspace root` runs them. Outside the gate the same checks are `legion-dev contract-tests`, `check-budgets`, `generate-adapters --check`, `frozen-paths check` and `python-lint check`.
- `.gate.toml` is the gate's step list for this repository: its Class A checks, the Go build and the tests of the Go workspace. A check added to CI or to this file is added to the other.

## Locked invariants
- Permissions belong to the harness (`settings.json`, `config.toml`). Legion hooks add no allow, deny or ask rule for shell commands, and nothing automatic computes depth, rungs, criteria or lifecycle (L6 to L9; C04 22D). Adding one back needs Adrian's own words, quoted in `OWNER-DECISIONS.md` first.
- Quote Adrian's words when you record a decision as his. Mark everything else as an agent's reading.
- Use Oracle for any independent review or verification of work Legion did not produce itself; never for its own fix. Routine replies & read-only answers need no Oracle.
- Keep Completion Validation read-only, semantic, source-first, and free of test reruns or review artifacts.
- Reconstruct scope from raw user requests rather than implementer summaries.
- Preserve one canonical owner for each role and routing concept.
- Never open a question dialog (AskUserQuestion or a host's equivalent) and never mark a turn as blocked on Adrian: an open dialog blocks messages from other chats. Ask in plain text in the closing message, with the options, a recommendation and the evidence.
- Classify every outward reference a packaged skill makes. There are four classes, defined in
  `src/registry/capabilities.json`: `PACKAGE_INTERNAL`, `HOST_CAPABILITY`, `PROJECT_OVERLAY`, and
  `HISTORICAL_EVIDENCE`. A reference that fits none of them is a leak.
- Declare each host capability in the registry with its degradation behaviour, and never ship a
  fallback the package does not contain.
- Keep skill development in Legion until the full Go port passes Z1. Only then move all skills, executable implementations, tests, hooks & packaging together to Membrane under Z2. Keep Legion for role cards, authority, SOUL & doctrine. See `docs/architecture/GO-MIGRATION.md`.
- The shared release stays pinned by `adapters/plugin/library.lock.json`. The root `library/` is a generated projection only. Keep it separate from `skill-library/library/`. No symlinks or junctions.
- Every skill file, script, hook, doctrine file, agent-rule file, or native CLI command module deleted after `c1d80c9d` gets a row naming its path (or a parent or glob) and its successor or why it was dropped. The row goes in the owning lane's fragment `docs/provenance/retirements.d/<lane>.md`, and `docs/provenance/retirements.md` indexes the fragments; `legion-dev check-retirements` enforces it.
- Generated files (`adapters/cards/`, `adapters/catalog/manifest.json`, the plugin manifests, the generated agents) are written only at integration, by `legion-dev generate-adapters`. `adapters/plugin/library.lock.json` is re-pinned only by `legion-dev generate-adapters --library <library source>`. Never edit them by hand.

## Verification
- `legion-dev contract-tests` and `legion-dev check-budgets` validate the 1.0.1 contracts and budgets. Model-graded cases report `requires-model` and are not proof.
- Run the focused roster and routing tests after role changes.
- Edit shared skills in `skill-library/library/`. Regenerate the development manifest with `legion-dev skill-manifest` & verify it with `--check`. Keep the release lock unchanged during source work.
