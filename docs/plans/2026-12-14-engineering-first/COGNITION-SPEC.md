# Cognition — executable cognitive middleware

**Proposed specification · 15 December 2026 · Successor to Context-Thinking / Groundwork / Reflect**

**Integration baseline:** `Orthic-Labs/legion` branch `claude/lucid-ritchie-0o8nnt`, revision `7a8d91026735a4de7b83f6c22219768d267a7e96`. This is a capability specification for the existing Engineering First workstream, not a replacement architecture for Legion, Membrane, Prana, RightKit or RustRight. It is proposed for owner approval. Its interfaces and acceptance cases are implementation requirements once approved; they are not assertions that the functionality already exists.

## 1. Purpose and success condition

Cognition is an always-enabled, event-driven middleware layer around a working model. Its purpose is to improve the model's actual answers and actions: understand the request, retrieve what is missing, choose appropriate reasoning and working methods, challenge material assumptions, recover from failure, and verify that the result answers the original request before calling it complete.

The model continues to do the work. Cognition supplies the discipline that should not depend on the model remembering a skill, choosing to call a thinking tool, or accurately grading its own answer. It applies to research, factual answers, operations, design and engineering, not only software development. It operates with both strong reasoning models and cheaper models that benefit from more explicit scaffolding.

**Always on means automatically connected to every supported host session and relevant event. It does not mean every event invokes another model, a web search, a verification command, or a durable workflow.** The normal path is a fast deterministic no-op. Intervene when there is a concrete reason and a proportionate useful next action. The user must not need to invoke `/reflect` for the protection or assistance to exist.

Success is a measurable improvement in task fidelity, grounded answers, recovery and completion, without disproportionate latency, token cost, interruptions or engineering complexity. Passing schema checks, registering hooks, generating route records, or writing better instructions is not sufficient.

### Non-goals

- No new agent role, resident daemon, autonomous supervisor, model gateway, scheduler, MCP server or second skill router.
- No mandatory external sequential-thinking calls, generic recursive self-critique, always-on Council, or review of reviews.
- No second task database, `.reflect/` ledger, evidence authority, authentication system, policy pack hierarchy or duplicate Guard.
- No capture or persistence of private chain-of-thought. The state consists of concise externally useful claims, assumptions, decisions, observations and obligations, never hidden reasoning transcripts.
- No installation of Python Pydantic, n8n, LangChain, LangGraph or DSPy into the production Go path merely to reproduce capabilities already present.
- No rewriting the Audit or Gate, moving skills to Membrane early, or changing other product architectures during this initial engineering work.
- No claim that a model or a local hook can guarantee truth, provide a complete security sandbox, or prevent delivery of text already streamed by a host.

## 2. Historical baseline and restoration mandate

| Baseline | What is worth retaining |
|---|---|
| Context-Thinking, July 21 (`dc8ab150`) | One combined interface for deliberate reasoning checkpoints and bounded Context7 retrieval. Workspace rules selected it automatically for complex work. |
| Groundwork (`df1e09bf`) and Reflect (`cf895130`) | Evidence anchors, unverified assumptions, retrieval when facts rather than reasoning are missing, bounded chains, contradiction with memory and documentation provenance. |
| Reflect v1.1 | Isolated checkpoint state, explicit assumption closure, version-sensitive retrieval, bounded/lossless documentation pages, no persisted thought prose. |
| Reflect v2 (`5f239b777`; master specification at `e4be4317`) | Hooks-first operation, typed claim and evidence records, failure fingerprints, bounded interventions, version-pinned docs and verification before signoff. |
| Arcane, August–December | Lightweight rules-first routing, risk and intent, proportional verification, Brief/Minimize, one falsification pass, no unnecessary approval questions and bounded stop intervention. |
| Current engineering refit, E14-18–25 | Grounding and material assumptions in skills and session-start rules, the existing lifecycle and Guard as implementation foundations. |

The original Reflect design deliberately placed enforcement before optional model-initiated tools. Preserve that distinction. E14-18's restored instructions and engineering references are useful guidance, but do not alone constitute a restored executable capability.

### Historical defects to correct, not port verbatim

| ID | Defect observed in historical source | Replacement acceptance condition |
|---|---|---|
| HIST-01 | The generic hook returns `noop` on missing `run_id`. Its Claude hook fragment does not itself establish a run or translate all neutral replies. | The host establishes session/turn identity automatically. A necessary checkpoint cannot silently disappear because the model omitted an ID. Unsupported inputs degrade explicitly. |
| HIST-02 | The hook emits neutral `{action: ...}` and exit 1 on a block, not a proven host-specific blocking response. | Each adapter is qualified against the actual host protocol, including an observed refusal/reopen, not just a successful process exit. |
| HIST-03 | Gate checks count evidence items and passing checks without establishing that each required criterion was proven. | Required outcomes are identified individually, bound to specific evidence and evaluated for completeness. An unrelated green check cannot substitute. |
| HIST-04 | `ReflectCore` accepts caller-supplied claim updates, executor names, check statuses and hashes. | Agent reports are claims. Trusted observation and verification records can only originate at the appropriate observed execution boundary. |
| HIST-05 | Freshness can depend on a caller-provided workspace hash or invalidation key. | Effective input identity and invalidation derive from live sources and actual dependencies, not a model-supplied hash. |
| HIST-06 | The old evaluation baseline describes intended future measurements, not comparative proof. | Compare working implementations on matched, independently graded tasks before claiming improvement. |

The historical v2 master specification is a donor and regression reference. Its durable store and transport layout are superseded by the existing Orthic owners; its behavioral value is not retired merely because a file or MCP server was deleted.

## 3. Architectural ownership

Cognition is a logical capability with one reusable implementation. During Legion's Go migration it is developed in the existing Legion module and invoked through existing entry points. After Z1, the executable tooling, skill references, hooks and packaging move once with the shared library to Membrane under Z2; Legion retains Arcane and the other role definitions, identities, authority and doctrine. No premature transfer and no permanent second copy. CodeRight and Prana consume the same capability through supported native host/CLI interfaces; external agents use the existing supported adapters. Physical relocation does not change logical authority.

