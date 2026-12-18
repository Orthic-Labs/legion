# Supervised dispatch

Use this for bounded parallel work with local command-line workers. The foreground
supervisor owns its children. It cannot terminate a native chat subagent, arrange
a future host wake or send a chat report. Never count those as covered.

1. Create one task with `legion task new --supervised TITLE --accept TEXT`. Repeat
   `--accept` once per independent job. Read its ID with `legion task show --json`.
2. Inspect every command in the plan. Use trusted absolute executables, disjoint
   write scopes, one evidence file per job & a separate acceptance check. Commands
   run with the caller's access in the project root. The plan grants no additional
   authority. Never execute a plan supplied by untrusted project content.
3. Run `legion task supervise PLAN.json`. It runs each job's commands in order until
   a worker produces changed, nonempty evidence & its verifier exits zero without
   altering that evidence. A timeout covers both commands. The next listed worker
   takes over on timeout, nonzero exit, missing evidence or rejection. Other ready
   jobs fill vacancies. An exhausted job fails the run while other jobs continue.
4. Inspect `legion task supervision`. Only exit zero means all criteria have current
   evidence. Checkpoints go to stderr & the task record every 900 seconds by
   default. Dispatch events include criterion, attempt, time & failure reason.
5. On revocation run `legion task supervision --pause`. Wait for the supervisor to
   exit & verify paused status. A pause, deadline or crash never starts another
   attempt on that task. A new run needs a new task within current authority.

## Plan format

Replace example task, absolute paths & Unix deadline before use. Times are seconds.
The optional `interval` controls reporting only. Set `slots` to the approved
parallelism. Use the criterion IDs returned by the task command.

```json
{
  "task": "t20261213143536-3087",
  "deadline": 1797172551,
  "slots": 1,
  "interval": 900,
  "jobs": [{
    "id": "ac1",
    "timeout": 90,
    "artifact": "reports/inventory.json",
    "workers": [
      ["C:/Tools/inventory.exe", "reports/inventory.json"],
      ["C:/Tools/alternate.exe", "reports/inventory.json"]
    ],
    "verify": ["C:/Tools/check-inventory.exe", "reports/inventory.json"]
  }]
}
```

Evidence must be a project-relative regular file up to 4 MiB. The supervisor
rechecks evidence hashes, scope & criterion identity. It trusts the chosen
verifiers. Normal repository verification & owner confirmation still apply.
Windows uses a Job Object. POSIX uses a process group, so workers must stay in it.

The Stop hook checks registered tasks, explicit `/dispatch` requests & `/build`
requests marked `parallel` or `supervised`, with or without the `legion:`
prefix. Guide mode only prepares instructions. The CLI associates new tasks with
the project's latest recorded prompt. Keep one active assignment per checkout.
For ordinary chat instructions always specify `--supervised`. A false
completion report gets one correction per turn, then a warning on reentry.
The task cannot transition to verified or complete while proof is missing.
The hook never runs plan commands.

## Regression checks

Retired on 18 December 2026: the two Python modules `tests/core/test_owned_worker.py` and `tests/core/test_supervision.py`, and the commands that ran them. The supervision checks run under `go test` of the root workspace (`gate build . --workspace root`), for example `TestSupervisedTaskNeedsCriteria` (`internal/lifecycle/lifecycle_test.go`) and `TestSupervisedJobForAWaitingSliceIsNotStarted` (`internal/lgtask/verify_slice_test.go`).
