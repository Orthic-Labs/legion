# Building a practitioner brain

Adds one practitioner a Council debate seat can hold. Adapted from the `newroaster` skill of `nateherkai/roast-room` (MIT, licence in `../../brains/LICENSE`); the brain layout and the two prompts beside this file are that skill's, with the command names changed.

The raw sources stay in a build folder outside the repository and never ship. Only the brain ships.

1. **Seat.** Fix the full name, the slug (`first-last`), the pillar (a few words), the one question the seat owns, and the dimension it scores through. If another practitioner owns that pillar, sharpen the angle so the two argue.
2. **Sources.** Find the person's own public work, best first: their site, essays, newsletter, long talks, long interviews. Public and lawful only; never paywalled or pirated text. Aim for 15 to 40 sources across several years, including the last two.
3. **Fetch.** `legion council brain-fetch <build> <url>...` saves each page as text and gives it an id. `--add <file> --title <t>` takes a transcript or notes you already have. Read what was fetched: drop a source that is mostly navigation or someone else's words.
4. **Extract.** In batches of about 40,000 words, follow `extract-prompt.md` into `<build>/notes/`. Every quote is copied from the source text with its id.
5. **Write.** Follow `writer-prompt.md` and `brain-spec.md` to write the eight files into your brains folder, `<legion home>/council/brains/<slug>/` (the `.legion` folder in your home directory). The built-in brains are part of the release and are never written; a slug a built-in already uses is refused. `legion council brain-sources <build> "<Full Name>"` prints `sources.md`.
6. **Check.** `legion council brain-check <build> <legion home>/council/brains/<slug>` must pass: eight files, a section on where the lens misfires, and every quote word for word in the source it cites. Fix or cut every defect; never loosen a quote to fit.
7. **Seat it.** `legion council brain-add --slug … --name … --pillar … --question … --dimension … [--board <board> --stance <stance>]` adds the roster entry and, when named, the place on a board, in `roster.json` and `boards.json` beside the brain. They survive a release update.
8. **Test.** Build a seat payload with `seat-payload --brain <slug>` on a small decision in the pillar, run it, and run `legion council check-quotes --brain <slug>` on the reply.

A person can ask for their own brain to be built from their own writing; the steps are the same.
