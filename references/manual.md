# Legion 1.0.1 manual

As of 2026-12-04. Base: `ee742afb` (Legion 0.3.23 plus 26 local commits) and tightloop 1.2.0.
Status: 1.0.1 is not landed. It lands as a tag on `main` after integration and qualification.
Companion files: `docs/legion-1.0/ARCHITECTURE.md` (the design), `docs/legion-1.0/CAPABILITIES.md` (every old
capability and its successor), `docs/legion-1.0/MIGRATION.md` (what changes for you), `contracts/` (C01 to C14).

Lines that depend on a section 18 ruling of the Unified Agent Architecture R5.2 pack carry "(assumed, pack
recommendation; ruling pending)" and a `[ruling N]` tag. They are proposals until Adrian rules.

## 1. What Legion is

Legion is one product, one repository and one plugin. It is the agent system: domain-neutral roles, the router, the
review processes, Guard (the hook engine) and the tools. Its engineering core was tightloop's Python code, hardened and
renamed; that Python was retired on 18 December 2026 and the core is Go. Skills are grouped by domain in a skill library. Legion retains the skill library and its qualified host discovery surfaces; the old Membrane selection proposal is superseded. See the [canonical product ownership boundary](../docs/LEGION-CANONICAL-SSOT.md#current-product-ownership-boundary).

Legion is self-contained. Anything optional (Blueprint, the decision model, the owner signer) reports `unavailable`
instead of passing. Nothing stays running: no MCP server, no monitors, no background process.

## 2. Install

The repository root is the plugin for every harness. Tools live in the top-level `bin/` and are called by bare name
(`legion verify`). Skills contain no harness-specific paths.

| Harness | Install | Fidelity |
| --- | --- | --- |
| Claude Code | Load the repository root as the plugin. `bin/` is on `PATH`. Roles are generated as subagents. The always-on cost is reported by `claude plugin details` | High; qualified live (required) |
| Codex | Harness-native install. `legion install path` for the tools and `legion install git` for git hooks. Generated agents | Medium; payload-tested, live on first use |
| Antigravity | Harness-native install; router line through PreInvocation | Medium; payload-tested, live on first use |
| Muse | Harness-native install; roles inline | Medium; payload-tested, live on first use |
| CodeRight | Native; speaks C04 directly (`legion hook coderight <event>`). The Python `core/hooks/run.py` and the import of `core` as a library were retired on 18 December 2026 | Exact, when its entry point lands |

Windows is first class. `legion install path` writes `.cmd` shims and copies. It never makes symlinks. The hook command
resolved the interpreter as `py -3`, then `python`, then `python3`; retired on 18 December 2026, it runs the installed Go `legion hook` with no interpreter. State lives under `~/.legion/` on every platform.

`legion install git` chains Legion's `pre-commit` and `pre-push` hooks into the repository's existing git hooks. It does
not replace `core.hooksPath`. `legion install git --rollback` restores the previous value. `pre-1.0` plus `legion install`
rollback is the way back.

`legion doctor` reports repository, binding and state health. It shows "rule changes unsigned" while no owner signer is
enrolled.

## 3. The ten roles

A role is three files in `roster/<role>/`:

- `agent.yaml`: the typed manifest (id `legion:<name>`, kind, revision, `model_requirements`, tool classes, isolation,
  triggers, can and cannot, escalation, required and conditional skills by library id and version).
- `SOUL.md`: identity, voice and instruction boundaries. Always loaded. At most 1 KB.
- `DOCTRINE.md`: `## Method` (at most 8 bullets) and `## Output contract` first, then long-form doctrine loaded on demand.

The role card `adapters/cards/<role>.md` is generated from the three files and is never edited by hand. Roles are
function names, never domain names.

| Role | Kind | Job | Attached when |
| --- | --- | --- | --- |
| `legion` | agent: lead | Reads intent, routes, owns delivery state and the final report | Always; its card is the session-start rules |
| `scout` | agent: investigator | Read-only investigation with sources; answers with path:line | Only when direct search or a bounded read won't do |
| `alchemist` | agent: doer | Bounded implementation of one slice inside the scope it is given | Independent slices run in parallel (at most 4) |
| `alchemist-specialist` | agent: doer | Implementation where a mistake would look right but be wrong | A risk tag on a slice, or one failed Alchemist attempt |
| `oracle` | agent: reviewer, two modes | Light for low-risk hunks; deep for high-risk hunks and completion validation against the raw request. Never reviews its own fix | L2 review; L3 completion; explicit `/oracle` |
| `sage` | agent: planner | Design and reassessment of material unresolved calls | L3 before implementation; loop-guard halt; explicit request |
| `council` | workflow; step agent `council-seat` | Isolated challenge over a frozen packet. Advisory | Explicit `/council` only |
| `sentry` | workflow; step agent `sentry` | Scheduled, mechanical checkpoints through the harness's scheduler. No judgment | Explicit `/watchdog`, `/wake` |
| `arcane` | module | Router: reports role, intent, risk and conditions; response policy; may abstain | Every prompt and first edit |
| `guard` | module | Hook engine: allow, deny, ask, halt; evidence; stop arbiter | Every event |

Each decision gets at most one Sage round and one Oracle round per tree. A further round needs new evidence: a changed
tree, a new failure signature, or a new requirement from you. A finding is withdrawn only by citing the line that
disproves it. Model tiers (`mechanical-cheap`, `balanced-executor`, `frontier-judgment`) are capability tiers the host
resolves, not vendor model names.

**Extension.** A personal agent may extend a role by id and revision. It may replace the soul, add skills, narrow
tools and raise model requirements. It may not replace the doctrine, remove a required skill, weaken a verification
token, widen the tool ceiling or add a mode (C03-R12).

**Host rules.** The engineering rules the 0.3.23 role cards carried are not in any role file. Workers run no builds,
tests, installs or re-pins. The integration owner checks after coding. Workers make no commits or pushes. These rules
sit in the engineering skills (`build`, `commit`, `verify`) and in the host rules block of the Claude Code and Codex
adapter templates.

**Default executor.** No subagent launches because a skill mentions one. Locate with deterministic search; inspect a
known file on the main thread; extract errors from a saved log; use Scout only when two direct searches did not
answer it.

## 4. Skills and domains

| Location | What it holds | Exposure |
| --- | --- | --- |
| `library/<domain>/<name>/SKILL.md` | Domain and method skills. Each carries `version`, `effects`, `host_requirements` and `phone_capable` | Domain tier; core skills always listed with short descriptions |
| `skills/<name>/SKILL.md` | Agent commands: `alchemist`, `oracle`, `council`, `watchdog`, `wake`, and five alias stubs | User-invoked or role-invoked; alias stubs cost no context |
| `tools/<name>/` | Helper code, called by a bare `bin/lg-*` launcher | Never library content |
| `library/manifest.json` | Generated skill inventory, read by the router | Generated at integration |
| `adapters/plugin/library.lock.json` | Digest-pinned generated copy of the library for the plugin | Generated at integration |

The library domains are `core`, `engineering`, `design`, `writing`, `research`, `marketing` and `operations`. Platform
skills (`ios-development`, `macos-development`, `android-development`) are engineering skills loaded on `paths:` globs.

The skill library is public (assumed, pack recommendation; ruling pending) `[ruling 1]`. The library holds no
executable file outside `assets/` (C02-R15). A skill's SKILL.md body is at most 6 KB; it is the index, and depth lives in `references/`.

**Aliases.** Old commands keep working through stubs that route to the new skill: `debugger` to `debug`, `dispatch` to
`build`, `tasklist` to `plan`, `delivery` to `commit`, `gotchas` to `learn`. The stubs are user-invoked only.

**Frontmatter (C02).** Top-level keys are only those the harness recognizes. Legion keys sit under `metadata.legion`.
Descriptions are at most 200 characters for always-tier skills and 140 for domain-tier.

## 5. Routing: role, intent and risk

Arcane decides four things and no skill:

- **role:** which role attaches, or none.
- **intent:** `design` (the work is to decide) or `do` (the work is to carry out).
- **risk:** `L0` to `L3`, set from the diff and never from words.
- **conditions:** `domain`, `critical_path`, `failure`, the task facts a role's conditional skills name in `when` clauses.

A `design` route runs no jury by itself. A `do` route runs no ceremony. A second round needs new evidence. "Just do it"
skips planning ceremony, never a security or verification gate: a first edit to a critical path raises risk to L3.
The hook line is at most 300 characters and names no skill. `legion route` prints the structured route.

## 6. The hands-off loop

Guard enforces at the event and at the boundary. Hooks act when a command, edit, failure, claim, commit or compaction
happens. Git hooks and the build broker enforce again where hooks can be bypassed.

- **Failures.** Legion refuses no run after a failure. Three repeats or an A-B-A-B
  cycle can trigger a warning. Repeated warnings can halt the run & produce a stuck report. For Go tests,
  the guard compares failing test names & assertion text, ignoring line numbers & elapsed time.
  A passing rerun clears prior failures for the same Go package set. A passing filtered rerun clears
  its matching filter & individual names in a simple `TestA|TestB` selection. It preserves failures
  from broader runs, other packages & unrelated filters.
- **Builds.** Any command that compiles goes through the broker, whatever its rung. Receipts are asynchronous and
  tree-bound. Nothing polls. A repeat of an expensive build on identical inputs is refused with the previous result.
- **Stop.** One stop arbiter decides per turn. It reopens a turn at most once per human turn, shared by every module.
  The second stop is allowed and recorded as `unverified`. A pending or unrun broker build never reopens a turn.
- **Interruptions.** Legion almost never asks. It denies with a reason and the agent finds another way. Work that
  destroys data or spends money is brought to you.
- **Standing orders.** A prompt beginning "from now on", "always", "never" or "standing rule" (or `/order`), typed by
  you, is stored and delivered to every session. Relays, scheduled tasks, host notices and cross-session messages are
  never orders. `legion orders` lists them.

Hooks are not a sandbox. Agents, the broker and build jobs run as one user, so every control is detection until an
owner boundary exists outside the agent's reach. Receipts stop accidents, not a determined agent.

## 7. Lifecycle

Task state lives in the state store (SQLite, WAL mode, opened by the Go store in `internal/state`; the Python store was retired on 18 December 2026), at `<git-common-dir>/legion/state.db`.
The states are `active`, `implemented`, `verifying`, `awaiting-run`, `verified`, `pending-acceptance`, `complete`,
`failed`, `blocked` and `halted`. C05's transition table is the source. Stopping is not completing: a session may stop
in `blocked`, `halted`, `awaiting-run`, `pending-acceptance`, `verified` or `complete` and report that state honestly.

Only you confirm manual criteria and amend acceptance criteria (`legion task confirm`). The agent's attempt is denied and
recorded. A changed criterion invalidates evidence. An edit to an affected path invalidates the rungs that covered it
and moves the task back to `active`.

Rule changes (loosening policy, unfreezing, amending or confirming criteria, force-closing a task) run through the owner
signer when one is enrolled, or from your terminal (`legion guard`, `legion task`) while it is not. Builds never need a signature.

## 8. Verification ladder, evidence and push policy

| Rung | What it proves |
| --- | --- |
| R0 | Deterministic, non-compiling checks. In a managed repository: the gate's Class A (`gate preflight`), which Legion reads and does not re-run |
| R1 | Fast incremental diagnostics on affected files, through the seam |
| R2 | Focused behavioral tests on the affected scope |
| R3 | Full integration or release verification, through the broker or, with `push.qualification: ci`, a CI run verified for the pushed tree |

A rung that cannot run is `not-run (unavailable)`, never a pass. Status names the highest rung proven (`verified@R0`).

| Depth | Completion requires | Push requires (default `push.policy: by_depth`) |
| --- | --- | --- |
| L0 docs or non-code | R0 on changed files | same |
| L1 localized code | R0 and applicable R1 or R2 | same |
| L2 substantial | R0 to R3 | R3 on the pushed tree |
| L3 critical | R0 to R3 and Oracle deep completion validation | R3 on the pushed tree, issuer-verified |

A repository may tighten this (`push.policy: r3`) and never loosen it below the table. Push depth is the highest depth
among the commits pushed.

`push.qualification` is `local` by default: R3 is verified locally before the push. For public CI-qualified
repositories it is `ci`: the push needs R0 and the commit's tree identity, and R3 is the CI run verified for the pushed
tree, required before delivery (`gh pr merge`, `gh release create`, a publish command, an install). `pre-push` enforces
the first; the delivery rule of `bash_gate` enforces the second.

Evidence binds the source revision, the working-tree id, the task id and a digest of its acceptance criteria, the policy
and command digest, the toolchain and environment digest, the result per rung, the timestamp and freshness window, the
issuer, and any artifact hash. The limit of receipts is stated: every build job can read the broker's signing key.

Oracle is optional independent assurance for Completion Validation, and never a delivery gate. A claim of done needs the
evidence for the task's depth, or the turn reopens once. Status is `unverified` when a check cannot run.

## 9. Budgets (checked in CI)

| Budget | Limit |
| --- | --- |
| Always-on plugin cost, `claude plugin details` | at most 1,000 tokens |
| Session-start rules | at most 1.2 KB |
| Standing orders | at most 4 KB; past it a visible warning, never a silent cut |
| Router line | at most 300 characters per turn |
| Blueprint status line (separate budget) | at most 400 characters |
| Role card body (generated) | at most 1.5 KB |
| `SOUL.md` | at most 1,024 bytes |
| Generated agent, with host rules | at most 2 KB |
| SKILL.md body (library and `skills/`) | at most 6 KB |
| Hook latency, per host (Mac and Dell) | p95 at most 150 ms; a single stop at most 2 s |
| Aggregate hook overhead | at most 3% of task wall time, on the qualification task set |
| Background processes, MCP servers, monitors, pip dependencies | 0 |
| Comments in new files | 0 lines (the no-comments ADR) |

A budget that fails stops the build. No token in a command, variable or approval waives it.

## 10. Not in 1.0.1

- No new agent role beyond the ten, and no role per domain.
- No skill selection and no skill catalog inside Legion.
- No executable code in the skill library.
- No mandatory MCP server or persistent process.
- No mandatory model-based routing.
- No second verification system beside the ladder and the broker.
- No ScaleDown stop review, no Oracle-receipt stop gate, no `legion serve`, no portable Agent Plugin projection,
  no `legion sweep`.
- No compiled hook launcher until the Python hooks measure a need (retired on 18 December 2026: the hook is now the compiled Go `legion hook`).

## Not verified

- Hook latency on either host. No Python measurement on the Mac or the Dell was made for this manual (the Python hooks were retired on 18 December 2026).
- Whether `claude plugin validate --strict` accepts `./library/<domain>/` skill roots.
- Whether `claude plugin details` counts library skills the same as `skills/` skills.
- Whether text injected at SubagentStart reaches a subagent (spike in L01).
- Whether Claude Code's "ask" stops an agent in bypass-permissions mode. No rule depends on an "ask".
