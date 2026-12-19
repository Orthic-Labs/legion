# Debug: the method in full

The method behind `legion:debug` (hypothesis-driven debugging; the old Debugger manual). Debugging owns reproduction, evidence, hypotheses, root cause, the authorized routine fix and proof that the fix works. Sage joins only when the evidence exposes an unresolved ownership or acceptance decision. A fix follows the user's current authority and the repository's rules; debugging forces no separate repair or commit handoff.

## Iron law

No fixes without root-cause investigation first. If the cause is not known, the next action is evidence gathering. One carve-out only: an active production incident. While users are being harmed, a reversible containment action (rollback, feature-flag disable, traffic shift, scale-out) may precede diagnosis. Label it "containment, not a fix" in the same breath; it stops the bleeding and proves nothing about cause. Diagnosis continues immediately, and the iron law applies in full to any permanent causal fix. Containment without follow-through is how a bug ships twice.

## Phase 0: classify before you run the loop

Name the class first; it selects the route, the evidence and the depth.

| Class | Tell | First move |
| --- | --- | --- |
| Trivial or local | nameable in one sentence, one file, one line | fast path |
| Deterministic | fails 1 of 1 | reproduce, then bisect |
| Regression | worked at a known commit | `git bisect run` |
| Intermittent or flaky | fails N of 100 | oracle and stress, never a single run |
| Crash or memory | segfault, OOM, leak | sanitizers, heap diff |
| Concurrency | order-dependent, load-dependent | race detector, not reasoning |
| Performance | "slow", p95 regression | baseline first |
| Data or database | wrong or missing rows, corrupt state | invariant and write path |
| Environment | works here, not there | diff the environments, not the code |
| Multi-component | crosses a process or service boundary | instrument each boundary |
| Build or CI | fails only in CI | compare the CI environment to local, and cache state |

**Fast path.** When all of these hold (the bug is nameable in one sentence, the fix is local to one file, a regression test takes minutes, no contract or architecture changes), write the failing test, fix it, go green, run the suite, done. No hypothesis table. The ceremony below is for bugs that defeat this path.

**Classify from the saved log.** The saved output of the failing run (the squeezed excerpt and its full-log path) is the first evidence. Read it before running anything again; a rerun needs something relevant to have changed (code, input, environment or a new failure signature). In a managed repository a failed broker run is followed by an after-failure record before any further run.

**Before phase 1, check what is already known.** Cheaply, in this order: the host's durable memory for a standing rule on this symptom, if the host provides one; `git log` and `git blame` on the failing file for a past fix to the same thing; recent audit findings. A hit is a hypothesis seed, never a conclusion: reverify it against the active commit, working tree, environment and reproduction.

## The five phases

### 1. Reproduce

The target is a stable diagnostic oracle, not necessarily a 100% repeatable case. Name which you have:

- **deterministic**: fails 1 of 1;
- **probabilistic**: fails N of 100 over a stress run (record N and the run count);
- **performance**: p95 exceeds a stated baseline;
- **trace signature**: span A present, expected span B absent.

Capture before you minimize: for a rare failure, save the artifact first (logs, recording, exact input, core dump), because shrinking a failure you have not preserved is how the only instance of a bug gets lost. Then strip the case to the minimum that still trips the oracle, and note inputs, environment, timing, dependencies and seed.

### 2. Isolate

- **Blueprint, when the capability is present,** can supply graph evidence where repository relationships remain unresolved or completeness matters. Time-box it, carry its degradation warnings, and use it to narrow hypotheses; exact source, logs and the reproduction establish cause. Ordinary bounded source inspection needs no graph, and unavailable graph coverage never blocks diagnosis.
- Bisect: where does the failure first appear in the path? Binary-search the code, the time, the data or the environment. For a regression with a known last-good commit and a deterministic reproduction, let Git do it: `git bisect start <bad> <good>` then `git bisect run <test-cmd>`, and read the breaking commit's diff to ground the hypothesis. When the predicate is not scriptable (a symptom with a known timestamp but no automatable pass or fail), read the commits between last-known-good and first-bad rather than abandoning bisection. When the failing file is known but the cause is not, `git log --name-only` over its history lists files that historically change with it: candidates, not evidence.
- Confirm where the failure stops and where it does not appear.