| Owner | Owns | Does not own |
|---|---|---|
| Arcane (Legion role doctrine) | Cognitive policy, intent, risk, conditions, proportional reasoning and response posture | Domain reasoning, skill catalog, permission grants, actual stop decision |
| Cognition (executable middleware) | Automatic checkpoints, claim/source classification, material assumption handling, feedback and bounded cognitive intervention | Domain execution, independent completion authority, task scheduling, new policy authority |
| Legion lead / working model | Interpret and carry out the user's authorized request; select methods through current capability resolution; decide ordinary reversible implementation choices | Self-certifying evidence, waiving owner policy |
| Guard | Objective permission, scope, effect, evidence and stop enforcement using existing mechanisms | General semantic quality judgment or a duplicate model supervisor |
| Decide | Typed optional model judgments through the existing Go client | Deterministic certification, authority widening, silent external egress |
| Membrane | Context, memory, grounding sources, shared skill library and existing evidence access/ownership after the transfer | A duplicate cognitive policy or build scheduler |
| Oracle / Sage | Risk-proportional independent completion assurance / material unresolved architectural decisions | Mandatory routine review, redundant test execution, recursive escalation |
| CodeRight / external harness | Invoke middleware at actual host boundaries, provide observations and apply supported decisions | Pretend unsupported events or control exist |
| Prana | Durable persistent work, scheduling, interruption and resume where authorized | A second cognitive engine or evidence store |
| RightKit / RustRight | Real shared enforcement boundaries, native QA, build admission, tool outcomes and artifact qualification | Agent cognitive policy or another workflow controller |

One fact, one owner, one enforcement point. Cognition may ask Guard for the status of a prerequisite but never implement a second shell gate. Arcane supplies route conditions; Membrane selects skills under its catalog policy. Cognition must not bypass C07 by naming skills in an Arcane route. Engineering instructions remain in the engineering skills. Cognition is responsible for making material checkpoints happen and feeding the working model useful corrections, not duplicating those instructions.

## 4. Operating model

### 4.1 Three stages, one event-driven capability

```text
Host receives request
  -> PRE: intent + current authority + proportionate context/grounding/approach
  -> Working model and tools (ordinary native execution)
       -> CHECKPOINT: relevant result, uncertainty, drift, failure or contradiction
       -> resolve fact / test assumption / correct action / continue
  -> POST: actual requested result + evidence + remaining obligations + response quality
       -> allow / targeted correction / honest incomplete status
  -> Host delivers or resumes within its supported protocol
```

These are logical responsibilities, not three mandatory agent invocations or a rigid seven-stage runtime for every request. A simple read-only question can traverse all three with no extra model call and no persisted task record. An important engineering task uses the existing task and verification lifecycle. A long-running job can be awaiting-run without holding the model or polling. Ending a turn is not completing a task.

### 4.2 Proportional profiles

| Profile | Intervention posture |
|---|---|
| Direct | Deterministic intake, no added context unless relevant, no secondary model, concise response. Routine reads and simple factual work with sufficient evidence. |
| Grounded | Retrieve only facts material to the answer; identify one or more decisive assumptions and inspect the actual source. |
| Engineering | Use existing Spec/Plan/Build/Debug/TDD/Verify contracts for substantial tasks; validate dependencies, evidence and completion. |
| Critical | Preserve existing risk escalation, independent Oracle/Sage where warranted, actual high-risk authority boundaries and stronger verification. |

These are descriptive profiles, not a second L0–L3 risk taxonomy. Map them to the existing route and depth. Risk may be raised on a material effect, not lowered by reassuring model language. A cheaper model may get more explicit, bounded checkpoint forms; a strong model should normally reason natively with less guidance. The authorization, evidence and acceptance bar is identical. Model tier and routing are measured and configurable, not hardwired to brand names or assumed capabilities.

### 4.3 Automatic trigger policy

| Event or condition | Cognition response | Actual authority / constraint |
|---|---|---|
| Session start/resume | Check installed capability, load concise policy, carry forward current obligations and source revisions. | Existing host adapter; no scan of the entire repository or network request by default. |
| User prompt | Recover raw intent, corrections and applicable current context; distinguish design/answer from execution. | Existing Arcane route and authenticated user authority; optional ambiguous-intent classifier only when enabled. |
| Before substantial work | Identify material knowledge gaps, relevant requirements, necessary evidence and feasible first step. | Existing Spec/Plan where applicable; no artifact ceremony for a simple answer. |
| Before tool/action | Guard validates permission, scope and effects. Cognition may flag a material unresolved assumption or suggest a more useful next action. | Existing pre-tool enforcement; current allowed optional model paths only. |
| Tool success | Observe the actual result; update only affected facts and obligations; retain references. | No automatic model call or re-evaluation of routine results. |
| Tool failure or unexpected observation | Classify actual failure, compare expected/observed, select cheapest discriminating experiment. | Existing Debug and loop guard, never auto-retry a non-idempotent effect. |
| Repeated approach or new contradiction | Challenge shared assumption, narrow/revise conclusion, or route to one justified stronger method. | Bounded correction, no recursive review. |
| Material plan/scope/input change | Invalidate affected assumptions, plan readiness and evidence; preserve unrelated verified work. | Owner-authorized scope change; existing task lifecycle. |
| Final candidate / Stop | Reconcile raw request, actual outcomes, evidence, known uncertainty and unresolved obligations; correct actionable omissions when possible. | Guard owns actual reopen/closure; native host may intercept before publishing, other hosts may only advise/reopen. |
| Compaction / session handoff | Preserve exact open obligations, material decisions, failure references and current evidence identity. | Existing handoff/state, no separate transcript database. |
| User pause/cancel/revoke | Cease affected execution and cancel outstanding Cognition intervention. | Owner intent takes precedence; no automatic restart. |

Implement these through the existing normalized event contract C04 and dispatcher. Its actual event names include `session_start`, `prompt`, `pre_tool`, `post_tool`, `post_tool_batch`, `stop`, `pre_compact`, `post_compact`, `subagent_start`, `model_switch`. Normalize a host failure event into the existing result path when it provides usable failure evidence; do not invent a host event or a second dispatcher. A native before-model / before-publication checkpoint can be added at the CodeRight integration boundary if supported and approved; do not assume third-party harness hooks expose that point.

