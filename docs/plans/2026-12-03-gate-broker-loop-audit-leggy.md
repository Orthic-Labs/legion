# Gate and broker loop: Legion's independent audit and plan (version 2)

- **Date:** 3 December 2026. **Author:** Legion lead chat on the Mac ("leggy").
- **Asked by:** Adrian, in the Pulse chat on the Dell, 3 December about 09:18 UTC: "do a deep audit, study all the failures surrounding gate and broker and why this fucking loop wont end ... all i need is 4 things. everything through gate, class a first, max cache hits adn parallelization within limits."
- **Status:** a proposal. Nothing was built, run or changed. Per Adrian's later orders no chat runs or implements anything until the master plan is validated.
- **Version 1 was blocked** by an independent review (`/Volumes/D/scratch/gate-coordination/loop-audit-leggy/oracle-review-plan-leggy.md`). It repeated five things that had already failed. Section 4 lists them. This version replaces it. I checked the review's citations in the record myself and found one of them stale (section 7).

## 1. What I read

| Evidence | Where |
|---|---|
| The SSOT, 16 October to 29 November: 60 asks, 42 decisions, 166 regressions, 21 plans | `rustright/docs/audits/loop-2026-11-10/SSOT.md`; sections 1, 2.2, 4.5, 5.2, 6 in full, decisions D4, D18, D20, D32, D41 in full, the rest by search |
| Gate history, broker history, Mac transcripts, Mac run records, other Mac chats | `evidence-A` to `evidence-E` in `/Volumes/D/scratch/gate-coordination/loop-audit-leggy/` |
| The 23 August cache experiment | RightKit `docs/plans/evidence/rightkit-thin-build-control-v2.8-cache-experiment.md`, lines 141 to 164 |
| Commits 29 November to 3 December, both repositories; the 1 December loop-exit plan; the top of the gate contract | read by me |
| CodeRight's plan, version 2 | `/Volumes/D/scratch/loop-audit/cr/plan-cr.md`, read after my version 1 was written |

**Not read:** the Dell's transcripts and run records. The Mac could not reach the Dell's files on 3 December.

## 2. Where the four requirements stand

| Requirement | Measured on the Mac | Reading |
|---|---|---|
| Everything through the gate | 4 "bypassed gate" complaints in 650 of Adrian's messages | The smallest of the four problems. A bypass that never reaches the broker leaves no record, so this is a count of complaints, not of bypasses. |
| Class A first | Class A runs first. But checks that need no compile still run after it: the Pulse Mac run of 2 December passed Class A and was refused one second into the compile stage, twice. | Not met. |
| Maximum cache hits | Gate row cache, Class A: 56% to 98% by week. Compiler cache: 0% on the Mac; on the Dell 61 hits against 9,460 misses on 29 November. | Not met, and the cause is not proven (section 5, part 3). |
| Parallel within limits | 88.5% of broker build jobs started with no other build job running. Queue wait: median 51 s, 90th percentile 9.6 min, worst 34 min. | See below. |

**The 88.5% figure does not mean what version 1 said.** Adrian's decision D4 ("One per app", 7 November) and D32 (29 November: "1 compiled per cargo lock unless multiple cargo locks ... build into the same directory in that case it was just 1 per app ... even within that compiled multiple crates ... together") put the parallelism inside one cargo call. Under those decisions, jobs of one app running one at a time is the design. The failure is that the gate asked for many small calls: 61 one-crate requests for CodeRight on 29 November, 32 run in 7,464 s and 29 cut by the broker's two-hour queue deadline (SSOT line 58). The number that matters is cargo calls per workspace and stage, and it should be 1.

## 3. Why the loop does not end

**C1. Every fix costs a gate release, and both ways of releasing have failed.** One fix per release: seven releases in one day on 25 and 26 November (L30). Every fix in one release: reopened within two days by its own next release (P20). The count is 91 gate versions and 66 gate installs on the Mac. The release rhythm is not the cause. The cause is that defects are found by app runs after the release, one at a time.

**C2. Two of the four requirements have no acceptance line.** The acceptance lines for cache cover the gate's row cache only (SSOT line 60). The one-call rule was tested on a fixture that could not show the split (line 58). So acceptance passed 13 of 13 on 29 November while CodeRight ran 61 requests one after another.

**C3. The compiler cache was worked on once, in August, and the result was not carried forward.** The 23 August experiment got 0 Rust hits in all three runs, including the run at an identical path with the base-directory setting on. It put the misses down to incremental workspace crates, crate types that invoke the linker, and cold dependencies, and it kept Cargo's incremental default. Since then, about 25 commits changed the gate's row-cache keys and none acted on the compiler cache. Agents (including me in version 1) kept proposing the base-directory setting as if it were untested.

