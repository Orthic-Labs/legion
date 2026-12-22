# Legion hooks against Adrian's decisions

Audit of 22 December 2026. Code read: the 1.0.19 candidate, branch `fix/audit-1.0.19`. The installed 1.0.18 has the same rules. Nothing in the hooks was changed by this audit.

## Verdict

Legion does not do what was decided. On 3 November every Legion refusal of a shell command was removed, because Claude and Codex settings own permissions. They came back on 4 December. #214 (19 December) removed three questions and left the rest. The verification ladder stopped blocking, but still runs by itself on every prompt and at the end of every turn.

## Why the decisions were reopened

1. **The rebuild was ranked above the decision.** The decision was written in `LEGION-CANONICAL-SSOT.md` section 8 on 3 November (`1c4450c9`): "The Guard decides only Stop, not tool calls". On 4 December the 1.0 rebuild ported the old shell rules back (`ff6d0224`). The same day `2fddc881` told every agent in `AGENTS.md` that the rebuild's architecture wins where the two differ.
2. **It was missing from the file agents treat as binding.** `orthic/OWNER-DECISIONS.md` had no row for hooks, permissions or the ladder.
3. **An agent's wording was filed as the owner's.** #214 is headed "Owner decision". Its line "The denials stay" came from an agent, drawing on two reviews Adrian had pasted. No message of his was found that says it.
4. **Nothing failed when the rules returned.** A test was offered on 18 December and never written. Four more changes the same day (#228, #231, #232, #233) then grew the refusal code: 2,146 lines added and 226 removed across the shell-rule and push-check files since #214.
5. **On 22 December the Legion chat repeated the fault.** It read only rows L1 to L5, said nothing had been decided, and advised keeping rules that had been removed. It also spent 1.0.19 making the automatic checks faster when they should have gone.

## Each decision against the code

The comparison Adrian sent was checked line by line. All nine rows hold.

| Area | Decided | Now | Where |
|---|---|---|---|
| Shell permissions | The harness owns them | **Not done.** Ten built-in refusals remain. Seven should go: destructive, hidden execution, symlink, force push, secret, staged scope and push (git's own hooks already check secrets and pushes). The raw-build and run-halt refusals should go too | `gate_rules.go:1328-1419`, `live_shell_gate.go:67`, `live_run_halt.go:108-113` |
| The three git questions | Removed | **Done** in #214. A force-push refusal remains | `gate_rules.go:1383-1394` |
| Build proof | The gate's stored result, read at push | **Done** in git's pre-push hook. Extra raw-build refusals remain in the shell rules | `githooks.go:274`, `gate_rules.go:1416` |
| Verification ladder | Optional, only when run | **Half done.** Blocks nothing, still computed at session start, compaction and stop | `live_session_start.go:104-117`, `live_compact.go:112-117`, `stop_verify.go:616` |
| Tasks and lifecycle | Not automatic | **Not done.** The stop creates a task nobody asked for and moves its state | `stop_verify.go:491-505` |
| Working-tree snapshot | No surveillance | **Not done.** A temporary git index and tree on every prompt and every stop | `live_prompt.go:124-167`, `stop_verify.go:598` |
| Stop | Reopens once, for a concrete integrity finding | **Partly.** Unverified work no longer reopens it. The full diff inspection still runs | `stop_verify.go:429-450`, `:622-659` |
| Scope and plan order | Advice | **Partly.** Plan order is a note. Staging a file outside the scope is still refused | `gate_rules.go:1187-1269` |
| Cognition, Squeeze, routing | Keep; fewer repeated hints | **Kept.** 443 routing hints in this repository, with no measure of how many helped | `legion stats` |

## Do the hooks repeat Claude and Codex?

**For permissions, yes, and they override the settings.** A hook's refusal applies even where the harness is told not to ask.

| | Claude `settings.json` | Codex settings | Legion on top |
|---|---|---|---|
| Mode | Bypass permissions, main profile on both machines | Never ask, full access, both machines | Refuses anyway |
| Raw `cargo`, `rustc`, `rustdoc` | Mac: denied in both profiles | Mac: forbidden | Refused again |
| Force push, `git reset --hard` | Dell main profile: denied | Not found on the Mac | Force push to a protected branch refused again |
| `rm -rf` | Dell main profile: asks | Not found on the Mac | The destructive forms refused again |
| Subagent builds | Mac main profile: own hook | Not found | Refused again as a raw build |
| Secrets and unproven pushes | Not covered | Not covered | Checked in git's hooks **and** again in the shell rules |
| Symlinks, hidden execution | Not found | Not found | Refused |

The settings differ by machine. The Mac's profiles and the Dell's second profile do not list force pushes, `git reset --hard` or `rm -rf`, so once Legion's rules go, nothing there refuses them. Copying the Dell's lines across is the settings-side way to cover that.

**For the rest, no.** The settings have no switch for shortening output (777 outputs, about 1.1 million tokens saved here), naming the right skill, noticing a repeated failure, or carrying work across compaction. Claude and Codex only offer the hook points; Legion's plugin is what plugs into them.

Refusals recorded in this repository: hidden execution 17, protected files 13, loosening a rule 9, skipping a hook 8, symlinks 7, push 5, destructive 1, secrets 1. Legion does not record which were right. It also counts 230 hook errors.

## What the slow tests were

The same fault. Session start made 20 git calls, a prompt 15 and a stop 23 in a 60-file test repository. Most serve the snapshot, the ladder and the task state above. The tests drive those hooks hundreds of times.

## What is now recorded

- `orthic/OWNER-DECISIONS.md`: L6 permissions, L7 ladder, L8 stop, L9 what stays, L10 decisions are not reopened. His words are quoted; readings are marked.
- `AGENTS.md` and `docs/agent-rules.md`: his decisions stand above every document; read them first; a new shell refusal needs his quoted words.
- `LEGION-CANONICAL-SSOT.md` section 8, `ARCHITECTURE.md` sections 7 and 8, and C04 22D-1 to 22D-5: the same decisions, marked decided and not yet built.

## What has to change in the code

1. Remove the shell refusals (seven files, about 4,100 lines, some shared with parts that stay). Keep only the protection of Legion's own state, policy and git hooks.
2. Take the snapshot, depth, rungs, task creation and lifecycle moves out of session start, prompt, compaction and stop.
3. Make the stop read only the files the turn changed.
4. Stop repeating a routing hint when nothing changed.
5. Add the test that fails when a shell refusal returns.
6. In the same change, correct the Guard role text (`roster/guard/DOCTRINE.md` still says it asks the three removed questions), the `gate.*` settings in C08, and the generated catalog.

## Not checked

The Dell's Codex command rules (only its mode lines were read), the settings of Antigravity, Muse and Grok, and whether each past refusal was right. No independent review was run on this audit.