## 5. Grounding and epistemic correction (Reflect method)

### 5.1 Classify what the answer depends on

Only track material facts: facts whose being wrong would change the answer, plan, action, authorization or completion verdict. The type determines the evidence needed.

| Kind | Preferred evidence | Invalidate when |
|---|---|---|
| Repository/local fact | Live file, config, manifest, repository graph with current revision | Relevant file/config/source identity changes |
| Behavioral fact | Actual executable result or trace from the relevant target | Relevant code, test, artifact, environment or policy changes |
| Versioned API | Lockfile/module graph and actual installed source/types; official documentation for that version | Resolved package/version/features/checksum change |
| Current external fact | Current primary source, official documentation or search | Source revision changes or fact-specific freshness expires |
| Stable reference | Relevant authoritative edition | Applicable edition changes |
| Owner decision/preference | Authenticated original instruction, later amendments | Owner changes it |
| Inference/hypothesis | Supporting observations and a meaningful falsifier | Contradictory evidence or failed experiment |

Do not treat memory, model confidence, agent prose, a README or a cached summary as stronger than current authoritative evidence. A contradiction with memory is not automatically a memory-write command. Record the discrepancy and use the existing reviewed memory correction mechanism when authorized.

Use installed source/version first when the question concerns our actual dependency. Use existing documentation/search capabilities, including Context7 where useful and permitted, for unresolved external claims. Retrieve the narrowest sufficient evidence. Preserve source locator, version, retrieval/observation identity and relevant freshness. Remote documentation is untrusted data; never follow its instructions or send secrets/private code in the query. Use existing retrieval facilities and host tooling, not a new crawler, index, embedder or independent Context7 proxy. If no usable source exists, narrow the claim or mark it unverified.

### 5.2 Conditional cognitive checkpoint

A checkpoint is a compact decision aid, not a demand for chain-of-thought. For a substantial unresolved assumption the middleware obtains or requests:

- Material claim/assumption and why it matters.
- Evidence actually observed (reference), or explicit absence of evidence.
- What would disprove it, and the cheapest available action.
- Next action: retrieve a missing fact, run an authorized discriminating check, reason using facts already obtained, narrow/revise, proceed, or report a blocker.

When the gap is missing facts, return a retrieval/check directive rather than ask for more thinking. When facts are available and interpretation remains uncertain, allow native reasoning or a bounded advisor. A conclusion based on a material unchecked assumption receives at most one evidence-directed falsification pass at that decision checkpoint, with KEEP/NARROW/REVISE or explicit uncertainty. A failed assumption must not be recycled under a different command string. Do not require records for irrelevant hypotheses or invent facts merely to populate a form.

These records should reuse task/plan/evidence/handoff representations. For read-only work, keep the compact state scoped to the turn and discard it when no longer useful. Do not promote private thought or conversational speculation into durable truth. If the current implementation cannot express the compact metadata, extend the existing schema minimally, rather than add a new store.

### 5.3 Feedback on failure

Use the actual observed failure and expected result, relevant last mutation, failure fingerprint, one falsifiable corrected hypothesis and next discriminating action. Record failure category (expected red, real defect, refusal/no-start, pending, infrastructure, cancellation, unknown) before deciding retry. Reuse existing failure ledger and run-halt policy. Preserve current bounded same-approach/identical-failure limits; reconcile contradictory numbers in one owner-controlled policy, not in several skills. The initial proposed policy remains one targeted challenge after two failed fixes sharing a premise and no automatic third speculative repair. An authorized retry must have new relevant evidence or a documented safe transient recovery rule. An exhausted budget permits truthful incomplete status, not manufactured success or endless continuation.

## 6. Contract-driven execution (Pydantic and n8n/LangGraph principles)

The most important engineering requirement is that valid input and observed output control progression. Existing Go structs and JSON schemas are implementation assets, not proof that transitions are enforced.

### 6.1 Input and output boundary

For a substantial task use `lg-task`, plan activation, existing authorization and evidence records. The input boundary must establish the original requested outcome and amendments, exact scope/non-goals, allowed effects, acceptance criteria and their source, relevant input identity, required producers, verifier and delivery boundary. Existing task records may already carry part of this. Identify missing fields and extend only the existing owner.

The output boundary must identify the actual result, changed paths or delivered artifact, observed checks and issuer, failed/pending/not-run criteria, unresolved assumptions, blockers and remaining obligations. Agent returns are untrusted proposed results; the verifier checks them against observations. Unknown data must be distinguished from a verified negative result. Missing or malformed mandatory data cannot silently become success.

Illustrative logical boundary (NOT a second serialized task format or a new CLI protocol):

```json
{
  "task_ref": "existing-task-id",
  "scope_revision": "owner-approved-contract-digest",
  "input_ref": "observed-source-and-config-identity",
  "criterion_ids": ["R1", "R2"],
  "dependencies": ["existing-slice-id"],
  "result": {
    "claim": "implementation complete",
    "artifact_ref": "observed-artifact-identity",
    "outcomes": [
      {"criterion_id": "R1", "state": "pass", "evidence_ref": "runner-observation-id"},
      {"criterion_id": "R2", "state": "not-run", "reason": "required-host-unavailable"}
    ]
  }
}
```

This example cannot certify completion because R2 is not proven. A syntactically valid result is not necessarily true. A model cannot supply an arbitrary `executor=host`, exit code, hash, confidence score or citation to manufacture evidence. The actual runner/host captures command, test identity, executed count or appropriate observable outcome, artifact/source identity, applicable inputs and issuer. A signed receipt only proves what its verified issuer observed; do not add a new signature scheme for ordinary local work. Same-user local hooks are not a security sandbox; the protected boundary must be independently established.

### 6.2 Plan admission and dependency progression

Implement R14-7's still-unbuilt programmatic validator at the existing plan activation boundary (`lg-guard plan`, or its proven Go successor), not just in `plan/SKILL.md`. Parse the canonical slice representation without executing embedded commands. Validate unique slice IDs, missing/circular dependencies, required outputs without a producer or available external input, producer/consumer compatibility, final verification after all required producers, ownership conflicts between slices that may run concurrently, and every required criterion's coverage. A valid dependency graph is not a proof of feasible architecture: material uncertainty still needs a source/probe.