**C4. The parallel rule was decided, committed and not shipped.** `224b3af08` (29 November, gate 0.6.95) makes the crates of a workspace compile in one call. It is not installed on the Mac, which runs 0.6.94. Meanwhile "send every command at once" was tried three times (0.6.64, 0.6.70, GC-A35) on a reading of the 615-second clippy that the broker's own receipts contradict (L27).

**C5. Nothing mechanical records a failure or refuses its repeat.** The ledger files behind the SSOT stop at 29 November. Decisions were reopened 124 times. Reviewers that judged proposals (Neon, the Council) became queues. My own version 1 is an example: it said "checked against the SSOT" and still repeated the August experiment.

**C6. The environment moves under the gate.** 22% of Class A reruns on the Mac followed a change of tool identity. The evidence infers that Node switched between v22 and v26 from one shell to the next; this is not proven. The list of RightKit packages is shipped inside each gate, so a new package blocks every app until a new gate is promoted. That stopped the Pulse Mac build on 2 December.

## 4. What version 1 repeated, and what replaces it

| Version 1 said | It was already tried | Version 2 |
|---|---|---|
| Turn on the base-directory setting; "never tried" | 23 August, three runs, 0 hits, setting left off | Part 3: attribute the misses from existing records first. The setting is tested only if the records point at paths, and then at two paths. |
| The broker orders writes to one folder | Gate 0.6.66 (`78159e4cd`), which produced the serial pattern I measured | Part 2: ship the one-call change that is already committed. No new design. |
| Each change ships as its own release | L30, seven releases in one day | One candidate, as Adrian asked. I do not claim the rhythm is the fix (C1). |
| A scoreboard outside the contract, no acceptance run | D18: "There should be no separate contract and test." D20: "remove all dependency of gate reporting anything". | Part 1: two missing lines in the existing acceptance, read from the broker's records. |
| Git commit hooks for the repeat check and the single writer | The pre-push hook never ran on the Mac. Adrian, 29 October: "the commit and push has to have no class a or compile checks ... if it's ... being bypassed, remove it". | Part 5: the check lives in the gate command. No git hook. |
| A model checks every commit and build request | Neon, 24 to 29 November: it became a queue | Part 5: the model labels a failed run after the fact and approves nothing. |
| "Predicted" numbers in the approval request | NN-23 evidence sheet: agent prose that nothing checked | Dropped. The request carries measured numbers only. |

Other errors in version 1, corrected here: 389,085 is the number of gate scans that ran, not broker jobs. The largest Mac failure cluster is the Xcode tool cache under `/var/folders`, inferred, not a compiler cache folder. "65% of broker installs were followed by a fix in the same area" counted any later commit with a fix word and is withdrawn. Earlier plans did score real runs (P01 version 2.7, P19). Acceptance moved onto real apps on 30 November (`eefb14fdc`).

## 5. The plan

Five parts. Parts 1, 2, 4 and 5 are gate code for the one writer Adrian named (the RightKit front-end chat). Part 3 starts as reading and may end there.

### Part 1. The two missing acceptance lines (all four requirements)

Add to the existing acceptance (GC-A27, which already runs on HeardRight, CodeRight and Pulse) the two lines it lacks, both computed from the broker's job records and not from anything the gate reports:

1. **One call:** cargo calls per workspace and stage on a real app. Pass is 1.
2. **Repeat costs nothing:** a second run of the same commit sends 0 jobs to the broker.

No third line for a compiler-cache rate yet. Nobody can state a reachable target for a changed commit until part 3 is done, and a line without a number is prose again.

- Resembles: the acceptance list was rewritten on 5, 20 and 30 November.
- Difference: this is not a new list. It adds the two lines whose absence let 29 November pass, to the test Adrian already locked, and takes nothing from the gate's reporting.
- This is contract text, so it is Adrian's decision.

### Part 2. Parallel: ship what was decided

Put `224b3af08` in the candidate. Under D4 and D32 that is the whole parallel change for one app. Then read three things from the broker's records of the acceptance runs, and change nothing further until they are read:

- whether the one call uses the machine up to the 80% pool (D41);
- whether any request still waits long enough to meet the two-hour deadline (with few large calls in place of 61 small ones it should not);
- each gap over 2 s, with what the gate and broker were doing in it. This is CodeRight's attribution table, and I adopt its measurement: a gap counts only when the broker had no job from any run.

Not included: sending every command at once, batching windows, or any change to one-per-app.

### Part 3. Compiler cache: find the cause before touching a setting

