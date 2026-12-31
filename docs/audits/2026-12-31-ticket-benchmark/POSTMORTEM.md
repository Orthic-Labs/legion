# Postmortem: Legion in the three-system ticket benchmark, 30 and 31 December 2026

Written by the agent that set up and ran the benchmark. "The harness" below means that agent's own scripts around the three systems. Every number comes from the files in [`evidence/`](evidence/). Code, ticket text, diffs and transcripts are left out because this repository is public; they are on the private CodeRight branches `bench/legion-1230`, `bench/noodle-1230` and `bench/pocock-1230`.

## Verdict

This run does not show how good Legion is, and it cannot name a best system. Of 59 tickets that counted, Legion's workers started 23. The other 36 were marked blocked without a worker ever reading them, because each sat behind a ticket that could not be finished or was not finished. Most of the lost time and the voided results were the harness's fault, not Legion's.

| Legion, 59 counted tickets | Tickets |
|---|---|
| Passed the independent judge | 10 |
| Claimed finished, judge rejected the proof | 2 (#865, #915) |
| Not finished in time | 1 (#871) |
| Blocked after a worker looked at it | 10 |
| Blocked, never given to a worker | 36 |

Seven more tickets needed paid API calls that could not be capped. They were excluded for every system.

Wall time was 7 h 19 min (17:34 to 00:53 UTC). Spend was $18.43 for Legion and $1.57 for the judge.

## Where the money went

| Spend | USD | Share |
|---|---|---|
| 10 tickets that passed | 10.71 | 58% |
| #871, not finished | 4.01 | 22% |
| 10 tickets found blocked by a worker | 1.67 | 9% |
| 2 excluded tickets that had already run | 1.32 | 7% |
| 2 rejected claims, including one repeated run | 0.72 | 4% |

One ticket, #910, cost $6.20 and took 124 minutes. That is more than the other nine passes together. Up to $0.76 of it came from two interruptions by the harness. Costs of killed calls are estimates and are marked in `calls.csv`.

## Where the time went

Two worker slots were available for 439 minutes.

| Workers busy | Minutes | Share |
|---|---|---|
| Two | 134 | 31% |
| One | 273 | 62% |
| None | 32 | 7% |

- **18:49 to 19:39, one slot idle for 50 minutes.** The harness released tickets in waves, and #910 held up the next wave.
- **20:21 to 20:51, both slots idle for 30 minutes.** The harness waited for the judge before opening dependent tickets.
- **21:39 to 00:53, one slot idle for over three hours.** Only #871 could run. Everything else was behind it or behind #886.

## Root causes

### 1. The ticket graph was never tested before the run

The harness froze 66 tickets and checked that the graph had no cycles. It did not check whether the tickets could be finished, or what would happen if one could not.

- #886 asks for a result that its own scope forbids. 21 tickets sit behind it.
- #868 and #869 need a Windows machine and a Mac. Two tickets sit behind them.
- 10 tickets were blocked at their own finish line, and 23 more could only be reached through them. **At most 26 of the 59 tickets could be finished by any system.** Thirteen of those 26 sit behind #871.

This could have been worked out from the ticket texts before spending anything. It was found at 22:02, four and a half hours into the run, by reading why #886 had failed. The benchmark should have stopped there for a corrected ticket set. It went on instead. The ticket was rewritten on 31 December at 02:27 UTC, after Noodle had been stopped. Legion's tickets from #886 on ran again in a second pass, described below.

### 2. The harness was wrong in ways that hit Legion first

| Fault in the harness | Started | Found | Effect on Legion |
|---|---|---|---|
| Tickets released in waves, with a 90-minute limit | 17:34 | 18:54, fixed 19:39 | 50 minutes with one slot idle |
| Dependency repository's main branch missing from the workers' copy | 17:34 | 20:13 | #865 run twice; 40 results voided |
| Dependents opened on the judge's pass, not the worker's claim | 17:34 | 20:51 | 39 results voided; about 30 minutes with no worker |
| Low-disk guard made one worker wait for the other | setup | 21:34 | #886 delayed about 2 minutes |
| Judge took #871's first claim as final and deleted its folder | setup | 23:07 | Session cut off, resumed at 23:08 |

In all, 93 results on 40 tickets were voided, some tickets up to three times; `voided.csv` lists them. Only two had used a worker: the first run of #865 ($0.20) and the first part of #871, whose session was resumed. Legion ran first, so it met every fault first. That alone makes its total time unfit for comparison.

The wave fault was seen at 18:54 and left running for 45 minutes. It was fixed only after Adrian asked what the worker was doing.

### 3. The full Legion method was not what ran

The harness used Legion's triage commands as a queue: freeze, lease, supervise, reconcile and validate. Each ticket went to one Sonnet session with the Legion plugin installed. The harness itself, not Legion, worked out dependencies, merged finished work and resumed interrupted sessions. No step made Oracle review a result. The run therefore tested Legion's queue and its plugin, not lead, Alchemist and Oracle working together.

### 4. Real gaps in Legion that the run exposed

- **The triage queue knows no order between tickets.** It has links for "superseded by" and "depends on a pull request", but none for "ticket B needs ticket A" (`internal/triage/types.go`). The harness had to create 46 separate runs to get the order right.
- **Nothing in the queue reruns a proof.** Validation checks the receipts, not the work. All 46 runs report `quality.sampled` as 0. #865 had typed the comparison number into its own proof, and #915 proved its installer only against a stand-in. Both were caught by the outside judge. In Legion's own records both stood as "qualification pending", not as proven.
- **A worker's receipt and the stop check can disagree.** On #871 the worker filed "failed". The stop check then asked whether it was really done, and it answered "No, I stopped early" and went back to work. The check was right, but nothing marked the first receipt as provisional.
- **There is no rule for a ticket that is too big.** #871 cut the wrong-way links from 349 to 105 in its first session, then used up a four-hour limit without finishing. It had no way to hand in the finished part and split off the rest.

## Why Legion was not fixed during the run

The assignment was to run each system as it ships, so changing Legion midway would have spoiled the comparison. That does not excuse what the harness author failed to do:

- the missing dependencies and the unchecked proofs in section 4 were visible by 19:40 and were not written up for Legion;
- the queue was not stopped when #886 showed that the ticket set could not work;
- status reports listed "46 blocked" without saying that 36 of those had never been started.

## Noodle, stopped by Adrian at 02:25 UTC

Noodle's counted run lasted 56 minutes and settled 19 of the 59 tickets: 9 passed, 9 were correctly blocked and 1 failed. It cost $6.20, plus $0.55 for the judge. See `noodle-results.csv`, `noodle-calls.csv` and `noodle-events.csv`.

**What it did right**
- Two workers with no waves: a freed slot was refilled within seconds.
- Each ticket got its own worktree, and finished work was rebased and merged through one queue. Six tickets merged and none conflicted.
- After a crash it restarted from its own files and picked up the interrupted tickets.

**What went wrong**
- It quit by itself three times in 48 minutes, plus once in an earlier voided run. It watches the folder it writes to, so its own saves flood the watcher. Four worker sessions were killed before they had claimed anything, about $1.41 of work, and a fifth just after its claim on #915.
- It waits for Claude to exit but never closes the session, so with this Claude Code version it hangs. It ran only because the harness closed idle sessions for it.
- Its scheduler is a model call that repeats when nothing has changed: 13 calls, $0.70, several of them about 30 seconds apart with no orders produced.
- It merged a commit from #903, a ticket its worker had reported as blocked.
- #915 was claimed done, then a crash sent it out again. The first claim passed the judge and the second failed.
- It gave up on #910 after 89 seconds. The judge rejected its reason. Legion passed that ticket.

Two faults were the harness's: the first start was not recorded (about $0.14), and a 28-minute run was voided because Noodle had not been told which branch to merge into ($1.12, plus $0.09 for the judge).

## Legion and Noodle on the same 19 tickets

These are the tickets Noodle had settled when it was stopped.

| | Legion | Noodle |
|---|---|---|
| Passed | 9 | 9 (counting #915's first claim) |
| Worker cost | $11.45 | $5.42, plus $0.70 for its scheduler |
| Worker minutes | 225 | 90 |
| Cost without #910 | $5.25 | $5.17, plus the scheduler |
| Minutes without #910 | 101 | 88 |

Apart from #910 the two are level. Both used the same model, and most of these tickets are small. **The visible difference is #910: Legion spent $6.20 and finished it; Noodle spent $0.25 and wrongly called it blocked.** Nineteen tickets, run once each, are too few to rank the systems. Noodle also had a warmer build cache because it ran second.

## Pocock, stopped by the harness at 03:35 UTC on 31 December

Adrian ruled that a full run was not needed once there was enough evidence to improve Legion. Pocock ran for 64 minutes on the corrected ticket set, for $6.55 plus $0.72 for the judge. See `pocock-results.csv`.

| Pocock, 59 counted tickets | Tickets |
|---|---|
| Passed the independent judge | 5 |
| Claim rejected | 5 (#865, #892, #910, #913, #927) |
| Blocked | 35 |
| Not finished or not started when stopped | 14 (#871 to #884) |

**What it did right**
- One orchestrator read the tickets, grouped related ones and handed each group to a worker: 14 worker tasks covered the 45 tickets it settled and #871. Four tickets on one crate shared one worker and one build.
- It settled 18 tickets that sat behind an unfinished one with a single cheap check, and wrote down what each was waiting for.

**What went wrong**
- It gives up early. It called #918 blocked because system packages were missing; Legion unpacked them without root and finished. #886 and the tickets behind it then stayed closed. It also gave up on #910 and #914, which Legion passed.
- Nothing proves a claim before the next ticket builds on it. The judge refused four of its nine finished claims, and its reason for calling #910 blocked.
- It merged partial work from five blocked tickets into the shared branch, as Noodle had done once.
- Its workers live inside one session. When that session went quiet, Claude Code ended it after ten minutes with two workers halfway. The harness raised that limit and restarted it at 03:00.

On #871 it had 140 wrong-way links left after its checkpoint; Legion had 105 after its own unfinished run, from 349.

**Comparison with the other two.** Pocock passed fewer tickets (5) than Legion (10) or Noodle (9), but it was judged on a corrected #886, had the warmest build cache and was stopped early. This is not a ranking.

## Second pass: the revised Legion, 03:36 to 10:08 UTC on 31 December

Pull request 304 ran the 35 tickets that were still open after the first pass, as one queue, with dependencies, a check on every claim and one merge line. #886 had been corrected first. The pass had what was left of Legion's $40: it spent $17.37 on workers and $0.92 on the judge. See `second-pass-results.csv`.

| Result | Tickets |
|---|---|
| Passed | 4: #865, #871, #886, #887 |
| Blocked, accepted by the judge | 1: #888 |
| Claim rejected | 1: #872 |
| Money ran out | 2: #895 (nothing handed in), #896 (a small part) |
| Not worked on | 27 |

**What worked**
- **Refused claims went back and were repaired.** #886 passed on its second try with the judge's reason in hand. #887 did too, but its first refusal was the harness's fault.
- **#871 was finished.** It is the ticket that beat all three systems the first time: 349 wrong-way links down to 0, no test removed, 541 and 548 tests passing. Linux only, and one change to how a runtime object is built needs a person's review.
- **#888 found something real.** The rebuilt program passed 3 of 64 end-to-end journeys; the older frozen build passed 52 on the same machine. Fixes made for the old build were never carried over.

**What did not**
- **It was slow because of builds, not thinking.** Up to the end of #871, about 80% of worker time went into running commands. #871 alone took 235 minutes and $8.44, with 93 compile commands and 11 full test runs.
- **A proof can be narrower than the ticket.** #872 proved the two crates it changed; the ticket asks for the whole workspace. Nobody compared the two before a build of about 17 minutes.
- **Money ran out in the middle of tickets.** The limits were the harness's, but the queue counts such a stop as a used attempt.

- **The code moved on during the run.** By the afternoon of 31 December the dependency repository had finished the server split another way. The finished work on #866, #871, #872 and #918 was no longer needed there, and 13 waiting tickets (#872 to #884) had lost their purpose. The run worked from a copy frozen on 30 December and never looked again.

**The harness's faults in this pass**

| Fault | When (UTC) | Effect |
|---|---|---|
| Judge folder not readable | 03:56 to 04:05 | First check delayed |
| Disk guard deleted build files in use | 05:24, and once for #871 | #887 wrongly refused; one failed compile in #871 |
| Resumed sessions counted twice | until 07:29 | $19.82 recorded instead of $13.63; the run stopped early at 07:27 and three tickets were wrongly blocked, then reopened |
| Per-ticket limits set too low | 06:33, 09:15 | #871 cut short once; #895 ended with nothing handed in |
| Shared package cache made unreadable while setting up another lane | 09:08 to 10:00 | #872's first check void. It was checked again on the same commit and failed on its merits |

$2.40 was moved from the judge's share to the workers' inside the same $40.

## CodeRight as the worker

Adrian asked whether the same work can run through CodeRight, both by driving the Claude CLI and through the API. The same tickets, start commit, prompt, model and judge were used three ways. No Legion plugin was loaded in any of them. See `coderight-results.csv`.

| Ticket | CodeRight via Claude CLI | CodeRight via API | Claude CLI alone | First Legion run |
|---|---|---|---|---|
| #862 | pass, 588 s, $0.14 | pass, 566 s, $0.06 | pass, 755 s, $0.17 | pass, 743 s, $0.18 |
| #892 | pass, 66 s, $0.10 | pass, 38 s, $0.06 | fail, 168 s, $0.21 | pass, 50 s, $0.11 |
| #904 | pass, 248 s, $1.44 | pass, 357 s, $1.75 | pass, 245 s, $1.63 | pass, 250 s, $1.20 |
| #914 | pass, 756 s, $1.26 | pass, 591 s, $0.70 | fail, 3372 s, $1.01 | pass, 640 s, $0.74 |
| #927 | pass, 206 s, $0.89 | pass, 232 s, $0.64 | pass on second judging, 264 s, $0.88 | pass, 136 s, $0.52 |
| **Total** | **5 of 5, $3.83** | **5 of 5, $3.21** | **3 of 5, $3.90** | **5 of 5, $2.75** |

The Legion column comes from the first pass, on the API and with the Legion plugin. The five tickets were picked because Legion had passed them, so its 5 of 5 is no result.

- **CodeRight completed real tickets on both routes.** All five passed on each route, with no plugin and no retry.
- **The Claude CLI alone failed two tickets** by calling them blocked: #892, where the finish line was already met, and #914, where a tool for freezing the register was missing. The judge accepted neither reason. CodeRight used its own checksum for #914 and said so.
- **#927 was judged twice in all three arms.** The judge sees the first 120,000 characters of a diff, and about 95% of the files were unchanged imports. The CLI alone failed the first time for lack of visible evidence. All three passed once the imports were left out.
- **Do not read the 56 minutes on #914 as CodeRight being faster.** The CLI alone chose a heavier proof with a release build, slept for fixed periods adding up to as much as 53 minutes, and shared the machine with other builds.
- **Dollar figures are not like for like.** The CLI stores its cache at the one-hour rate and the API route at the five-minute rate, which is half the price. CLI figures are list-price equivalents.
- One run per ticket. This shows that CodeRight can do the work. It does not show that it is better.

Harness faults here: the first start of both CodeRight arms was void because CodeRight keeps its state in the account's real home folder, whatever `HOME` says. One API cost was first misread as $0.03 instead of $1.75. A full disk broke the first check of #862 in two arms; both were checked again. Only #862 ran one arm at a time, so its times are the cleanest.

## Third pass: 12:01 to 23:21 UTC on 31 December

Adrian raised Legion's cap to $80 in total. This pass started from newer code and ran a new ticket, #935, first. #936 was added during the pass. It spent $30.69 on workers and $0.93 on the judge. $6.98 of the worker figure is estimated from token counts, because those sessions were stopped before they reported a cost. Some of that may be counted twice, so read it as an upper limit. See `third-pass-results.csv`.

| Result | Tickets |
|---|---|
| Passed | 5: #895, #896, #897, #935, #936 |
| Blocked, accepted by the judge | 1: #888. All but one of its journeys pass; the last needs a program signed in to Adrian's account |
| Never started, for lack of money | 14: #898, #901, #902, #905, #907, #908, #911, #912, #913, #915, #920, #921, #922, #926 |

The passed work is in open pull requests or being prepared as one. None is merged or published.

**What worked**
- **The judge caught two proofs that proved nothing.** #935 compared the old program with itself. #896 had run its journeys on the old code but did not show it. Both passed on the second try.
- **#888's finding from the second pass led to a fix.** Regression journeys passing on the main branch went from 41 to 55 of 64 with #935, and the last failures but one turned out to be a mistake in a test.
- **#936 passed on its first try, and found a fault that no test had shown:** the idle requests meant to keep a cache warm could never succeed, because their empty replies were refused.

**What did not, in Legion**
- **A parked or interrupted ticket is labelled "accepted"**, the same word as a passed one. The lead has to look up which it is.
- **A live ticket cannot be sent back or reordered.** Tickets run by number. The lead told Adrian that #936 would run first; it did not.
- **Stopping the runner leaves its workers running**, and a worker's cost shows only when it ends.
- **"Done" does not include being ready to merge.** #935 and #936 broke lint rules, and #896 and #936 changed published packages without raising a version. Neither the workers nor the judge said so.
- **Workers repeat whole proofs.** Told not to, #935 skipped the clean copy that would have shown its proof was broken.
- **The target moved again.** The main branch changed under #935's pull request within two hours, and the work had to be merged and tested again.

**What did not, in the harness and the lead's own work**

| Fault | Effect |
|---|---|
| The judge crashed in a loop from 15:45 to 16:16 because its copy of the code had no history | 31 minutes lost, noticed late |
| The secret scan stopped on a test fixture and on git setting names | Evidence pushed late; nothing secret was involved |
| Holding the 14 tickets still made a copy of the code for each | 7 GB used; #936 waited about 10 minutes |
| The container restarted at 19:55 | Running work stopped; the queue was frozen again with two tickets |
| The lead's script carried on after an error and pushed a commit that deleted most of a pull request's files | Replaced within minutes; only that branch was affected |
| The lead raised package versions wrongly twice for #896, once after overlooking an error in its own check | Two failed Linux builds before a clean one |

**Changes to make next, in this order**
1. Give parked, interrupted and passed tickets different labels.
2. Require a proof to show the old code failing, with a check that the two programs differ.
3. Add lint and version checks to what a worker must run before handing in.
4. Compare the start commit with the main branch when a ticket passes, not when its pull request is opened.
5. Let the lead set an order and send back a live ticket; make stopping the runner stop its workers.

## Limits of this evidence

- One run per system, one model, one container with 4 cores and 16 GB.
- The judge is a script plus one Sonnet call. It accepts a blocked claim if the reason is plausible and does not prove it. #886 was checked by hand and corrected from fail to blocked.
- In the first pass #865 was rejected for its proof. A separate count showed that its claim was true (539 tests on main, 540 on the port).
- #910 passed the judge, but its commit conflicted when merged with the other finished work and was left out.
