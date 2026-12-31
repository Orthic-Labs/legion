# Proposal: what to change in Legion after the benchmark

Status, 31 December: Adrian asked for the fixes. They are in [pull request 304](https://github.com/Orthic-Labs/legion/pull/304), not merged. It rests on [`POSTMORTEM.md`](POSTMORTEM.md). The order is by how much of the lost work each change would have prevented.

| # | Built in pull request 304 | Still open |
|---|---|---|
| 1 | `triage plan`: how many tickets sit behind each one, loops, and how many can finish when some cannot | Comparing a ticket's scope with its finish line. A person or a model still has to say which tickets are impossible. |
| 2 | `--deps` | |
| 3 | `--check-cmd`: a command judges each result, and a refusal goes back to the worker | The command itself. Legion does not ship one yet. |
| 4 | With a check set, a claim counts only after its verdict | |
| 5 | One work folder per ticket across attempts | The worker command has to resume its own session. |
| 6 | | Splitting a ticket that is too big |
| 7 | `--land-cmd`: merges one at a time; conflicts and refusals go back; blocked work is never merged | |

The parts are options on Legion's triage queue and stay off unless asked for.

| # | Change | Evidence | Done when |
|---|---|---|---|
| 1 | **Check the ticket set before spending.** For each ticket, compare the scope with the finish line, and list the machines, rights and decisions it needs. Then show how many tickets sit behind each one. | 36 of 59 tickets never reached a worker. #886 alone held 21. | On this ticket set, it flags #868, #869 and #886 and reports the number of tickets behind each before any worker starts. |
| 2 | **Give the triage queue ticket-to-ticket dependencies.** Lease a ticket only when the tickets it needs are claimed done, and record which claim opened it. | The harness needed 46 runs to imitate this and got it wrong twice (waves, then waiting for the judge). | One run handles all 59 tickets in order, and a free slot is never idle while a ticket is ready. |
| 3 | **Rerun the proof before accepting a result.** Use a fresh checkout of the claimed commit, then have Oracle read the ticket, the diff and the output. A number to compare against must be measured, not typed in. | #865 and #915; `quality.sampled` was 0 in all 46 runs. | Both claims go back to their worker with the reason, before the run counts them. |
| 4 | **Make a receipt final only when the worker has stopped.** A claim made before the stop check is provisional and can be replaced. | #871 filed "failed", then went back to work. | A test in which the stop check restarts a worker ends with one final receipt. |
| 5 | **Resume interrupted work.** Keep the worktree and session id with the lease, and continue them after a crash or timeout. | #910 was interrupted twice and resumed only because the harness did it. Noodle lost about $1.41 to restarts. | Killing a worker halfway leads to the same session continuing in the same folder. |
| 6 | **Handle tickets that are too big.** At a set time or cost, stop, keep the proven part, and split off the rest as a new ticket. | #871 used $4.01 and four hours, went from 349 links to 105, and delivered nothing that counts. | The proven part is accepted and the remainder appears as its own ticket. |
| 7 | **Merge finished work through one queue.** Rebase, merge one at a time, and send a conflict back to its worker. Never merge from a blocked ticket. | Noodle merged six tickets without a conflict but also merged blocked #903. Legion's #910 conflicted and was left out. | A conflicting result is repaired and merged, or reported as not merged. |

## Added after the second pass

None of these is built yet. They are in order of value.

| # | Change | Evidence | Done when |
|---|---|---|---|
| 8 | **Compare the proof with the finish line before running it.** A cheap read of the ticket and the proof command, before any build. | #872 proved two crates where the ticket asks for the workspace. It was refused after a build of about 17 minutes. | A claim like #872's goes back within a minute. |
| 9 | **Running out of money pauses the queue.** It must not use up an attempt or block the ticket. Before the limit, the worker commits and writes down what is left. | #895 spent $1.24 and handed in nothing. Three tickets were blocked by a false stop. | After the limit is raised, the same session continues where it stopped. |
| 10 | **Quick checks while editing, the full test run once before handing in.** | #871: 93 compile commands and 11 full test runs in 235 minutes. | The worker's instructions say so, and a repeat of a large ticket shows fewer full runs. |
| 11 | **Split big tickets before starting** (extends change 6). | #871 cost $8.44, almost half of the pass. | A ticket above a set size is cut into parts that can each be proven. |
| 12 | **Show the judge what changed, not the first part of the diff.** Give it a list of all files, leave out unchanged imports, and put small files first. | #927: the same kind of work passed or failed depending on what fitted. | The judge's reason never says the diff was cut. |
| 13 | **Let the judge reuse unchanged build output.** | Checks often started from an empty build folder, which cost 5 to 20 minutes on large crates. | A second check of the same ticket compiles only what changed. |
| 14 | **Look at the target branch again before each ticket starts.** If its goal is already met there, close the ticket without a worker. | #871 cost $8.44 and was overtaken the same day. | A ticket finished elsewhere is reported, not worked on. |

## Keep

- Legion's persistence on hard tickets. #910 is the one ticket where the systems clearly differed, and Legion finished it.
- The stop check. On #871 it was right that work remained.
- Leases, receipts and the run database. The run was stopped and restarted several times without losing a ticket.

## Take from Noodle

- Refill a free slot at once.
- One worktree per ticket and one merge queue.

## Take from Pocock

- Group small related tickets for one worker, so they share the reading and the build. Not built: the queue has a batch size, but it does not know which tickets are related.
- Settle tickets that wait on an unfinished one without a worker, and name what they wait for. Built.

## Do not take from Pocock

- All workers inside one session. When it ends, they all end.
- "Blocked" as an answer nobody questions. A missing package is work, not a blocker.

## Do not take from Noodle

- A model call as the scheduler. Choosing the next ready ticket is a graph lookup and costs nothing.
- Watching a folder that the same program writes to.
- Treating a process exit as proof that a ticket is finished.

## Next test

1. Correct any ticket that change 1 flags, as was done for #886 on 31 December. Leave out tickets that need a Mac, Windows or an owner decision.
2. Run the check from change 1 on the new set. Do not start until every remaining ticket can be reached.
3. Rehearse with two tickets that depend on each other, through claim, judge, merge and a deliberate kill, before the paid run.
4. Run at least three rounds per system, so that one ticket like #910 cannot decide the result.