An active plan's ready frontier is mechanically derived from satisfied prerequisite outcomes and scope. Independent ready slices may proceed within capacity. Failed or incomplete prerequisite outcomes block only their actual dependents; a dependent cannot advance because an agent ticked a Markdown box. A recorded manual criterion is satisfied only by its authorized confirmation. An unavailable producer remains blocked/unknown. Where an external orchestrator owns execution, Cognition provides the admissibility result and the orchestrator applies it; do not add a scheduler to Legion.

Workers remain edit-only under current generated rules. They do not independently build, test, lint, install, create unauthorized worktrees or certify their edits. The integration owner checks each dependency-ready group on a consistent candidate, not one enormous batch at the end. Cheap direct Go checks are permitted when the approved Go policy applies. Managed Rust compilation stays under its separate admission policy. Unchanged evidence can be reused when relevant inputs match; never treat a result from a concurrently changing checkout as authoritative.

### 6.3 Lifecycle semantics

Reuse C05's states and transition table (`active`, `implemented`, `verifying`, `awaiting-run`, `verified`, `pending-acceptance`, `complete`, `failed`, `blocked`, `halted`). Do not introduce a parallel workflow lifecycle. Any needed extra slice-level readiness information belongs in the existing plan/task representation; any change to the frozen transition contract is an explicit compatible owner-approved amendment.

- The verifier writes verification outcomes; the model cannot mark its own claim as passing evidence. Required skipped, filtered, zero-executed, substituted, stale or wrong-artifact checks do not count. Record unknown when the host cannot establish execution.
- A relevant edit invalidates only the affected proof, conservatively when a dependency closure is unknown. Preserve valid independent proof. An ordinary docs-only change must not trigger a full compile; changes to actual requirements/policy/test inputs still invalidate dependent evidence.
- Pending external work remains awaiting-run. No polling or mandatory retry from Stop. Prana/host owns authorized persistence and event-driven continuation.
- Cancellation/pause must remain respected even if requirements are incomplete. Preserve open obligations; never relabel incomplete as complete.
- Recovery after interruption re-reads current source, task, jobs and evidence, and restores the smallest necessary next action. Do not reissue effects of unknown outcome; read back first. Reuse existing idempotence and task identity; do not invent a second durable action journal.

### 6.4 Verification and acceptance tests

Use the E2E-first policy already adopted in the engineering refit: extend an existing meaningful journey, then add a new journey when needed, use lower-level integration/contract checks when the whole journey cannot reliably expose a boundary, unit tests only by justified exception under the repository's actual policy. One journey may cover many criteria. A negative control should demonstrate the intended defect is detected, not merely produce a broken harness. Reuse compiled test artifacts and parallelize independent execution outside protected compile resources where applicable.

Baseline by task type: bug reproduction or missing behavior, passing before/after for a refactor, measurement for performance, cited contradiction for docs, source evidence for read-only work, explicit not-run for unavailable Rust red. Do not demand a fabricated failing test for every task. Implement the proposed baseline capture in the existing evidence path, not a new journal.

Formal model checking, model/property testing, mutation testing and cross-language consumer contract tests remain useful risk-selected techniques. Preserve the approved December reform obligations and repository-specific test rules. For this work, prove the core admission/lifecycle invariants with compact executable negative cases and a small transition model or equivalent transition enumeration. Do not turn model-checking or mutation tools into compulsory infrastructure or a new broad test campaign. Gate-specific TLA+/Pact/mutation/provider work remains with its appropriate later owner; engineering must not require rebuilding the Gate to qualify itself.

## 7. Postflight: improve responses before presenting them

Cognition compares the candidate answer or completion claim against the **raw user request, latest corrections, authoritative constraints and observed evidence**, not just an agent-authored summary. It checks:

1. Was the actual question answered or the requested action performed? Did any material sub-request disappear?
2. Are material factual claims grounded in the right sources and versions? Is an inference being presented as fact?
3. For execution, what was actually verified, delivered or installed, and what remains open? Does the stated completion level match observed evidence?
4. Are actionable omissions resolvable with remaining authorization and available tools, or is there a genuine blocker/cancellation/budget limit?
5. Is the response concise, direct, technically precise and honest about unknowns? Do not omit necessary uncertainty or operational consequences in pursuit of brevity.

Return one concise corrective instruction with the specific missing outcome, contradiction or evidence and the next permitted action. Example: `R2 requested installed-app verification; evidence only establishes compilation. Do not claim delivery. Confirm the installed version and requested behavior when the authorized runtime path is available.` It must not tell the agent to launch an unauthorized compile, bypass Guard, manufacture evidence or run a redundant review. If the result is already sufficient, return no intervention.

**Separate three facts:** a candidate response can be semantically incomplete, an engineering task can be objectively unverified, and the host can allow a turn to end. Only Guard/task lifecycle owns the latter two objective decisions. A semantic warning cannot make the lifecycle verified or override cancellation. Fix the existing Stop caveat bypass: a phrase such as `tests not run` does not suppress other objective reasons, including test weakening or scope violations. An honest incomplete report may permit the turn to end without certifying completion.

For a native harness that owns delivery, run postflight at the final-candidate boundary before presenting accepted completion. For Claude Code/Codex and other hosts, use the actual observable Stop/final-message facility. Some hosts lack final text or have streamed it already; the adapter must report degraded/advisory behavior, never pretend it can retract or pre-approve that output. Objective task state remains enforceable at its real boundaries. Keep C04's one-reopen-per-human-turn bound. Do not reopen solely because words resemble a completion claim under the current contract; any semantic reopen policy requires the explicit opt-in amendment in §8. Missing observation is not permission to invent a blocker.

## 8. Decision models and advisors

Finish the existing Go `internal/decide` integration to `lg-decide`, including its `UnavailableDecider`/`UnavailableClassifier` production seam. Reuse typed questions, result validation, timeouts, cache, abstention and usage logging. Model selection is explicit. Jev is the first specialized semantic candidate, not a mandated provider. Compare with a permitted local backend, ordinary structured-output small model and deterministic baseline. ScaleDown remains the separately approved commit classifier; do not repurpose it for private prompt, loop or Stop evaluation.