1. From records that already exist, split the Dell's 9,460 misses by the cache's own categories: not cacheable because incremental, not cacheable because of crate type, or a true miss. No run is needed if the broker kept the cache's statistics per job. Whether it did is not verified.
2. If most are "incremental" or "crate type", the August finding stands: this cache cannot serve an app's own crates under Cargo's default. The reuse that matters for them is the app's warm output folder, which D4 already keeps to one per app. The measure is then how many crates Cargo rebuilt against how many changed, from the job logs.
3. Only if true misses on dependency crates dominate does the sccache version come into it. The installed broker already turns the base-directory setting on by default (RustRight `config.rs:1357` at `2eb95f3e`; version 1 wrongly said it was absent), but sccache 0.17.0 ignores it for Rust. The test would be sccache 0.20.1, the first version that applies the setting to Rust, at two different paths, which August could not run. Within one app the path is fixed, so the possible gain is reuse of shared dependencies across apps (SSOT line 16473 names exactly this as blocked on that support).

Step 3 changes installed configuration and needs compiles, so it needs Adrian's approval and comes last.

### Part 4. Class A first, by what a check reads

Adopt CodeRight's rule. A check that reads no compiled output runs in Class A. The gate refuses its own plan when such a check sits after the first compile.

The review found a hole: if each check's author declares what it reads, a wrong declaration passes. So the gate should derive it from the inputs it already hashes for that check's cache key, not from a declaration. Whether the planner records inputs well enough for that is not verified; the RightKit front-end chat can confirm from code.

- Resembles: moving checks into Class A one at a time (`d1ecaf7e6`, `1a24a0b21`, `0f34b08fa`).
- Difference: a rule over all checks, including ones not yet written.

### Part 5. The decision layer: a classifier and two refusals, in the gate command

I adopt the shape CodeRight and the master draft reached, because my hook design repeated failed mechanisms.

- **Classifier.** When a run fails or stops, one model call reads that run's folder and writes one ledger row: a cause from a fixed list and the earlier rows it matches. It judges no proposal and blocks nothing.
- **Two refusals, no model.** The gate command refuses a compile-bearing run when the same commit and command already failed with unchanged inputs, and when the last failed run of that repository has no ledger row.
- **Where.** In the gate command, which every harness goes through. No git hook, no Claude-only hook.
- **Who writes the ledger.** The classifier, not a chat. That answers who appends after 29 November.
- **The approval request.** It carries the Class A output on the exact commit (workspace rule R3), the measured numbers from the last run, and the ledger lookup. No predictions.
- **Model.** CodeRight is our own harness, but its installed build would need the gate to update, so it cannot carry this first. The model call is spend and is Adrian's decision.

**One writer.** I found no enforcement that is not a repeat: a git hook cannot tell chats apart under one git identity and was ruled out on 29 October. What remains is what Adrian ordered: the RightKit front-end chat writes, and the other four leads validate by reading commits and transcripts.

**Left open on purpose.** Reading the package list at run time is new, but the trust design is missing: which commit, how it is verified, and how the list enters the Class A key. Pinning Node rests on an inferred cause. Both go to the RightKit front-end chat as questions, not as plan items.

## 6. Order and exit

1. Part 3 step 1 and the gap table: reading only.
2. Parts 1, 2, 4 and 5 written and unit-tested into one candidate, without a compile. Adrian's asks 13 and 47 as quoted in CodeRight's plan: "finish all the coding first and build once"; "no gate release with one fix in it".
3. One approval request, then the existing acceptance on the three apps on each host.
4. Part 3 steps 2 and 3, if the reading calls for them.

**Done means:** the existing acceptance, with the two added lines, passes on HeardRight, CodeRight and Pulse on both hosts; and no gap over 2 s remains unexplained in the table.

**ETA:** unmeasured. The first step on the critical path is the RightKit front-end chat confirming what part 4 needs from the planner.

## 7. What I am not sure of

- The cause of the compiler-cache misses. The August explanation is the only tested one.
- Whether the broker kept per-job cache statistics and Cargo's fresh-or-rebuilt counts.
- What made one clippy take 615 s on 24 November. The recorded cause is wrong (L27) and nothing replaces it.
- The Dell's records, which I did not read.
- A stale fact in the record, which the review of my plan also repeated: decision D41's row says the installer still writes a pool of 2. SSOT lines 1696 and 13302 say it has written 10 since `f5e8c1fe` on 10 November. I have not read `bootstrap.rs` to settle it.
- This version has not had its own independent review.

## 8. Prior art

| Project | What it offers here | Licence | Use |
|---|---|---|---|
| [sccache](https://github.com/mozilla/sccache) | The cache already in the broker. Version 0.20.0 applies the base-directory setting to Rust ([PR 2918](https://github.com/mozilla/sccache/pull/2918)); both hosts pin 0.17.0. It reports non-cacheable calls by reason. | Apache-2.0 | Reuse its own miss categories in part 3 |
| [Bazel remote cache debugging](https://bazel.build/remote/cache-remote) | Method for a missed hit: record two runs and compare them | Apache-2.0 | Method only, if part 3 reaches step 3 |

RightKit owners: the gate is `@rightkit/release`, the broker is RustRight. Nothing new is built outside them.
