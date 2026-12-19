---
name: spec
description: Turn a conversation or brief into a spec with testable acceptance criteria and a task contract; no interview.
argument-hint: "[brief path | --issue]"
metadata:
  legion:
    domain: engineering
    tier: always
    triggers: [write a spec, acceptance criteria]
    version: 1.0.1
    effects: [source-read, artifact-write, process-exec, network-request]
    host_requirements: [legion task, github-cli, legion verify]
    phone_capable: false
---
# spec: conversation to executable spec

1. Source: the `$ARGUMENTS` path, else the latest `.legion/briefs/*.md`, else this conversation. Do not re-interview; mark unknowns as Open questions.
2. Write `.legion/specs/<slug>.md`, at most 1.5 pages:
   - **Problem** (2 to 3 lines) and **Users**.
   - **Behavior**: numbered acceptance criteria, each observable and testable (Given/When/Then, or input to output) and citing the user's words it comes from. The first is the command a real user would run on the real thing.
   - **Interfaces touched**: public APIs, CLI flags, schemas, events, with the caller's view (a 3 to 5 line usage example).
   - **Non-goals**, **Constraints**, **Open questions**.
   - **Verification**: which tests or commands prove each criterion.
3. **Fix the contract** so "done" is checked, not claimed: turn the acceptance criteria into the active task:
   `legion task new "<title>" --accept "<criterion> :: <command that proves it>" ... --scope "<glob>"`.
   Give every criterion a check command when one can exist (a specific test, a CLI call with expected output); the rest are manual and the user confirms them. `legion verify` then runs each check as a gate, and the stop gate holds the task unverified until they pass. Changing the contract later (`legion task amend`) needs the user's OK.
4. With `--issue` and a working `gh`: `gh issue create --title "<title>" --body-file .legion/specs/<slug>.md`, and print the URL. Filing an issue on a public repository is publication: show the draft and ask once first.

Next: `legion:plan .legion/specs/<slug>.md`.
