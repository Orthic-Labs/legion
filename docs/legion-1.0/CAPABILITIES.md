# Legion 1.0.1 — Capability successors

Every capability that Legion 0.3.23 provided (including the 26 local commits at `ee742afb`), what provides it in
1.0.1, and the qualification scenario that proves the behavior survived (scenario ids refer to
`IMPLEMENTATION-PLAN.md` §6). Files can be retired; behavior can't be retired silently. A row marked **retired** has a
stated reason and needs no test.

| # | Capability in 0.3.23 | Where it lived | Successor in 1.0.1 | Proven by |
| --- | --- | --- | --- | --- |
| 1 | Independent completion validation against the raw request | Oracle agent, `/oracle` | Oracle deep tier (completion validation); lifecycle state `pending-acceptance` | Q13, Q19 |
| 2 | Bounded review rounds and persistent findings (a finding is withdrawn only by citing the line that disproves it) | `commit/references/review-loop.md`, `legion review-loop` | review skill: at most 2 rounds; findings stored with their anchor in the state store; withdrawal needs a disproving citation | Q19 |
| 3 | Delivery safeguards: frozen scope, verified push, local HEAD equals remote HEAD after push | delivery skill, `legion delivery`, commit manual | commit skill push policy; `pre-push` git hook; post-push readback of remote HEAD | Q06, Q15 |
| 4 | Worker ownership and one integration owner; root-only builds | dispatch skill, Alchemist doctrine | build skill; Alchemist card (code only); plan file lists; scope check at stop | Q12 |
| 5 | Handoff continuity: validated cold-start packet | handoff skill, `legion handoff` | handoff skill; automatic handoff at compaction; `lg-handoff` | Q17 |
| 6 | Audit continuation, gates and evidence | `legion audit continue/gate`, audit journal | unchanged (Rust kept) | Q30 (corpus parity) |
| 7 | Standing orders delivered to every chat, recording only your typed words | `legion-hook` words.rs and transcript.rs at `ee742afb` (relays, scheduled tasks, host notices, cross-session messages and Codex's suggestion prompt are never orders) | `core/hooks/orders.py`, `lg-orders` | Q22 |
| 8 | A named skill must actually be called | `legion-hook` skills.rs | `core/hooks/named_skill.py` | Q23 |
| 9 | Progress checks: stall, open items, "ready" with no read-back | `legion-hook` progress.rs | `core/hooks/progress.py` | Q15 |
| 10 | Claim words need matching tool evidence | `legion-hook` evidence.rs (shadow by default) | stop arbiter + tree-bound evidence (enforced by default); a pending or unrun broker build is `awaiting-run` and never reopens a turn; depth comes from the diff | Q10, Q13, Q34 |
| 11 | Scoped approvals | `legion-hook` approvals.rs | `lg-guard approve`: single use, bound to the exact command or files, expires. Rule changes (loosening policy, unfreezing, amending or confirming acceptance criteria, force-closing a task) go through the owner signer (`core/lib/signer.py`): unsigned from your terminal until a signer is enrolled, refused when unsigned once enrolled | Q07, Q11 |
| 12 | Route and child-lifecycle traces | `legion-hook` JSONL traces | `events` table in the state store; `lg-stats` | — (observability) |
| 13 | Isolated Council challenge | `/council`, council-seat agent | unchanged identity; seat scripts in Python | Q24 |
| 14 | Arcane challenge-pass and single-escalation limits | `deterministic_arcane_control` | bounded escalation: one Sage/Oracle round per decision or tree; more only with new evidence | Q19 |
| 15 | Freeze a diff or scope | `legion freeze*` | `lg-guard freeze`, plan scope check, hunk-id staging | Q12, Q14 |
| 16 | Task contracts and completion records | `legion contract`, `legion completion` | `lg-task` + lifecycle (C05) | Q11 |
| 17 | Work-plan validation | `legion work-plan validate` | plan skill check + `lg-task` | Q12 |
| 18 | Budget and loop limits | `legion budget` | loop guard call budget, failure history, dedupe; after-failure halt for broker runs | Q01, Q03, Q33 |
| 19 | Minimize decisions and commits | `legion minimize` | diff checks (abstractions, knobs, new files) + review simplify pass | Q16 |
| 20 | Skill and catalog inventory | `legion skills`, `legion catalog`, `skills/manifests` | `core/router/catalog.json` + `lg-doctor` | Q25 |
| 21 | Install, bind, host projection, doctor | `legion setup/bind/host/doctor` | plugin install + `lg-install` (with rollback) + `lg-doctor` | Q26 |
| 22 | Skill helper scripts | `legion script <skill>/<x>` | restored `.mjs` (designer, QA), Python helpers (council, foundation, brand-identity), upstream CLIs (SEO, MobileBuildMCP) | Q27 |
| 23 | Research helper | `legion research` | unchanged (Rust kept) | Q27 |
| 24 | Apple build/test/simulator operations | `legion apple` (CLI + MCP) | MobileBuildMCP CLI; `legion apple` for extras | Q28 |
| 25 | Session compat modes (status, brief, file search) | `/session` | `lg-ctx`, handoff, Scout | — |
| 26 | Lessons file | `/gotchas` | learn skill (checks first, `gotchas.md` last) | — |
| 27 | Scheduled supervision | Sentry, `/watchdog`, `/wake`, `legion schedule/daily` | Sentry via the harness's scheduler; no Legion scheduler | Q29 |
| 28 | ScaleDown stop review | `legion-hook` review.rs | **retired**: sent your request and Claude's reply to a third party whenever a key existed; the opt-in decision model in shadow mode replaces it | — |
| 29 | Oracle-receipt stop gate | `legion-hook` main.rs | **retired**: its trigger field never arrives in real sessions; replaced by lifecycle + evidence issuer | — |
| 30 | MCP server (`legion serve`) | `legion-mcp` | **retired**: nothing stays running | — |
| 31 | Portable Agent Plugin projection | `engine/assets/legion-plugin` | **retired**: the repo root is the plugin for every harness | — |
| 32 | `legion sweep` | Rust command | **retired**: no caller in any kept skill; reintroduce on demand | — |
| 33 | Designer reminder after UI edits; the stop asks for a rendered capture | `legion-hook` designer.rs | `core/hooks/designer.py` (reports to the stop arbiter) | translated Rust cases in `tests/core/test_ports.py` |
| 34 | Skill-start records; failed-build and commit nudges | `legion-hook` routing.rs | `core/hooks/skill_records.py` | translated Rust cases in `tests/core/test_ports.py` |
| 35 | `legion comments` and the no-comments ratchet | `engine/bins/legion/src/commands/comments/` | unchanged (Rust kept; `comments` is on the C09 keep-list) | its Rust tests, `commands/comments/tests.rs` |
| 36 | ScaleDown Classify call (commit classifier client) | `legion-hook` classify.rs | `core/lib/scaledown.py` `scaledown.classify()`, ported before `classify.rs` is deleted; `decide`'s backend, commit classifier only, shadow mode first; accuracy test of 40 labelled commits (at least 18 of 20 repeats flagged, at most 2 of 20 non-repeats) before it turns on | L04's accuracy test |
