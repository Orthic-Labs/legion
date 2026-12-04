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
CHILD_AGENTS_MAX: 7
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

At most two rounds per artifact state; a changed artifact makes an earlier verdict stale. Never re-run on unchanged material.

## Round, in short

Capture the working-state baseline first. Then: request with the verbatim user intent and `transcriptRef`; `lg-council digest` into `packetDigest`; six seats in parallel from `lg-council mix <type>` and `lg-council seats`, each payload from `lg-council seat-payload`, checked with `lg-council check-isolation`; the adjudicator; the read-only assertion against the baseline; `lg-council validate-record <record> --request <request>`; report with attribution and dissents; fixes by the owner; hand off the next state. NIM seats run `lg-council nim-seat`. Fewer than four seats returned is DEGRADED with no record; a failed seat is never replaced, simulated or relaunched on another model.

## PACKET_ONLY

Fill `assets/external-review-packet-template.md` and validate it with `lg-council validate-packet`. No seats run and no record or outcome exists.
