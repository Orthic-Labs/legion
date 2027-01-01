# Dispatch review · keep the delegation rules, repair discovery & handoff

**Verdict** — Useful for bounded edits. Incomplete as a standalone Claude-to-Savant handoff. Keep the alias thin. Give the shared procedure an explicit preparation mode that returns instructions without starting execution.

## What I checked

Paths below that name `membrane/skill-library/` are historical. Legion `skill-library/` remains the active source; the former final move is superseded. I followed the [Dispatch entry](../../../skills/dispatch/SKILL.md) into the pinned Pulse source, read `membrane/skill-library/library/engineering/build/SKILL.md` & `references/parallel.md`, ran `legion ctx` & used the rules to author the three first-batch assignments. An independent Oracle inspected the existing procedure. No Savant session, install, model bridge, build or live migration was exercised.

| Finding | Evidence | Recommended change |
|---|---|---|
| Keep the delegation discipline | [Alchemist manual](../../../skills/alchemist/references/manual.md) & parallel reference lines 9–22, 42–50, 75–86 | Fresh context, explicit write ownership, root-only verification, scoped recovery & compact returns survive. |
| Planning can be mistaken for execution | Dispatch is an alias. Build lines 18–20 select a plan, including the latest by default, then activate it. | A3 separates preparation from execution. A guide-only request must produce cards without activating a guard, launching workers or editing implementation files. |
| Scheduling contradicts itself | Build line 35 includes three slices in both inline & parallel conditions. Parallel reference lines 44–46 require one owner, while line 60 permits serialized writes under dependency. | A3 defines scheduling precedence. Maintain one writer per file within the change. Retire a stale assignment before replacement. |
| Role does not identify a model connection | Parallel reference lines 24–40 assigns tiers & describes native host spawning. [Alchemist](../../../skills/alchemist/SKILL.md) supplies no external gateway. | Bind actual host, model identity, capabilities & delivery route per job. Accept a manual return only after local inspection. Do not advertise automated Savant dispatch without a real invocation. |
| Source & older catalog disagree | [Older catalog](../../../src/registry/skills/index.json#L776) declares a producing workflow & references absent `skills/manifests/dispatch.json`. [Generator](../../../engine/bins/legion-dev/src/generators/skill_catalog.rs) names this output. | B1 traces live consumers. Correct the owner or retire obsolete routing after consumer proof. A historical row alone does not establish a runtime failure. |

## Why a bare /legion is missing here

The installed Codex plugin 1.0.1 declares [one skills directory](../../../.codex-plugin/plugin.json). Ten command entries appear in this session, including `legion:dispatch`. None is named `legion`. The cached plugin has 45 additional skills under `library/`, outside that declared directory. Neither `legion:build` nor a separately projected `legion-build` appeared in the active list. The two Build copies also differ in the declared host tools. The parallel reference matches after newline normalization.

[Installer code](../../../bin/lg-install#L671) collects library skills plus commands, renames them with a hyphenated prefix & writes a separate projection when requested. Host discovery, alias resolution & model routing are three distinct checks. No install was performed.

For this session, write **use legion:dispatch** in your request. For other surfaces, [OpenAI's skill guide](https://developers.openai.com/codex/skills/) describes explicit invocation. It documents `/skills` or `$` for CLI & IDE. Desktop menu rendering was not directly inspected. A literal `/legion` command would require a corresponding entry & host support. Fix missing targets first.

## Acceptance examples for A3 & B1

| Input | Required observation |
|---|---|
| “Write dispatches only” with an unrelated recent plan | Cards returned. No unrelated activation or worker launch. |
| Exactly three independent ready tasks, explicitly parallel | Three different owners within capacity. One integration owner. |
| Two tasks share a file with alternate casing | Conflict detected before dispatch. One final owner. |
| Requested executor inaccessible | Explicit manual route or unavailable status. No claim of native execution. |
| Conflicting base or stale return | Quarantine only the affected result. Refresh scope before reuse. |
| Alias present, target missing or digest mismatched | Name the missing or mismatched dependency. Never execute a different skill silently. |
| Worker says “all tests passed” without verified output | Inspect source, mark tests unverified, reserve acceptance for integration owner. |

[Baselines & launch instructions](README.md) · [Follow-up assignments](NEXT.md)
