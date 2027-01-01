# C07: Router (Arcane): role, intent, risk and conditions

> Current ownership amendment: the [canonical ownership boundary](../docs/LEGION-CANONICAL-SSOT.md#current-product-ownership-boundary) supersedes historical skill-library transfer, manifest ownership and Membrane selection proposals in this contract. Legion retains the pinned library and qualified host discovery interfaces. Existing schemas, route output, permission, invocation and release boundaries are unchanged; no new automatic selection is introduced.

Status: frozen at tag `contracts-1.0.1`; amended 4 Dec 2026 by L00 for Unified Agent Architecture R5.2 (`docs/architecture/unified-agent-architecture-handoff.md` LG-5, LG-6; pack sections 4.5 and 8). The amendment is a proposal (assumed, pack recommendation; ruling pending) [ruling 4]. Base: `ee742afb`.
Sources: `ARCHITECTURE.md` §6, §7, §15, `IMPLEMENTATION-PLAN.md` §3 (C07) and §4 (L04), `docs/plans/2026-12-04-legion-1.0.1-final-plan.md` (section 4, L04; section 8), and the R5.2 pack. The ScaleDown rules are the final plan's and are unchanged.

Lines marked "(defined here)" are not in the base plan or the pack.

C07 changes what the router decides. Before R5.2 Arcane classified a prompt into domains and offered skills from `catalog.json`. Now Arcane decides four things and nothing else (LG-5):

1. the **role** to attach,
2. the **intent**: `design` or `do`,
3. the **risk**: `L0` to `L3`,
4. the **task conditions** that switch on the conditional skills of an agent (C03).

R5.2 proposed that Membrane resolve skills from those conditions; that ownership proposal is superseded. Legion retains its packaged method library; the qualified host discovery surface consumes pinned methods. This ownership update does not change the historical router shape: it never reads a skill description or `library/manifest.json`, and never names a skill.

## Shape: the route

`classify` returns the route, a JSON object:

```json
{
  "role": "alchemist",
  "intent": "do",
  "risk": "L1",
  "conditions": {"domain": "engineering", "critical_path": false, "failure": false},
  "why": "imperative edit request; path rule core/**",
  "tier_used": 0,
  "abstained": false
}
```

| Key | Type | Rule |
| --- | --- | --- |
| `role` | role name or `null` | One of `legion`, `scout`, `sage`, `alchemist`, `alchemist-specialist`, `oracle`, `council`, `sentry` (never `arcane` or `guard`; C03-R09). `null` when `abstained` is true: the lead handles it inline |
| `intent` | `"design"` or `"do"` | Required, also when abstained (defined here) |
| `risk` | `"L0"`, `"L1"`, `"L2"` or `"L3"` | Provisional at the prompt. This is the depth dimension of 1.0.1 under R5.2's name; `depth_at_edit` and `depth_from_diff` keep their names and values |
| `conditions` | object | Exactly the keys `domain`, `critical_path`, `failure` (below) |
| `why` | string, at most 200 characters | The rule that matched |
| `tier_used` | `0` or `1` | Which tier decided |
| `abstained` | boolean | True when no role is attached |

Task conditions, the closed vocabulary that C03's `when` grammar uses together with `intent` and `risk`:

| Key | Values | Set from |
| --- | --- | --- |
| `domain` | `engineering`, `design`, `writing`, `research`, `marketing`, `operations`, `other` | The domain keyword tables and the path rules of `rules.json` (defined here). A fact about the work, not a skill choice |
| `critical_path` | boolean | A path of `depth.critical_paths` (C08) is named or edited |
| `failure` | boolean | A build or test failure is in the turn (`loop_guard` and `skill_records` record it) |

A new task condition is a C07 amendment. The route is printed by the tool `legion route <prompt>` and written to the state store `events` as a `route` record, so a supported host can read the conditions without importing Legion code. The historical Membrane-specific selection proposal is superseded; the route record grants no authority.

## Shape: intent and risk, two dimensions

Two separate questions decide the process (pack section 8). What the user asked for decides planning; what the change touches decides verification.

| Request | Intent | Planning | Verification (risk) |
| --- | --- | --- | --- |
| Fix a spelling error | `do` | None | `L0`: mechanical checks (R0) |
| Add a settings option | `do` | None | `L1`: Oracle light, R0 to R2 on the affected scope |
| Design a new subsystem | `design` | The design process | Deep when it is built |
| Fix a payment-processing bug | `do` | One Sage round before further edits (critical path) | `L3`: Oracle deep, R0 to R3 |
| Change the authentication architecture | `design` | The design process | `L3` |

- **The design process.** Sage is the design authority for the scope it is given: a frozen plan, isolated jurors once (the `council` workflow), the arbiter once if they disagree, and a decision record. The root lead stays the agent the user opened.
- **Doing.** No jury and no planning ceremony. One Oracle check sized to risk: none for trivial work, light for ordinary changes, deep for critical paths.
- **Invariant.** "Just do it" skips planning ceremony, never security or verification gates. A first edit to a critical path (migrations, auth, signing, entitlements, data deletion, payments, concurrency) raises the task to `L3`: one Sage round before more edits, Oracle deep and R0 to R3 (the 1.0.1 critical-path rule, unchanged). A `do` task that hits a material design question raises Sage once.
- **No loops.** Each step runs one round. A second round needs new evidence: a changed plan, a new failure, a new requirement (the 1.0.1 bounded escalation and loop guard, unchanged).
- **Override.** The user can override intent, never risk. Explicit wording ("design this", "just do it", "no jury") sets `intent`. No wording lowers `risk`; risk comes from the diff and the paths (C07-R04).

The router reports and does not run a process. `ARCHITECTURE.md` §7 states the processes. Outside engineering, risk follows the task contract's effect classes (reversible, irreversible destruction, spend, publication): work that publishes, spends or destroys irreversibly is not `L0` or `L1` whatever the wording (pack section 8; defined here as a floor of `L2`; the effect classes belong to the host's task contract and are not specified in Legion).

