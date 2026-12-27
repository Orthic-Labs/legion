# Register and evidence

## Register

One JSON file for one repository, kept in that repository. `register.schema.json` lists the fields, `register.example.json` is a working file.

- `broken` and `fixed` are full commit IDs. `broken` shows the failure; `fixed` is normally the commit that fixed it, with `broken` its parent.
- `cause` names the mistake, not the symptom. Two cases with the same cause and platform are refused as duplicates.
- `platform` is `any`, `windows`, `macos` or `linux`. A case that failed differently on two platforms is two cases.
- `entry` is the production entry point the failure reached: a command, a function or an app journey.
- `recurrence` is how many times it happened; `impact` is `high`, `medium` or `low`. They order the work and do not weight the score.
- `check` can be added or changed after freezing. Everything else changes the denominator and needs a new `version`.

## Check

| Field | Meaning |
|---|---|
| `command` | Program and arguments, run from the root of the copy |
| `files` | The check's own files. The current version of each is put into every copy, because the check is usually younger than the failure |
| `setup` | Optional preparation. If it fails, the run proves nothing |
| `cleanup` | Optional. Runs on every exit, also after a timeout or Ctrl+C |
| `failure` | Text the check prints only for this failure: the assertion, not the test's name |
| `passed` | Text it prints when it ran and passed, so that "no tests found" is not a pass |
| `timeout_seconds` | 300 when absent, at most 3600. Covers setup and command |

The copies hold the files of the revision, not `.git` and not installed dependencies. A check that needs either, or that Gate has to build, runs its own way.

## Commands

```bash
legion regression check --register regressions.json
legion regression freeze --register regressions.json
legion regression replay --register regressions.json --current HEAD --case R1
legion regression record --register regressions.json --current HEAD --case R2 --run broken --exit 1 --log broken.log
legion regression mark --register regressions.json --case R3 --state blocked --note "needs a Bluetooth headset"
legion regression report --register regressions.json --current HEAD --baseline before.json --out coverage.md
```

`record` needs all three runs (`broken`, `fixed`, `current`) of the same check. `replay` in a repository with a `.gate.toml` refuses to run `go` or `cargo` itself.

## What makes a case direct

The log of the broken run contains `failure` and the check failed. The logs of the fixed and current runs contain `passed`, not `failure`, and the check exited 0. All three used the check as it is now, and the current run is of the revision the report is for. Any other result is shown as `rejected` with the reason:

| Reason | What to do |
|---|---|
| It failed for another reason | Read the log. A missing dependency or a compile error is not the failure |
| The check passed on the broken revision | It does not catch the failure. Change the check |
| The run is of another revision | The code moved on. Replay it |
| The check changed after this run | Replay all three |
| The evidence is missing or changed | Replay it. Logs are never edited |

The command compares text. You still read each broken log once and confirm that the assertion is about the recorded trigger.
