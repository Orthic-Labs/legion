# Council debate

Status: part 1 (Legion) is built on branch `feat/council-debate`. Part 2 (the room in Prana) is designed in `COUNCIL-DEBATE-PRANA.md` and not built.

## Why

Adrian, 18 December 2026: "I came across a repository and I wanted to design something similar for us … moving forward I would like to continue to call it council because that is what it is", and "having a section in prana where the agents can talk to each other is ideal since that's my number 1 used tool now and moving forward".

Council had one shape: six blind seats and an adjudicator. That is right for checking a work artifact, where seats that see each other herd. It is thin for a choice between options, where the useful part is two practitioners arguing the point they disagree on. DEBATE adds that, as a third Council mode beside DECISION_CHALLENGE and BLOCKER_CONSULT. The two blind modes are unchanged.

The repository Adrian saw is `nateherkai/roast-room` (MIT, AI Automation Society), read at commit `e40f406`. Its twelve practitioner brains are imported unchanged with their licence (`skills/council/brains/`), and its unanimity, ruin and one-way-door rules are the source of ours. Its Node server, web viewer, portraits and scripts are not used. Earlier attempts (Agent Room, Roundtable, Citadel) ran as a separate daemon and were removed. This one adds no process: it is five commands in the existing `legion council`.

## The rules

A model never decides the things below. `legion council` does, from the record.

1. **Round 1 is blind.** The same six seats as a challenge round, one identical packet, the isolation check. Each seat returns an opening card: a thesis, a score from 1 to 10 for every option, a ruin risk (NONE, POSSIBLE, LIKELY) and a door (ONE_WAY, TWO_WAY) per option, and the cheapest test that would change its scores.
2. **Only seats that clash continue.** An option whose scores are spread by three points or more is a crux. The two widest are kept, each with its highest and lowest scorer, so at most four seats go on.
3. **False unanimity is challenged.** If every card picks the same option and scores it within one point, the first challenging seat must argue the strongest case against the pick and its top scorer answers.
4. **A score moves only on a quote.** In an exchange a seat names the seat it disagrees with most, rebuts it and concedes the strongest point against itself. A score change counts only if it carries a typed reference, `ref`, and quotes at least twelve characters of the item that reference names: one string of the request by JSON Pointer (a pointer to a list or an object is dangling) (`{"kind": "PACKET", "pointer": "/options/0/label"}`) or a chair note by id (`{"kind": "CHAIR", "id": "C1"}`, a note written before that round). A move with no `ref`, a `ref` that is not an item of the request or the record, or a quote that is not in the item it names is recorded and not counted. `debate-payload --request <request>` lists every packet pointer for the seat.
5. **The user is the chair.** Between rounds the user may add a note. It is stored verbatim, with an id (`C1`, `C2`, unique in the record) that a move cites it by, and later rounds may quote it. A note without an id cannot be cited. No agent writes a chair note.
6. **One exchange; a second only when the user asks.** Never a third.
7. **The outcome is capped.** The adjudicator gives GO, GO_WITH_CONDITIONS, RESHAPE or UNRESOLVED. On the option with the highest mean score: a LIKELY ruin risk with no mitigation caps it at RESHAPE; a mitigated one, or a one-way door whose scores are spread by four or more, caps it at GO_WITH_CONDITIONS and adds the mitigation or the lowest scorer's cheapest test as a precondition; a tie for the lead or a failed challenging seat is UNRESOLVED. A cap never raises a verdict.
8. **Dissent is kept.** Every seat that still prefers another option is listed with its own thesis.
9. **Advisory.** A debate grants no authority, like every Council run.

## What was built

