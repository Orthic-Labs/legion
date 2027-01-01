# Skill library

Edit the shared skill library here. The source came from Pulse `7059d7475` with the pending A3 Build changes. Keep the existing release pinned. Legion retains the library, command entries, tooling, roles and doctrine; the historical transfer to Membrane is superseded. See the [canonical product ownership boundary](../docs/LEGION-CANONICAL-SSOT.md#current-product-ownership-boundary).

## What is here

- `library/<domain>/<skill>/`: 46 skills in seven domains. Each is a `SKILL.md` with optional `references/`, `evals/` and assets. `library/_shared/` holds references several skills use.
- `library/manifest.json`: generated. One entry per skill with its id, version, digest, effects, host requirements, whether it can run on a phone, and every file with its SHA-256.
- `package.json`: the package version and its visibility.
- `legion-dev skill-manifest`: checks every skill against the format rules and writes the manifest (the Python `tools/manifest.py` was retired on 18 December 2026).
- `legion-dev skill-package`: builds the package (the Python `tools/package.py`, retired on 18 December 2026), a directory tree and one archive. The archive is byte for byte the same on every run. It publishes nothing.
- `legion-dev skill-journey`: the end-to-end journey below (the Python `tools/journey.py`, retired on 18 December 2026).

## Visibility

`package.json` says `"visibility": "unconfirmed"`. Whether the packaged skills are public is Adrian's to rule (R5.2 ruling 1, bogusyogi/orthic#41). Either answer is a one-word change here; nothing in the format, the package or Membrane depends on it. Nothing is published until he rules.

## How it is delivered

One shared copy per machine (ruling P2): the package is installed at `<suite>/tools/skill-library/current`, one folder with no second copy named after its version (`current.previous` holds a different, earlier library for rollback), where `<suite>` is `Orthic Labs/shared` under the per-user data folder. An app installs and activates it through RightKit's runtime-artifact route; Membrane only reads it. Legion's plugin does not carry a copy: `legion install library` checks the shared copy against the manifest digest Legion pins (`adapters/plugin/library.lock.json`), installs it from a package when it is missing, and writes `<suite>/tools/skill-library/.claude-plugin/marketplace.json`, a local marketplace through which Claude Code reads `current` in place; it makes no link. A generated projection inside the plugin remains only for Muse, whose manifest names plugin-relative paths. The lock pins the manifest exactly as built, so a package built with another `--version`, `--source-commit` or `--visibility` is a different library and Legion re-pins before it accepts it.

## How Membrane reads it

- `membrane memory ingest-skills` reads `current/library/manifest.json` and stores each `SKILL.md` whose bytes match the digest the manifest states. A skill that does not match is refused and named; the text last verified for it stays. A skill the manifest no longer lists is removed. `--library <dir>` reads another library directory; `--root <workspace>` keeps the old `tools/skills` scan as an authoring override.
- `membrane memory skill-read <id>` returns the text from the installed library (`source: library`), or from the engine store when the library is not installed (`source: engine`).
- Each stored skill carries its library id, version and digest, so the skills generation changes whenever the library does.

## Commands

```bash
legion-dev skill-manifest --check
```

```bash
legion-dev skill-package --out /tmp/skill-library-package
```

```bash
legion-dev skill-journey --membrane <path to the built membrane binary>
```

The journey packages the library, installs it under a throwaway home the way the suite lays it out, and has the built `membrane` ingest it, serve a skill, refuse an edited skill, and serve from the engine store once the library is removed.

## Not done here

- Required and conditional skill resolution from Legion's router output (MB-3), learned skills (MB-4), project skills (MB-5) and harness projection through the Pulse plugin (MB-7).
- The skill-choice fixtures of LG-5: Legion's router fixtures already test role, intent, risk and conditions only, so none moved.
- The eval cases under `library/**/evals/` have never been run against a model. Legion's `legion-dev check-skill-evals --root <this folder>` still checks their structure.
