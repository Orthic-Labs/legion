# For the Legion agent: the shared intelligence service

6 December 2026, R11 (every ruling given; R8, R9 and R11 change none; the R9 and R11 lines below are proposals awaiting Adrian's approval). One document for the Legion agent, to commit at `docs/architecture/decision-service-handoff.md`. If an earlier copy of the decision-service common file sits in this repository, it becomes a one-line pointer to RightKit. The Unified Agent Architecture (`unified-agent-architecture.md`, R5.2) is a different document and is left alone. Legion already has the caller this architecture needs: `legion decide` sends typed questions and reads probabilities. The ask is one more backend, and no change to what Legion decides.

It does not change Legion 1.0.1's plan or contracts until Legion's own owner edits them. It is not permission to build, run, publish or push. Confirm Adrian's words with him; a document carries no approval.

Read at: Legion `287a41f2`; the paths named below were confirmed again at `e51508d` on 6 December. Section numbers without a file name are those of RightKit `docs/DECISION-SERVICE.md` (R11).

## Commit

| Pack file | Commit as |
|---|---|
| Canonical architecture, evidence and binding | Not copied here. Read `docs/DECISION-SERVICE.md`, `docs/DECISION-SERVICE-EVIDENCE.md` and `docs/INTELLIGENCE-CONTEXT-BINDING.md` in RightKit at the commit and SHA-256 the pack `README.md` gives |
| This file | `docs/architecture/decision-service-handoff.md` |


## What changed in R5 to R11 for you

- The common files live only in RightKit now; this repository keeps only this handoff.
- The architectural name is the shared intelligence service; crate, method and file names are unchanged.
- Every request names a question **family**. A family registry in RightKit sets its content class, allowed backends and where it hands up; the hosted backend refuses by registry, whatever a caller declares.
- Hosting gains the **always-on computer**: the Linux box runs `pulse-engine` as a service and is placed first for work it is eligible for (Prana C48). It needs no local decision model (R7: OD9 withdrawn). Desktops keep the visible-app rule. There is no duty lease (Prana C17).
- R7 (Adrian's rulings, 4 December; no ruling is left open): Prana alone owns the task list, and other apps receive work from Prana and report through their own channel (B1); the embedder is EmbeddingGemma 2, each record embedded once and its vector synced (binding section 7); RightKit's sync service on Cloudflare is the sealed carrier, Drive until it passes a two-device test; nothing calls a cloud model in the background, and what a family cannot settle becomes visible work for Prana's agent.
- R8 (review of 5 December; no ruling changed): the work side now uses RightKit's own task, duty and rule records (Pulse `docs/architecture/intent-and-work/`); standing decisions for a repository are written into its contract and its rules file (edited at the `docs/agent-rules/` sources and synced), with an issue, as the workspace rule already requires. That is how Legion and every other agent in a Claude Code or Codex chat is told; Membrane still attaches nothing to those chats (C-M1, 29 October). Prana prepares the lines; the repository's owning chat writes them.
- R9 (research review of 5 December; proposed, no ruling changed): nothing changes for Legion's typed questions. For reference, origin is now fixed at write and inherited across the three layers (binding section 4b).
- R11 (consolidation of 6 December; proposed, no ruling changed): nothing changes for Legion's typed questions. LG-D7 below adds two small things about evidence.
- Datasets carry provenance, and forgetting reaches training rows, exports and shadow journals.

## What Legion has today

| Piece | Where |
|---|---|
| `legion decide`: yes or no, pick one, ordered score, over up to 48 items a call | `cmd/lg-decide` (the Python `bin/lg-decide` was retired on 18 December 2026); `library/core/decide/SKILL.md` |
| Backends `off`, `auto`, `scaledown`, `subq`, `typesafe`, `openrouter`, `scaledown-or`, `cloudflare`, `systemone` | `internal/decide` (the Python `core/lib/lg.py` was retired on 18 December 2026); C08 |
| `systemone` defaults to a loopback address | `internal/decide` (the Python `core/lib/lg.py` was retired on 18 December 2026) |
| ScaleDown serves the commit classifier only, opt-in, shadow first | C07-R07, R13, R14 |
| No model call on any hook event except three opt-in paths | C07-R06 |
| The accuracy test has not run; the labelled commits are not Legion's | C07, open items |

## What stays exactly as it is

- Legion owns its questions: what counts as a repeat, a risk, a flaky test. The service never supplies them.
- ScaleDown remains the commit classifier's backend, under C07-R07, until the local decider passes `legion decide commit-accuracy` on the labelled commits. The common file names this exception E1: it is the only path by which code reaches a hosted provider, with exactly C07-R14's payload: the diff cut at a stated size and the matching corpus rows, opt-in, shadow first, never from a hook.
- Hooks make no network call. A call to a local service on the same machine is still a model call, so C07-R06 covers it unchanged.
- Legion holds no model, no weights and no label file.

## Asks

### LG-D1. One backend that reaches the shared service

Add a backend to `decide` that sends the same typed questions to the RightKit decision service on the machine. C08's backend list is a contract, so this is Legion's edit to make.

It reaches the service through the RightKit client (RK-D10): a small CLI that speaks JSON on stdin and stdout, bundled by every host app. That is OD6's default, and it means Legion never needs Pulse. If a resident answers, the client asks it. If none does, the call is a one-shot: the model loads, answers and exits, and nothing is left running. That is slower per call, which suits the commit classifier and not a hook.

If no model is installed, or the client cannot be found, the backend reports "unavailable", as `ARCHITECTURE.md` already says optional inputs do. It does not fall back to a hosted provider on its own. Requests carry priority `background` unless a person is waiting on the answer.

### LG-D2. The accuracy test decides the switch

The commit classifier moves from ScaleDown to the local backend only after `legion decide commit-accuracy` passes on it. That is journey D-J6. Until then both may run, the local one in shadow.

### LG-D3. Data for the spike

Tell the Prana lead where the labelled commits and the corpus rows live and who holds them; C07 says they came from the HR chat under master v6, E5. DS-1 scores every arm on Legion's own question with them. The hosted arm sees them only if Legion's existing ScaleDown opt-in is on. Counts and scores only leave the machine.

### LG-D4. Question design feeds the manifest guidance

`library/core/decide/references/question-design.md` already says how to write a question a decision model answers well. The service's manifest guidance should say the same thing once, so point the Prana lead at it and note any rule that turns out to be backend-specific.

### LG-D5. Pin the schemas

When RightKit publishes the JSON Schemas for the typed-questions request and result (RK-D1), pin them in the client and add one contract fixture. The shapes match what `legion decide` builds today.

### LG-D6. Registry entries (R5)

Register `legion.commit_classifier` with `content_class = code` and exception E1 as its only hosted permission, and Legion's other `legion decide` families as local-only. The hosted backend then refuses anything else from Legion by registry, whatever a request declares.

### LG-D7. Receipts and an independent check (R11, proposed)

- **Qualification receipts are evidence.** A gate result Legion produces is kept by reference as Ledger evidence, with the commit and graph generation it was run on, so that a standing decision's check and a later drift finding can cite it (journey N-J5).
- **An independent check where no typed check exists.** For delegated work that cannot be undone and has no typed check, a second pass in a clean context reviews the result against terms agreed before the work began (Pulse intent-and-work `04` section 4, item A25). Legion is the natural place for it on engineering work. It is not applied where a typed check already decides.
- The regression journeys and the evidence bundle are in RightKit `docs/QUALIFICATION.md`. Legion still holds no task authority of its own.

### LG-D8. What the rest of this architecture asks of Legion (6 December)

The Legion documents Adrian approved on 6 December carry a section for this, "what the Prana, Membrane and RightKit architecture asks of Legion", in `LEGION-INTEGRATION.md`, items PL1 to PL15. That section is the working copy for the Legion agent. In short: a skill is never admitted by rule; `legion task` is a run's record and not a second task list (ruling B1); Membrane attaches nothing to a Claude Code or Codex chat (C-M1); gate results reach Ledger by reference; an order comes only from a person's own typed turn; a key pin and a receipt name their algorithm; a skill's digest is checked when it is loaded; product pilots inside Pulse follow Pulse's own test rule.

## What Legion does not do

- Host a resident. An open app does; Legion is a caller, by resident or by one-shot.
- Send code to a hosted provider through the shared service. E1 stays on Legion's own backend, and if it ever moves onto the service it keeps C07-R14's limits and gains the service's payload check.
- Use the service's answer to approve anything. `auto`, `yes` and `no` keep the meaning the `decide` skill gives them, and destructive actions stay behind Legion's own confirmation.