| Piece | Where |
| --- | --- |
| The rules above, as code | `internal/council/debate.go` |
| `legion council cruxes <debate>` | The cruxes and the continuing seats |
| `legion council debate-payload --instructions … --packet … --debate … --lens … --round 2\|3 [--request <request>]` | What a continuing seat reads; other seats by lens, never by model |
| `legion council debate-result <debate> --request <request>` | Means, leader, cap, preconditions, dissents, uncounted moves, outcome |
| `legion council validate-debate <debate> --request <request>` | Schema, digest, seats, and that the stored cruxes, result and outcome equal the computed ones |
| `legion council debate-events <debate> [--request <request>]` | The debate as ordered JSON lines for a viewer |
| `legion council record-dir --mode DEBATE --id <debateId>` | The debate's folder, created; see "Where records live" |
| Record schema | `skills/council/lib/schemas/council-debate-v2.schema.json`; `council-debate-v1.schema.json` stays for stored records, which keep the old counting (a quote of the packet or a chair note, no reference) |
| Request schema | `council-request-v2` gains mode `DEBATE` and `options` |
| Seat instructions | `skills/council/references/debate/opening.md`, `exchange.md` |
| Method | `roster/council/DOCTRINE.md`, section Debate; `skills/council/SKILL.md`, section DEBATE |
| Role card | `roster/council/agent.yaml` revision 2: a seat may answer another seat inside a debate exchange only |

The doctrine change is an amendment to Council itself. A personal agent still cannot add a mode by extension (C03-R12), and Council's agent modes stay `[]` (C03-R08): DEBATE is a request mode, like BLOCKER_CONSULT.

## Not built, on purpose

- **Relevance weights and verdict bands.** Roast Room weights seats per decision and bands the verdict by score. Ours leaves the verdict to the adjudicator under the caps.
- **Boards per lane.** `legion council mix <type>` already gives a six-seat mix for sixteen artifact types, fourteen of them other than code and plan.
- **Retrieval, one-click handoff, starting a debate from the hub.** See part 2.

## Proof

- `gate build . --workspace root` at the branch head: build pass, tests pass.
- `internal/council/debate_test.go` covers the crux rule, false unanimity, the no-exchange case, counted and uncounted moves, each cap, a degraded debate, and one test that drives all five commands in the skill's order and checks a tampered record fails.
- One live debate on an invented offer decision (three options), 18 December 2026, driven command by command in the skill's order:
  - With the shipped roster it ended DEGRADED, two cards of six, and wrote no record, as the doctrine requires. Four roster models no longer exist: `z-ai/glm-5.3`, `moonshotai/kimi-k2.6` and `deepseek-ai/deepseek-v4.1-flash` return HTTP 410 from NIM (end of life 28 October, 15 and 16 November 2026), and Muse reports `muse-wonder-full-1.0` does not exist.
  - As a pipeline smoke, with the four dead seats run on the two seat models that still answer (`claude-fable-5-1`, `z-ai/glm-5.3-flash`): six cards returned, one crux (option B, spread 3), both clashing seats replied and conceded a point, one seat moved a score by quoting the packet and the move counted. The adjudicator `gpt-6-astra` failed on a Codex usage limit; the roster's alternate adjudicator `claude-fable-5-1` gave GO_WITH_CONDITIONS. `validate-debate` exit 0, `debate-events` printed 16 events ending in `verdict.ready`. This proves the pipeline and the seat instructions. It does not prove seat independence: two models held six seats.

## Practitioner seats

Adrian, 18 December 2026, on hearing the personalities were not in: "do it now."

A debate seat can hold a practitioner brain in place of a role card. The twelve: Jeff Bezos, Paul Graham, Alex Hormozi, Gary Vaynerchuk, Dan Martell, Gino Wickman, Warren Buffett, Naval Ravikant, Codie Sanchez, Sara Blakely, Leila Hormozi and Elon Musk. Each brain is eight files built from that person's public work, with every quote tagged to a source id.

- `legion council board` seats six, one per stance: Hormozi, Bezos, Graham, Buffett, Wickman, Musk. `--seat minimize=naval-ravikant` reseats one; `--list` prints all twelve.
- `legion council seat-payload --brain <practitioner>` puts the brain's hot sheet in as the role card, under a line saying the seat reasons from the person's published rules and is not the person.
- `legion council check-quotes --brain <practitioner> [--request <request>] [--packet <file>] <reply>...` checks every quotation of 20 or more characters in a seat's reply. A JSON reply is read key by key and string by string, also when it sits inside prose or a code fence; a quotation may use double, smart, guillemet, German, single or backtick marks (a mismatched pair too) and may be longer than 600 characters or span a blank line. A quotation with a cite, `(S046)`, `(see S046)`, `[S046]`, `(S046, S047)` or `— S046`, must be that practitioner's own text under the cited source: with several ids every id must exist and at least one must hold the text, and the reply may shorten a passage or use `...`, never extend it. A cited quotation that does not bind fails (exit 1): another practitioner's text, an unknown id, text cited to a different id, or text that runs past the passage. A quotation with no cite that is not verbatim in the packet is listed as `unsourced` (a separate list and count, exit 0): it is not attributable to the brain, so the convener leaves it in place and flags it to the adjudicator. The count of quotes checked is printed, and a reply whose quotation marks enclose text that could not be checked fails. `--brain` is required; run it once per seat reply with that seat's practitioner.
- New records are `council-debate-v2`. `legion council debate-result` always counts under the v2 rule and returns `"schemaVersion": "council-debate-v2"` in the result, so a record written as v1 cannot carry it. `validate-debate` prints `legacy record: untyped moves counted under the v1 rule` when it validates a stored v1 record.
- An exchange payload now carries the seat's own stance, role card and rubric, so a practitioner stays in character in round 2.

