# CodeRight

CodeRight is a client of Legion. It does not parse Legion's Markdown and it does not crawl skill folders. It reads two manifests and calls one entry point.

## Entry points (C04)
- Hooks: `legion hook coderight <event>` (`internal/hookcli`), with the harness JSON on stdin and the answer on stdout. The Python `core/hooks/run.py` and the import of `core` as a library (C13) were retired on 18 December 2026. Events are the normalized names of C04: `session_start`, `prompt`, `pre_tool`, `post_tool`, `post_tool_batch`, `stop`, `pre_compact`, `post_compact`, `subagent_start`, `model_switch`.
- Route: `legion route <prompt>` prints `{role, intent, risk, conditions, why, tier_used, abstained}` and writes a `route` record to the state store (C07).

## Agent catalog manifest
`adapters/catalog/manifest.json` has one entry per role: `id`, `kind`, `revision`, `digest`, `modes` and the three files (`agent.yaml`, `SOUL.md`, `DOCTRINE.md`) with their `sha256` and size. Ten entries, sorted by id. It replaces `adapters/coderight/roles.json`.

- The `digest` is the SHA-256 of each file's path, a NUL, its hash and a line feed, in path order. A changed digest needs a higher `revision`; the generator refuses otherwise.
- Kinds are `agent` (`legion`, `scout`, `sage`, `alchemist`, `alchemist-specialist`, `oracle`), `workflow` (`council`, `sentry`) and `module` (`arcane`, `guard`). A module is never an agent.
- A personal agent extends a role by id and revision and may not replace its doctrine (C03-R12).
- The manifest is a stand-in for RightKit's package format. `compat.min_host_schema` is `null` until that format exists.

## Library manifest
`library/manifest.json` has one entry per library skill: `id`, `version`, `path`, `digest`, `domain`, `tier`, `description`, `paths`, `triggers`, `roles`, `disable_model_invocation`, `effects`, `host_requirements`, `phone_capable` and `files`. Read the manifest; do not read the skill folders for these keys. Legion owns the packaged skill library; CodeRight is an independent host consumer. The router reports role, intent, risk and task conditions. Use the supported, qualified host discovery surface and pinned manifest; this ownership clarification does not enable new automatic selection or grant authority. See the [canonical product ownership boundary](../../docs/LEGION-CANONICAL-SSOT.md#current-product-ownership-boundary).

## iPhone bundle
CodeRight's iPhone bundle takes exactly the entries with `phone_capable: true`. A skill is phone capable only when its `effects` has no `process-exec` and its `host_requirements` is empty (C02-R14), because a phone runs no commands.

## Plugin pin
`adapters/plugin/library.lock.json` records the library version, the SHA-256 of `library/manifest.json` and the skill count, so a copy of the library is verifiable against the manifest.
