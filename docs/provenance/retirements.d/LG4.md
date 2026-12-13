# Retirements: LG4 (the skill library leaves Legion, 9 December 2026)

Adrian's ruling L1 (9 December 2026) and R5.2 item LG-4: the skill library's source is Membrane's, in `bogusyogi/pulse` under `membrane/skill-library/`. Legion pins it in `adapters/plugin/library.lock.json` and carries no copy (ruling P2).

| path | action | successor or reason |
| --- | --- | --- |
| `library/` | `move` | `bogusyogi/pulse membrane/skill-library/library/` (45 skills, `_shared/`, `README.md`, `manifest.json`); pinned by `adapters/plugin/library.lock.json`; installed once per machine at `<suite>/tools/skill-library/current`; `lg-install library` detects it and writes the harness projection |
| `library/engineering/ios-development/config/tool-catalog.json` | `move` | `engine/crates/legion-apple/assets/tool-catalog.json` (the engine's compile-time copy; the library keeps its own file) |
| `library/engineering/audit/references/ponytail-lens.md` | `move` | `engine/crates/legion-audit/assets/ponytail-lens.md` (the engine's compile-time copy; the library keeps its own file) |
| `engine/crates/legion-apple/assets/tool-catalog.json` | `move` | `internal/apple/tool-catalog.json` (byte-identical; the Go port embeds it for `lg-apple` preflight) |
