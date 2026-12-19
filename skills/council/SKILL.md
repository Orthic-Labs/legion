---
name: council
description: Convene Council, Legion's optional isolated challenge chamber, for a named decision, work artifact or blocker, or prepare a packet-only review. Use /council.
metadata:
  legion:
    domain: core
    tier: always
    roles: [council]
---

# Council

PRIMARY_DELIVERABLE: Digest-bound Council request, record or packet-only artifact.
CHILD_AGENTS_MAX: 7 (DEBATE: 11, or 15 with the second exchange round)
EXTERNAL_REQUESTS_MAX: 0 beyond the seat and adjudicator sessions (the owner's source research for a blocker is outside them)
MAY_ADD_TASKS: NO
MAY_CALL_SKILLS: NONE
TERMINAL: Mode-specific record exists, or the packet-only marker proves no panel ran.

Use only on explicit request. The run is advisory: its findings grant no authorization, seal nothing and close no Oracle finding. Inside it the adjudicator is the designated decider. The method is the `legion:council` doctrine, `../../roster/council/DOCTRINE.md`: read its round procedure before convening. A seat is the `council-seat` agent and plays one stance, one role card (`references/lenses/`) and the artifact's rubric (`references/rubrics/`).

## Convener

Only the Legion main thread convenes, on the user's `/council` (also `/covenant`) or when Sage returns `COUNCIL_REQUESTED: <decision>`. No seat, other agent or skill convenes it, and it is never ceremony for routine work.

| Invocation | Runs |
|---|---|
| `/council` (`/jury`, `/council quick`) | One round: six blind seats, then the adjudicator |
| `/council again` | Round 2 on the revised artifact, only when the user asks |
| `/council packet` | PACKET_ONLY: author an outside-reviewer brief, run nothing |
| BLOCKER_CONSULT | Three seats and the adjudicator |
| `/council ideas` | IDEATE: six blind ideas, one discussion where every seat builds on the others, then the shortlist |
| `/council debate` | DEBATE: blind opening cards, an exchange between the seats that clash, then the adjudicator |

At most two rounds per artifact state; a changed artifact makes an earlier verdict stale. Never re-run on unchanged material.

## Round, in short

Capture the working-state baseline first. Then: request with the verbatim user intent and `transcriptRef`; `legion council digest` into `packetDigest`; six seats in parallel from `legion council mix <type>` and `legion council seats`, each payload from `legion council seat-payload`, checked with `legion council check-isolation`; the adjudicator; the read-only assertion against the baseline; `legion council validate-record <record> --request <request>`; report with attribution and dissents; fixes by the owner; hand off the next state. A `host` seat is the `council-seat` subagent on the host's default model; `legion council seats --seat <seat>=<provider>:<model>` or the file named by `LEGION_COUNCIL_SEATS` assigns a provider, a model or both. NIM seats run `legion council nim-seat`. Fewer than four seats returned is DEGRADED with no record; a failed seat is never replaced, simulated or relaunched on another model.

## DEBATE
Only when the user asks for a debate on two to five named options; the request has mode `DEBATE` and `options`. Folder: `legion council record-dir --mode DEBATE --id <debateId>`. Round 1 is the blind round above with `references/debate/opening.md` as the instructions; put each card in the debate record (`lib/schemas/council-debate-v2.schema.json`, `schemaVersion` `council-debate-v2`; a stored `council-debate-v1` record keeps validating against its own schema and the old counting). For practitioner seats use `legion council board` in place of `mix` and `seat-payload --brain <practitioner>` in place of `--domain --role --rubric`; run `legion council check-quotes --brain <that seat's practitioner> --request <request> <reply>` on every reply (add `--packet <file>` for other quoted text). A quotation of 20 or more characters that cites a source id must be that practitioner's own text under that source: a cited quotation that does not bind fails the check and the convener removes it. A quotation with no cite that is not words of the packet is listed as `unsourced`: the convener leaves it in place and flags it to the adjudicator, as not attributable to the brain. `legion council cruxes <debate>` names the continuing seats; store its output as `cruxes`. Ask the user, as chair, for any note before each exchange and store it in `chair` with an id (`C1`, `C2`); a score move cites a note only by that id. For each continuing seat build `legion council debate-payload --instructions references/debate/exchange.md --packet <packet> --seat-payload <that seat's round-1 payload> --debate <debate> --lens <lens> --round 2 --request <request>` and run it on that seat's model in a fresh session. Round 3 runs only when the user asks. Then the adjudicator; store `legion council debate-result <debate> --request <request>` as `result` (it carries `"schemaVersion": "council-debate-v2"`, and every new record is written as `council-debate-v2`, never v1) and its outcome as `outcome`; `legion council validate-debate <debate> --request <request>`. `legion council debate-events <debate> --request <request>` prints ordered JSON lines for a viewer; run it after each step.
## IDEATE
When the user asks the seats for ideas; the request has mode `IDEATE`. Round 1 is the blind round with `references/ideate/idea.md` as the instructions; put each idea in the ideas record (`lib/schemas/council-ideas-v1.schema.json`), in folder `legion council record-dir --mode IDEATE --id <id>`. Ask the user, as chair, for any note. For every seat with an idea build `legion council ideas-payload --instructions references/ideate/discuss.md --packet <packet> --seat-payload <that seat's round-1 payload> --ideas <ideas> --lens <lens>` and run it on that seat's model in a fresh session. Store `legion council ideas-result <ideas>` as `result`; `legion council validate-ideas <ideas> --request <request>`; `legion council ideas-events <ideas>` prints the session as ordered JSON lines. Write a synthesis only when the user asks.
## PACKET_ONLY

Fill `assets/external-review-packet-template.md` and validate it with `legion council validate-packet`. No seats run and no record or outcome exists.
