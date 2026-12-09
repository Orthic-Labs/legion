# Legion repository

The workspace rules and the Legion identity apply here; this file adds only the rules for developing the Legion package. Role doctrine lives in `roster/<role>/` (`agent.yaml`, `SOUL.md`, `DOCTRINE.md`) and agent-command method in `skills/<name>/`. Library skills are not in this repository: their source is Membrane's (`bogusyogi/pulse`, `membrane/skill-library/`), pinned here by `adapters/plugin/library.lock.json`. They load when a skill or role needs them. The 1.0.1 architecture is `docs/legion-1.0/ARCHITECTURE.md`.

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
- Compile, check and test locally through the gate, only with Adrian's approval (workspace rules); the broker queues builds, so never poll. GitHub CI qualifies; it never discovers compile errors.
- Windows installer commands (native check, unsigned development build, CI route) live in `docs/reference/release/local-windows-development.md`. Read it before any installer work.
- Python checks run without the gate: `python3 -I -m unittest` and `python3 -I contracts/tools/contract_tests.py`.
- `gate.json` is the gate's step list for this repository: its Class A checks, and `b`, `build` and `tests` for `engine/`. A check added to CI or to this file is added to the other.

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
- Legion carries agents and its ten agent commands, never a copy of the skill library (rulings L1 and P2,
  9 December 2026). The library is one shared install per machine; `adapters/plugin/library.lock.json` pins
  the version and manifest digest Legion works with, and `lg-install library` detects the shared copy, refuses
  one the lock does not pin, and writes the harness projection. No symlink or junction, and no hand-made copy.
- Every skill file, script, hook, doctrine file, agent-rule file, or native CLI command module deleted after `c1d80c9d` gets a row naming its path (or a parent or glob) and its successor or why it was dropped. The row goes in the owning lane's fragment `docs/provenance/retirements.d/<lane>.md`, and `docs/provenance/retirements.md` indexes the fragments; `legion-dev check-retirements` enforces it.
- Generated files (`adapters/cards/`, `adapters/catalog/manifest.json`, the plugin manifests, the generated agents) are written only at integration, by `adapters/generate.py`. `adapters/plugin/library.lock.json` is re-pinned only by `adapters/generate.py --library <library source>`. Never edit them by hand.

## Verification
- `contracts/tools/contract_tests.py` and `contracts/tools/check_budgets.py` validate the 1.0.1 contracts and budgets. Model-graded cases report `requires-model` and are not proof.
- Run the focused roster and routing tests after role changes.
- A library skill is edited in its source (`bogusyogi/pulse`, `membrane/skill-library/`), where its manifest is rebuilt; Legion then re-pins the lock, so digests and consumers stay truthful.