## Shape: rules.json (defined here)

```json
{
  "schema": 2,
  "roles": ["legion", "scout", "sage", "alchemist", "alchemist-specialist", "oracle", "council", "sentry"],
  "domains": ["engineering", "design", "writing", "research", "marketing", "operations", "other"],
  "intent": {"design": ["design", "architect", "propose"], "do": ["fix", "add", "rename"]},
  "explicit": {"/oracle": "oracle", "/council": "council", "/watchdog": "sentry", "/wake": "sentry", "/alchemist": "alchemist"},
  "events": {"UserPromptSubmit": ["router"]},
  "depth": {"l0_max_files": 1, "l0_max_changed_lines": 19, "l2_min_packages": 2, "l3_min_packages": 3}
}
```

The word lists and the `events` values above are examples only; the tables are L04's, built from `ARCHITECTURE.md` §5, §7 and the C03 triggers. `explicit` maps the commands a user types to a role. There are no `aliases` and no skill names in `rules.json`: the alias stubs are agent commands (C02), and a prompt that names a skill gets no router entry of its own.

## Shape: functions

Retired on 18 December 2026: the Python signatures `classify(prompt, cfg, rules) -> dict`, `depth_at_edit(path, cfg) -> str` and `depth_from_diff(paths, changed_lines, packages, new_dependency, public_api, cfg) -> str`. The Go successors in `internal/route` are `Classify(prompt, cfg, rules, facts) (Route, error)` (`classify.go`), `DepthAtEdit(path, cfg) string` and `DepthFromDiff(...) string` (`paths.go`); the names in the next paragraph refer to them.

`classify` returns the route above. `depth_at_edit` and `depth_from_diff` return one risk level (`"L0"` to `"L3"`); their names and behavior are the 1.0.1 ones, so the Guard modules that call them need no change.

Example:

```json
{"role":"alchemist","intent":"do","risk":"L1","conditions":{"domain":"engineering","critical_path":false,"failure":true},"why":"failing test output; path rule core/**","tier_used":0,"abstained":false}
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

- C07-R01. (Retired by R5.2.) `catalog.json` and `catalog.py` no longer exist. The skill manifest is `library/manifest.json`, built by the library loader `tools/library/manifest.py` (C02-R10; retired on 18 December 2026, successor `LibFlavorTools` in `internal/gatetools/libmanifest.go`). The router never reads it.
- C07-R02. `rules.json` has the keys above, `schema` is `2`, every `explicit` target is in `roles`, and no skill name or alias appears in it. A violation fails the build.
- C07-R03. `classify` runs tier 0 first: explicit commands, event rules, path rules, domain keyword tables, intent keyword tables, task contract, cached decisions (`ARCHITECTURE.md` §7).
- C07-R04. Risk comes from the diff and the paths: `depth_at_edit` and `depth_from_diff`. Words in the agent's message are never a risk signal, and a user's wording never lowers risk. The prompt sets only the provisional risk (defined here).
- C07-R05. Tier 1, the small model, is off by default. It starts in shadow mode, runs only when tier 0 is ambiguous, may abstain, never runs on routine hook events, and never grants permission or certifies work (`ARCHITECTURE.md` §7).
- C07-R06. No model call happens on any hook event, except the three opt-in paths C08 defines, each off by default: router tier 1 on `prompt` (`router.use_model`, `router.shadow`, `router.min_p`; C07-R05), the gray-zone model of `bash_gate` (`gate.use_model`, inert while `decide.backend` is `off`; it never decides in a mandatory module, C04's decision table) and the injection screen (`screen.enabled`, `screen.min_chars`, `screen.flag_p`) on `post_tool`. No other hook event calls a model, and the commit classifier runs detached from the `post-commit` git hook, not on a hook event (C07-R14).
- C07-R07. The ScaleDown backend of `decide` serves the commit classifier only. The stop, loop and squeeze hooks never call it.
- C07-R08. The commit classifier starts in shadow mode. It turns on only after the accuracy test passes: 40 labelled commits, 20 repeats and 20 non-repeats. Pass means at least 18 of the 20 repeats flagged and at most 2 of the 20 non-repeats flagged.
- C07-R09. Tier 1 and the ScaleDown backend are separate settings. The ScaleDown backend is not a tier-1 router model (defined here).
- C07-R10. The router output on a hook is one context line of at most 300 characters per turn (`ARCHITECTURE.md` §7), of the form `legion route: role=<role or none>; intent=<design|do>; risk=<L0..L3>; domain=<domain>`, with `critical_path` and `failure` appended only when true. A failure in the engineering domain also appends `skill=legion:debug`; the line names no other skill. CodeRight and `legion route` get the structured route.
- C07-R11. The routing test set has at least 200 labelled prompts, 30% of them needing no role (`role` null). Each row is `{"prompt", "role", "intent", "risk", "conditions"}`. Pass means at least 90% top-1 role, at least 90% intent, at least 90% correct abstention, at least 90% of risk within one level of the label, and no prompt that names a critical-path term labelled `L2` or higher is answered `L0` or `L1` (Q25, amended). The routing fixture does not include skill-choice labels. Retain any separate skill-choice evaluation evidence with Legion's method ownership; do not transfer it to Membrane or introduce automatic skill selection through C07. The route schema and scoring criteria remain unchanged.
- C07-R12. The router function is `classify.classify` in `core/router/classify.py`, retired on 18 December 2026; its successor is `Classify` in `internal/route`. The ScaleDown client is `scaledown.classify` in `core/lib/scaledown.py` (C13), retired on 18 December 2026; its successor is `Classify` in `internal/scaledown`. The two are never imported under one name.
- C07-R13. The `decide` ScaleDown backend uses the Classify call (C13). The Decisions endpoint that tightloop's `scaledown` backend calls (`tl.py:669`) is not carried into the commit classifier (defined here).
- C07-R14. The commit classifier is the tool `legion decide`. Legion's `post-commit` git hook starts it detached after every commit, so it never delays or blocks the commit. It is off by default and then makes no external call. It runs only when turned on (`decide.commit_classifier` `on`, with an approved corpus file in `decide.commit_corpus` and a ScaleDown key) or when `decide.backend` is `scaledown`, and it stays in shadow mode until `commit-accuracy` passes. When it is on, it sends the commit's diff (cut at a stated size) and the matching corpus rows to ScaleDown (defined here; ARCH §15).
- C07-R15. The router attaches a role and reports conditions; it starts no process. A `design` route never runs jurors by itself, and a `do` route never runs a jury or a planning ceremony. No second round runs without new evidence (LG-6).
- C07-R16. "Just do it" skips planning ceremony and never a security or verification gate: a first edit to a critical path raises risk to `L3` whatever the intent.
- C07-R17. The route is the only interface to skill resolution. A condition key outside the three above, or a route that names a skill, is an error.
- C07-R18 (19 December 2026; #205). A prompt that is a message from another chat (a Pulse header line `[Pulse Chat …]` followed by the message, or a `<cross-session-message>` element) is routed by its body, and the route line is injected as for a typed prompt; its `route` event carries `peer` true. It stays untyped for everything else: it is never read as a standing order and it grants nothing. An envelope with no body, and every other untyped prompt, is still not routed. Not covered: a message a peer delivers as another hook's output (a wake line in the prompt with the body in hook context, or a stop reason); the router sees only its own event's prompt.

## Not verified

- The ScaleDown host. The code calls `api.scaledown.xyz`; ScaleDown's docs say `api.scaledown.ai`. C13 carries the same note.
- The accuracy test has not run. The 40 labelled commits are not Legion's. The loop-exit plan (master v6, E5) gives the labels to the HR chat and the corpus, and gives the classifier calls to Pulse. Legion supplies the client only and holds no label file.
- What counts as a repeat is not defined in this repository. The labels come from the HR chat and the corpus (master v6, E5).
- Whether `decide` keeps the Decisions endpoint. The final plan says L04 ports the Classify call. It does not say the Decisions call is dropped.
- The event-to-procedure map in `rules.json.events` (L04 builds it).
- Historical, superseded proposal: Membrane resolution from task conditions. No new selection interface is required by the current ownership amendment. `legion route` and the `route` event record are the smallest local stand-in.
- The effect-class floor of `L2` for work outside engineering. The pack says such work gets a deep check and an exact-payload approval but names no router rule.
- Whether `tier` (C02) can stay in the library skills' frontmatter. The pack says domain tiers leave Legion; they are kept here only as the plugin projection's exposure class, because the 1.0.1 skills already carry them. Changes to that qualified projection require the Legion owner and compatibility evidence.