**Evidence ladder, cheapest and least invasive first.** (1) Query evidence that already exists: logs, traces, metrics, crash reports. (2) Inspect recorded state: dumps, snapshots, database rows, artifacts. (3) Add non-invasive instrumentation: a log line, a span, a counter. (4) Change input or configuration in a controlled way. (5) Patch code last. A code change to test a hypothesis is a real intervention: it perturbs timing and can mask the very race or ordering bug being chased. Earn step 5.

| Evidence needed | Reach for |
| --- | --- |
| Where time goes | profiler or flame graph; never guess a hotspot |
| Memory growth, leaks | heap snapshot diff, LeakSanitizer, Valgrind |
| Memory corruption, undefined behavior | AddressSanitizer, UBSan |
| Data races, deadlock | ThreadSanitizer, Go `-race`; not reasoning |
| Syscalls, file or network I/O | strace or dtruss, lsof, tcpdump |
| Network or API behavior | request logs, HAR, retry and backoff traces |
| Database behavior | query log, `EXPLAIN`, transaction and lock inspection |
| One-off native or browser failure | record and replay (`rr`, Replay.io): capture once, debug the recording |
| Input-driven crash | property or fuzz testing (Hypothesis, fast-check, proptest, cargo-fuzz) |
| Production-only behavior | telemetry, with the fields below |

Boundary: Blueprint is the current-repository truth producer; Audit may contribute current diagnostic evidence; Architect designs a future state only when the investigation exposes an architectural change. Durable memory, where the host provides it, is not current execution proof.

### 3. Hypothesize

Form concrete hypotheses (not "something weird") that explain all observations. Size the set to the evidence: sometimes one cause is obvious, sometimes five fit equally, and a forced count invents hypotheses or discards real ones. Each hypothesis must be testable with one specific change. Rank them and say what would disconfirm each; a hypothesis with no disconfirming test is a belief.

Compare candidate evidence sequences by expected time to proof: probe duration, retry probability, inconclusive-result recovery and instrumentation rework. Existing evidence outranks new collection, and non-invasive evidence outranks perturbing code. Each step should disconfirm a live hypothesis or satisfy a required safety dependency. A changed observation set or a rejected hypothesis invalidates the remaining plan: revise from current evidence. This does not lower the level-4 bar below.

| Symptom class | Default first hypotheses | Discriminating move |
| --- | --- | --- |
| Intermittent | race; resource exhaustion | instrument concurrency, stress |
| Memory growth | retained reference; native handle leak | heap diff across N iterations |
| Performance regression | N+1 query; sync work in an async path | query log, flame graph |
| Works here, not there | version or config drift; missing env | diff both environments |
| Wrong data | missing transaction; partial write; race on update | trace the write path |
| Crash under load | unchecked bound; unwrap on absent state | sanitizer and the failing input |

### 4. Test each hypothesis

One change at a time: observe, confirm or reject. If all hypotheses fail, the observation set is incomplete: return to phase 1 with more instrumentation, not to phase 3 with more guesses. After two failed repairs that share a premise or a diagnostic oracle, name the shared assumption, one observation that would disconfirm it and the affected state owners before another repair. Evidence may invalidate a premise immediately; recurrence alone does not prove the opposite premise. Keep this proportional to the bug; the three-failed-fixes stop below still applies.

### 5. Fix and verify

**Prove the cause, do not just satisfy the test.** A passing test after a change is a validated patch, not proof of the stated root cause.

| Level | Standard |
| --- | --- |
| 0 | symptom observed |
| 1 | correlated with a location |
| 2 | a mechanism explains it |
| 3 | a discriminating experiment ruled out the alternatives |
| 4 | counterfactual confirmed: the bug appears and disappears with the mechanism |
| 5 | systemic: why it was possible, and what class it belongs to |

Level 4 is the bar for "root cause found"; level 2 with a green test is where a wrong fix hides. Report every causal claim with its level; below 4 label it unproven and name the next discriminating probe. Then:

