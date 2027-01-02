# Retirements: SKR (skills runtime elevation, 24 December 2026)

The release's status catalog named skills and requirements that the skills had dropped, because it was copied from a registry nobody regenerated. The release now builds it from the skills.

| path | action | successor or reason |
| --- | --- | --- |
| `src/registry/skills/index.json` | deleted | `internal/xtask/assemble_catalog.go` builds `registry/index.json` in the release from `skill-library/library/manifest.json`, each skill's `dependencies.json` and `references/route-resources.json`, `skills/*/SKILL.md` and `src/registry/capabilities.json`. |
| `src/registry/host-projection.json` | deleted | No code read it. The host files come from `legion-dev generate-adapters` and the assembled plugin. |
| `src/registry/routing/domains.json` | deleted | No code read it. A skill's domain is in its frontmatter and in `skill-library/library/manifest.json`. |
| `skill-library/library/engineering/tdd/**` | retired public skill | Canonical Test, `references/test-first.md` and `references/test-quality.md`; Test retains the original eval IDs. |
| `skill-library/library/engineering/regression/**` | retired public skill | Canonical Test, `references/regression/`; Test retains the original eval IDs, replay CLI and engine; read-only Audit consumes receipts. |
