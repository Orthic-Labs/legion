# Council debate, part 2: the room in Prana

Status: design, nothing built. Part 1 (`COUNCIL-DEBATE.md`) is built in Legion and is the contract this part reads.

## What this is

A page in the Prana hub where a Council debate plays out seat by seat, and where the user chairs it: reads the cards, sees where the seats clash, answers a question or pins a constraint between rounds, and asks for one more exchange.

Prana draws the room and carries the chair's words. Legion keeps every rule: which seats continue, which moves count, what caps the outcome. Prana never recomputes any of it.

## The seam

Legion writes one file per debate, the debate record (`council-debate-v1`), and grows it step by step. One command turns that file into ordered events:

```
legion council debate-events <debate.json> --request <request.json>
```

It prints one JSON object per line. Every line has `seq` (1, 2, 3, …), `type` and `debateId`. The stream is prefix-stable: after the record grows, the earlier lines come out unchanged and new lines follow. So the hub keeps the last `seq` it drew, re-runs the command when the file changes, and draws only the lines after it. No socket, no daemon, no new runtime.

| Event | Carries | The room draws |
| --- | --- | --- |
| `debate.opened` | `options`, `seats` (lens, stance, side, status) | The table: one place per seat, the options across the top |
| `round.started` | `round`, `kind` (`BLIND` or `EXCHANGE`), `seats` for an exchange | A round divider; in an exchange, which seats are still at the table |
| `seat.card` | `lens`, `thesis`, `cheapestTest`, `options` (score, ruinRisk, door per option) | The seat's opening card with a score per option and its ruin and door marks |
| `crux.opened` | `kind` (`SPREAD` or `FALSE_UNANIMITY`), `option`, `spread`, `high`, `low`, `question` | The clash: the two seats, the option and the question between them |
| `chair.note` | `afterRound`, `text` | The user's own note, in the user's words |
| `seat.rebuttal` | `lens`, `to`, `text`, `conditionsForYes` | A reply addressed from one seat to another |
| `seat.conceded` | `lens`, `to`, `point` | The point a seat gives up, attached to its rebuttal |
| `seat.moved` | `lens`, `option`, `from`, `to`, `evidence`, `counted`, `reason` when not counted | A score change. `counted: false` is drawn struck through with the reason |
| `verdict.ready` | `verdict`, `outcome`, `resolution`, `leader`, `means`, `spread`, `cap`, `capReasons`, `preconditions`, `dissents` | The result: the outcome, why it was capped, the conditions, and each dissent in the seat's words |

Seats are named by lens (`red-team/offer:demand-skeptic`), never by model. The room shows the role name; the model stays in the record for the audit trail.

## What the chair can do

Each action is the user's own and is written to the record by the engine, not typed by an agent.

1. **Add a note** between rounds. It is stored in `chair[]` with `afterRound` and becomes evidence the seats may quote in the next round.
2. **Ask for the second exchange** after round 2. Legion allows two exchange rounds and no more.
3. **Stop** and go to the verdict.

Out of scope for the first build: swapping a seat mid-debate, promoting a precondition to a task, and editing a seat's card. Legion has no rule for the first and third, and the second belongs to the task ledger once the room exists.

## Who runs the seats

A debate is convened by a Legion session, on the user's `/council debate`. That session launches the seat models and writes the record. The first build of the room is a viewer and a chair's desk for a debate some session is running: the hub watches a debates folder, and a chair action is written where the convening session reads it before the next round.

Starting a debate from the hub itself needs the resident engine to run the convener's steps. That is a second build, after the room has been used on real debates.

## Shape in the hub

- A nav item beside Chat, since both are agents talking; working name "Council".
- The page lists debates (question, outcome or "round 2 running") and opens one into the room.
- `hub/src/views/Council.tsx` with its stylesheet, registered in `hub/src/App.tsx` like `Chat`.
- One Tauri command that returns the event lines for a debate, routed to the engine like the `chat_*` commands in `hub/src-tauri`. The engine finds the installed `legion council` and the debates folder; if Legion is not installed the page says so and shows nothing else.
- A setting to turn the page on, off by default, as every hub feature has.

## Open decisions for Adrian

1. **Where debate records live.** Decided: `<legion home>/council/debates/<debateId>/`, holding `request.json`, `debate.json` and the seat payloads. `legion council record-dir --mode DEBATE --id <debateId>` creates and prints it (COUNCIL-DEBATE.md, "Where records live"), and the hub watches this one folder.
2. **How a chair note reaches a running session.** Recommended: the engine appends it to `debate.json` and sends the convening chat a Pulse chat message naming the debate; the session reads the record before building the next payload.
3. **Mockup first.** The hub rule is that a changed screen is compared with an approved mockup. The room needs one before code.

## Proof this part must show

End-to-end journeys only, per the Prana rule: open a finished debate and see every event of its stream drawn in order; follow a debate while its record grows and see only the new events appear; add a chair note and see it in `debate.json` and in the next round's payload; an uncounted move is visibly not counted; with Legion absent the page states it.