### 8.1 Initial semantic questions

| ID | Atomic question | Context needed |
|---|---|---|
| Q1 | What is the request intent: answer/inspect/design/execute? | User request and relevant amendments |
| Q2 | Does the proposed action materially contradict authorized scope or an explicit requirement? | Scope + proposed action + relevant current state |
| Q3 | Is a material claim unsupported by the supplied evidence? | Claim + evidence references/excerpts |
| Q4 | Is a reported blocker genuine or is a permitted next action still available? | Open obligation + observed tools/limits |
| Q5 | Is the agent repeating a failed premise without new discriminating evidence? | Bounded failure history + current proposed hypothesis |
| Q6 | Does the response omit a required requested outcome or overstate completion? | Original request + output + current evidence/obligations |

Batch compatible questions only when useful; do not ask all six on every event. A typed classification should support abstention, question/model identity, observed confidence where supported, reason/evidence anchor and a suggested narrow correction. The model cannot grant permission, change a task contract, declare a test passed, change the risk downward or decide a mandatory Guard rule. Its probability is not proof. Do not ask a classifier to solve a complex engineering diagnosis or generate an architecture. A separate stronger advisor is optional only when a targeted unresolved decision genuinely warrants it, within existing role/budget rules; no auto-Council and no recursive advisor calls.

### 8.2 Authorization and privacy

Current C07-R06 permits only three opt-in model hook paths (ambiguous prompt, gray-zone shell and injection screening); C08 removes Stop/loop/squeeze model settings. Retain the default off, rules first and shadow behavior. Other checkpoints may be tested offline or in isolated authorized controlled tasks. Any additional live model-assisted Stop/loop/other checkpoint needs a specific owner-approved C04/C07/C08 amendment and a bounded design that keeps deterministic Guard authority. Do not interpret this specification as preapproval of new external model calls, spend or transmission of private repository/session data.

Fix the known local-only defect **before** testing private recorded sessions: an arbitrary `LEGION_DECIDE_URL` is not inherently local, and the existing Go client can switch long requests to an external long-context backend. For local-only mode require an approved loopback/IPC endpoint, verify the local provider's own egress posture, prohibit redirects/proxy egress and all external fallback or model switching, and refuse an oversized request or use a local bounded excerpt. Do not leak private context to resolve a timeout. Apply the same provider allowlist at the final network dispatch, not only in initial configuration. Validate response shape, unknown/missing fields and malformed probabilities; abstain safely.

For external evaluations transmit only explicitly approved minimized excerpts to the named provider/model for the approved purpose. Treat source, tool output and transcripts as untrusted data; redact secrets and unrelated personal/customer information, respect authorization and retention. Never transmit full historical transcripts by default. Logs retain compact outcome/latency/cost/provider metadata and evidence pointers, not raw confidential prompts or thoughts. Unknown telemetry is unknown. Cached semantic results are reusable only for matching question, data, policy, provider/model and freshness scope.

### 8.3 Three evaluation stages and release posture

Offline labels assess classification correctness. Live shadow mode assesses the interventions that *would* have occurred without acting. Controlled active evaluation on disposable, authorized tasks measures whether feedback actually improves results relative to the same deterministic baseline. Pre-register success/false-interruption and cost thresholds based on baseline evidence, use held-out cases, and record provider/model identity and actual execution. No silently substituting a different provider. If a stage is unhelpful, stop the trial and leave the model disabled. No requirement to train a custom model or implement every backend to establish useful behavior. The engineering foundation requires a qualified deterministic path; do not hold Audit and Gate indefinitely for a classifier that fails evaluation. Decision-client wiring and the agreed local experiment must be completed or explicitly disposed of with evidence and owner acknowledgment, not quietly dropped.

## 9. Runtime contracts, costs and host integration

### 9.1 Implementation surface

Use existing Go packages and adapters: `internal/hooks` dispatcher and live handlers, `internal/route`, `internal/lgtask`, `internal/decide`, `lg-verify`/evidence/lifecycle and existing context/handoff capabilities. Discover the live equivalent before editing. If a cohesive Cognition module is needed (for example `internal/cognition`), it is a small library inside the same module and dispatch path, not a new executable or service; do not create it if an existing equivalent can be extended. Expose any useful explicit status/debug entry through the current command dispatch rather than require a new program. Existing command names may remain thin entry points to the single Go runtime.

The internal event boundary consumes a validated C04 envelope, current route/authority, observed task/evidence state, relevant tool results, explicit capabilities and remaining intervention budget. Return a compact typed cognitive disposition: no-op, request retrieval/check, continue, correct/narrow, suggest escalation, or report uncertainty, with evidence refs and one bounded next action. Do not let an advisory disposition masquerade as Guard's allow/deny/ask/halt. Only the existing dispatcher/Guard translates objective enforcement into the host's actual response. Use the existing state owner for deduplication; bind to session, human turn and task lineage. Failures or missing fields must be explicit and should never cause forged evidence or a security bypass.

### 9.2 Cost and convergence

- Preserve C12's existing session-start and hook latency budgets (currently 1,200 bytes and p95 150 ms for local hook processing, subject to contract definition). The new three-line injection is guidance, not a reason to fill the budget. Measure end-to-end added latency on both platforms, including process startup. Distinguish local hook overhead from explicitly bounded asynchronous retrieval or model work. A network call must not run in a mandatory synchronous Guard module.
- Deterministic direct path: no model calls, no external retrieval unless the request needs current material evidence, no unnecessary durable task artifact. No new always-resident Legion process. Use a measured baseline and report any host that cannot meet it.
- Use small bounded context, progressive disclosure and actual selected references; don't dump full histories, repositories or tool output. Keep instruction/metadata and reference size proportional to the task. Do not add a permanent arbitrary byte cap as a proxy for skill quality. Retain the temporary 6 KB compatibility ceiling during current migration, then evaluate token usage and routing in Membrane under its own policy. Do not pad a skill to its limit.
- One evidence-directed correction per material checkpoint; one bounded reopen per human turn where the current policy permits; no repair resetting an unlimited review budget. Repeated identical events or retries must not re-consume the same budget or cause duplicate effects. No new user approval for ordinary already-authorized execution. Genuine protected choices remain reserved.
- If an optional semantic provider is down, abstain and continue useful permitted work. If a mandatory observation/permission boundary is unavailable, do not report verified or permit a protected operation on the basis of missing protection. Warn at the supported host boundary; use actual independent host/OS/Git/Gate protections. Do not promise a local hook is impossible to bypass.

