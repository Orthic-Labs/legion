# C07: Router and catalog

Status: frozen at tag `contracts-1.0.1`. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §6, §7, §15, `IMPLEMENTATION-PLAN.md` §3 (C07) and §4 (L04), and `docs/plans/2026-12-04-legion-1.0.1-final-plan.md` (section 4, L04; section 8). The ScaleDown rules are the final plan's.

Lines marked "(defined here)" are not in the base plan. Two keys of `catalog.json` and `rules.json` are shaped here because the base plan names the schemas without fields.

## Shape: catalog.json (defined here)

```json
{
  "schema": 1,
  "skills": [
    {
      "name": "debug",
      "domain": "engineering",
      "tier": "always",
      "description": "<C02 description>",
      "paths": [],
      "triggers": [],
      "roles": [],
      "disable_model_invocation": false,
      "alias_of": null
    }
  ]
}
```

One entry per skill, sorted by `name`. Values copy the SKILL.md frontmatter (C02). `alias_of` is non-null only when `tier` is `alias`.

## Shape: rules.json (defined here)

```json
{
  "schema": 1,
  "domains": ["core", "engineering", "design", "writing", "research", "marketing", "operations"],
  "aliases": {"debugger": "debug", "dispatch": "build", "tasklist": "plan", "delivery": "commit", "gotchas": "learn"},
  "events": {"UserPromptSubmit": ["router"], "PostCompact": ["handoff"]},
  "depth": {"l0_max_files": 1, "l0_max_changed_lines": 19, "l2_min_packages": 2, "l3_min_packages": 3}
}
```

The `events` values above are an example only. The event-to-procedure map is L04's, built from `ARCHITECTURE.md` §6.

## Shape: functions

```python
classify(prompt: str, cfg: dict, catalog: dict, rules: dict) -> dict
depth_at_edit(path: str, cfg: dict) -> str
depth_from_diff(paths: list[str], changed_lines: int, packages: list[str],
                new_dependency: bool, public_api: bool, cfg: dict) -> str
```

`classify` returns:

| Key | Type | Rule |
| --- | --- | --- |
| `domains` | list of string | Domain enum values only. |
| `skills` | list of string | Skill names from the catalog. |
| `depth` | `"L0"`, `"L1"`, `"L2"` or `"L3"` | Provisional at the prompt (defined here). |
| `why` | string, at most 200 characters | The rule that matched. |
| `tier_used` | `0` or `1` | Which tier decided. |
| `abstained` | boolean | True when no skill is offered. |

`depth_at_edit` and `depth_from_diff` return one depth value (defined here).

Example:

```json
{"domains":["engineering"],"skills":["debug"],"depth":"L1","why":"failing test output; path rule core/**","tier_used":0,"abstained":false}
```

Illustrative.

## Depth

| Level | Signal (`ARCHITECTURE.md` §7) |
| --- | --- |
| L0 | One file, fewer than 20 changed lines, docs or non-code, no public API or critical path |
| L1 | At most one package, no critical path |
| L2 | More than one package, a new dependency, or a public API change |
| L3 | A critical path (`depth.critical_paths` in C08), a cross-repository change, or at least 3 packages |

The thresholds are in `rules.json.depth`. `critical_paths` comes from the config (C08), not from `rules.json`.

## Rules

- C07-R01. `catalog.py` emits `catalog.json` only after C02-R10 passes, and sorts it by `name`.
- C07-R02. `rules.json` has the keys above. An alias target that is not a catalog skill fails the build.
- C07-R03. `classify` runs tier 0 first: explicit names and aliases, event rules, path rules, domain keyword tables, task contract, cached decisions (`ARCHITECTURE.md` §7).
- C07-R04. Depth comes from the diff and the paths: `depth_at_edit` and `depth_from_diff`. Words in the agent's message are never a depth signal. The prompt sets only the provisional depth (defined here).
- C07-R05. Tier 1, the small model, is off by default. It starts in shadow mode, runs only when tier 0 is ambiguous, may abstain, never runs on routine hook events, and never grants permission or certifies work (`ARCHITECTURE.md` §7).
- C07-R06. No model call happens on any hook event, except the three opt-in paths C08 defines, each off by default: router tier 1 on `prompt` (`router.use_model`, `router.shadow`, `router.min_p`; C07-R05), the gray-zone model of `bash_gate` (`gate.use_model`, inert while `decide.backend` is `off`; it never decides in a mandatory module, C04's decision table) and the injection screen (`screen.enabled`, `screen.min_chars`, `screen.flag_p`) on `post_tool`. No other hook event calls a model, and the commit classifier is not a hook event (C07-R14).
- C07-R07. The ScaleDown backend of `decide` serves the commit classifier only. The stop, loop and squeeze hooks never call it.
- C07-R08. The commit classifier starts in shadow mode. It turns on only after the accuracy test passes: 40 labelled commits, 20 repeats and 20 non-repeats. Pass means at least 18 of the 20 repeats flagged and at most 2 of the 20 non-repeats flagged.
- C07-R09. Tier 1 and the ScaleDown backend are separate settings. The ScaleDown backend is not a tier-1 router model (defined here).
- C07-R10. The router output is one context line of at most 300 characters per turn (`ARCHITECTURE.md` §7).
- C07-R11. The routing test set has at least 200 labelled prompts, 30% of them needing no skill. Pass means at least 90% top-1 domain and at least 90% correct abstention (Q25).
- C07-R12. The router function is `classify.classify` in `core/router/classify.py`. The ScaleDown client is `scaledown.classify` in `core/lib/scaledown.py` (C13). The two are never imported under one name.
- C07-R13. The `decide` ScaleDown backend uses the Classify call (C13). The Decisions endpoint that tightloop's `scaledown` backend calls (`tl.py:669`) is not carried into the commit classifier (defined here).
- C07-R14. The commit classifier is not a hook. It is the tool `lg-decide`, which a person or a run tool starts explicitly. It is opt-in and starts in shadow mode. When it is on, it sends the commit's diff (cut at a stated size) and the matching corpus rows to ScaleDown (defined here; ARCH §15).

## Not verified

- The ScaleDown host. The code calls `api.scaledown.xyz`; ScaleDown's docs say `api.scaledown.ai`. C13 carries the same note.
- The accuracy test has not run. The 40 labelled commits are not Legion's. The loop-exit plan (master v6, E5) gives the labels to the HR chat and the corpus, and gives the classifier calls to Pulse. Legion supplies the client only and holds no label file.
- What counts as a repeat is not defined in this repository. The labels come from the HR chat and the corpus (master v6, E5).
- Whether `decide` keeps the Decisions endpoint. The final plan says L04 ports the Classify call. It does not say the Decisions call is dropped.
- The event-to-procedure map in `rules.json.events` (L04 builds it).