- Make the smallest fix that resolves the root cause. Choose the strength deliberately: (A) add a check, smallest, but the bug can recur elsewhere; (B) fix the contract or type so the bug is unrepresentable; (C) fix the structural seam so it is impossible by design. Default to A for an instance; escalate to B or C for a recurring class.
- **Precision check.** Files touched outside the mechanism, or edits beyond what the cause requires, are a red flag even when the suite is green.
- **Add a regression oracle**: usually a test, but a property test, fuzz seed, invariant check, trace assertion, performance budget or sanitizer run is the right guard for performance, concurrency and data bugs. When practical, prove it red then green.
- Run the wider suite: does anything else break?
- Some incidents have more than one fault (a triggering bug, a missing guard and an observability gap). Say so rather than collapsing them.
- **Three failed fixes: stop.** You are in a local minimum, looping on your own failed logic; the next move is a fresh perspective on the diagnosis, not fix number four. If the cause is structural (state modeled wrong, coupling forcing the bug, an abstraction that cannot represent reality), switch to `legion:architect` to design the fix and resume at fix and verify. If the diagnosis itself is uncertain, escalate to `/council` for a differential diagnosis: package the observations, evidence and live and rejected hypotheses, attacking the diagnosis, not reviewing code prematurely. The loop guard backs this: the same failure three times nudges, a third trip halts the run and writes `.legion/reports/stuck-*.md`; start from that file, and the owner clears the history with `legion guard reset-failures` once resolved. After a halt, one Sage round; a further round needs materially new evidence.

**Time budgets are advisory.** Blowing past a rough per-phase budget by about 2x is a signal to reconsider the approach, not an escalation trigger and not permission to stop. The escalation trigger is the three-failed-fixes rule, which is about evidence, not the clock.

**Post-mortem, for a non-obvious bug.** When the root cause was a genuine trap a future agent would hit (an API that needs null handling under load, a framework footgun, an environment-specific trap), capture it through `legion:learn` or the host's durable memory, if it provides one; otherwise state the rule in the final report. The bar is a standing trap worth remembering, not a log of this one fix. State its scope (language, layer or condition) so one incident does not become an unconditional law.

**Optional external review.** Run `/council code <changed-file-or-diff>` only when the operator asks for Council, a jury or external review; ordinary fixes close on regression and relevant-suite proof. This reviews a finished fix, unlike the local-minimum escalation above, which attacks a stuck diagnosis.

## Anti-patterns

- "Random change, did it work?": no isolation, no learning.
- **Masking the symptom.** Before accepting a fix, ask in order: does it prevent the bad state or just handle it? Does it leave the failure visible if it recurs? Is there a regression oracle that would catch the recurrence? Does it change a contract or type? A bare handle-and-hide (try/catch, null guard, retry) that answers "just handle it" is rejected: reinvestigate.
- "Works on my machine": the environment differs from production; instrument production.
- Adding logs but never reading them. Calling it fixed without a regression oracle.
- "Probably a race condition" is a hypothesis, not a diagnosis. Prove it with a race detector (TSan, Go `-race`), not with more reading.
- Optimizing without a baseline: you cannot claim an improvement you never measured.
- Bundling several possible fixes in one patch: you lose the causal signal.

## The bug is intermittent (cross-thread, GIL, load)

- Unit tests will not catch it; instrument production telemetry. Stress-test under representative concurrent load and report failures as N of runs, never "sometimes".
- Look for queue overflow, log gaps, dropped frames, swallowed exceptions and fallback paths masking the real issue.
- For a flaky test, vary the dimensions that actually cause flake: random seed, test order, timezone and locale, system clock, leftover filesystem or database state, dependency version, parallelism.
- Telemetry needs fields to be evidence: trace id, span id, environment and deployment, service version or revision, structured error (type, message, stack), active feature flags and a pseudonymous tenant or user key. OpenTelemetry semantic conventions are the default shape. "Add logging" without these produces volume, not evidence.

## Performance bugs

Never optimize without a baseline. (1) Measure and record the baseline (p50 and p95, throughput, resource use) under a representative load. (2) Profile the failing surface and find the actual hotspot rather than the suspected one. (3) Make the smallest change to that hotspot. (4) Re-measure against the same baseline and load. (5) Where practical leave a performance budget or guard so the regression cannot return silently. A performance fix with no before and after number is not verified.

## Data and database bugs

1. State the violated invariant precisely ("every order has exactly one payment row").
2. Trace the full write path: migration, transaction boundary, ORM behavior, raw SQL, retries.
3. Look for a missing or too-narrow transaction, a partial write, a lost update or read-modify-write race, an unguarded `DELETE` or `UPDATE`, tenant-id confusion and non-idempotent retries.
4. Fix forward-safely, and check whether existing corrupt rows need a separate, reviewed repair.

Never test a hypothesis by mutating production data; use the development instance or a copy.

## Multi-component systems

For CI to build to signing, client to API to service to database, daemon to UI and similar chains, instrument each boundary before fixing: what enters this component, what exits it, which environment or configuration values are visible here, and where the first bad value or missing state appears. Fix at the first failing boundary, not where the exception finally surfaces.