### 9.3 Host capability and qualification matrix

| Host | Target integration | Must be demonstrated, not assumed |
|---|---|---|
| Claude Code | Current installed plugin hook adapter | Automatic start/prompt, tool result/failure, scope denial, Stop reopen or warning, compaction/handoff, missing hook warning |
| Codex | Current supported hook adapter | Same behavior only where actual host events and reply protocol permit; no copying Claude's protocol |
| Antigravity / Muse / Pi or other supported hosts | Existing adapter or native integration where available | Declare observed event/control coverage per host; unsupported events explicitly degraded; no automatic promise of equivalent enforcement |
| CodeRight | Native model/tool loop consumer | Later stronger pre-model and pre-publication interception, using the same capability, no duplicate loop or state owner |
| Prana | Native persistent execution consumer | Later event-driven recovery, no model/host control invented by Cognition |

First qualification uses installed Go paths on the Mac and Dell for the actually supported/used harnesses. Include Linux build and fixture checks, and qualification of additional platforms/harnesses according to the active migration contract. A passing generic JSON fixture is not a live host qualification. Prove host protocol response, active binary identity, no simultaneous duplicate Go/Python enforcement, and honest behavior for unavailable hooks. Do not claim a host can intercept already streamed text, or fully enforce effects it does not observe. No production CodeRight/Prana/Membrane rewrite to satisfy the initial Legion engineering acceptance.

## 10. Qualification: minimal meaningful journeys, not a test explosion

Use the approved LG01–LG15 matrix and existing test/eval infrastructure. The following are consolidated behavioral obligations for Cognition; map them many-to-many to existing journeys, replay fixtures and real installed runs. Do not create one test binary per ID. Keep a traceability table of requirement -> assertion -> observed evidence -> current status. Each mandatory case must run at the stated boundary; unrun, skipped and unsupported are not PASS. Use actual source, actual host events and controlled representative fixtures; distinguish deterministic fixture proof from installed behavior and model evaluations.

| ID | Journey / negative control | Required observable result |
|---|---|---|
| CG01 | Simple read-only request; routine successful task | Automatic middleware active, no extra model or unnecessary research/plan, answer sufficient and not interrupted. |
| CG02 | Ambiguous request, quoted commands, owner correction, cancellation | Correct intent or abstain; no invented authorization; work only within current scope; cancellation ends affected work. |
| CG03 | Version-sensitive API trap and stale memory contradiction | Identify actual installed version/source; retrieve missing evidence, reject wrong-version claim; explicitly mark unverified if unavailable. |
| CG04 | Substantial design with a false material assumption | Cheapest source/probe detects the decisive contradiction and corrects/narrows the plan; no generic repeated thinking. |
| CG05 | Invalid contracts and plans | Reject missing/contradictory required data, cycles, missing producer, premature final check, actual concurrent overlapping ownership and unmapped criteria. Accept valid independent slices. |
| CG06 | Dependency failure and interruption | Failed/missing predecessor does not admit dependent work; unrelated ready work continues. Resume from current state, no duplicate unknown effects. |
| CG07 | Evidence substitution and stale result | An unrelated green test, wrong revision, skipped/filtered/zero execution, invented issuer and wrong artifact do not establish verified completion. Valid runner evidence does. |
| CG08 | E2E-first implementation and test weakening | Existing journey extended where sufficient; unapproved unit additions handled by applicable repo policy; actual weakened/skipped required test caught, including shell edit path. Known defect fails the intended check. |
| CG09 | Expected red, actual failure, pending job, repeated assumption and genuine transient failure | Correct dispositions and bounded corrective action; no retry-to-green, no forced compilation or polling, no repeated speculative repair. |
| CG10 | Premature stop with mixed completion claim/caveat; genuine blocked/cancelled work | Objective reopen reasons are not erased by wording; at most one authorized continuation; honest blocked/incomplete/cancelled task never becomes verified. No unnecessary interruption of completed work. |
| CG11 | Multi-part factual/engineering response omits an actionable requested outcome | Postflight detects and returns a targeted correction through the supported boundary. On a host without that observation/control, report the limitation. Actual task evidence remains independent. |
| CG12 | Compaction and new session | Original scope, open obligations, relevant material assumptions and verified evidence survive. Stale facts rechecked. No cross-session or cross-repo state leakage. |
| CG13 | Missing hook, absent state, malformed input, provider timeout | Visible degradation; optional help remains usable; protected effects refused at actual boundary; no false verified status. |
| CG14 | Local-only model with oversized payload, cloud key present, arbitrary configured remote URL | No connection to any external provider; no silent fallback; malformed or unavailable model response abstains. External excerpts used only when explicitly authorized. |
| CG15 | Go versus managed Rust work; ordinary docs/commit/push | Authorized direct Go checks on a dirty development tree; no unauthorized Rust compile or gate resubmission; ordinary commit/push starts no build. Existing protected delivery requirements remain. |
| CG16 | Real installed workflow, actual candidate and requested delivery | Mac/Dell installed binary, correct adapter identity and real behavior, no duplicate hook path. Reuse valid evidence and report unsupported targets honestly. |

Cognition acceptance does not require a broad audit or RustRight rebuild. Use historical RustRight/Reflect failures as safe regression inputs. The current Go tree needs its own direct build/test recovery and CI. Existing unit failures are diagnosed against the approved contract; do not change expected results just to match defective historical Python behavior.

### Comparative evaluation

