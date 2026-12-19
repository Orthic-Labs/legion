# Practitioner brains

Practitioner brains a Council debate seat can hold in place of a role card. Each is built from one person's public work. A seat that holds one reasons from that person's published rules and frameworks; it is not the person and does not speak as them.

Source: `nateherkai/roast-room`, commit `e40f406`, MIT, copyright (c) 2026 AI Automation Society; the licence is `LICENSE` in this folder. Twelve brains are copied unchanged from it: Bezos, Graham, both Hormozis, Vaynerchuk, Martell, Wickman, Buffett, Ravikant, Sanchez, Blakely and Musk. `roster.json` started as its roster and gains an entry for each brain built here. The portraits, the web viewer and the Node scripts were not taken.

| File in a brain | What it holds |
| --- | --- |
| `_hot.md` | Worldview, the eight rules, five frameworks and where the lens misfires. A seat always reads this |
| `frameworks.md`, `principles.md`, `positions.md`, `stories.md`, `voice.md`, `books.md` | The longer reference |
| `sources.md` | The public sources, by id. Every quote in a brain carries one, like (S014) |

Built here on 18 December 2026 with `references/brains/BUILD.md`, each from the person's own free public pages, with every quote checked word for word against its source: Andrej Karpathy, Matt Pocock, Lauren Tan, Garry Tan, Rich Hickey, John Carmack (engineering); Caleb Ralston, Nicolas Cole, Justin Welsh, Dan Koe (personal brand); Matthew Dicks, Donald Miller, Shaan Puri, Robert McKee (storytelling); Joanna Wiebe, Dan Kennedy, Harry Dry, Gary Halbert (copywriting); Steve Schoger, Julie Zhuo, Don Norman, Jakob Nielsen (design). Their source lists are thinner than the imported twelve; each `sources.md` shows what was read.

`boards.json` names the boards. `legion council board <board>` seats one practitioner per stance. `legion council check-quotes --brain <slug> <file>...` fails on any quote of a reply that is not that practitioner's own text under the source id it cites.

These brains are read-only. Brains and boards you add live in `<legion home>/council/brains/` and are laid over these.