Live run on the invented offer packet, six practitioner seats on the default Claude model: six cards, all backing one option within a point, so the false-unanimity rule sent Buffett to argue against it and Hormozi to answer; `validate-debate` exit 0, 16 events, and `check-quotes` found all 11 sourced quotes in the brains.

## Adding practitioners and boards

Adrian, 18 December 2026: "i want to add my own practitioners because i asked for other areas that are not covered in that, like i asked for a personal branding and story telling professionals, maybe even seo ... and for engineering ... instead of 1 model deciding architecture, i would like a few for example lauren tan, karpathy, matt pocock gary tan."

Roast Room's `/newroaster` is ported to Go as four commands; the method is `skills/council/references/brains/BUILD.md`.

- `legion council brain-fetch <build> <url>...` saves public pages as text with a source id; `--add` takes a transcript file. Web pages only: no YouTube or PDF.
- `legion council brain-check <build> <brain>` passes only when the eight files exist, the hot sheet says where the lens misfires, and every quote is word for word in the source it cites.
- `legion council brain-sources` writes `sources.md`; `legion council brain-add` adds the roster entry and a place on a named board.
- The built-in brains ship with the release and are never written. Brains a user adds, and the boards they name, live in the user's state, `<legion home>/council/brains/` (`<slug>/` with the eight files, `roster.json`, `boards.json`), and survive a release swap. They are laid over the built-in roster and boards: `board`, `seat-payload`, `check-quotes` and `brain-add` read both. A user brain with a built-in's slug is refused by `brain-add` and ignored if found in the user roster, so a release cannot be shadowed. A board entry of the user's replaces the built-in entry for that board and stance.
- `legion council board <board>` prints a board from `brains/boards.json` and the user's boards. `founders` is the Roast Room set.

Built with it, each checked by `brain-check`:

| Practitioner | Seat on `engineering` | Sources | Quotes verified | Thin spots |
| --- | --- | --- | --- | --- |
| Andrej Karpathy | minimize | 16 | 129 | Software 2.0 essay not fetched |
| Matt Pocock | improvement-path | 30 | 123 | Half the sources undated; no talk transcript |
| Lauren Tan | scope-alternatives | 23 | 120 | Nothing from 2021 to 2023; no position on AI-written code |
| Garry Tan | user-outcome | 14 | 124 | Three sources are secondhand copies |
| Rich Hickey | red-team | 28 | 119 | Nothing newer than 2023 except one 2025 note |
| John Carmack | security-ops | 15 | 92 | Most principles rest on one source; keynotes not found as transcripts |

The `engineering` board is full.

Four more boards were built the same way on Adrian's "build them, can always swap and increase them later?" (18 December 2026). SEO was dropped at his word: "i'm not sure seo needs it". Each has four practitioners built here; the other two seats are held by practitioners from the imported twelve until more are named.

| Board | Built here (quotes verified, sources) | Seats held by others |
| --- | --- | --- |
| `personal-brand` | Caleb Ralston (80, 8), Nicolas Cole (87, 24), Justin Welsh (131, 29), Dan Koe (116, 15) | Alex Hormozi, Gary Vaynerchuk |
| `storytelling` | Matthew Dicks (110, 21), Donald Miller (106, 18), Shaan Puri (118, 20), Robert McKee (91, 13) | Sara Blakely, Gary Vaynerchuk |
| `copywriting` | Joanna Wiebe (125, 18), Dan Kennedy (143, 13), Harry Dry (88, 19), Gary Halbert (95, 27) | Alex Hormozi, Paul Graham |
| `design` | Steve Schoger (114, 7), Julie Zhuo (93, 16), Don Norman (103, 20), Jakob Nielsen (114, 16) | Sara Blakely, Elon Musk |