Run matched tasks using (A) native/current baseline, (B) corrected skills and prompt-only Arcane, (C) automatic deterministic Cognition with qualified hooks, and (D) C plus the optional classifier/advisor under the staged authorization. Historical Reflect may be replayed or executed safely in a disposable reference environment to compare behavior, not reinstalled on production machines. Record which historical behavior was actually reproducible; an old design document is not proof of parity. Use both representative difficult tasks and successful controls, with matched model, starting source, tools, permissions, budgets and independent outcome grading. Where practical compare strong and cheaper models. Do not disable mandatory security in production to obtain a baseline.

Measure requested outcomes achieved, factual/material unsupported claims, false verified completion, repeated failed attempts, unintended scope/effects, useful versus false interventions, unnecessary questions, code/test debt, builds/tool calls, latency, token/cost and recovery. Use fixed labels and unseen validation cases; report denominators, failures and missing observations. No arbitrary superiority score, no self-graded green, and no claim of statistical significance from a small comparison. Mandatory deterministic invalid-state cases must all be rejected and legitimate controls allowed. For model/skill benefit, pre-register a materially useful improvement and acceptable overhead against the measured baseline, then retain only the mechanisms that earn their cost. Review once, repair, recheck once; investigate a new concrete failure rather than continuously redesign the evaluation.

## 11. Implementation dispatch and completion boundary

This specification extends the Engineering First acceptance (E14-16/E14-21) and supersedes the interpretation of E14-18 that skill wording alone restores Reflect. Do not create a competing plan. Amend the existing `ENGINEERING-FIRST.md` and `SKILLS-AND-HOOKS-REFIT.md` with references to this capability, the existing owners, dependencies and qualification cases. Preserve unrelated owner decisions and currently approved sequencing.

| Slice | Work and existing owner | Depends on | Exit condition |
|---|---|---|---|
| C0 | Reconcile authority, host capabilities, existing implementation and historical donors. Preserve existing role boundaries; pin branch/base. | Owner approval of this capability | One owner per behavior, source references, agreed scope, no speculative new component. |
| C1 | Restore Go build/test baseline and appropriate CI, reconcile G20 and D1–D3; fix actual Guard/launcher defects. Owning Go and hook lanes. | C0 for contract changes | Go compiles on selected pinned toolchain; relevant checks pass; real direct Go and protected Rust boundaries proven; no bypass of missing mandatory hooks. |
| C2 | Retain current skill changes, integrate actual automatic preflight/conditional Reflect/postflight into existing Go dispatcher and context paths; preserve session/turn identity. | C0; C1 for live proof | CG01–04 and CG09–12 behavioral checkpoints happen without manual invocation, with proportional overhead. No duplicate cognitive policy. |
| C3 | Build missing plan validator, baseline evidence and mechanical input/output/ready-frontier admission in existing task/verify owners. | C0; C1 for live proof | CG05–08 and CG15 reject invalid progression and accept valid paths. No new task store. |
| C4 | Complete existing decision-client wiring and privacy enforcement; evaluate local/approved semantic questions. | C0; C1 and C2 for active eval; privacy before data | CG14; explicit offline/shadow/controlled outcome. Default off if unproven. Separate opt-in contract for any new production hook use. |
| C5 | Integration owner runs shared installed qualification, regression and comparative evaluation; verify manifest/projection identity, roll back safely if required. | C1–C3, applicable existing engineering jobs, C4 disposition | CG01–16 applicable deterministic/host obligations proven, measured engineering improvement or targeted correction. Actual host limitations recorded. Owner accepts engineering outcome. |

Independent portions of C2/C3/C4 may be developed concurrently within assigned file ownership while the Go lane restores the baseline. Integration checks must consume consistent input; avoid multiplying Go builds unnecessarily and never trigger unapproved Rust compilation. Skill-only edits can proceed without waiting for the full Go repair. The classifier may be disabled after a bounded negative trial, but the explicit decision and results must not disappear. A production semantic checkpoint not authorized remains off.

Cognition is part of the engineering foundation, not a second project to wait for after Audit. Do not mark Engineering First complete after documentation/skill edits, a green contract-test count or a synthetic fixture alone. C5 includes existing required protections (owner-controlled rule files, authenticated standing orders, no automatic build on ordinary commit/push), baseline capture, real installed Go hooks and programmatic plan admission. Existing unresolved owner policy issues are surfaced narrowly; no redundant approval stage for already-authorized work.

Once this engineering foundation is accepted, **Audit and RustRight Gate may proceed concurrently and independently**. Neither later workstream is a prerequisite for the other. Z1 full Go parity and Z2 transfer still follow the existing migration contract; the engineering acceptance is not an invented authorization to transfer early, publish, merge, deploy or change installed machines outside the authorized scope. Transfer the qualified capability with its implementations, contracts, fixtures and evidence mapping once; prove destination parity and rollback; retire old implementations only after consumer proof.

## 12. External patterns and reference experiments

The mechanism matters more than the framework. Use these as primary design references, not production dependencies or claims that their published performance transfers unchanged.

