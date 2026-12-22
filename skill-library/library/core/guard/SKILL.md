---
name: guard
description: "Session safety switches the hooks enforce: freeze edits to a directory, careful mode, active plan, lane, approvals, status."
disable-model-invocation: true
argument-hint: "freeze <dir> | unfreeze | careful on|off | plan <file>|off | lane <glob>...|off | pending | reset-failures | status"
allowed-tools: ["Bash(legion guard *)"]
metadata:
  legion:
    domain: core
    tier: user-only
    triggers: [freeze, careful mode, approve]
    version: 1.0.1
    effects: [process-exec]
    host_requirements: [lg-guard, lg-task]
    phone_capable: false
---
Run `legion guard $ARGUMENTS` and report the resulting state in one line.

- **freeze <dir>**: the edit hook denies edits outside `<dir>`; the stop gate also flags files changed outside it by any tool (`sed -i`, scripts), so the freeze holds for shell edits too.
- **careful on**: records that the owner wants care, shown at session start. It decides no command: approvals for pushes, deletes and deploys belong in the host's own permission settings.
- **plan <file>**: makes that plan the active scope; the stop gate flags changed files the plan never mentions. `plan off` clears it.
- **lane <glob>... | off**: limits this checkout's edits to the globs, one lane's owned paths.
- **pending** and **approve**: list and grant approvals queued by an older release. Legion queues none for shell commands now; the host's own settings ask. `approve` is the owner's, in their own terminal.
- **reset-failures** [all]: clears this task's failure history in the loop guard's ledger, shared across sessions and agents; `all` clears every task. It also releases a halt.
- **config** `set|unset|show` and **signer** `enroll|unsign|status`: owner-terminal rule changes.
- Loosening a guard (`unfreeze`, `careful off`, `plan off`, `reset-failures`) or the task contract (`legion task amend`, `off`, `close --force`) from the agent's shell is denied and asks the owner first; `approve` is blocked for the agent entirely. Never run it yourself.