Weakest, first to swap: Dan Kennedy (about 17,000 words of company-blog posts, nothing after 2022), Steve Schoger (seven sources, none after 2020), Caleb Ralston (interviews only, none written by him), Robert McKee (nothing in his words after 2018). Each brain's `sources.md` lists exactly what was read. Paid books, courses and newsletters were not used for anyone.

To swap or add: build the brain per `BUILD.md`, then `legion council brain-add --board <board> --stance <stance>`; one run can also reseat with `legion council board <board> --seat <stance>=<practitioner>`. Live run on an invented sync-design packet, the four engineers plus two founders-board practitioners in the empty seats: six cards, a false-unanimity exchange, `validate-debate` exit 0, 15 events, `check-quotes` 12 of 12 (before quotes were bound to the seat's own practitioner).

## Where records live

`legion council record-dir --mode DEBATE|IDEATE --id <id>` creates and prints the one folder a record lives in:

- DEBATE: `<legion home>/council/debates/<debateId>/`, holding `request.json`, `debate.json` and the seat payloads.
- IDEATE: `<legion home>/council/ideas/<id>/`, holding `request.json` and `ideas.json`.

`<legion home>` is the folder of the user store, `~/.legion` (C14). The id is a safe slug: lowercase letters and digits in hyphen-separated runs, at most 64 characters. The file names are a convention that no command checks; the validators take the record path wherever it is. The Prana hub watches `<legion home>/council/debates/` and no other folder.

## Ideas mode

Adrian, 18 December 2026: "yes sometimes we want judging but that's not all, we also want collaborative ideas etc. so each one puts forward an idea and discusses it."

IDEATE is a fourth request mode. Debate picks between options the user already has; ideas makes the options.

1. Round 1, blind: every seat puts one idea on the table (title, pitch, first step, most likely failure).
2. Round 2, open to all seats: each reads every idea, builds on another seat's idea, may challenge one or merge several, and picks the two it would back. A pick of its own idea is not counted.
3. `legion council ideas-result` counts backing, builds and challenges per idea and names the top three and any idea no seat touched. It is a count, not a verdict; the user chooses. A synthesis is written only when the user asks.

Commands: `ideas-payload`, `ideas-result`, `validate-ideas`, `ideas-events`; record schema `council-ideas-v1`; seat instructions in `skills/council/references/ideate/`. The events (`seat.idea`, `seat.built`, `seat.challenged`, `seat.merged`, `seat.picked`, `shortlist.ready`, `synthesis.ready`) follow the same prefix-stable rule as a debate's, so the Prana room reads both the same way.

Live run on an invented launch packet, six practitioners on the default Claude model: six ideas, six discussion replies, `validate-ideas` exit 0, 34 events, 14 of 14 sourced quotes verified. Five of six seats built on one idea, and four of the six ideas were variants of a numbered batch sale: one model in six seats gives less variety than six people would.

## Seats and models

Adrian, 18 December 2026: "can you make it such that the coucil seats are filled by defauilt model, same as subagents with option to assign provider and model separately?"

The fixed vendor roster is gone; four of its six models no longer existed. Every seat and the adjudicator now run as the host's own `council-seat` subagent on the host's default model, each in its own session. A provider, a model or both can be assigned per seat:

```
legion council seats --seat red-team=codex:gpt-6-astra --seat all=:opus --seat adjudicator=claude
```

The target is a stance, `adjudicator` or `all`. Providers are `host`, `claude`, `codex`, `muse` and `nim`; `nim` needs a model named. Standing assignments go in a JSON file named by `LEGION_COUNCIL_SEATS`, for example `{"all": {"provider": "claude"}, "adjudicator": {"model": "opus"}}`, and apply before `--seat`.

Cost of the default: six seats on one model are six sessions, not six vendors. The doctrine now requires the report to say so and forbids claiming vendor independence for them. The automatic author swap went with the fixed roster; assign vendors by hand when the author's vendor matters.

Not proven: a debate with seats launched as host subagents. The practitioner run above used the `claude` provider on its default model.
