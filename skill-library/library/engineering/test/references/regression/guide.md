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
| `test` | Stable test ID. A historical entry without one cannot earn direct credit |
| `command` | Argument array. Include `{case}`, `{test}` & `{result}` once each as separate arguments to the check |
| `files` | The check's own files. The current version of each is put into every copy, because the check is usually younger than the failure |
| `setup` | Optional preparation. If it fails, the run proves nothing |
| `cleanup` | Optional. Runs on every exit, also after a timeout or Ctrl+C |
| `failure` | Exact reason for the named failure |
| `passed` | Exact reason for the named pass |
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

`record` retains redacted history. It cannot earn direct credit. Orthic replay uses approved Go tests through Gate, even when the product is Rust. Preserve earlier reports as historical evidence.

## What makes a case direct

Run from a clean checkout with `--current HEAD`. The runner resolves each commit, copies its files, overlays the current check files & measures the result. Setup may add dependencies. It may not replace an input. Replay records the host, resolved tools, arguments, timings & evidence hashes. Each phase has its own log. Cleanup runs even on interruption.

Only the check receives a fresh `{result}` path. After running the named test, the checker writes exactly one JSON object there before it exits. The failure object for case R1 in the example looks like this.

```json
{"schema":1,"case":"R1","test":"preserve-primary-shortcut","status":"fail","reason":"primary shortcut was dropped"}
```

The broken revision must exit 1 with the registered failure reason. The fixed & current revisions must exit 0 with `status` set to `pass` & the registered pass reason. Use only stable, nonprivate reasons. Logs never decide the outcome. A missing, duplicate or different result, changed input, timeout or failed cleanup invalidates the attempt. Replay after a source, host, tool or check change.

Report detection & enforcement separately. To count enforcement, break the observed behavior & confirm that the ordinary required route fails for that test. Restore the code & verify the same route passes. Keep every blocked incident in the denominator.
