# Legion repository

The workspace rules and the Legion identity apply here; this file adds only the rules for developing the Legion package. Role doctrine lives in `roster/<role>/` (`agent.yaml`, `SOUL.md`, `DOCTRINE.md`) and agent-command method in `skills/<name>/`. During the Go port shared skill development lives in `skill-library/`. See `docs/architecture/GO-MIGRATION.md` for current ownership. The 1.0.1 architecture is `docs/legion-1.0/ARCHITECTURE.md`.

> `docs/agent-rules.md` mirrors the Package Rules section below. Edit both together.

# Legion Package Rules

## Purpose
Legion provides shared routing, execution, and independent semantic validation as an installable package.

## Canonical sources
- Precedence: `docs/LEGION-CANONICAL-SSOT.md` > `AGENTS.md` > `roster/<role>/*` & `docs/legion-1.0/ARCHITECTURE.md` > `skills/<name>/SKILL.md` and the pinned skill library > generated projections. Where the SSOT and the 1.0.1 architecture differ, the architecture governs.
- Read `docs/legion-1.0/ARCHITECTURE.md` for system architecture, routing (section 7) and ownership boundaries. Read `docs/LEGION-CANONICAL-SSOT.md` for the global invariants it still carries.
- Read `roster/legion/DOCTRINE.md` for the lead's routing reference.
- Read `roster/<role>/SOUL.md` and `roster/<role>/DOCTRINE.md` for role identity, authority, trigger boundary and method. Oracle's Completion Validation method is in `roster/oracle/DOCTRINE.md`; Sage's in `roster/sage/DOCTRINE.md`; Alchemist's in `roster/alchemist/DOCTRINE.md`.
- `docs/provenance/**` (including `docs/provenance/canon/` & `docs/provenance/pending/`) is frozen history that cites deleted code. It is not authoritative and not a pending-work index.

## Commands
- Go builds, vets and tests directly: the compile hold in the workspace rules covers Rust builds only, and Legion has none (Adrian, 4 and 14 December 2026). Check in proportion: `gofmt -l` and `go vet` on the changed package at the edit; `go build ./...` and `go test -count=1` on the changed packages before a commit; `go vet ./cmd/... ./internal/...` and `go test -count=1 ./cmd/... ./internal/...` before a push. A documentation-only change needs no Go build. Where the shell hook refuses one of these (contract C04, rule G20), report it and never route around it. GitHub CI qualifies; it never discovers compile errors.
- Windows installer commands (native check, unsigned development build, CI route) live in `docs/reference/release/local-windows-development.md`. Read it before any installer work.
- Python checks run without the gate: `python3 -I -m unittest` and `python3 -I contracts/tools/contract_tests.py`.
- `gate.json` is the gate's step list for this repository: its Class A checks and the tests of the Go workspace. A check added to CI or to this file is added to the other.

## Locked invariants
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
- Generated files (`adapters/cards/`, `adapters/catalog/manifest.json`, the plugin manifests, the generated agents) are written only at integration, by `adapters/generate.py`. `adapters/plugin/library.lock.json` is re-pinned only by `adapters/generate.py --library <library source>`. Never edit them by hand.

## Verification
- `contracts/tools/contract_tests.py` and `contracts/tools/check_budgets.py` validate the 1.0.1 contracts and budgets. Model-graded cases report `requires-model` and are not proof.
- Run the focused roster and routing tests after role changes.
- Edit shared skills in `skill-library/library/`. Regenerate the development manifest with `skill-library/tools/manifest.py` & verify it with `--check`. Keep the release lock unchanged during source work.