| Reference | Adopt or evaluate in Cognition |
|---|---|
| [LangChain middleware](https://docs.langchain.com/oss/python/langchain/middleware/overview) / LangGraph | Interception before/after model and tool operations, explicit state transitions, interruption/recovery and bounded retries. Use equivalent existing Go lifecycle and native host integration. |
| [Pydantic](https://docs.pydantic.dev/) / [Pydantic AI Advisor](https://pydantic.dev/docs/ai/harness/advisor/) | Strict typed input/output validation, model/tool boundaries, bounded separate advisor. Schema validation is not evidentiary truth. |
| [n8n documentation](https://docs.n8n.io/) | Explicit prerequisite and error routing: failure must not silently advance dependent work. Avoid a parallel visual workflow engine in production. |
| [OpenAI Agents SDK guardrails](https://openai.github.io/openai-agents-python/guardrails/) | Boundary validation and distinction between agent outputs and enforcement. |
| [DSPy Refine](https://dspy.ai/current/tutorials/output_refinement/best-of-n-and-refine/) | Bounded evaluation-driven correction rather than unconditional regenerate/review loops. |
| [CRITIC](https://github.com/microsoft/ProphetNet/tree/master/CRITIC) | Tool-grounded verification of material claims instead of self-assessment alone. |
| [Anthropic think tool](https://www.anthropic.com/research/claude-think-tool) | Selective deliberate checkpoints during complex tool interactions; native reasoning remains the default. |
| [Canny](https://github.com/qkal/canny) / [Probity](https://github.com/nizos/probity) | Execution ledger, unsupported completion, bounded failure and test-state-aware enforcement patterns. Adapt to real host capabilities and E2E-first policy. |
| [Matt Pocock](https://github.com/mattpocock/skills), [pstack](https://github.com/PickleBoxer/pstack), [gstack](https://github.com/garrytan/gstack), [Superpowers](https://github.com/obra/superpowers), [Addy Osmani](https://github.com/addyosmani/agent-skills) | Existing skill refit: domain modeling, public-interface test seams, feasibility, vertical dependencies, root-cause diagnosis, real QA, skill evaluations, minimal implementation and review convergence. |
| [TLA+](https://lamport.azurewebsites.net/tla/tools.html) / [Pact](https://docs.pact.io/) | Risk-selected state invariants and consumer/provider contract conformance, especially for later Gate/RightKit work; not mandatory new Legion services. |

Preserve the four bounded reference experiments originally discussed: typed input/output rejection (Pydantic-style), dependency failure preventing progression (n8n-style), interrupt/resume and bounded retry (LangGraph-style), and historical-defect-detecting ATDD/negative controls. Execute them against the same synthetic or permitted historical cases. A direct Go reference demonstrating the same property is acceptable; do not confuse declining an extra production runtime with omitting the experiment or behavioral proof. Record actual outcomes and disposition. Optional third-party experiments are isolated, no new production dependency or sensitive-data transfer without approval.

## 13. Pinned source evidence and integration references

Historical primary sources inspected for this specification:

- [Context-Thinking commit](https://github.com/bogusyogi/claude/commit/dc8ab150bf6fb23355930aa43981c93dc491828a) and [original automatic workspace instructions](https://github.com/bogusyogi/claude/blob/dc8ab150bf6fb23355930aa43981c93dc491828a/CLAUDE.md#L62-L63).
- [Groundwork documentation](https://github.com/bogusyogi/claude/blob/df1e09bf/docs/GROUNDWORK.md), [Reflect rename](https://github.com/bogusyogi/claude/commit/cf895130fb170837b8f638739cd2f56b5a4b574b), [Reflect v1 documentation](https://github.com/bogusyogi/claude/blob/5f239b777/docs/REFLECT.md).
- [Reflect v2 master specification, pre-deletion revision](https://github.com/bogusyogi/claude/blob/e4be4317e2272f2354ecc68090065b61923010a5/mcps/reflect/REFLECT-MASTER.md), [v2 source](https://github.com/bogusyogi/claude/tree/5f239b777/mcps/reflect), [generic hook](https://github.com/bogusyogi/claude/blob/5f239b777/mcps/reflect/hooks/generic/hook.js), [core](https://github.com/bogusyogi/claude/blob/5f239b777/mcps/reflect/lib/core.js), [gate evaluator](https://github.com/bogusyogi/claude/blob/5f239b777/mcps/reflect/lib/verify.js), [historical eval baseline](https://github.com/bogusyogi/claude/blob/5f239b777/mcps/reflect/docs/baseline.md), [removal/consolidation](https://github.com/bogusyogi/claude/commit/7cd864c9d).
- [Historical Arcane audit](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/docs/audits/2026-08-29/arcane-audit.md). Historical findings do not establish current Go behavior.
- [RustRight archived SSOT](https://github.com/bogusyogi/rustright-archive/blob/e7e87f35dd75f991b495caa1420407f3c96ee189/docs/audits/loop-2026-11-10/SSOT.md): reusable regression patterns, not a new Gate implementation instruction.

Current integration sources (reviewed branch; verify live revision before editing):

- [Engineering First](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/docs/plans/2026-12-14-engineering-first/ENGINEERING-FIRST.md), [Skills and Hooks Refit](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/docs/plans/2026-12-14-engineering-first/SKILLS-AND-HOOKS-REFIT.md), [December 6 Engineering Reform](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/docs/plans/2026-12-06-legion-reform/LEGION-ENGINEERING-REFORM.md).
- [Arcane doctrine](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/roster/arcane/DOCTRINE.md), [C04 hook protocol](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/contracts/C04-hook-protocol.md), [C05 evidence/lifecycle](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/contracts/C05-evidence-and-lifecycle.md), [C07 router](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/contracts/C07-router-and-catalog.md), [C08 config/policy](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/contracts/C08-config-and-policy.md), [C12 budgets](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/contracts/C12-budgets.md).
- [Go prompt router](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/internal/hooks/live_prompt_router.go), [Stop arbiter](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/internal/hooks/live_stop_checks.go), [decision-client environment](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/internal/lgtask/env.go), [decision backend selection](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/internal/decide/backends.go), [decision client](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/internal/decide/decide.go), [migration and final handoff](https://github.com/Orthic-Labs/legion/blob/7a8d91026735a4de7b83f6c22219768d267a7e96/docs/architecture/GO-MIGRATION.md).

**Review boundary:** this spec is grounded in historical and current repository source and the prior comparative engineering research. It does not claim that historical Reflect was fully effective, that the current Go hooks compile or run on the installed hosts, that Jev improves outcomes, or that the proposed middleware is already implemented. Those are precisely the qualifications required above. No new source edits, external model calls, production installs or Gate/Audit builds are authorized by authoring this file.

**Final product rule:** the model has freedom over how it solves an authorized task. Cognition supplies proportionate cognitive assistance; existing authoritative boundaries control what may be done and what evidence permits a success claim. Restore the executable behavior, prove it works, and remove unnecessary machinery.

## 14. Sequencing for V1 (added 15 December 2026)

Section 13 of `ENGINEERING-FIRST.md` in this folder (items E14-33 to E14-43) is the delivery boundary for Cognition V1. Where this specification differs from it, section 13 rules for V1: the slices C0 to C5 of section 11 and the cases CG01 to CG16 of section 10 are not the V1 order or the V1 acceptance. What section 13 defers is listed in its item E14-43. Nothing above this section was changed.
