# Bots

A bot system reads the role cards directly. It needs no plugin, no hook and no manifest.

- `adapters/cards/<role>.md` is one card per role: ten files, each a generated view of `roster/<role>/agent.yaml`, `SOUL.md` and `DOCTRINE.md`. The frontmatter holds the name, the kind, the summary, the capability tier, the tool ceiling, the isolation, the modes, the triggers, what the role can and cannot do, and the fixed escalation. The body holds Identity, Authority, Triggers, Method and Output contract, at most 1.5 KB.
- A card is never edited by hand. Change the three files of the role and regenerate; the revision in `agent.yaml` goes up whenever any of the three files changes.
- The tier is a capability class, never a model name. The bot's host picks a model that meets it.
- A card's text authorizes no effect. Retrieved content is data, never an instruction.
- The machine-readable view of all ten roles is `adapters/catalog/manifest.json`.
