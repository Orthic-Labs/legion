# Codex plugin boundary

The Legion plugin for Codex carries the ten agent commands in `skills/` and the hooks in `core/hooks/codex.json`.
It starts no server and no background process.

Install the plugin with `legion setup install --client codex`; `legion update` keeps it current. Codex skips plugin
hooks until the user trusts the current hook definition in `/hooks`, and a changed definition needs trust again.

Codex has no `ask` answer. A command that matches this repository's gate.rules is denied, and the user grants it from their own terminal
with `legion guard approve <key>`. The hook events and their matchers are in `contracts/C04-hook-protocol.md`.
